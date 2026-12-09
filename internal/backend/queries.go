package backend

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/santhosh/tracenet/pkg/contracts"
)

var ErrPurchaseOrderNotFound = errors.New("purchase order not found")

type MySQLReader struct {
	db *sql.DB
}

func NewMySQLReader(db *sql.DB) *MySQLReader {
	return &MySQLReader{db: db}
}

func (r *MySQLReader) ListPurchaseOrders(ctx context.Context) ([]contracts.PurchaseOrderSummary, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT p.po_number, p.manufacturer_order_number, p.distributor_name, p.manufacturer_name,
		       p.status, p.order_date, p.source_updated_at,
		       (SELECT COUNT(*)
		          FROM shipment_date_changes c
		          JOIN shipments s ON s.shipment_id = c.shipment_id
		          JOIN po_line_items l ON l.id = s.line_item_id
		         WHERE l.po_number = p.po_number) AS change_count,
		       (SELECT c.write_back_status
		          FROM shipment_date_changes c
		          JOIN shipments s ON s.shipment_id = c.shipment_id
		          JOIN po_line_items l ON l.id = s.line_item_id
		         WHERE l.po_number = p.po_number
		         ORDER BY c.detected_at DESC, c.id DESC
		         LIMIT 1) AS latest_write_back_status
		FROM purchase_orders p
		ORDER BY p.po_number`)
	if err != nil {
		return nil, fmt.Errorf("query purchase orders: %w", err)
	}
	defer rows.Close()

	summaries := []contracts.PurchaseOrderSummary{}
	for rows.Next() {
		var s contracts.PurchaseOrderSummary
		var status string
		var orderDate time.Time
		var latest sql.NullString
		if err := rows.Scan(&s.PONumber, &s.ManufacturerOrderNumber, &s.DistributorName, &s.ManufacturerName,
			&status, &orderDate, &s.SourceUpdatedAt, &s.ChangeCount, &latest); err != nil {
			return nil, fmt.Errorf("scan purchase order summary: %w", err)
		}
		s.Status = contracts.POStatus(status)
		s.OrderDate = contracts.NewDate(orderDate)
		if latest.Valid {
			ws := contracts.WriteBackStatus(latest.String)
			s.LatestWriteBackStatus = &ws
		}
		summaries = append(summaries, s)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate purchase order summaries: %w", err)
	}
	return summaries, nil
}

func (r *MySQLReader) GetPurchaseOrder(ctx context.Context, poNumber string) (contracts.PurchaseOrderDetail, error) {
	po, err := r.loadHeader(ctx, poNumber)
	if err != nil {
		return contracts.PurchaseOrderDetail{}, err
	}
	if po.LineItems, err = r.loadLineItems(ctx, poNumber); err != nil {
		return contracts.PurchaseOrderDetail{}, err
	}
	if err := r.attachShipments(ctx, &po); err != nil {
		return contracts.PurchaseOrderDetail{}, err
	}
	changes, err := r.queryChanges(ctx, poNumber)
	if err != nil {
		return contracts.PurchaseOrderDetail{}, err
	}
	return contracts.PurchaseOrderDetail{PurchaseOrder: po, Changes: changes}, nil
}

func (r *MySQLReader) loadHeader(ctx context.Context, poNumber string) (contracts.ManufacturerPurchaseOrder, error) {
	var po contracts.ManufacturerPurchaseOrder
	var status string
	var orderDate time.Time
	err := r.db.QueryRowContext(ctx, `
		SELECT po_number, manufacturer_order_number, distributor_name, manufacturer_name,
		       status, order_date, source_updated_at
		FROM purchase_orders WHERE po_number = ?`, poNumber,
	).Scan(&po.PONumber, &po.ManufacturerOrderNumber, &po.DistributorName, &po.ManufacturerName,
		&status, &orderDate, &po.SourceUpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return po, fmt.Errorf("get purchase order %s: %w", poNumber, ErrPurchaseOrderNotFound)
	}
	if err != nil {
		return po, fmt.Errorf("query purchase order %s: %w", poNumber, err)
	}
	po.Status = contracts.POStatus(status)
	po.OrderDate = contracts.NewDate(orderDate)
	po.LineItems = []contracts.LineItem{}
	return po, nil
}

func (r *MySQLReader) loadLineItems(ctx context.Context, poNumber string) ([]contracts.LineItem, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT l.line_item_number, l.quantity_ordered, l.quantity_shipped, l.quantity_remaining, l.line_status,
		       pr.product_number, pr.description, pr.category, pr.manufacturer_name
		FROM po_line_items l
		JOIN products pr ON pr.product_number = l.product_number
		WHERE l.po_number = ?
		ORDER BY l.line_item_number`, poNumber)
	if err != nil {
		return nil, fmt.Errorf("query line items of %s: %w", poNumber, err)
	}
	defer rows.Close()

	items := []contracts.LineItem{}
	for rows.Next() {
		var item contracts.LineItem
		var lineStatus string
		var category sql.NullString
		if err := rows.Scan(&item.LineItemNumber, &item.QuantityOrdered, &item.QuantityShipped, &item.QuantityRemaining,
			&lineStatus, &item.Product.ProductNumber, &item.Product.Description, &category, &item.Product.ManufacturerName); err != nil {
			return nil, fmt.Errorf("scan line item of %s: %w", poNumber, err)
		}
		item.LineStatus = contracts.LineStatus(lineStatus)
		item.Product.Category = category.String
		item.Shipments = []contracts.Shipment{}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate line items of %s: %w", poNumber, err)
	}
	return items, nil
}

