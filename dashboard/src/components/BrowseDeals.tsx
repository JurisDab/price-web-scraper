import { useEffect, useState } from "react";
import { createProduct, listDeals } from "../api";
import type { Deal } from "../types";
import { SITE_TYPES } from "../types";

interface Props {
  onTracked: () => void;
}

export function BrowseDeals({ onTracked }: Props) {
  const [siteType, setSiteType] = useState<string>(SITE_TYPES[0]);
  const [deals, setDeals] = useState<Deal[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [trackedUrls, setTrackedUrls] = useState<Set<string>>(new Set());

  useEffect(() => {
    setLoading(true);
    setError(null);
    setDeals([]);
    listDeals(siteType)
      .then(setDeals)
      .catch((err) => setError(err instanceof Error ? err.message : "Failed to load deals"))
      .finally(() => setLoading(false));
  }, [siteType]);

  async function handleTrack(deal: Deal) {
    try {
      await createProduct(deal.url, siteType);
      setTrackedUrls((prev) => new Set(prev).add(deal.url));
      onTracked();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Failed to track product");
    }
  }

  return (
    <div className="browse-deals">
      <div className="browse-deals-header">
        <select value={siteType} onChange={(e) => setSiteType(e.target.value)} className="add-product-select">
          {SITE_TYPES.map((site) => (
            <option key={site} value={site}>
              {site}
            </option>
          ))}
        </select>
      </div>

      {error && <p className="form-error">{error}</p>}
      {loading && <p className="empty-state">Loading deals…</p>}
      {!loading && deals.length === 0 && !error && <p className="empty-state">No deals found right now.</p>}

      <div className="deals-grid">
        {deals.map((deal) => {
          const tracked = trackedUrls.has(deal.url);
          return (
            <div key={deal.url} className="deal-card">
              {deal.image_url && <img src={deal.image_url} alt="" className="deal-card-image" />}
              <div className="deal-card-body">
                <p className="deal-card-title">{deal.title}</p>
                <div className="deal-card-price-row">
                  <span className="deal-card-price">
                    {deal.price.toFixed(2)} {deal.currency}
                  </span>
                  {deal.old_price != null && <span className="deal-card-old-price">{deal.old_price.toFixed(2)}</span>}
                  {deal.discount_pct != null && <span className="deal-card-discount">-{deal.discount_pct}%</span>}
                </div>
                <button className="add-product-button" disabled={tracked} onClick={() => handleTrack(deal)}>
                  {tracked ? "Tracked" : "Track"}
                </button>
              </div>
            </div>
          );
        })}
      </div>
    </div>
  );
}
