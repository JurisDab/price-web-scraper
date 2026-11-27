package scrapeservice

import (
	"context"
	"log"
	"time"

	"pricetracker/internal/alert"
	"pricetracker/internal/dealscore"
	"pricetracker/internal/product"
	"pricetracker/internal/scrapeclient"
	"pricetracker/internal/snapshot"
)

type Service struct {
	products  *product.Repository
	snapshots *snapshot.Repository
	alerts    *alert.Repository
	scraper   *scrapeclient.Client
	dealScore *dealscore.Client // nil disables deal scoring entirely
}

func New(products *product.Repository, snapshots *snapshot.Repository, alerts *alert.Repository, scraper *scrapeclient.Client, dealScore *dealscore.Client) *Service {
	return &Service{products: products, snapshots: snapshots, alerts: alerts, scraper: scraper, dealScore: dealScore}
}

func (s *Service) ScrapeProduct(ctx context.Context, id string) (snapshot.Snapshot, error) {
	p, err := s.products.GetByID(ctx, id)
	if err != nil {
		return snapshot.Snapshot{}, err
	}

	scrapeCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	result, err := s.scraper.Scrape(scrapeCtx, p.URL, p.SiteType)
	if err != nil {
		if markErr := s.products.MarkError(ctx, id, err.Error()); markErr != nil {
			return snapshot.Snapshot{}, markErr
		}
		return snapshot.Snapshot{}, err
	}

	minPriceEver, err := s.snapshots.MinPrice(ctx, id)
	if err != nil {
		return snapshot.Snapshot{}, err
	}

	for _, c := range alert.Detect(p.CurrentPrice, p.InStock, result.Price, result.InStock, minPriceEver) {
		if _, err := s.alerts.Create(ctx, id, c.Type, c.Message, c.Price); err != nil {
			log.Printf("scrapeservice: creating %s alert for product %s: %v", c.Type, id, err)
		}
	}

	if s.dealScore != nil && p.CurrentPrice != nil && result.Price < *p.CurrentPrice {
		history, histErr := s.snapshots.ListByProduct(ctx, id, 100)
		if histErr != nil {
			log.Printf("scrapeservice: loading history for deal score, product %s: %v", id, histErr)
		} else {
			go s.evaluateDealScore(id, toPricePoints(history), result.Price)
		}
	}

	snap, err := s.snapshots.Create(ctx, id, result.Price, result.Currency, result.InStock)
	if err != nil {
		return snapshot.Snapshot{}, err
	}

	var title *string
	if result.Title != "" {
		title = &result.Title
	}
	if err := s.products.UpdateAfterScrape(ctx, id, title, result.Price, result.Currency, result.InStock); err != nil {
		return snap, err
	}

	return snap, nil
}

// evaluateDealScore runs in its own goroutine with its own context — the
// request that triggered it has usually already returned by the time the
// local model answers. Every failure here is log-and-drop by design.
func (s *Service) evaluateDealScore(productID string, history []dealscore.PricePoint, newPrice float64) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	verdict, err := s.dealScore.Evaluate(ctx, history, newPrice)
	if err != nil {
		log.Printf("scrapeservice: deal score for product %s: %v", productID, err)
		return
	}

	// The score goes in its own column, not the message — the dashboard
	// renders it as a badge, so repeating it in the text would duplicate it.
	if _, err := s.alerts.CreateDealScore(ctx, productID, verdict.Score, verdict.Message, &newPrice); err != nil {
		log.Printf("scrapeservice: storing deal score alert for product %s: %v", productID, err)
	}
}

// toPricePoints converts newest-first repository rows (ListByProduct's
// ORDER BY scraped_at DESC) into the oldest-first series the prompt wants.
func toPricePoints(history []snapshot.Snapshot) []dealscore.PricePoint {
	points := make([]dealscore.PricePoint, len(history))
	for i, h := range history {
		points[len(history)-1-i] = dealscore.PricePoint{Price: h.Price, At: h.ScrapedAt}
	}
	return points
}
