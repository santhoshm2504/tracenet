import type { PollResult, PurchaseOrderDetail, PurchaseOrderSummary } from "./types";

const baseUrl: string = import.meta.env.VITE_API_URL ?? "http://localhost:8080";

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(baseUrl + path, init);
  if (!res.ok) {
    const body = await res.json().catch(() => null);
    throw new Error(body?.error ?? `request failed with status ${res.status}`);
  }
  return res.json() as Promise<T>;
}

export function listPurchaseOrders(): Promise<PurchaseOrderSummary[]> {
  return request("/api/purchase-orders");
}

export function getPurchaseOrder(poNumber: string): Promise<PurchaseOrderDetail> {
  return request(`/api/purchase-orders/${encodeURIComponent(poNumber)}`);
}

export function triggerPoll(): Promise<PollResult> {
  return request("/api/poll", { method: "POST" });
}
