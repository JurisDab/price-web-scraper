package main

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"pricetracker/internal/alert"
	"pricetracker/internal/auth"
	"pricetracker/internal/db"
	"pricetracker/internal/dealscore"
	"pricetracker/internal/product"
	"pricetracker/internal/scheduler"
	"pricetracker/internal/scrapeclient"
	"pricetracker/internal/scrapeservice"
	"pricetracker/internal/snapshot"
)

func main() {
	ctx, cancelBackground := context.WithCancel(context.Background())
	defer cancelBackground()

	pool, err := db.NewPool(ctx)
	if err != nil {
		log.Fatalf("connecting to database: %v", err)
	}
	defer pool.Close()

	authRepo := auth.NewRepository(pool)
	products := product.NewRepository(pool)
	snapshots := snapshot.NewRepository(pool)
	alerts := alert.NewRepository(pool)
	scraper := scrapeclient.New()
	scrapeSvc := scrapeservice.New(products, snapshots, alerts, scraper, dealscore.New())

	sched := scheduler.New(products, scrapeSvc)
	go sched.Run(ctx)

	mux := http.NewServeMux()
	registerRoutes(mux, authRepo, products, snapshots, alerts, scrapeSvc, scraper)

	srv := &http.Server{Addr: ":8080", Handler: withCORS(mux)}

	go func() {
		log.Printf("listening on %s", srv.Addr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("server error: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop

	cancelBackground() // stops the scheduler loop

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("shutdown error: %v", err)
	}
}

func withCORS(next http.Handler) http.Handler {
	origin := os.Getenv("DASHBOARD_ORIGIN")
	if origin == "" {
		origin = "http://localhost:5173"
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", origin)
		w.Header().Set("Access-Control-Allow-Credentials", "true")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func registerRoutes(mux *http.ServeMux, authRepo *auth.Repository, products *product.Repository, snapshots *snapshot.Repository, alerts *alert.Repository, scrapeSvc *scrapeservice.Service, scraper *scrapeclient.Client) {
	mux.HandleFunc("POST /auth/signup", signupHandler(authRepo))
	mux.HandleFunc("POST /auth/login", loginHandler(authRepo))
	mux.HandleFunc("POST /auth/logout", logoutHandler(authRepo))
	mux.HandleFunc("GET /auth/me", requireAuth(authRepo, meHandler()))

	mux.HandleFunc("POST /products", requireAuth(authRepo, createProductHandler(products)))
	mux.HandleFunc("GET /products", requireAuth(authRepo, listProductsHandler(products)))
	mux.HandleFunc("GET /products/{id}", requireAuth(authRepo, getProductHandler(products, snapshots, alerts)))
	mux.HandleFunc("POST /products/{id}/scrape", requireAuth(authRepo, scrapeProductHandler(products, scrapeSvc)))
	mux.HandleFunc("GET /products/{id}/alerts", requireAuth(authRepo, listProductAlertsHandler(products, alerts)))
	mux.HandleFunc("GET /alerts", requireAuth(authRepo, listAlertsHandler(alerts)))
	mux.HandleFunc("GET /listings/{site_type}", requireAuth(authRepo, listDealsHandler(scraper)))
}

func createProductHandler(products *product.Repository) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user, _ := auth.UserFromContext(r.Context())

		var req struct {
			URL      string `json:"url"`
			SiteType string `json:"site_type"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid request body", http.StatusBadRequest)
			return
		}
		if req.URL == "" || req.SiteType == "" {
			http.Error(w, "url and site_type are required", http.StatusBadRequest)
			return
		}

		p, err := products.Create(r.Context(), user.ID, req.URL, req.SiteType)
		if err != nil {
			log.Printf("creating product: %v", err)
			http.Error(w, "failed to create product", http.StatusInternalServerError)
			return
		}

		writeJSON(w, http.StatusCreated, p)
	}
}

func listProductsHandler(products *product.Repository) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user, _ := auth.UserFromContext(r.Context())

		list, err := products.List(r.Context(), user.ID)
		if err != nil {
			log.Printf("listing products: %v", err)
			http.Error(w, "failed to list products", http.StatusInternalServerError)
			return
		}
		writeJSON(w, http.StatusOK, list)
	}
}

func getProductHandler(products *product.Repository, snapshots *snapshot.Repository, alerts *alert.Repository) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user, _ := auth.UserFromContext(r.Context())
		id := r.PathValue("id")

		p, err := products.Get(r.Context(), user.ID, id)
		if err != nil {
			http.Error(w, "product not found", http.StatusNotFound)
			return
		}

		history, err := snapshots.ListByProduct(r.Context(), id, 100)
		if err != nil {
			log.Printf("listing snapshots: %v", err)
			http.Error(w, "failed to load price history", http.StatusInternalServerError)
			return
		}

		productAlerts, err := alerts.ListByProduct(r.Context(), id, 50)
		if err != nil {
			log.Printf("listing alerts: %v", err)
			http.Error(w, "failed to load alerts", http.StatusInternalServerError)
			return
		}

		writeJSON(w, http.StatusOK, struct {
			product.Product
			PriceHistory []snapshot.Snapshot `json:"price_history"`
			Alerts       []alert.Alert       `json:"alerts"`
		}{p, history, productAlerts})
	}
}

func listProductAlertsHandler(products *product.Repository, alerts *alert.Repository) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user, _ := auth.UserFromContext(r.Context())
		id := r.PathValue("id")

		if _, err := products.Get(r.Context(), user.ID, id); err != nil {
			http.Error(w, "product not found", http.StatusNotFound)
			return
		}

		list, err := alerts.ListByProduct(r.Context(), id, 100)
		if err != nil {
			log.Printf("listing alerts for product %s: %v", id, err)
			http.Error(w, "failed to list alerts", http.StatusInternalServerError)
			return
		}
		writeJSON(w, http.StatusOK, list)
	}
}

func listAlertsHandler(alerts *alert.Repository) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user, _ := auth.UserFromContext(r.Context())

		list, err := alerts.List(r.Context(), user.ID, 100)
		if err != nil {
			log.Printf("listing alerts: %v", err)
			http.Error(w, "failed to list alerts", http.StatusInternalServerError)
			return
		}
		writeJSON(w, http.StatusOK, list)
	}
}

func scrapeProductHandler(products *product.Repository, scrapeSvc *scrapeservice.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user, _ := auth.UserFromContext(r.Context())
		id := r.PathValue("id")

		if _, err := products.Get(r.Context(), user.ID, id); err != nil {
			http.Error(w, "product not found", http.StatusNotFound)
			return
		}

		s, err := scrapeSvc.ScrapeProduct(r.Context(), id)
		if err != nil {
			log.Printf("scrape failed for product %s: %v", id, err)
			http.Error(w, "scrape failed", http.StatusBadGateway)
			return
		}

		writeJSON(w, http.StatusCreated, s)
	}
}

func listDealsHandler(scraper *scrapeclient.Client) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		siteType := r.PathValue("site_type")

		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()

		deals, err := scraper.ListDeals(ctx, siteType)
		if err != nil {
			log.Printf("listing deals for %s: %v", siteType, err)
			http.Error(w, "failed to list deals", http.StatusBadGateway)
			return
		}

		writeJSON(w, http.StatusOK, deals)
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	// Logged, not returned: the status line is already on the wire by
	// now, so there's no way to turn this into an error response. In
	// practice it means the client hung up mid-write.
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("writing %d response: %v", status, err)
	}
}
