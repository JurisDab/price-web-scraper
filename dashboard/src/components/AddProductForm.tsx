import { useState } from "react";
import type { FormEvent } from "react";
import { createProduct } from "../api";
import { SITE_TYPES } from "../types";

interface Props {
  onCreated: () => void;
}

export function AddProductForm({ onCreated }: Props) {
  const [url, setUrl] = useState("");
  const [siteType, setSiteType] = useState<string>(SITE_TYPES[0]);
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);

  async function handleSubmit(e: FormEvent) {
    e.preventDefault();
    setSubmitting(true);
    setError(null);
    try {
      await createProduct(url.trim(), siteType);
      setUrl("");
      onCreated();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Failed to add product");
    } finally {
      setSubmitting(false);
    }
  }

  return (
    <form className="add-product-form" onSubmit={handleSubmit}>
      <input
        type="url"
        required
        placeholder="Product page URL"
        value={url}
        onChange={(e) => setUrl(e.target.value)}
        className="add-product-input"
      />
      <select value={siteType} onChange={(e) => setSiteType(e.target.value)} className="add-product-select">
        {SITE_TYPES.map((site) => (
          <option key={site} value={site}>
            {site}
          </option>
        ))}
      </select>
      <button type="submit" disabled={submitting} className="add-product-button">
        {submitting ? "Adding…" : "Track product"}
      </button>
      {error && <p className="form-error">{error}</p>}
    </form>
  );
}
