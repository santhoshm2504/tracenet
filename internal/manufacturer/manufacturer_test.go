package manufacturer_test

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/santhosh/tracenet/internal/manufacturer"
	"github.com/santhosh/tracenet/pkg/contracts"
)

func steppingClock() func() time.Time {
	current := time.Date(2026, 6, 1, 10, 0, 0, 0, time.UTC)
	return func() time.Time {
		current = current.Add(time.Minute)
		return current
	}
}

func newService(t *testing.T) *manufacturer.Service {
	t.Helper()

	svc, err := manufacturer.LoadSeed(steppingClock())
	if err != nil {
		t.Fatalf("load seed: %v", err)
	}
	return svc
}

func lookupN(t *testing.T, svc *manufacturer.Service, po string, n int) contracts.ManufacturerPurchaseOrder {
	t.Helper()

	var last contracts.ManufacturerPurchaseOrder
	for i := 0; i < n; i++ {
		got, err := svc.Lookup(po)
		if err != nil {
			t.Fatalf("lookup %d of %s: %v", i+1, po, err)
		}
		last = got
	}
	return last
}

func findShipment(t *testing.T, po contracts.ManufacturerPurchaseOrder, id string) contracts.Shipment {
	t.Helper()

	for _, item := range po.LineItems {
		for _, shp := range item.Shipments {
			if shp.ShipmentID == id {
				return shp
			}
		}
	}
	t.Fatalf("shipment %s not found in %s", id, po.PONumber)
	return contracts.Shipment{}
}

func TestLookupShipmentDateScenarios(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		po           string
		lookups      int
		shipmentID   string
		wantShipDate string
		wantDelivery string
	}{
		{name: "PO-1001 lookup 1 baseline", po: "PO-1001", lookups: 1, shipmentID: "SHP-1001-1", wantShipDate: "2026-06-10", wantDelivery: "2026-06-14"},
		{name: "PO-1001 lookup 3 shifted", po: "PO-1001", lookups: 3, shipmentID: "SHP-1001-1", wantShipDate: "2026-06-15", wantDelivery: "2026-06-19"},
		{name: "PO-1001 sibling shipment never moves", po: "PO-1001", lookups: 5, shipmentID: "SHP-1001-2B", wantShipDate: "2026-06-12", wantDelivery: "2026-06-16"},
		{name: "PO-1002 never moves", po: "PO-1002", lookups: 6, shipmentID: "SHP-1002-1", wantShipDate: "2026-06-12", wantDelivery: "2026-06-17"},
		{name: "PO-1006 lookup 2 first shipment moves earlier", po: "PO-1006", lookups: 2, shipmentID: "SHP-1006-1", wantShipDate: "2026-06-05", wantDelivery: "2026-06-09"},
		{name: "PO-1006 lookup 2 third shipment moves later", po: "PO-1006", lookups: 2, shipmentID: "SHP-1006-3", wantShipDate: "2026-06-22", wantDelivery: "2026-06-26"},
		{name: "PO-1007 lookup 5 only delivery moves", po: "PO-1007", lookups: 5, shipmentID: "SHP-1007-1", wantShipDate: "2026-06-09", wantDelivery: "2026-06-17"},
		{name: "PO-1021 keeps shifted dates after closing at lookup 8", po: "PO-1021", lookups: 8, shipmentID: "SHP-1021-1", wantShipDate: "2026-06-15", wantDelivery: "2026-06-19"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			svc := newService(t)
			got := findShipment(t, lookupN(t, svc, tc.po, tc.lookups), tc.shipmentID)

			if got.EstimatedShipmentDate.String() != tc.wantShipDate {
				t.Fatalf("estimated shipment date %s, want %s", got.EstimatedShipmentDate, tc.wantShipDate)
			}
			if got.EstimatedDeliveryDate.String() != tc.wantDelivery {
				t.Fatalf("estimated delivery date %s, want %s", got.EstimatedDeliveryDate, tc.wantDelivery)
			}
		})
	}
}

