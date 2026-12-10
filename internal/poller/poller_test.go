package poller_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"slices"
	"testing"
	"time"

	"github.com/santhosh/tracenet/internal/poller"
	"github.com/santhosh/tracenet/pkg/contracts"
)

var fixedNow = time.Date(2026, 6, 1, 10, 0, 0, 0, time.UTC)

type fakeDistributor struct {
	orders []contracts.DistributorPurchaseOrder
	err    error
}

func (f *fakeDistributor) ListPurchaseOrders(context.Context) ([]contracts.DistributorPurchaseOrder, error) {
	return f.orders, f.err
}

type fakeManufacturer struct {
	status string
	failOn map[string]bool
	calls  []string
}

func (f *fakeManufacturer) GetPurchaseOrder(_ context.Context, poNumber string) (contracts.ManufacturerPurchaseOrder, error) {
	f.calls = append(f.calls, poNumber)
	if f.failOn[poNumber] {
		return contracts.ManufacturerPurchaseOrder{}, errors.New("manufacturer unavailable")
	}
	status := f.status
	if status == "" {
		status = "OPEN"
	}
	return contracts.ManufacturerPurchaseOrder{
		PONumber:         poNumber,
		ManufacturerName: "manufacturer-1",
		Status:           contracts.POStatus(status),
	}, nil
}

type fakePublisher struct {
	failOn map[string]bool
	events []contracts.EventEnvelope
}

func (f *fakePublisher) Publish(_ context.Context, env contracts.EventEnvelope) error {
	if f.failOn[env.PONumber] {
		return errors.New("broker unavailable")
	}
	f.events = append(f.events, env)
	return nil
}

func order(po, status string) contracts.DistributorPurchaseOrder {
	return contracts.DistributorPurchaseOrder{PONumber: po, Status: status}
}

func newPoller(dist *fakeDistributor, manu *fakeManufacturer, pub *fakePublisher) *poller.Poller {
	return poller.New(dist, manu, pub, slog.New(slog.NewTextHandler(io.Discard, nil)), func() time.Time { return fixedNow })
}

func TestPollPublishesOnlyOpenPurchaseOrders(t *testing.T) {
	t.Parallel()

	dist := &fakeDistributor{orders: []contracts.DistributorPurchaseOrder{
		order("PO-1", "OPEN"),
		order("PO-2", "closed"),
		order("PO-3", "ACTIVE"),
		order("PO-4", "CLOSED"),
	}}
	manu := &fakeManufacturer{}
	pub := &fakePublisher{}

	res, err := newPoller(dist, manu, pub).Poll(context.Background())
	if err != nil {
		t.Fatalf("poll: %v", err)
	}

	if res.Published != 2 || res.Skipped != 2 || res.Failed != 0 {
		t.Fatalf("unexpected result %+v", res)
	}
	if want := []string{"PO-1", "PO-3"}; !slices.Equal(manu.calls, want) {
		t.Fatalf("manufacturer called for %v, want %v", manu.calls, want)
	}
	var published []string
	for _, e := range pub.events {
		published = append(published, e.PONumber)
	}
	if want := []string{"PO-1", "PO-3"}; !slices.Equal(published, want) {
		t.Fatalf("published %v, want %v", published, want)
	}
}

func TestPollBuildsEventEnvelope(t *testing.T) {
	t.Parallel()

	dist := &fakeDistributor{orders: []contracts.DistributorPurchaseOrder{order("PO-1", "OPEN"), order("PO-2", "OPEN")}}
	manu := &fakeManufacturer{status: "IN PROGRESS"}
	pub := &fakePublisher{}

	if _, err := newPoller(dist, manu, pub).Poll(context.Background()); err != nil {
		t.Fatalf("poll: %v", err)
	}
	if len(pub.events) != 2 {
		t.Fatalf("published %d events, want 2", len(pub.events))
	}

	first, second := pub.events[0], pub.events[1]
	if first.EventID == "" || first.EventID == second.EventID {
		t.Fatalf("event ids must be set and unique: %q %q", first.EventID, second.EventID)
	}
	if first.PONumber != "PO-1" || first.Payload.PONumber != "PO-1" {
		t.Fatalf("po number not carried: %+v", first)
	}
	if first.SourceSystem != contracts.SourceSystemManufacturer {
		t.Fatalf("source system %q", first.SourceSystem)
	}
	if !first.CapturedAt.Equal(fixedNow) {
		t.Fatalf("captured at %v, want %v", first.CapturedAt, fixedNow)
	}
	if first.Payload.Status != contracts.POStatusOpen {
		t.Fatalf("payload status %q, want normalized OPEN", first.Payload.Status)
	}
	if first.Payload.ManufacturerName != "manufacturer-1" {
		t.Fatalf("payload not carried through: %+v", first.Payload)
	}
}

