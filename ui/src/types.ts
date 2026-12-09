export type POStatus = "OPEN" | "CLOSED";
export type WriteBackStatus = "PENDING" | "COMPLETED" | "FAILED";

export interface PurchaseOrderSummary {
  po_number: string;
  manufacturer_order_number: string;
  distributor_name: string;
  manufacturer_name: string;
  status: POStatus;
  order_date: string;
  source_updated_at: string;
  change_count: number;
  latest_write_back_status?: WriteBackStatus;
}

export interface Product {
  product_number: string;
  description: string;
  category?: string;
  manufacturer_name: string;
}

export interface Shipment {
  shipment_id: string;
  line_item_number: number;
  estimated_shipment_date: string;
  actual_shipment_date?: string;
  estimated_delivery_date: string;
  actual_delivery_date?: string;
  carrier?: string;
  tracking_number?: string;
  shipment_status: string;
}

export interface LineItem {
  line_item_number: number;
  product: Product;
  quantity_ordered: number;
  quantity_shipped: number;
  quantity_remaining: number;
  line_status: string;
  shipments: Shipment[];
}

export interface PurchaseOrder {
  po_number: string;
  manufacturer_order_number: string;
  distributor_name: string;
  manufacturer_name: string;
  status: POStatus;
  order_date: string;
  source_updated_at: string;
  line_items: LineItem[];
}

export interface ShipmentDateChange {
  id: number;
  po_number: string;
  line_item_number: number;
  shipment_id: string;
  product_number: string;
  product_description: string;
  previous_estimated_shipment_date: string;
  new_estimated_shipment_date: string;
  detected_at: string;
  correlation_id: string;
  write_back_status: WriteBackStatus;
  write_back_at?: string;
  write_back_error?: string;
}

export interface PurchaseOrderDetail {
  purchase_order: PurchaseOrder;
  changes: ShipmentDateChange[];
}

export interface PollResult {
  triggered: boolean;
  polled_at: string;
  published: number;
  skipped: number;
  failed: number;
}