func TestLookupClosesPurchaseOrderAfterThreshold(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		lookups    int
		wantStatus contracts.POStatus
	}{
		{name: "lookup 3 still open", lookups: 3, wantStatus: contracts.POStatusOpen},
		{name: "lookup 4 closed", lookups: 4, wantStatus: contracts.POStatusClosed},
		{name: "lookup 6 stays closed", lookups: 6, wantStatus: contracts.POStatusClosed},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			svc := newService(t)
			got := lookupN(t, svc, "PO-1003", tc.lookups)

			if got.Status != tc.wantStatus {
				t.Fatalf("status %s, want %s", got.Status, tc.wantStatus)
			}
			for _, item := range got.LineItems {
				closed := tc.wantStatus == contracts.POStatusClosed
				if closed {
					if item.QuantityShipped != item.QuantityOrdered || item.QuantityRemaining != 0 || item.LineStatus != contracts.LineStatusClosed {
						t.Fatalf("line %d not fully closed: %+v", item.LineItemNumber, item)
					}
					for _, shp := range item.Shipments {
						if shp.ShipmentStatus != contracts.ShipmentStatusDelivered || shp.ActualShipmentDate == nil || shp.ActualDeliveryDate == nil {
							t.Fatalf("shipment %s not delivered on closed order: %+v", shp.ShipmentID, shp)
						}
					}
				} else if item.QuantityRemaining == 0 {
					t.Fatalf("line %d closed too early", item.LineItemNumber)
				}
			}
		})
	}
}

func TestLookupClosesPurchaseOrderWithoutDateChange(t *testing.T) {
	t.Parallel()

	svc := newService(t)
	if got := lookupN(t, svc, "PO-1008", 1); got.Status != contracts.POStatusOpen {
		t.Fatalf("lookup 1 status %s, want OPEN", got.Status)
	}
	got, err := svc.Lookup("PO-1008")
	if err != nil {
		t.Fatalf("lookup 2: %v", err)
	}
	if got.Status != contracts.POStatusClosed {
		t.Fatalf("lookup 2 status %s, want CLOSED", got.Status)
	}
}

func TestLookupUnknownPurchaseOrder(t *testing.T) {
	t.Parallel()

	_, err := newService(t).Lookup("PO-9999")
	if !errors.Is(err, manufacturer.ErrNotFound) {
		t.Fatalf("got %v, want ErrNotFound", err)
	}
}

func TestLookupDoesNotMutateStoredData(t *testing.T) {
	t.Parallel()

	svc := newService(t)
	first := lookupN(t, svc, "PO-1002", 1)
	first.LineItems[0].Shipments[0].Carrier = "tampered"
	first.LineItems[0].QuantityOrdered = 1

	second := lookupN(t, svc, "PO-1002", 1)
	if second.LineItems[0].Shipments[0].Carrier == "tampered" || second.LineItems[0].QuantityOrdered == 1 {
		t.Fatal("caller mutation leaked into stored data")
	}
}

func TestResetRestartsSequence(t *testing.T) {
	t.Parallel()

	svc := newService(t)
	shifted := findShipment(t, lookupN(t, svc, "PO-1001", 3), "SHP-1001-1")
	if shifted.EstimatedShipmentDate.String() != "2026-06-15" {
		t.Fatalf("precondition failed: %s", shifted.EstimatedShipmentDate)
	}

	svc.Reset()

	fresh := findShipment(t, lookupN(t, svc, "PO-1001", 1), "SHP-1001-1")
	if fresh.EstimatedShipmentDate.String() != "2026-06-10" {
		t.Fatalf("after reset got %s, want 2026-06-10", fresh.EstimatedShipmentDate)
	}
}

func allSeededPOs() []string {
	pos := []string{"PO-1001", "PO-1002", "PO-1003", "PO-1004", "PO-1006", "PO-1007", "PO-1008"}
	for n := 1009; n <= 1026; n++ {
		pos = append(pos, fmt.Sprintf("PO-%d", n))
	}
	return pos
}

func TestEveryLookupStateIsAValidEvent(t *testing.T) {
	t.Parallel()

	svc := newService(t)
	for _, po := range allSeededPOs() {
		for n := 1; n <= 11; n++ {
			got, err := svc.Lookup(po)
			if err != nil {
				t.Fatalf("lookup %d of %s: %v", n, po, err)
			}
			env := contracts.EventEnvelope{
				EventID:      "evt",
				PONumber:     got.PONumber,
				SourceSystem: contracts.SourceSystemManufacturer,
				CapturedAt:   got.SourceUpdatedAt,
				Payload:      got,
			}
			if err := env.Validate(); err != nil {
				t.Fatalf("%s lookup %d is not a valid event: %v", po, n, err)
			}
			for _, item := range got.LineItems {
				if item.QuantityRemaining != item.QuantityOrdered-item.QuantityShipped {
					t.Fatalf("%s line %d quantity remaining inconsistent: %+v", po, item.LineItemNumber, item)
				}
				for _, shp := range item.Shipments {
					if shp.LineItemNumber != item.LineItemNumber {
						t.Fatalf("%s shipment %s line number mismatch", po, shp.ShipmentID)
					}
				}
			}
		}
	}
}
