package backend

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/santhosh/tracenet/pkg/contracts"
)

type MySQLStore struct {
	db     *sql.DB
	logger *slog.Logger
	now    func() time.Time
}

func NewMySQLStore(db *sql.DB, logger *slog.Logger, now func() time.Time) *MySQLStore {
	return &MySQLStore{db: db, logger: logger, now: now}
}

func (s *MySQLStore) ApplyEvent(ctx context.Context, event contracts.EventEnvelope) ([]PendingChange, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin transaction: %w", err)
	}
	defer func() {
		if err := tx.Rollback(); err != nil && !errors.Is(err, sql.ErrTxDone) {
			s.logger.Error("rollback transaction", "error", err)
		}
	}()

	changes, err := s.applyEvent(ctx, tx, event)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit transaction: %w", err)
	}
	return changes, nil
}

func (s *MySQLStore) applyEvent(ctx context.Context, tx *sql.Tx, event contracts.EventEnvelope) ([]PendingChange, error) {
	po := event.Payload

	inserted, err := markProcessed(ctx, tx, event)
	if err != nil {
		return nil, err
	}
	if !inserted {
		s.logger.Info("duplicate event ignored", "event_id", event.EventID, "po_number", event.PONumber)
		return nil, nil
	}

	sourceUpdatedAt := po.SourceUpdatedAt.UTC().Truncate(time.Millisecond)
	stale, err := isStale(ctx, tx, po.PONumber, sourceUpdatedAt)
	if err != nil {
		return nil, err
	}
	if stale {
		s.logger.Info("stale event ignored", "event_id", event.EventID, "po_number", event.PONumber)
		return nil, nil
	}

	stored, err := loadShipmentDates(ctx, tx, po.PONumber)
	if err != nil {
		return nil, err
	}
	detected := Detect(stored, po)

	if err := upsertPurchaseOrder(ctx, tx, po, sourceUpdatedAt); err != nil {
		return nil, err
	}

	detectedAt := s.now().UTC().Truncate(time.Millisecond)
	pending := make([]PendingChange, 0, len(detected))
	for _, change := range detected {
		req := change.WriteBackRequest(event.EventID, detectedAt)
		id, err := insertChange(ctx, tx, req)
		if err != nil {
			return nil, err
		}
		pending = append(pending, PendingChange{ID: id, Request: req})
	}
	return pending, nil
}

