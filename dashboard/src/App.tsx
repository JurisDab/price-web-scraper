import { useCallback, useEffect, useState } from "react";
import { ApiError, getMe, listAlerts, listProducts, logout } from "./api";
import type { Alert, Product, User } from "./types";
import { ProductList } from "./components/ProductList";
import { AddProductForm } from "./components/AddProductForm";
import { ProductDetail } from "./components/ProductDetail";
import { AlertsList } from "./components/AlertsList";
import { BrowseDeals } from "./components/BrowseDeals";
import { AuthForm } from "./components/AuthForm";
import "./App.css";

type Tab = "tracked" | "browse";

export default function App() {
  const [user, setUser] = useState<User | null>(null);
  const [authChecked, setAuthChecked] = useState(false);
  const [tab, setTab] = useState<Tab>("tracked");
  const [products, setProducts] = useState<Product[]>([]);
  const [alerts, setAlerts] = useState<Alert[]>([]);
  const [selectedId, setSelectedId] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    getMe()
      .then(setUser)
      .catch(() => setUser(null))
      .finally(() => setAuthChecked(true));
  }, []);

  const refresh = useCallback(() => {
    Promise.all([listProducts(), listAlerts()])
      .then(([p, a]) => {
        setProducts(p);
        setAlerts(a);
        setError(null);
      })
      .catch((err) => {
        if (err instanceof ApiError && err.status === 401) {
          setUser(null);
          return;
        }
        setError(err instanceof Error ? err.message : "Failed to load data");
      });
  }, []);

  useEffect(() => {
    if (user) refresh();
  }, [user, refresh]);

  async function handleLogout() {
    try {
      await logout();
    } finally {
      setUser(null);
      setProducts([]);
      setAlerts([]);
      setSelectedId(null);
    }
  }

  if (!authChecked) {
    return null;
  }

  if (!user) {
    return <AuthForm onAuthenticated={setUser} />;
  }

  return (
    <div className="app">
      <header className="app-header">
        <h1>Price Tracker</h1>
        <div className="app-header-user">
          <span>{user.email}</span>
          <button className="auth-switch" onClick={handleLogout}>
            Log out
          </button>
        </div>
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
