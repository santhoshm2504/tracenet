package backend_test

import (
	"testing"

	"github.com/santhosh/tracenet/internal/backend"
	"github.com/santhosh/tracenet/pkg/contracts"
)

func shipment(id string, line uint32, shipDate string) contracts.Shipment {
	return contracts.Shipment{
		ShipmentID:            id,
		LineItemNumber:        line,
		EstimatedShipmentDate: contracts.MustParseDate(shipDate),
		EstimatedDeliveryDate: contracts.MustParseDate("2026-06-30"),
		Carrier:               "carrier-1",
		TrackingNumber:        "TRK-" + id,
		ShipmentStatus:        contracts.ShipmentStatusPlanned,
	}
}

func purchaseOrder(lines ...contracts.LineItem) contracts.ManufacturerPurchaseOrder {
	return contracts.ManufacturerPurchaseOrder{PONumber: "PO-1001", LineItems: lines}
}

func line(number uint32, shipments ...contracts.Shipment) contracts.LineItem {
	return contracts.LineItem{
		LineItemNumber: number,
		Product:        contracts.Product{ProductNumber: "SKU-1", Description: "product-1"},
		Shipments:      shipments,
	}
}

func TestDetect(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		stored      map[string]contracts.Date
		po          contracts.ManufacturerPurchaseOrder
		wantChanged []string
		wantPrev    map[string]string
	}{
		{
			name:   "first time seen is a baseline",
			stored: map[string]contracts.Date{},
			po:     purchaseOrder(line(1, shipment("S1", 1, "2026-06-10"))),
		},
		{
			name:   "unchanged date",
			stored: map[string]contracts.Date{"S1": contracts.MustParseDate("2026-06-10")},
			po:     purchaseOrder(line(1, shipment("S1", 1, "2026-06-10"))),
		},
		{
			name:        "changed date",
			stored:      map[string]contracts.Date{"S1": contracts.MustParseDate("2026-06-10")},
			po:          purchaseOrder(line(1, shipment("S1", 1, "2026-06-15"))),
			wantChanged: []string{"S1"},
			wantPrev:    map[string]string{"S1": "2026-06-10"},
		},
		{
			name: "only the moved shipment is reported",
			stored: map[string]contracts.Date{
				"S1": contracts.MustParseDate("2026-06-10"),
				"S2": contracts.MustParseDate("2026-06-12"),
			},
			po: purchaseOrder(
				line(1, shipment("S1", 1, "2026-06-15")),
				line(2, shipment("S2", 2, "2026-06-12")),
			),
			wantChanged: []string{"S1"},
			wantPrev:    map[string]string{"S1": "2026-06-10"},
		},
		{
			name:   "new shipment on a known purchase order is a baseline",
			stored: map[string]contracts.Date{"S1": contracts.MustParseDate("2026-06-10")},
			po: purchaseOrder(
				line(1, shipment("S1", 1, "2026-06-10"), shipment("S2", 1, "2026-06-20")),
			),
		},
		{
			name: "several shipments moved on one line",
			stored: map[string]contracts.Date{
				"S1": contracts.MustParseDate("2026-06-10"),
				"S2": contracts.MustParseDate("2026-06-11"),
			},
			po: purchaseOrder(
				line(1, shipment("S1", 1, "2026-06-12"), shipment("S2", 1, "2026-06-13")),
			),
			wantChanged: []string{"S1", "S2"},
			wantPrev:    map[string]string{"S1": "2026-06-10", "S2": "2026-06-11"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := backend.Detect(tc.stored, tc.po)

			if len(got) != len(tc.wantChanged) {
				t.Fatalf("got %d changes, want %d: %+v", len(got), len(tc.wantChanged), got)
			}
			for i, want := range tc.wantChanged {
				c := got[i]
				if c.Shipment.ShipmentID != want {
					t.Fatalf("change %d is for %s, want %s", i, c.Shipment.ShipmentID, want)
				}
				if c.PreviousDate.String() != tc.wantPrev[want] {
					t.Fatalf("previous date %s, want %s", c.PreviousDate, tc.wantPrev[want])
				}
				if c.PONumber != "PO-1001" || c.Product.ProductNumber != "SKU-1" {
					t.Fatalf("change lost context: %+v", c)
				}
			}
		})
	}
}
