export type ProductStatus = "pending_first_scrape" | "active" | "error";

export interface Product {
  id: string;
  url: string;
  site_type: string;
  title: string | null;
  status: ProductStatus;
  last_error?: string;
  current_price: number | null;
  currency: string;
  in_stock: boolean | null;
  last_scraped_at: string | null;
  created_at: string;
  updated_at: string;
}

export interface Snapshot {
  id: number;
  product_id: string;
  price: number;
  currency: string;
  in_stock: boolean;
  scraped_at: string;
}

export type AlertType = "price_drop" | "all_time_low" | "back_in_stock" | "deal_score";

export interface Alert {
  id: number;
  product_id: string;
  type: AlertType;
  message: string;
  price?: number;
  deal_score?: number;
  created_at: string;
  read_at?: string;
}

export interface ProductDetail extends Product {
  price_history: Snapshot[];
  alerts: Alert[];
}

export interface Deal {
  title: string;
  url: string;
  price: number;
  currency: string;
  in_stock: boolean | null;
  old_price: number | null;
  discount_pct: number | null;
  image_url: string | null;
}

export const SITE_TYPES = ["varle", "skytech", "baitukas", "topocentras"] as const;

export interface User {
  id: string;
  email: string;
  created_at: string;
}
