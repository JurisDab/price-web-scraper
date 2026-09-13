import type { Alert, Deal, Product, ProductDetail, Snapshot } from "./types";

const API_BASE = import.meta.env.VITE_API_BASE ?? "http://localhost:8080";

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(`${API_BASE}${path}`, {
    headers: { "Content-Type": "application/json" },
    ...init,
  });
  if (!res.ok) {
    const body = await res.text();
    throw new Error(`${init?.method ?? "GET"} ${path} failed: ${res.status} ${body}`);
  }
  return res.json() as Promise<T>;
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
