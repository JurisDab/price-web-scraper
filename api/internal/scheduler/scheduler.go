package scheduler

import (
	"context"
	"log"
	"net/url"
	"sync"
	"time"

	"pricetracker/internal/product"
	"pricetracker/internal/scrapeservice"
)

const (
	DefaultInterval             = 6 * time.Hour
	DefaultPerDomainConcurrency = 2
)

type Scheduler struct {
	products             *product.Repository
	scraper              *scrapeservice.Service
	interval             time.Duration
	perDomainConcurrency int
}

func New(products *product.Repository, scraper *scrapeservice.Service) *Scheduler {
	return &Scheduler{
		products:             products,
		scraper:              scraper,
		interval:             DefaultInterval,
		perDomainConcurrency: DefaultPerDomainConcurrency,
	}
}

func (s *Scheduler) Run(ctx context.Context) {
	s.sweep(ctx)

	ticker := time.NewTicker(s.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.sweep(ctx)
		}
	}
}

func (s *Scheduler) sweep(ctx context.Context) {
	products, err := s.products.ListAll(ctx)
	if err != nil {
		log.Printf("scheduler: listing products: %v", err)
		return
	}

	byDomain := make(map[string][]product.Product)
	for _, p := range products {
		domain := domainOf(p.URL)
		byDomain[domain] = append(byDomain[domain], p)
	}

	var wg sync.WaitGroup
	for domain, items := range byDomain {
		wg.Add(1)
		go func(domain string, items []product.Product) {
			defer wg.Done()
			s.sweepDomain(ctx, items)
		}(domain, items)
	}
	wg.Wait()
}

func (s *Scheduler) sweepDomain(ctx context.Context, items []product.Product) {
	sem := make(chan struct{}, s.perDomainConcurrency)
	var wg sync.WaitGroup

	for _, p := range items {
		wg.Add(1)
		sem <- struct{}{}
		go func(p product.Product) {
			defer wg.Done()
			defer func() { <-sem }()

			if _, err := s.scraper.ScrapeProduct(ctx, p.ID); err != nil {
				log.Printf("scheduler: scraping product %s (%s): %v", p.ID, p.URL, err)
			}
		}(p)
	}
	wg.Wait()
}

func domainOf(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return rawURL
	}
	return u.Hostname()
}
