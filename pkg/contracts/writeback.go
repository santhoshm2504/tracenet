package contracts

import "time"

type WriteBackStatus string

const (
	WriteBackStatusPending   WriteBackStatus = "PENDING"
	WriteBackStatusCompleted WriteBackStatus = "COMPLETED"
	WriteBackStatusFailed    WriteBackStatus = "FAILED"
)

type WriteBackRequest struct {
	PONumber                      string         `json:"po_number"`
	LineItemNumber                uint32         `json:"line_item_number"`
	ProductNumber                 string         `json:"product_number"`
	ProductDescription            string         `json:"product_description"`
	ShipmentID                    string         `json:"shipment_id"`
	PreviousEstimatedShipmentDate Date           `json:"previous_estimated_shipment_date"`
	NewEstimatedShipmentDate      Date           `json:"new_estimated_shipment_date"`
	ShipmentStatus                ShipmentStatus `json:"shipment_status"`
	Carrier                       string         `json:"carrier,omitempty"`
	TrackingNumber                string         `json:"tracking_number,omitempty"`
	ChangeDetectedAt              time.Time      `json:"change_detected_at"`
	CorrelationID                 string         `json:"correlation_id"`
}

type WriteBackResponse struct {
	Accepted   bool      `json:"accepted"`
	PONumber   string    `json:"po_number"`
	ShipmentID string    `json:"shipment_id"`
	ReceivedAt time.Time `json:"received_at"`
	Message    string    `json:"message,omitempty"`
}
