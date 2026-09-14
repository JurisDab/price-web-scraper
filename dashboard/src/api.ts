import type { Alert, Deal, Product, ProductDetail, Snapshot, User } from "./types";

const API_BASE = import.meta.env.VITE_API_BASE ?? "http://localhost:8080";

export class ApiError extends Error {
  status: number;
  constructor(status: number, message: string) {
    super(message);
    this.status = status;
  }
}

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(`${API_BASE}${path}`, {
    headers: { "Content-Type": "application/json" },
    credentials: "include",
    ...init,
  });
  if (!res.ok) {
    const body = await res.text();
    throw new ApiError(res.status, `${init?.method ?? "GET"} ${path} failed: ${res.status} ${body}`);
  }
  if (res.status === 204) {
    return undefined as T;
  }
  return res.json() as Promise<T>;
}

export function getMe(): Promise<User> {
  return request("/auth/me");
}

export function signup(email: string, password: string): Promise<User> {
  return request("/auth/signup", { method: "POST", body: JSON.stringify({ email, password }) });
}

export function login(email: string, password: string): Promise<User> {
  return request("/auth/login", { method: "POST", body: JSON.stringify({ email, password }) });
}

export function logout(): Promise<void> {
  return request("/auth/logout", { method: "POST" });
}

export function listProducts(): Promise<Product[]> {
  return request("/products");
}

export function getProduct(id: string): Promise<ProductDetail> {
  return request(`/products/${id}`);
}

export function createProduct(url: string, siteType: string): Promise<Product> {
  return request("/products", {
    method: "POST",
    body: JSON.stringify({ url, site_type: siteType }),
  });
}

export function scrapeProduct(id: string): Promise<Snapshot> {
  return request(`/products/${id}/scrape`, { method: "POST" });
}

export function listAlerts(): Promise<Alert[]> {
  return request("/alerts");
}

export function listDeals(siteType: string): Promise<Deal[]> {
  return request(`/listings/${siteType}`);
}
