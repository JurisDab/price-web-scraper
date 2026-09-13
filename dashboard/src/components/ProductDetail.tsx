import { useCallback, useEffect, useState } from "react";
import { getProduct, scrapeProduct } from "../api";
import type { ProductDetail as ProductDetailType } from "../types";
import { PriceChart } from "./PriceChart";
import { AlertsList } from "./AlertsList";

interface Props {
  productId: string;
  onBack: () => void;
}

export function ProductDetail({ productId, onBack }: Props) {
  const [product, setProduct] = useState<ProductDetailType | null>(null);
  const [scraping, setScraping] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const load = useCallback(() => {
    getProduct(productId)
      .then(setProduct)
      .catch((err) => setError(err instanceof Error ? err.message : "Failed to load product"));
  }, [productId]);

  useEffect(() => {
    load();
  }, [load]);

  async function handleScrape() {
    setScraping(true);
    setError(null);
    try {
      await scrapeProduct(productId);
      load();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Scrape failed");
    } finally {
      setScraping(false);
    }
  }

  if (error && !product) {
    return (
      <div className="product-detail">
        <button className="back-link" onClick={onBack}>
          ← Back to products
        </button>
        <p className="form-error">{error}</p>
      </div>
    );
  }

  if (!product) {
    return <p className="empty-state">Loading…</p>;
  }

  return (
    <div className="product-detail">
      <button className="back-link" onClick={onBack}>
        ← Back to products
      </button>

      <h2>{product.title ?? product.url}</h2>
      <p className="product-detail-url">
        <a href={product.url} target="_blank" rel="noreferrer">
          {product.url}
        </a>
      </p>

      <div className="product-detail-stats">
        <div className="stat-tile">
          <span className="stat-label">Current price</span>
          <span className="stat-value">
            {product.current_price != null ? `${product.current_price.toFixed(2)} ${product.currency}` : "—"}
          </span>
        </div>
        <div className="stat-tile">
          <span className="stat-label">Stock</span>
          <span className="stat-value">{product.in_stock == null ? "—" : product.in_stock ? "In stock" : "Out of stock"}</span>
        </div>
        <div className="stat-tile">
          <span className="stat-label">Status</span>
          <span className="stat-value">{product.status}</span>
        </div>
      </div>

      <button className="scrape-button" onClick={handleScrape} disabled={scraping}>
        {scraping ? "Scraping…" : "Scrape now"}
      </button>
      {error && <p className="form-error">{error}</p>}

      <h3>Price history</h3>
      <PriceChart snapshots={product.price_history} currency={product.currency} />

      <h3>Alerts</h3>
      <AlertsList alerts={product.alerts} emptyMessage="No alerts for this product yet." />
    </div>
  );
}
