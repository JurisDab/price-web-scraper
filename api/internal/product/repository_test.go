package product_test

import (
	"context"
	"testing"

	"pricetracker/internal/product"
	"pricetracker/internal/testdb"
)

func TestCreateAndGet(t *testing.T) {
	pool := testdb.New(t)
	repo := product.NewRepository(pool)
	ctx := context.Background()
	userID := testdb.NewUser(t, pool)

	created, err := repo.Create(ctx, userID, "https://example.com/widget", "varle")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if created.Status != product.StatusPendingFirstScrape {
		t.Errorf("status = %q, want %q", created.Status, product.StatusPendingFirstScrape)
	}
	if created.URL != "https://example.com/widget" {
		t.Errorf("url = %q, want the URL passed to Create", created.URL)
	}

	fetched, err := repo.Get(ctx, userID, created.ID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if fetched.ID != created.ID {
		t.Errorf("Get returned id %q, want %q", fetched.ID, created.ID)
	}
}

func TestGetDoesNotReturnAnotherUsersProduct(t *testing.T) {
	pool := testdb.New(t)
	repo := product.NewRepository(pool)
	ctx := context.Background()
	owner := testdb.NewUser(t, pool)
	intruder := testdb.NewUser(t, pool)

	created, err := repo.Create(ctx, owner, "https://example.com/widget", "varle")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	if _, err := repo.Get(ctx, intruder, created.ID); err == nil {
		t.Fatal("Get returned another user's product, want an error (not found)")
	}
}

func TestListOnlyReturnsThatUsersProducts(t *testing.T) {
	pool := testdb.New(t)
	repo := product.NewRepository(pool)
	ctx := context.Background()
	userA := testdb.NewUser(t, pool)
	userB := testdb.NewUser(t, pool)

	if _, err := repo.Create(ctx, userA, "https://example.com/a", "varle"); err != nil {
		t.Fatalf("Create for userA: %v", err)
	}
	if _, err := repo.Create(ctx, userB, "https://example.com/b", "skytech"); err != nil {
		t.Fatalf("Create for userB: %v", err)
	}

	list, err := repo.List(ctx, userA)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(list) != 1 {
		t.Fatalf("List(userA) returned %d products, want 1 (only userA's)", len(list))
	}
	if list[0].URL != "https://example.com/a" {
		t.Errorf("List(userA) returned %q, want userA's product", list[0].URL)
	}
}

func TestListAllReturnsAcrossUsers(t *testing.T) {
	pool := testdb.New(t)
	repo := product.NewRepository(pool)
	ctx := context.Background()
	userA := testdb.NewUser(t, pool)
	userB := testdb.NewUser(t, pool)

	if _, err := repo.Create(ctx, userA, "https://example.com/a", "varle"); err != nil {
		t.Fatalf("Create for userA: %v", err)
	}
	if _, err := repo.Create(ctx, userB, "https://example.com/b", "skytech"); err != nil {
		t.Fatalf("Create for userB: %v", err)
	}

	list, err := repo.ListAll(ctx)
	if err != nil {
		t.Fatalf("ListAll: %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("ListAll returned %d products, want 2 (across both users, for the scheduler's sweep)", len(list))
	}
}

func TestUpdateAfterScrapeSetsActiveAndPrice(t *testing.T) {
	pool := testdb.New(t)
	repo := product.NewRepository(pool)
	ctx := context.Background()
	userID := testdb.NewUser(t, pool)

	created, err := repo.Create(ctx, userID, "https://example.com/widget", "varle")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	title := "Widget 3000"
	if err := repo.UpdateAfterScrape(ctx, created.ID, &title, 19.99, "EUR", true); err != nil {
		t.Fatalf("UpdateAfterScrape: %v", err)
	}

	updated, err := repo.GetByID(ctx, created.ID)
	if err != nil {
		t.Fatalf("GetByID: %v", err)
	}
	if updated.Status != product.StatusActive {
		t.Errorf("status = %q, want %q", updated.Status, product.StatusActive)
	}
	if updated.Title == nil || *updated.Title != title {
		t.Errorf("title = %v, want %q", updated.Title, title)
	}
	if updated.CurrentPrice == nil || *updated.CurrentPrice != 19.99 {
		t.Errorf("current_price = %v, want 19.99", updated.CurrentPrice)
	}
	if updated.InStock == nil || !*updated.InStock {
		t.Errorf("in_stock = %v, want true", updated.InStock)
	}
}

func TestMarkErrorSetsErrorStatus(t *testing.T) {
	pool := testdb.New(t)
	repo := product.NewRepository(pool)
	ctx := context.Background()
	userID := testdb.NewUser(t, pool)

	created, err := repo.Create(ctx, userID, "https://example.com/widget", "varle")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	if err := repo.MarkError(ctx, created.ID, "connection refused"); err != nil {
		t.Fatalf("MarkError: %v", err)
	}

	updated, err := repo.GetByID(ctx, created.ID)
	if err != nil {
		t.Fatalf("GetByID: %v", err)
	}
	if updated.Status != product.StatusError {
		t.Errorf("status = %q, want %q", updated.Status, product.StatusError)
	}
	if updated.LastError == nil || *updated.LastError != "connection refused" {
		t.Errorf("last_error = %v, want %q", updated.LastError, "connection refused")
	}
}
