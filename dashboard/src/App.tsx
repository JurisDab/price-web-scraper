import { useCallback, useEffect, useState } from "react";
import { listAlerts, listProducts } from "./api";
import type { Alert, Product } from "./types";
import { ProductList } from "./components/ProductList";
import { AddProductForm } from "./components/AddProductForm";
import { ProductDetail } from "./components/ProductDetail";
import { AlertsList } from "./components/AlertsList";
import { BrowseDeals } from "./components/BrowseDeals";
import "./App.css";

type Tab = "tracked" | "browse";

export default function App() {
  const [tab, setTab] = useState<Tab>("tracked");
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
          <nav className="tabs">
            <button className={`tab ${tab === "tracked" ? "tab-active" : ""}`} onClick={() => setTab("tracked")}>
              Tracked products
            </button>
            <button className={`tab ${tab === "browse" ? "tab-active" : ""}`} onClick={() => setTab("browse")}>
              Browse deals
            </button>
          </nav>

          {tab === "tracked" ? (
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
          ) : (
            <section>
              <BrowseDeals onTracked={refresh} />
            </section>
          )}
        </>
      )}
    </div>
  );
}
