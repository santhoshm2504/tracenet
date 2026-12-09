import type { PurchaseOrderDetail as Detail, Shipment, ShipmentDateChange } from "../types";
import { Badge } from "./Badge";

interface PurchaseOrderDetailProps {
  detail: Detail;
}

function latestChangeByShipment(changes: ShipmentDateChange[]): Map<string, ShipmentDateChange> {
  const latest = new Map<string, ShipmentDateChange>();
  for (const change of changes) {
    if (!latest.has(change.shipment_id)) {
      latest.set(change.shipment_id, change);
    }
  }
  return latest;
}

function ChangeCell({ change }: { change?: ShipmentDateChange }) {
  if (!change) {
    return <span>No</span>;
  }
  return (
    <div>
      <div className="changed">
        {change.previous_estimated_shipment_date} <span className="arrow">→</span>{" "}
        {change.new_estimated_shipment_date}
      </div>
      <Badge label={change.write_back_status} title={change.write_back_error} />
    </div>
  );
}

function ShipmentRow({ shipment, change }: { shipment: Shipment; change?: ShipmentDateChange }) {
  return (
    <tr className={change ? "row-changed" : undefined}>
      <td>{shipment.shipment_id}</td>
      <td>{shipment.estimated_shipment_date}</td>
      <td>{shipment.actual_shipment_date ?? "-"}</td>
      <td>{shipment.estimated_delivery_date}</td>
      <td>{shipment.actual_delivery_date ?? "-"}</td>
      <td>{shipment.carrier ?? "-"}</td>
      <td>{shipment.tracking_number ?? "-"}</td>
      <td>
        <Badge label={shipment.shipment_status} />
      </td>
      <td>
        <ChangeCell change={change} />
      </td>
    </tr>
  );
}

export function PurchaseOrderDetail({ detail }: PurchaseOrderDetailProps) {
  const { purchase_order: po, changes } = detail;
  const latest = latestChangeByShipment(changes);

  return (
    <section className="detail">
      <h2>
        {po.po_number} <Badge label={po.status} />
      </h2>
      <dl className="header">
        <dt>Manufacturer order</dt>
        <dd>{po.manufacturer_order_number}</dd>
        <dt>Manufacturer</dt>
        <dd>{po.manufacturer_name}</dd>
        <dt>Distributor</dt>
        <dd>{po.distributor_name}</dd>
        <dt>Order date</dt>
        <dd>{po.order_date}</dd>
        <dt>Last updated</dt>
        <dd>{new Date(po.source_updated_at).toLocaleString()}</dd>
      </dl>

      {po.line_items.map((item) => (
        <div className="line-item" key={item.line_item_number}>
          <h3>
            Line {item.line_item_number}: {item.product.product_number} - {item.product.description}{" "}
            <Badge label={item.line_status} />
          </h3>
          <p className="meta">
            Category: {item.product.category ?? "-"} | Manufacturer: {item.product.manufacturer_name} | Ordered:{" "}
            {item.quantity_ordered} | Shipped: {item.quantity_shipped} | Remaining: {item.quantity_remaining}
          </p>
          <table>
            <thead>
              <tr>
                <th>Shipment</th>
                <th>Est. shipment</th>
                <th>Actual shipment</th>
                <th>Est. delivery</th>
                <th>Actual delivery</th>
                <th>Carrier</th>
                <th>Tracking</th>
                <th>Status</th>
                <th>Date changed</th>
              </tr>
            </thead>
            <tbody>
              {item.shipments.map((shipment) => (
                <ShipmentRow key={shipment.shipment_id} shipment={shipment} change={latest.get(shipment.shipment_id)} />
              ))}
            </tbody>
          </table>
        </div>
      ))}

      <h3>Change history</h3>
      {changes.length === 0 ? (
        <p className="empty">No shipment date changes detected.</p>
      ) : (
        <table>
          <thead>
            <tr>
              <th>Detected</th>
              <th>Shipment</th>
              <th>Product</th>
              <th>Previous date</th>
              <th>New date</th>
              <th>Write-back</th>
            </tr>
          </thead>
          <tbody>
            {changes.map((change) => (
              <tr key={change.id}>
                <td>{new Date(change.detected_at).toLocaleString()}</td>
                <td>{change.shipment_id}</td>
                <td>{change.product_description}</td>
                <td>{change.previous_estimated_shipment_date}</td>
                <td>{change.new_estimated_shipment_date}</td>
                <td>
                  <Badge label={change.write_back_status} title={change.write_back_error} />
                  {change.write_back_error ? <div className="error-text">{change.write_back_error}</div> : null}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </section>
  );
}
