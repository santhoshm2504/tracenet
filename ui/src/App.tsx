import { useCallback, useEffect, useState } from "react";
import { getPurchaseOrder, listPurchaseOrders, triggerPoll } from "./api";
import { PurchaseOrderDetail } from "./components/PurchaseOrderDetail";
import { PurchaseOrderTable } from "./components/PurchaseOrderTable";
import type { PurchaseOrderDetail as Detail, PurchaseOrderSummary } from "./types";

const refreshIntervalMs = 5000;
const pollInterval: string | undefined = import.meta.env.VITE_POLL_INTERVAL || undefined;

function messageOf(err: unknown): string {
  return err instanceof Error ? err.message : String(err);
}

export default function App() {
  const [orders, setOrders] = useState<PurchaseOrderSummary[]>([]);
  const [selected, setSelected] = useState<string | null>(null);
  const [detail, setDetail] = useState<Detail | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [pollMessage, setPollMessage] = useState<string | null>(null);
  const [polling, setPolling] = useState(false);

  const refresh = useCallback(async () => {
    try {
      setOrders(await listPurchaseOrders());
      if (selected) {
        setDetail(await getPurchaseOrder(selected));
      }
      setError(null);
    } catch (err) {
      setError(messageOf(err));
    }
  }, [selected]);

  useEffect(() => {
    void refresh();
    const timer = setInterval(() => void refresh(), refreshIntervalMs);
    return () => clearInterval(timer);
  }, [refresh]);

  const select = (poNumber: string) => {
    if (poNumber !== selected) {
      setDetail(null);
      setSelected(poNumber);
    }
  };

  const pollNow = async () => {
    setPolling(true);
    try {
      const result = await triggerPoll();
      setPollMessage(`Polled: published ${result.published}, skipped ${result.skipped}, failed ${result.failed}`);
      await refresh();
    } catch (err) {
      setPollMessage(`Poll failed: ${messageOf(err)}`);
    } finally {
      setPolling(false);
    }
  };

  return (
    <main>
      <header className="toolbar">
        <h1>Tracenet</h1>
        {pollInterval ? <span className="poll-message">Auto-polls every {pollInterval}</span> : null}
        <button onClick={() => void pollNow()} disabled={polling}>
          {polling ? "Polling..." : "Poll Now"}
        </button>
        {pollMessage ? <span className="poll-message">{pollMessage}</span> : null}
      </header>

      {error ? <div className="banner">Cannot reach the backend: {error}</div> : null}

      <PurchaseOrderTable orders={orders} selected={selected} onSelect={select} />

      {detail ? (
        <PurchaseOrderDetail detail={detail} />
      ) : (
        <p className="empty">{selected ? "Loading..." : "Select a purchase order to see its line items and shipments."}</p>
      )}
    </main>
  );
}
