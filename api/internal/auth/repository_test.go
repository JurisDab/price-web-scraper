package auth_test

import (
	"context"
	"testing"
	"time"

	"pricetracker/internal/auth"
	"pricetracker/internal/testdb"
)

func TestCreateUserAndGetByEmail(t *testing.T) {
	pool := testdb.New(t)
	repo := auth.NewRepository(pool)
	ctx := context.Background()

	hash, err := auth.HashPassword("correct horse battery staple")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}

	created, err := repo.CreateUser(ctx, "alice@example.com", hash)
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	if created.Email != "alice@example.com" {
		t.Errorf("Email = %q, want alice@example.com", created.Email)
	}

	fetched, fetchedHash, err := repo.GetUserByEmail(ctx, "alice@example.com")
	if err != nil {
		t.Fatalf("GetUserByEmail: %v", err)
	}
	if fetched.ID != created.ID {
		t.Errorf("GetUserByEmail returned id %q, want %q", fetched.ID, created.ID)
	}
	if !auth.CheckPassword("correct horse battery staple", fetchedHash) {
		t.Error("CheckPassword failed against the stored hash for the correct password")
	}
	if auth.CheckPassword("wrong password", fetchedHash) {
		t.Error("CheckPassword succeeded for the wrong password")
	}
}

func TestDuplicateEmailIsRejected(t *testing.T) {
	pool := testdb.New(t)
	repo := auth.NewRepository(pool)
	ctx := context.Background()

	if _, err := repo.CreateUser(ctx, "alice@example.com", "hash1"); err != nil {
		t.Fatalf("first CreateUser: %v", err)
	}
	if _, err := repo.CreateUser(ctx, "alice@example.com", "hash2"); err == nil {
		t.Fatal("second CreateUser with the same email succeeded, want a unique-constraint error")
	}
}

func TestSessionRoundTrip(t *testing.T) {
	pool := testdb.New(t)
	repo := auth.NewRepository(pool)
	ctx := context.Background()

	user, err := repo.CreateUser(ctx, "alice@example.com", "hash")
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}

	token, expiresAt, err := repo.CreateSession(ctx, user.ID)
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	if token == "" {
		t.Fatal("CreateSession returned an empty token")
	}
	if !expiresAt.After(time.Now()) {
		t.Errorf("expiresAt = %v, want a time in the future", expiresAt)
	}

	got, err := repo.GetUserBySession(ctx, token)
	if err != nil {
		t.Fatalf("GetUserBySession: %v", err)
	}
	if got.ID != user.ID {
		t.Errorf("GetUserBySession returned user %q, want %q", got.ID, user.ID)
	}

	if err := repo.DeleteSession(ctx, token); err != nil {
		t.Fatalf("DeleteSession: %v", err)
	}
	if _, err := repo.GetUserBySession(ctx, token); err == nil {
		t.Error("GetUserBySession succeeded after DeleteSession, want an error")
	}
}

func TestGetUserBySessionRejectsExpiredToken(t *testing.T) {
	pool := testdb.New(t)
	repo := auth.NewRepository(pool)
	ctx := context.Background()

	user, err := repo.CreateUser(ctx, "alice@example.com", "hash")
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}

	const token = "expired-token"
	_, err = pool.Exec(ctx, `
		INSERT INTO sessions (token, user_id, expires_at) VALUES ($1, $2, now() - interval '1 hour')
	`, token, user.ID)
	if err != nil {
		t.Fatalf("inserting expired session: %v", err)
	}

	if _, err := repo.GetUserBySession(ctx, token); err == nil {
		t.Error("GetUserBySession succeeded for an expired token, want an error")
	}
}

func TestGetUserBySessionRejectsUnknownToken(t *testing.T) {
	pool := testdb.New(t)
	repo := auth.NewRepository(pool)
	ctx := context.Background()

	if _, err := repo.GetUserBySession(ctx, "not-a-real-token"); err == nil {
		t.Error("GetUserBySession succeeded for an unknown token, want an error")
	}
}
