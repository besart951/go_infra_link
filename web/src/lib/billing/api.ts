export type Plan = {
  id: string;
  name: string;
  monthlyCents: number;
  seats: number;
  negotiated: boolean;
};
export type Catalog = { plans: Plan[]; fixture: boolean };
export type OrderStatus = "pending" | "active" | "failed" | "past_due" | "cancelled";
export type Order = {
  id: string;
  company: string;
  email: string;
  plan: string;
  monthlyCents: number;
  setupCents: number;
  seats: number;
  status: OrderStatus;
  tenantId: string;
};
export type Invoice = {
  id: string;
  monthlyCents: number;
  setupCents: number;
  initial: boolean;
  currency: string;
};
export type Receipt = {
  order: Order;
  invoices: Invoice[];
  subscription: { plan: string; monthlyCents: number; seats: number };
};
export type Company = {
  plan: string;
  status: OrderStatus;
  seats: number;
  occupied: number;
  monthlyCents: number;
};
export type Action = "pay" | "fail" | "renew" | "past_due" | "cancel" | "change_plan";

export const stateNames: Record<OrderStatus, string> = {
  pending: "Zahlung ausstehend",
  active: "Aktiv",
  failed: "Zahlung fehlgeschlagen",
  past_due: "Zahlung überfällig",
  cancelled: "Gekündigt",
};

export function money(cents: number) {
  return new Intl.NumberFormat("de-CH", {
    style: "currency",
    currency: "CHF",
    minimumFractionDigits: cents % 100 === 0 ? 0 : 2,
    maximumFractionDigits: 2,
  }).format(cents / 100);
}

async function get<T>(path: string, body?: object): Promise<T> {
  const response = await fetch("/api/billing/" + path, {
    method: body ? "POST" : "GET",
    mode: "same-origin",
    cache: "no-store",
    headers: body ? { "Content-Type": "application/json" } : undefined,
    body: body ? JSON.stringify(body) : undefined,
  });
  if (!response.ok) throw new Error("billing_unavailable");
  return response.json();
}

export const readCatalog = () => get<Catalog>("plans");
export const readOrder = (id: string) => get<Receipt>("orders/" + encodeURIComponent(id));
export const readCompany = () => get<Company>("company");
export const createOrder = (data: {
  email: string;
  company: string;
  plan: string;
  requestId: string;
}) => get<Order>("orders", data);
export const simulate = (
  id: string,
  action: Action,
  plan: string | undefined,
  operationId: string,
) => get<Order>("orders/" + encodeURIComponent(id) + "/simulate", { action, plan, operationId });
