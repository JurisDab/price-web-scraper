import type { Product } from "../types";

interface Props {
  products: Product[];
  onSelect: (id: string) => void;
}

const STATUS_LABEL: Record<Product["status"], string> = {
  pending_first_scrape: "Pending first scrape",
  active: "Active",
  error: "Error",
};

export function ProductList({ products, onSelect }: Props) {
  if (products.length === 0) {
    return <p className="empty-state">No products tracked yet — add one above.</p>;
  }

  return (
    <table className="product-table">
      <thead>
        <tr>
          <th>Title</th>
          <th>Site</th>
          <th>Price</th>
          <th>Stock</th>
          <th>Status</th>
        </tr>
      </thead>
      <tbody>
        {products.map((p) => (
          <tr key={p.id} className="product-row" onClick={() => onSelect(p.id)}>
            <td>{p.title ?? p.url}</td>
            <td>{p.site_type}</td>
            <td>{p.current_price != null ? `${p.current_price.toFixed(2)} ${p.currency}` : "—"}</td>
            <td>
              {p.in_stock == null ? (
                "—"
              ) : (
                <span className={`stock-badge ${p.in_stock ? "in-stock" : "out-of-stock"}`}>
                  {p.in_stock ? "In stock" : "Out of stock"}
                </span>
              )}
            </td>
            <td>
              <span className={`status-badge status-${p.status}`}>{STATUS_LABEL[p.status]}</span>
            </td>
          </tr>
        ))}
      </tbody>
    </table>
  );
}
