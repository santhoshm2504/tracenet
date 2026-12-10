package distributor_test

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/santhosh/tracenet/internal/distributor"
	"github.com/santhosh/tracenet/pkg/contracts"
)

var fixedNow = time.Date(2026, 6, 1, 10, 0, 0, 0, time.UTC)

func newTestServer(t *testing.T) *httptest.Server {
	t.Helper()

	now := func() time.Time { return fixedNow }
	store, err := distributor.LoadSeed(now)
	if err != nil {
		t.Fatalf("load seed: %v", err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	srv := httptest.NewServer(distributor.NewHandler(store, logger, now))
	t.Cleanup(srv.Close)
	return srv
}

func validWriteBack(po string) contracts.WriteBackRequest {
	return contracts.WriteBackRequest{
		PONumber:                      po,
		LineItemNumber:                1,
		ProductNumber:                 "SKU-100",
		ProductDescription:            "product-1",
		ShipmentID:                    "SHP-1001-1",
		PreviousEstimatedShipmentDate: contracts.MustParseDate("2026-06-10"),
		NewEstimatedShipmentDate:      contracts.MustParseDate("2026-06-15"),
		ShipmentStatus:                contracts.ShipmentStatusPlanned,
		Carrier:                       "carrier-1",
		TrackingNumber:                "TRK-1001-A",
		ChangeDetectedAt:              fixedNow,
		CorrelationID:                 "evt-1",
	}
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()

	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return b
}

func postWriteBack(t *testing.T, srv *httptest.Server, path string, body []byte) *http.Response {
	t.Helper()

	resp, err := http.Post(srv.URL+"/purchase-orders/"+path+"/write-back", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatalf("post write-back: %v", err)
	}
	t.Cleanup(func() {
		if err := resp.Body.Close(); err != nil {
			t.Logf("close body: %v", err)
		}
	})
	return resp
}

func getJSON[T any](t *testing.T, srv *httptest.Server, path string) T {
	t.Helper()

	resp, err := http.Get(srv.URL + path)
	if err != nil {
		t.Fatalf("get %s: %v", path, err)
	}
	defer func() {
		if err := resp.Body.Close(); err != nil {
			t.Logf("close body: %v", err)
		}
	}()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("get %s: status %d", path, resp.StatusCode)
	}
	var out T
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
	return out
}

func TestWriteBackStatusCodes(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		path string
		req  func() contracts.WriteBackRequest
		raw  []byte
		want int
	}{
		{
			name: "valid",
			path: "PO-1001",
			req:  func() contracts.WriteBackRequest { return validWriteBack("PO-1001") },
			want: http.StatusOK,
		},
		{
			name: "unknown purchase order",
			path: "PO-9999",
			req:  func() contracts.WriteBackRequest { return validWriteBack("PO-9999") },
			want: http.StatusNotFound,
		},
		{
			name: "path and body po mismatch",
			path: "PO-1001",
			req:  func() contracts.WriteBackRequest { return validWriteBack("PO-1002") },
			want: http.StatusBadRequest,
		},
		{
			name: "missing correlation id",
			path: "PO-1001",
			req: func() contracts.WriteBackRequest {
				r := validWriteBack("PO-1001")
				r.CorrelationID = ""
				return r
			},
			want: http.StatusBadRequest,
		},
		{
			name: "missing new shipment date",
			path: "PO-1001",
			req: func() contracts.WriteBackRequest {
				r := validWriteBack("PO-1001")
				r.NewEstimatedShipmentDate = contracts.Date{}
				return r
			},
			want: http.StatusBadRequest,
		},
		{
			name: "missing shipment id",
			path: "PO-1001",
			req: func() contracts.WriteBackRequest {
				r := validWriteBack("PO-1001")
				r.ShipmentID = ""
				return r
			},
			want: http.StatusBadRequest,
		},
		{
			name: "malformed json",
			path: "PO-1001",
			raw:  []byte(`{"po_number":`),
			want: http.StatusBadRequest,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			srv := newTestServer(t)
			body := tc.raw
			if body == nil {
				body = mustJSON(t, tc.req())
			}

			resp := postWriteBack(t, srv, tc.path, body)
			if resp.StatusCode != tc.want {
				t.Fatalf("status %d, want %d", resp.StatusCode, tc.want)
			}

			stored := getJSON[[]distributor.ReceivedWriteBack](t, srv, "/write-backs")
			wantStored := 0
			if tc.want == http.StatusOK {
				wantStored = 1
			}
			if len(stored) != wantStored {
				t.Fatalf("stored %d write-backs, want %d", len(stored), wantStored)
			}
		})
	}
}

func TestWriteBackIsIdempotentOnCorrelationAndShipment(t *testing.T) {
	t.Parallel()

	srv := newTestServer(t)
	body := mustJSON(t, validWriteBack("PO-1001"))

	first := postWriteBack(t, srv, "PO-1001", body)
	if first.StatusCode != http.StatusOK {
		t.Fatalf("first status %d", first.StatusCode)
	}
	var firstBody contracts.WriteBackResponse
	if err := json.NewDecoder(first.Body).Decode(&firstBody); err != nil {
		t.Fatalf("decode first: %v", err)
	}

	second := postWriteBack(t, srv, "PO-1001", body)
	if second.StatusCode != http.StatusOK {
		t.Fatalf("second status %d", second.StatusCode)
	}
	var secondBody contracts.WriteBackResponse
	if err := json.NewDecoder(second.Body).Decode(&secondBody); err != nil {
		t.Fatalf("decode second: %v", err)
	}

	if !secondBody.Accepted || secondBody.Message == firstBody.Message {
		t.Fatalf("duplicate not reported: first %q second %q", firstBody.Message, secondBody.Message)
	}

	stored := getJSON[[]distributor.ReceivedWriteBack](t, srv, "/write-backs")
	if len(stored) != 1 {
		t.Fatalf("duplicate stored twice: %d entries", len(stored))
	}

	other := validWriteBack("PO-1001")
	other.CorrelationID = "evt-2"
	postWriteBack(t, srv, "PO-1001", mustJSON(t, other))

	stored = getJSON[[]distributor.ReceivedWriteBack](t, srv, "/write-backs")
	if len(stored) != 2 {
		t.Fatalf("distinct correlation id should be stored: %d entries", len(stored))
	}
}
