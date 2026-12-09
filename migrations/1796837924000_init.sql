CREATE TABLE IF NOT EXISTS purchase_orders (
    po_number VARCHAR(64) NOT NULL,
    manufacturer_order_number VARCHAR(64) NOT NULL,
    distributor_name VARCHAR(255) NOT NULL,
    manufacturer_name VARCHAR(255) NOT NULL,
    status ENUM('OPEN', 'CLOSED') NOT NULL DEFAULT 'OPEN',
    order_date DATE NOT NULL,
    source_updated_at DATETIME(3) NOT NULL,
    created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
    PRIMARY KEY (po_number),
    KEY idx_po_status_source_updated (status, source_updated_at)
);

CREATE TABLE IF NOT EXISTS products (
    product_number VARCHAR(64) NOT NULL,
    description VARCHAR(512) NOT NULL,
    category VARCHAR(128) NULL,
    manufacturer_name VARCHAR(255) NOT NULL,
    created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
    PRIMARY KEY (product_number),
    KEY idx_products_manufacturer (manufacturer_name)
);

CREATE TABLE IF NOT EXISTS po_line_items (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    po_number VARCHAR(64) NOT NULL,
    line_item_number INT UNSIGNED NOT NULL,
    product_number VARCHAR(64) NOT NULL,
    quantity_ordered INT UNSIGNED NOT NULL,
    quantity_shipped INT UNSIGNED NOT NULL DEFAULT 0,
    quantity_remaining INT UNSIGNED GENERATED ALWAYS AS (quantity_ordered - quantity_shipped) STORED,
    line_status ENUM('OPEN', 'PARTIALLY_SHIPPED', 'SHIPPED', 'CLOSED', 'CANCELLED') NOT NULL DEFAULT 'OPEN',
    created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
    PRIMARY KEY (id),
    UNIQUE KEY uq_po_line_item (po_number, line_item_number),
    KEY idx_line_items_product (product_number),
    CONSTRAINT chk_line_item_qty CHECK (quantity_shipped <= quantity_ordered),
    CONSTRAINT fk_line_items_po FOREIGN KEY (po_number)
        REFERENCES purchase_orders (po_number) ON DELETE CASCADE,
    CONSTRAINT fk_line_items_product FOREIGN KEY (product_number)
        REFERENCES products (product_number)
);

CREATE TABLE IF NOT EXISTS shipments (
    shipment_id VARCHAR(64) NOT NULL,
    line_item_id BIGINT UNSIGNED NOT NULL,
    estimated_shipment_date DATE NOT NULL,
    actual_shipment_date DATE NULL,
    estimated_delivery_date DATE NOT NULL,
    actual_delivery_date DATE NULL,
    carrier VARCHAR(128) NULL,
    tracking_number VARCHAR(128) NULL,
    shipment_status ENUM('PLANNED', 'IN_TRANSIT', 'SHIPPED', 'DELIVERED', 'DELAYED', 'CANCELLED') NOT NULL DEFAULT 'PLANNED',
    source_updated_at DATETIME(3) NOT NULL,
    created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
    PRIMARY KEY (shipment_id),
    KEY idx_shipments_line_item (line_item_id),
    KEY idx_shipments_tracking (tracking_number),
    CONSTRAINT fk_shipments_line_item FOREIGN KEY (line_item_id)
        REFERENCES po_line_items (id) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS shipment_date_changes (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    shipment_id VARCHAR(64) NOT NULL,
    correlation_id VARCHAR(64) NOT NULL,
    previous_estimated_shipment_date DATE NOT NULL,
    new_estimated_shipment_date DATE NOT NULL,
    detected_at DATETIME(3) NOT NULL,
    write_back_status ENUM('PENDING', 'COMPLETED', 'FAILED') NOT NULL DEFAULT 'PENDING',
    write_back_at DATETIME(3) NULL,
    write_back_error TEXT NULL,
    PRIMARY KEY (id),
    UNIQUE KEY uq_change_correlation_shipment (correlation_id, shipment_id),
    KEY idx_changes_shipment_detected (shipment_id, detected_at),
    KEY idx_changes_detected_at (detected_at),
    KEY idx_changes_writeback_status (write_back_status),
    CONSTRAINT fk_changes_shipment FOREIGN KEY (shipment_id)
        REFERENCES shipments (shipment_id) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS processed_events (
    event_id VARCHAR(64) NOT NULL,
    po_number VARCHAR(64) NOT NULL,
    processed_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    PRIMARY KEY (event_id),
    KEY idx_processed_events_po (po_number)
);