func (s *MySQLStore) RecordWriteBack(ctx context.Context, changeID uint64, status contracts.WriteBackStatus, errMessage string) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE shipment_date_changes
		 SET write_back_status = ?, write_back_at = ?, write_back_error = ?
		 WHERE id = ?`,
		string(status), s.now().UTC().Truncate(time.Millisecond), nullString(errMessage), changeID,
	)
	if err != nil {
		return fmt.Errorf("update write-back status of change %d: %w", changeID, err)
	}
	return nil
}

func markProcessed(ctx context.Context, tx *sql.Tx, event contracts.EventEnvelope) (bool, error) {
	res, err := tx.ExecContext(ctx,
		`INSERT IGNORE INTO processed_events (event_id, po_number) VALUES (?, ?)`,
		event.EventID, event.PONumber,
	)
	if err != nil {
		return false, fmt.Errorf("record processed event %s: %w", event.EventID, err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("read rows affected for event %s: %w", event.EventID, err)
	}
	return n > 0, nil
}

func isStale(ctx context.Context, tx *sql.Tx, poNumber string, incoming time.Time) (bool, error) {
	var stored time.Time
	err := tx.QueryRowContext(ctx,
		`SELECT source_updated_at FROM purchase_orders WHERE po_number = ? FOR UPDATE`,
		poNumber,
	).Scan(&stored)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("load source_updated_at of %s: %w", poNumber, err)
	}
	return incoming.Before(stored), nil
}

func loadShipmentDates(ctx context.Context, tx *sql.Tx, poNumber string) (map[string]contracts.Date, error) {
	rows, err := tx.QueryContext(ctx,
		`SELECT s.shipment_id, s.estimated_shipment_date
		 FROM shipments s
		 JOIN po_line_items l ON l.id = s.line_item_id
		 WHERE l.po_number = ?`,
		poNumber,
	)
	if err != nil {
		return nil, fmt.Errorf("load stored shipments of %s: %w", poNumber, err)
	}
	defer rows.Close()

	stored := map[string]contracts.Date{}
	for rows.Next() {
		var id string
		var date time.Time
		if err := rows.Scan(&id, &date); err != nil {
			return nil, fmt.Errorf("scan stored shipment of %s: %w", poNumber, err)
		}
		stored[id] = contracts.NewDate(date)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate stored shipments of %s: %w", poNumber, err)
	}
	return stored, nil
}

func upsertPurchaseOrder(ctx context.Context, tx *sql.Tx, po contracts.ManufacturerPurchaseOrder, sourceUpdatedAt time.Time) error {
	_, err := tx.ExecContext(ctx,
		`INSERT INTO purchase_orders
		   (po_number, manufacturer_order_number, distributor_name, manufacturer_name, status, order_date, source_updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?) AS new
		 ON DUPLICATE KEY UPDATE
		   manufacturer_order_number = new.manufacturer_order_number,
		   distributor_name = new.distributor_name,
		   manufacturer_name = new.manufacturer_name,
		   status = new.status,
		   order_date = new.order_date,
		   source_updated_at = new.source_updated_at`,
		po.PONumber, po.ManufacturerOrderNumber, po.DistributorName, po.ManufacturerName,
		string(po.Status), po.OrderDate.String(), sourceUpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("upsert purchase order %s: %w", po.PONumber, err)
	}

	for _, item := range po.LineItems {
		if err := upsertProduct(ctx, tx, item.Product); err != nil {
			return err
		}
		lineID, err := upsertLineItem(ctx, tx, po.PONumber, item)
		if err != nil {
			return err
		}
		for _, shp := range item.Shipments {
			if err := upsertShipment(ctx, tx, lineID, shp, sourceUpdatedAt); err != nil {
				return err
			}
		}
	}
	return nil
}

func upsertProduct(ctx context.Context, tx *sql.Tx, p contracts.Product) error {
	_, err := tx.ExecContext(ctx,
		`INSERT INTO products (product_number, description, category, manufacturer_name)
		 VALUES (?, ?, ?, ?) AS new
		 ON DUPLICATE KEY UPDATE
		   description = new.description,
		   category = new.category,
		   manufacturer_name = new.manufacturer_name`,
		p.ProductNumber, p.Description, nullString(p.Category), p.ManufacturerName,
	)
	if err != nil {
		return fmt.Errorf("upsert product %s: %w", p.ProductNumber, err)
	}
	return nil
}

func upsertLineItem(ctx context.Context, tx *sql.Tx, poNumber string, item contracts.LineItem) (uint64, error) {
	_, err := tx.ExecContext(ctx,
		`INSERT INTO po_line_items
		   (po_number, line_item_number, product_number, quantity_ordered, quantity_shipped, line_status)
		 VALUES (?, ?, ?, ?, ?, ?) AS new
		 ON DUPLICATE KEY UPDATE
		   product_number = new.product_number,
		   quantity_ordered = new.quantity_ordered,
		   quantity_shipped = new.quantity_shipped,
		   line_status = new.line_status`,
		poNumber, item.LineItemNumber, item.Product.ProductNumber,
		item.QuantityOrdered, item.QuantityShipped, string(item.LineStatus),
	)
	if err != nil {
		return 0, fmt.Errorf("upsert line item %d of %s: %w", item.LineItemNumber, poNumber, err)
	}

	var id uint64
	err = tx.QueryRowContext(ctx,
		`SELECT id FROM po_line_items WHERE po_number = ? AND line_item_number = ?`,
		poNumber, item.LineItemNumber,
	).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("load id of line item %d of %s: %w", item.LineItemNumber, poNumber, err)
	}
	return id, nil
}

func upsertShipment(ctx context.Context, tx *sql.Tx, lineID uint64, shp contracts.Shipment, sourceUpdatedAt time.Time) error {
	_, err := tx.ExecContext(ctx,
		`INSERT INTO shipments
		   (shipment_id, line_item_id, estimated_shipment_date, actual_shipment_date,
		    estimated_delivery_date, actual_delivery_date, carrier, tracking_number,
		    shipment_status, source_updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?) AS new
		 ON DUPLICATE KEY UPDATE
		   line_item_id = new.line_item_id,
		   estimated_shipment_date = new.estimated_shipment_date,
		   actual_shipment_date = new.actual_shipment_date,
		   estimated_delivery_date = new.estimated_delivery_date,
		   actual_delivery_date = new.actual_delivery_date,
		   carrier = new.carrier,
		   tracking_number = new.tracking_number,
		   shipment_status = new.shipment_status,
		   source_updated_at = new.source_updated_at`,
		shp.ShipmentID, lineID, shp.EstimatedShipmentDate.String(), optionalDate(shp.ActualShipmentDate),
		shp.EstimatedDeliveryDate.String(), optionalDate(shp.ActualDeliveryDate),
		nullString(shp.Carrier), nullString(shp.TrackingNumber), string(shp.ShipmentStatus), sourceUpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("upsert shipment %s: %w", shp.ShipmentID, err)
	}
	return nil
}

func insertChange(ctx context.Context, tx *sql.Tx, req contracts.WriteBackRequest) (uint64, error) {
	res, err := tx.ExecContext(ctx,
		`INSERT INTO shipment_date_changes
		   (shipment_id, correlation_id, previous_estimated_shipment_date,
		    new_estimated_shipment_date, detected_at, write_back_status)
		 VALUES (?, ?, ?, ?, ?, 'PENDING')`,
		req.ShipmentID, req.CorrelationID, req.PreviousEstimatedShipmentDate.String(),
		req.NewEstimatedShipmentDate.String(), req.ChangeDetectedAt,
	)
	if err != nil {
		return 0, fmt.Errorf("insert date change for shipment %s: %w", req.ShipmentID, err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("read id of date change for shipment %s: %w", req.ShipmentID, err)
	}
	return uint64(id), nil
}

func nullString(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func optionalDate(d *contracts.Date) any {
	if d == nil || d.IsZero() {
		return nil
	}
	return d.String()
}
