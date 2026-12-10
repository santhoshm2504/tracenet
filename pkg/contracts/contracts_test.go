package contracts_test

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/santhosh/tracenet/pkg/contracts"
)

func TestDateJSONRoundTrip(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		input   string
		want    string
		wantErr bool
	}{
		{
			name:  "valid date",
			input: `"2026-06-10"`,
			want:  `"2026-06-10"`,
		},
		{
			name:    "invalid format",
			input:   `"06/10/2026"`,
			wantErr: true,
		},
		{
			name:    "empty string",
			input:   `""`,
			wantErr: true,
		},
		{
			name:    "non-string json",
			input:   `12345`,
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var d contracts.Date
			err := json.Unmarshal([]byte(tc.input), &d)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error for input %s, got nil", tc.input)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected unmarshal error: %v", err)
			}

			got, err := json.Marshal(d)
			if err != nil {
				t.Fatalf("unexpected marshal error: %v", err)
			}
			if string(got) != tc.want {
				t.Fatalf("got %s, want %s", string(got), tc.want)
			}
		})
	}
}

func TestEventEnvelopeValidate(t *testing.T) {
	t.Parallel()

	shipDate := contracts.MustParseDate("2026-06-10")
	deliveryDate := contracts.MustParseDate("2026-06-18")
	orderDate := contracts.MustParseDate("2026-06-01")
	now := time.Date(2026, 6, 1, 10, 0, 0, 0, time.UTC)

	validEnvelope := func() contracts.EventEnvelope {
		return contracts.EventEnvelope{
			EventID:      "evt-1",
			PONumber:     "PO-1001",
			SourceSystem: contracts.SourceSystemManufacturer,
			CapturedAt:   now,
			Payload: contracts.ManufacturerPurchaseOrder{
				PONumber:                "PO-1001",
				ManufacturerOrderNumber: "MFG-9001",
				DistributorName:         "distributor-1",
				ManufacturerName:        "manufacturer-1",
				Status:                  contracts.POStatusOpen,
				OrderDate:               orderDate,
				SourceUpdatedAt:         now,
				LineItems: []contracts.LineItem{
					{
						LineItemNumber: 1,
						Product: contracts.Product{
							ProductNumber:    "SKU-100",
							Description:      "product-1",
							Category:         "category-1",
							ManufacturerName: "manufacturer-1",
						},
						QuantityOrdered:   100,
						QuantityShipped:   20,
						QuantityRemaining: 80,
						LineStatus:        contracts.LineStatusOpen,
						Shipments: []contracts.Shipment{
							{
								ShipmentID:            "SHP-1001-1",
								LineItemNumber:        1,
								EstimatedShipmentDate: shipDate,
								EstimatedDeliveryDate: deliveryDate,
								Carrier:               "carrier-1",
								TrackingNumber:        "TRK-001",
								ShipmentStatus:        contracts.ShipmentStatusPlanned,
							},
						},
					},
				},
			},
		}
	}

	tests := []struct {
		name    string
		mutate  func(*contracts.EventEnvelope)
		wantErr error
	}{
		{
			name:   "valid envelope",
			mutate: func(*contracts.EventEnvelope) {},
		},
		{
			name: "missing event id",
			mutate: func(e *contracts.EventEnvelope) {
				e.EventID = ""
			},
			wantErr: contracts.ErrInvalidEvent,
		},
		{
			name: "missing po number",
			mutate: func(e *contracts.EventEnvelope) {
				e.PONumber = ""
			},
			wantErr: contracts.ErrInvalidEvent,
		},
		{
			name: "mismatched payload po number",
			mutate: func(e *contracts.EventEnvelope) {
				e.Payload.PONumber = "PO-9999"
			},
			wantErr: contracts.ErrInvalidEvent,
		},
		{
			name: "missing captured at",
			mutate: func(e *contracts.EventEnvelope) {
				e.CapturedAt = time.Time{}
			},
			wantErr: contracts.ErrInvalidEvent,
		},
		{
			name: "missing shipment id",
			mutate: func(e *contracts.EventEnvelope) {
				e.Payload.LineItems[0].Shipments[0].ShipmentID = ""
			},
			wantErr: contracts.ErrInvalidEvent,
		},
		{
			name: "missing estimated shipment date",
			mutate: func(e *contracts.EventEnvelope) {
				e.Payload.LineItems[0].Shipments[0].EstimatedShipmentDate = contracts.Date{}
			},
			wantErr: contracts.ErrInvalidEvent,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			env := validEnvelope()
			tc.mutate(&env)

			err := env.Validate()
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("got error %v, want %v", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected validation error: %v", err)
			}
		})
	}
}
