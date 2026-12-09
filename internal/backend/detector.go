package backend

import (
	"time"

	"github.com/santhosh/tracenet/pkg/contracts"
)

type Change struct {
	PONumber       string
	LineItemNumber uint32
	Product        contracts.Product
	Shipment       contracts.Shipment
	PreviousDate   contracts.Date
}

func Detect(stored map[string]contracts.Date, po contracts.ManufacturerPurchaseOrder) []Change {
	var changes []Change
	for _, item := range po.LineItems {
		for _, shp := range item.Shipments {
			previous, known := stored[shp.ShipmentID]
			if !known || previous.Equal(shp.EstimatedShipmentDate) {
				continue
			}
			changes = append(changes, Change{
				PONumber:       po.PONumber,
				LineItemNumber: item.LineItemNumber,
				Product:        item.Product,
				Shipment:       shp,
				PreviousDate:   previous,
			})
		}
	}
	return changes
}

func (c Change) WriteBackRequest(correlationID string, detectedAt time.Time) contracts.WriteBackRequest {
	return contracts.WriteBackRequest{
		PONumber:                      c.PONumber,
		LineItemNumber:                c.LineItemNumber,
		ProductNumber:                 c.Product.ProductNumber,
		ProductDescription:            c.Product.Description,
		ShipmentID:                    c.Shipment.ShipmentID,
		PreviousEstimatedShipmentDate: c.PreviousDate,
		NewEstimatedShipmentDate:      c.Shipment.EstimatedShipmentDate,
		ShipmentStatus:                c.Shipment.ShipmentStatus,
		Carrier:                       c.Shipment.Carrier,
		TrackingNumber:                c.Shipment.TrackingNumber,
		ChangeDetectedAt:              detectedAt,
		CorrelationID:                 correlationID,
	}
}
