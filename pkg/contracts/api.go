package contracts

import "time"

type HealthResponse struct {
	Status    string    `json:"status"`
	Service   string    `json:"service"`
	Timestamp time.Time `json:"timestamp"`
}

type PurchaseOrderSummary struct {
	PONumber                string           `json:"po_number"`
	ManufacturerOrderNumber string           `json:"manufacturer_order_number"`
	DistributorName         string           `json:"distributor_name"`
	ManufacturerName        string           `json:"manufacturer_name"`
	Status                  POStatus         `json:"status"`
	OrderDate               Date             `json:"order_date"`
	SourceUpdatedAt         time.Time        `json:"source_updated_at"`
	ChangeCount             int              `json:"change_count"`
	LatestWriteBackStatus   *WriteBackStatus `json:"latest_write_back_status,omitempty"`
}

type ShipmentDateChangeView struct {
	ID                            uint64          `json:"id"`
	PONumber                      string          `json:"po_number"`
	LineItemNumber                uint32          `json:"line_item_number"`
	ShipmentID                    string          `json:"shipment_id"`
	ProductNumber                 string          `json:"product_number"`
	ProductDescription            string          `json:"product_description"`
	PreviousEstimatedShipmentDate Date            `json:"previous_estimated_shipment_date"`
	NewEstimatedShipmentDate      Date            `json:"new_estimated_shipment_date"`
	DetectedAt                    time.Time       `json:"detected_at"`
	CorrelationID                 string          `json:"correlation_id"`
	WriteBackStatus               WriteBackStatus `json:"write_back_status"`
	WriteBackAt                   *time.Time      `json:"write_back_at,omitempty"`
	WriteBackError                string          `json:"write_back_error,omitempty"`
}

type PurchaseOrderDetail struct {
	PurchaseOrder ManufacturerPurchaseOrder `json:"purchase_order"`
	Changes       []ShipmentDateChangeView  `json:"changes"`
}

type PollTriggerResponse struct {
	Triggered bool      `json:"triggered"`
	PolledAt  time.Time `json:"polled_at"`
	Published int       `json:"published"`
	Skipped   int       `json:"skipped"`
	Failed    int       `json:"failed"`
	Message   string    `json:"message,omitempty"`
}
