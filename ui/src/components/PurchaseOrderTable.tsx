import type { PurchaseOrderSummary } from "../types";
import { Badge } from "./Badge";

interface PurchaseOrderTableProps {
  orders: PurchaseOrderSummary[];
  selected: string | null;
  onSelect: (poNumber: string) => void;
}

export function PurchaseOrderTable({ orders, selected, onSelect }: PurchaseOrderTableProps) {
  if (orders.length === 0) {
    return <p className="empty">No purchase orders yet. Click Poll Now to fetch them.</p>;
  }

  return (
    <table>
      <thead>
        <tr>
          <th>PO number</th>
          <th>Status</th>
          <th>Manufacturer</th>
          <th>Distributor</th>
          <th>Order date</th>
          <th>Date changes</th>
          <th>Write-back</th>
        </tr>
      </thead>
      <tbody>
        {orders.map((order) => (
          <tr
            key={order.po_number}
            className={order.po_number === selected ? "selected" : "clickable"}
            onClick={() => onSelect(order.po_number)}
          >
            <td>{order.po_number}</td>
            <td>
              <Badge label={order.status} />
            </td>
            <td>{order.manufacturer_name}</td>
            <td>{order.distributor_name}</td>
            <td>{order.order_date}</td>
            <td>{order.change_count > 0 ? <span className="badge badge-changed">{order.change_count} changed</span> : "-"}</td>
            <td>{order.latest_write_back_status ? <Badge label={order.latest_write_back_status} /> : "-"}</td>
          </tr>
        ))}
      </tbody>
    </table>
  );
}
