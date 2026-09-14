package main

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"pricetracker/internal/auth"
)

const sessionCookieName = "session"

func requireAuth(authRepo *auth.Repository, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie(sessionCookieName)
		if err != nil {
			http.Error(w, "not authenticated", http.StatusUnauthorized)
			return
		}

		user, err := authRepo.GetUserBySession(r.Context(), cookie.Value)
		if err != nil {
			http.Error(w, "not authenticated", http.StatusUnauthorized)
			return
		}

		next(w, r.WithContext(auth.WithUser(r.Context(), user)))
	}
}

func setSessionCookie(w http.ResponseWriter, token string, expiresAt time.Time) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    token,
		Path:     "/",
		Expires:  expiresAt,
		HttpOnly: true,
		Secure:   os.Getenv("COOKIE_SECURE") == "true",
		SameSite: http.SameSiteLaxMode,
	})
}

func clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   os.Getenv("COOKIE_SECURE") == "true",
		SameSite: http.SameSiteLaxMode,
	})
}

func signupHandler(authRepo *auth.Repository) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Email    string `json:"email"`
			Password string `json:"password"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid request body", http.StatusBadRequest)
			return
		}
		if req.Email == "" || len(req.Password) < 8 {
			http.Error(w, "email and a password of at least 8 characters are required", http.StatusBadRequest)
			return
		}

		hash, err := auth.HashPassword(req.Password)
		if err != nil {
			log.Printf("hashing password: %v", err)
			http.Error(w, "failed to create account", http.StatusInternalServerError)
			return
		}

		user, err := authRepo.CreateUser(r.Context(), req.Email, hash)
		if err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" {
				http.Error(w, "email already registered", http.StatusConflict)
				return
			}
			log.Printf("creating user: %v", err)
			http.Error(w, "failed to create account", http.StatusInternalServerError)
			return
		}

		token, expiresAt, err := authRepo.CreateSession(r.Context(), user.ID)
		if err != nil {
			log.Printf("creating session: %v", err)
			http.Error(w, "account created but failed to log in", http.StatusInternalServerError)
			return
		}

		setSessionCookie(w, token, expiresAt)
		writeJSON(w, http.StatusCreated, user)
	}
}

func loginHandler(authRepo *auth.Repository) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Email    string `json:"email"`
			Password string `json:"password"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid request body", http.StatusBadRequest)
			return
		}

		user, passwordHash, err := authRepo.GetUserByEmail(r.Context(), req.Email)
		if err != nil || !auth.CheckPassword(req.Password, passwordHash) {
			http.Error(w, "invalid email or password", http.StatusUnauthorized)
			return
		}

		token, expiresAt, err := authRepo.CreateSession(r.Context(), user.ID)
		if err != nil {
			log.Printf("creating session: %v", err)
			http.Error(w, "failed to log in", http.StatusInternalServerError)
			return
		}

		setSessionCookie(w, token, expiresAt)
		writeJSON(w, http.StatusOK, user)
	}
}

func logoutHandler(authRepo *auth.Repository) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if cookie, err := r.Cookie(sessionCookieName); err == nil {
			if err := authRepo.DeleteSession(r.Context(), cookie.Value); err != nil {
				log.Printf("deleting session: %v", err)
			}
		}
		clearSessionCookie(w)
		w.WriteHeader(http.StatusNoContent)
	}
}

func meHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user, _ := auth.UserFromContext(r.Context())
		writeJSON(w, http.StatusOK, user)
	}
}