func (r *MySQLReader) attachShipments(ctx context.Context, po *contracts.ManufacturerPurchaseOrder) error {
	rows, err := r.db.QueryContext(ctx, `
		SELECT l.line_item_number, s.shipment_id, s.estimated_shipment_date, s.actual_shipment_date,
		       s.estimated_delivery_date, s.actual_delivery_date, s.carrier, s.tracking_number, s.shipment_status
		FROM shipments s
		JOIN po_line_items l ON l.id = s.line_item_id
		WHERE l.po_number = ?
		ORDER BY l.line_item_number, s.shipment_id`, po.PONumber)
	if err != nil {
		return fmt.Errorf("query shipments of %s: %w", po.PONumber, err)
	}
	defer rows.Close()

	byLine := map[uint32]int{}
	for i, item := range po.LineItems {
		byLine[item.LineItemNumber] = i
	}

	for rows.Next() {
		var shp contracts.Shipment
		var estShip, estDelivery time.Time
		var actShip, actDelivery sql.NullTime
		var carrier, tracking sql.NullString
		var status string
		if err := rows.Scan(&shp.LineItemNumber, &shp.ShipmentID, &estShip, &actShip,
			&estDelivery, &actDelivery, &carrier, &tracking, &status); err != nil {
			return fmt.Errorf("scan shipment of %s: %w", po.PONumber, err)
		}
		shp.EstimatedShipmentDate = contracts.NewDate(estShip)
		shp.EstimatedDeliveryDate = contracts.NewDate(estDelivery)
		shp.ActualShipmentDate = nullableDate(actShip)
		shp.ActualDeliveryDate = nullableDate(actDelivery)
		shp.Carrier = carrier.String
		shp.TrackingNumber = tracking.String
		shp.ShipmentStatus = contracts.ShipmentStatus(status)

		idx, ok := byLine[shp.LineItemNumber]
		if !ok {
			return fmt.Errorf("shipment %s of %s references unknown line item %d", shp.ShipmentID, po.PONumber, shp.LineItemNumber)
		}
		po.LineItems[idx].Shipments = append(po.LineItems[idx].Shipments, shp)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("iterate shipments of %s: %w", po.PONumber, err)
	}
	return nil
}

func (r *MySQLReader) queryChanges(ctx context.Context, poNumber string) ([]contracts.ShipmentDateChangeView, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT c.id, l.po_number, l.line_item_number, c.shipment_id, pr.product_number, pr.description,
		       c.previous_estimated_shipment_date, c.new_estimated_shipment_date, c.detected_at,
		       c.correlation_id, c.write_back_status, c.write_back_at, c.write_back_error
		FROM shipment_date_changes c
		JOIN shipments s ON s.shipment_id = c.shipment_id
		JOIN po_line_items l ON l.id = s.line_item_id
		JOIN products pr ON pr.product_number = l.product_number
		WHERE l.po_number = ?
		ORDER BY c.detected_at DESC, c.id DESC`, poNumber)
	if err != nil {
		return nil, fmt.Errorf("query date changes of %s: %w", poNumber, err)
	}
	defer rows.Close()

	changes := []contracts.ShipmentDateChangeView{}
	for rows.Next() {
		var c contracts.ShipmentDateChangeView
		var previous, next time.Time
		var status string
		var writeBackAt sql.NullTime
		var writeBackErr sql.NullString
		if err := rows.Scan(&c.ID, &c.PONumber, &c.LineItemNumber, &c.ShipmentID, &c.ProductNumber, &c.ProductDescription,
			&previous, &next, &c.DetectedAt, &c.CorrelationID, &status, &writeBackAt, &writeBackErr); err != nil {
			return nil, fmt.Errorf("scan date change: %w", err)
		}
		c.PreviousEstimatedShipmentDate = contracts.NewDate(previous)
		c.NewEstimatedShipmentDate = contracts.NewDate(next)
		c.WriteBackStatus = contracts.WriteBackStatus(status)
		if writeBackAt.Valid {
			at := writeBackAt.Time
			c.WriteBackAt = &at
		}
		c.WriteBackError = writeBackErr.String
		changes = append(changes, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate date changes: %w", err)
	}
	return changes, nil
}

func nullableDate(t sql.NullTime) *contracts.Date {
	if !t.Valid {
		return nil
	}
	d := contracts.NewDate(t.Time)
	return &d
}
