import { useCallback, useEffect, useState } from "react";
import { listAlerts, listProducts } from "./api";
import type { Alert, Product } from "./types";
import { ProductList } from "./components/ProductList";
import { AddProductForm } from "./components/AddProductForm";
import { ProductDetail } from "./components/ProductDetail";
import { AlertsList } from "./components/AlertsList";
import "./App.css";

export default function App() {
  const [products, setProducts] = useState<Product[]>([]);
  const [alerts, setAlerts] = useState<Alert[]>([]);
  const [selectedId, setSelectedId] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);

  const refresh = useCallback(() => {
    Promise.all([listProducts(), listAlerts()])
      .then(([p, a]) => {
        setProducts(p);
        setAlerts(a);
        setError(null);
      })
      .catch((err) => setError(err instanceof Error ? err.message : "Failed to load data"));
  }, []);

  useEffect(() => {
    refresh();
  }, [refresh]);

  return (
    <div className="app">
      <header className="app-header">
        <h1>Price Tracker</h1>
      </header>

      {error && <p className="form-error">{error}</p>}

      {selectedId ? (
        <ProductDetail
          productId={selectedId}
          onBack={() => {
            setSelectedId(null);
            refresh();
          }}
        />
      ) : (
        <>
          <section>
            <h2>Add a product</h2>
            <AddProductForm onCreated={refresh} />
          </section>

          <section>
            <h2>Tracked products</h2>
            <ProductList products={products} onSelect={setSelectedId} />
          </section>

          <section>
            <h2>Recent alerts</h2>
            <AlertsList alerts={alerts} />
          </section>
        </>
      )}
    </div>
  );
}
