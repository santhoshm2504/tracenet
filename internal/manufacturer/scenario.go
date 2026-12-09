package manufacturer

import (
	"slices"

	"github.com/santhosh/tracenet/pkg/contracts"
)

type dateShift struct {
	shipmentDays int
	deliveryDays int
}

type scenario struct {
	shiftAtLookup int
	shifts        map[string]dateShift
	closeAtLookup int
}

func defaultScenarios() map[string]scenario {
	return map[string]scenario{
		"PO-1001": {
			shiftAtLookup: 3,
			shifts: map[string]dateShift{
				"SHP-1001-1": {shipmentDays: 5, deliveryDays: 5},
			},
		},
		"PO-1003": {closeAtLookup: 4},
		"PO-1006": {
			shiftAtLookup: 2,
			shifts: map[string]dateShift{
				"SHP-1006-1": {shipmentDays: -3, deliveryDays: -3},
				"SHP-1006-3": {shipmentDays: 7, deliveryDays: 7},
			},
		},
		"PO-1007": {
			shiftAtLookup: 5,
			shifts: map[string]dateShift{
				"SHP-1007-1": {shipmentDays: 0, deliveryDays: 4},
			},
		},
		"PO-1008": {closeAtLookup: 2},
		"PO-1009": {
			shiftAtLookup: 3,
			shifts: map[string]dateShift{
				"SHP-1009-1": {shipmentDays: 5, deliveryDays: 5},
			},
		},
		"PO-1010": {
			shiftAtLookup: 4,
			shifts: map[string]dateShift{
				"SHP-1010-1": {shipmentDays: -3, deliveryDays: -3},
			},
		},
		"PO-1011": {
			shiftAtLookup: 5,
			shifts: map[string]dateShift{
				"SHP-1011-1": {shipmentDays: 4, deliveryDays: 4},
			},
		},
		"PO-1012": {
			shiftAtLookup: 6,
			shifts: map[string]dateShift{
				"SHP-1012-1": {shipmentDays: -2, deliveryDays: -2},
			},
		},
		"PO-1013": {
			shiftAtLookup: 7,
			shifts: map[string]dateShift{
				"SHP-1013-1": {shipmentDays: 6, deliveryDays: 6},
			},
		},
		"PO-1014": {
			shiftAtLookup: 8,
			shifts: map[string]dateShift{
				"SHP-1014-1": {shipmentDays: -4, deliveryDays: -4},
			},
		},
		"PO-1015": {
			shiftAtLookup: 4,
			shifts: map[string]dateShift{
				"SHP-1015-1": {shipmentDays: 3, deliveryDays: 3},
				"SHP-1015-3": {shipmentDays: -4, deliveryDays: -4},
			},
		},
		"PO-1016": {
			shiftAtLookup: 6,
			shifts: map[string]dateShift{
				"SHP-1016-1": {shipmentDays: -2, deliveryDays: -2},
				"SHP-1016-3": {shipmentDays: 6, deliveryDays: 6},
			},
		},
		"PO-1017": {
			shiftAtLookup: 9,
			shifts: map[string]dateShift{
				"SHP-1017-1": {shipmentDays: 4, deliveryDays: 4},
				"SHP-1017-3": {shipmentDays: -5, deliveryDays: -5},
			},
		},
		"PO-1018": {
			closeAtLookup: 5,
		},
		"PO-1019": {
			closeAtLookup: 7,
		},
		"PO-1020": {
			closeAtLookup: 10,
		},
		"PO-1021": {
			shiftAtLookup: 4,
			shifts: map[string]dateShift{
				"SHP-1021-1": {shipmentDays: 2, deliveryDays: 2},
			},
			closeAtLookup: 8,
		},
		"PO-1022": {
			shiftAtLookup: 6,
			shifts: map[string]dateShift{
				"SHP-1022-1": {shipmentDays: -3, deliveryDays: -3},
			},
			closeAtLookup: 10,
		},
		"PO-1025": {
			shiftAtLookup: 6,
			shifts: map[string]dateShift{
				"SHP-1025-1": {shipmentDays: 0, deliveryDays: 3},
			},
		},
		"PO-1026": {
			shiftAtLookup: 8,
			shifts: map[string]dateShift{
				"SHP-1026-1": {shipmentDays: 0, deliveryDays: 5},
			},
		},
	}
}

func (sc scenario) apply(order contracts.ManufacturerPurchaseOrder, lookup int) contracts.ManufacturerPurchaseOrder {
	order = clone(order)
	if sc.shiftAtLookup > 0 && lookup >= sc.shiftAtLookup {
		applyShifts(&order, sc.shifts)
	}
	if sc.closeAtLookup > 0 && lookup >= sc.closeAtLookup {
		closeOrder(&order)
	}
	return order
}

func clone(order contracts.ManufacturerPurchaseOrder) contracts.ManufacturerPurchaseOrder {
	order.LineItems = slices.Clone(order.LineItems)
	for i := range order.LineItems {
		order.LineItems[i].Shipments = slices.Clone(order.LineItems[i].Shipments)
	}
	return order
}

func applyShifts(order *contracts.ManufacturerPurchaseOrder, shifts map[string]dateShift) {
	for i := range order.LineItems {
		for j := range order.LineItems[i].Shipments {
			shp := &order.LineItems[i].Shipments[j]
			shift, ok := shifts[shp.ShipmentID]
			if !ok {
				continue
			}
			shp.EstimatedShipmentDate = addDays(shp.EstimatedShipmentDate, shift.shipmentDays)
			shp.EstimatedDeliveryDate = addDays(shp.EstimatedDeliveryDate, shift.deliveryDays)
		}
	}
}

func closeOrder(order *contracts.ManufacturerPurchaseOrder) {
	order.Status = contracts.POStatusClosed
	for i := range order.LineItems {
		item := &order.LineItems[i]
		item.QuantityShipped = item.QuantityOrdered
		item.QuantityRemaining = 0
		item.LineStatus = contracts.LineStatusClosed
		for j := range item.Shipments {
			shp := &item.Shipments[j]
			if shp.ActualShipmentDate == nil {
				shipped := shp.EstimatedShipmentDate
				shp.ActualShipmentDate = &shipped
			}
			if shp.ActualDeliveryDate == nil {
				delivered := shp.EstimatedDeliveryDate
				shp.ActualDeliveryDate = &delivered
			}
			shp.ShipmentStatus = contracts.ShipmentStatusDelivered
		}
	}
}

func addDays(d contracts.Date, days int) contracts.Date {
	return contracts.NewDate(d.Time().AddDate(0, 0, days))
}
