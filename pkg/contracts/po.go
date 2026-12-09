package contracts

import "time"

type POStatus string

const (
	POStatusOpen   POStatus = "OPEN"
	POStatusClosed POStatus = "CLOSED"
)

func (s POStatus) IsValid() bool {
	return s == POStatusOpen || s == POStatusClosed
}

type LineStatus string

const (
	LineStatusOpen             LineStatus = "OPEN"
	LineStatusPartiallyShipped LineStatus = "PARTIALLY_SHIPPED"
	LineStatusShipped          LineStatus = "SHIPPED"
	LineStatusClosed           LineStatus = "CLOSED"
	LineStatusCancelled        LineStatus = "CANCELLED"
)

type ShipmentStatus string

const (
	ShipmentStatusPlanned   ShipmentStatus = "PLANNED"
	ShipmentStatusInTransit ShipmentStatus = "IN_TRANSIT"
	ShipmentStatusShipped   ShipmentStatus = "SHIPPED"
	ShipmentStatusDelivered ShipmentStatus = "DELIVERED"
	ShipmentStatusDelayed   ShipmentStatus = "DELAYED"
	ShipmentStatusCancelled ShipmentStatus = "CANCELLED"
)

type DistributorPurchaseOrder struct {
	PONumber         string    `json:"po_number"`
	DistributorName  string    `json:"distributor_name"`
	ManufacturerName string    `json:"manufacturer_name"`
	Status           string    `json:"status"`
	CreatedDate      Date      `json:"created_date"`
	LastUpdatedDate  time.Time `json:"last_updated_date"`
}

type Product struct {
	ProductNumber    string `json:"product_number"`
	Description      string `json:"description"`
	Category         string `json:"category,omitempty"`
	ManufacturerName string `json:"manufacturer_name"`
}

type Shipment struct {
	ShipmentID            string         `json:"shipment_id"`
	LineItemNumber        uint32         `json:"line_item_number"`
	EstimatedShipmentDate Date           `json:"estimated_shipment_date"`
	ActualShipmentDate    *Date          `json:"actual_shipment_date,omitempty"`
	EstimatedDeliveryDate Date           `json:"estimated_delivery_date"`
	ActualDeliveryDate    *Date          `json:"actual_delivery_date,omitempty"`
	Carrier               string         `json:"carrier,omitempty"`
	TrackingNumber        string         `json:"tracking_number,omitempty"`
	ShipmentStatus        ShipmentStatus `json:"shipment_status"`
}

type LineItem struct {
	LineItemNumber    uint32     `json:"line_item_number"`
	Product           Product    `json:"product"`
	QuantityOrdered   uint32     `json:"quantity_ordered"`
	QuantityShipped   uint32     `json:"quantity_shipped"`
	QuantityRemaining uint32     `json:"quantity_remaining"`
	LineStatus        LineStatus `json:"line_status"`
	Shipments         []Shipment `json:"shipments"`
}

type ManufacturerPurchaseOrder struct {
	PONumber                string     `json:"po_number"`
	ManufacturerOrderNumber string     `json:"manufacturer_order_number"`
	DistributorName         string     `json:"distributor_name"`
	ManufacturerName        string     `json:"manufacturer_name"`
	Status                  POStatus   `json:"status"`
	OrderDate               Date       `json:"order_date"`
	SourceUpdatedAt         time.Time  `json:"source_updated_at"`
	LineItems               []LineItem `json:"line_items"`
}
