package contracts

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

const (
	TopicManufacturerPOReceived = "Tracenet.manufacturer.purchase-order.received"
	TopicManufacturerPODLQ      = "Tracenet.manufacturer.purchase-order.dlq"
	ConsumerGroupBackend        = "tracenet-backend"
	SourceSystemManufacturer    = "manufacturer"
)

var ErrInvalidEvent = errors.New("invalid purchase order event")

type EventEnvelope struct {
	EventID      string                    `json:"event_id"`
	PONumber     string                    `json:"po_number"`
	SourceSystem string                    `json:"source_system"`
	CapturedAt   time.Time                 `json:"captured_at"`
	Payload      ManufacturerPurchaseOrder `json:"payload"`
}

func (e EventEnvelope) Validate() error {
	if strings.TrimSpace(e.EventID) == "" {
		return fmt.Errorf("%w: missing event_id", ErrInvalidEvent)
	}
	if strings.TrimSpace(e.PONumber) == "" {
		return fmt.Errorf("%w: missing po_number", ErrInvalidEvent)
	}
	if strings.TrimSpace(e.SourceSystem) == "" {
		return fmt.Errorf("%w: missing source_system", ErrInvalidEvent)
	}
	if e.CapturedAt.IsZero() {
		return fmt.Errorf("%w: missing captured_at", ErrInvalidEvent)
	}
	if strings.TrimSpace(e.Payload.PONumber) == "" {
		return fmt.Errorf("%w: missing payload.po_number", ErrInvalidEvent)
	}
	if e.Payload.PONumber != e.PONumber {
		return fmt.Errorf("%w: payload.po_number %q does not match envelope po_number %q", ErrInvalidEvent, e.Payload.PONumber, e.PONumber)
	}
	if !e.Payload.Status.IsValid() {
		return fmt.Errorf("%w: invalid payload.status %q", ErrInvalidEvent, e.Payload.Status)
	}
	if e.Payload.OrderDate.IsZero() {
		return fmt.Errorf("%w: missing payload.order_date", ErrInvalidEvent)
	}
	if e.Payload.SourceUpdatedAt.IsZero() {
		return fmt.Errorf("%w: missing payload.source_updated_at", ErrInvalidEvent)
	}
	for _, item := range e.Payload.LineItems {
		if item.LineItemNumber == 0 {
			return fmt.Errorf("%w: line_item_number must be positive", ErrInvalidEvent)
		}
		if strings.TrimSpace(item.Product.ProductNumber) == "" {
			return fmt.Errorf("%w: missing product_number on line %d", ErrInvalidEvent, item.LineItemNumber)
		}
		if item.QuantityShipped > item.QuantityOrdered {
			return fmt.Errorf("%w: quantity_shipped exceeds quantity_ordered on line %d", ErrInvalidEvent, item.LineItemNumber)
		}
		for _, shp := range item.Shipments {
			if strings.TrimSpace(shp.ShipmentID) == "" {
				return fmt.Errorf("%w: missing shipment_id on line %d", ErrInvalidEvent, item.LineItemNumber)
			}
			if shp.EstimatedShipmentDate.IsZero() {
				return fmt.Errorf("%w: missing estimated_shipment_date on shipment %s", ErrInvalidEvent, shp.ShipmentID)
			}
			if shp.EstimatedDeliveryDate.IsZero() {
				return fmt.Errorf("%w: missing estimated_delivery_date on shipment %s", ErrInvalidEvent, shp.ShipmentID)
			}
		}
	}
	return nil
}

type DeadLetterMessage struct {
	OriginalTopic string    `json:"original_topic"`
	Partition     int       `json:"partition"`
	Offset        int64     `json:"offset"`
	Key           string    `json:"key,omitempty"`
	Error         string    `json:"error"`
	FailedAt      time.Time `json:"failed_at"`
	RawPayload    string    `json:"raw_payload"`
}