func TestPollContinuesAfterPerPurchaseOrderFailure(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		orders []contracts.DistributorPurchaseOrder
		manu   *fakeManufacturer
		pub    *fakePublisher
	}{
		{
			name:   "manufacturer lookup fails",
			orders: []contracts.DistributorPurchaseOrder{order("PO-1", "OPEN"), order("PO-2", "OPEN")},
			manu:   &fakeManufacturer{failOn: map[string]bool{"PO-1": true}},
			pub:    &fakePublisher{},
		},
		{
			name:   "publish fails",
			orders: []contracts.DistributorPurchaseOrder{order("PO-1", "OPEN"), order("PO-2", "OPEN")},
			manu:   &fakeManufacturer{},
			pub:    &fakePublisher{failOn: map[string]bool{"PO-1": true}},
		},
		{
			name:   "unknown distributor status",
			orders: []contracts.DistributorPurchaseOrder{order("PO-1", "WHATEVER"), order("PO-2", "OPEN")},
			manu:   &fakeManufacturer{},
			pub:    &fakePublisher{},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			res, err := newPoller(&fakeDistributor{orders: tc.orders}, tc.manu, tc.pub).Poll(context.Background())
			if err != nil {
				t.Fatalf("poll: %v", err)
			}
			if res.Published != 1 || res.Failed != 1 {
				t.Fatalf("unexpected result %+v", res)
			}
			if len(tc.pub.events) != 1 || tc.pub.events[0].PONumber != "PO-2" {
				t.Fatalf("PO-2 should still be published: %+v", tc.pub.events)
			}
		})
	}
}

func TestPollFailsWhenDistributorUnavailable(t *testing.T) {
	t.Parallel()

	manu := &fakeManufacturer{}
	pub := &fakePublisher{}
	_, err := newPoller(&fakeDistributor{err: errors.New("down")}, manu, pub).Poll(context.Background())

	if err == nil {
		t.Fatal("expected error")
	}
	if len(manu.calls) != 0 || len(pub.events) != 0 {
		t.Fatal("nothing should be fetched or published when the distributor list fails")
	}
}

func TestNormalizeStatus(t *testing.T) {
	t.Parallel()

	tests := []struct {
		raw     string
		want    contracts.POStatus
		wantErr bool
	}{
		{raw: "OPEN", want: contracts.POStatusOpen},
		{raw: " open ", want: contracts.POStatusOpen},
		{raw: "Active", want: contracts.POStatusOpen},
		{raw: "In Progress", want: contracts.POStatusOpen},
		{raw: "CLOSED", want: contracts.POStatusClosed},
		{raw: "completed", want: contracts.POStatusClosed},
		{raw: "Cancelled", want: contracts.POStatusClosed},
		{raw: "", wantErr: true},
		{raw: "SOMETHING_ELSE", wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.raw, func(t *testing.T) {
			t.Parallel()

			got, err := poller.NormalizeStatus(tc.raw)
			if tc.wantErr {
				if !errors.Is(err, poller.ErrUnknownStatus) {
					t.Fatalf("got %v, want ErrUnknownStatus", err)
				}
				return
			}
			if err != nil || got != tc.want {
				t.Fatalf("got %q, %v; want %q", got, err, tc.want)
			}
		})
	}
}
