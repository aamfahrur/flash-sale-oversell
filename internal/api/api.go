// Package api contains the HTTP endpoints.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"

	"flash-sale-oversell/internal/store"
)

func New(s *store.Store) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /buy-unsafe", buy(s.BuyUnsafe))
	mux.HandleFunc("POST /buy-safe", buy(s.BuySafe))

	// Demo only: restores the initial state.
	mux.HandleFunc("POST /reset", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Stock int `json:"stock"`
		}
		if json.NewDecoder(r.Body).Decode(&body) != nil || body.Stock < 1 {
			reply(w, http.StatusBadRequest, map[string]string{"error": "stock must be at least 1"})
			return
		}
		if err := s.Reset(r.Context(), body.Stock); err != nil {
			serverError(w, err)
			return
		}
		reply(w, http.StatusOK, map[string]int{"stock": body.Stock})
	})

	mux.HandleFunc("GET /stats", func(w http.ResponseWriter, r *http.Request) {
		st, err := s.Stats(r.Context())
		if err != nil {
			serverError(w, err)
			return
		}
		reply(w, http.StatusOK, st)
	})
	return mux
}

// buy serves both endpoints, so only the purchase function differs.
func buy(fn func(context.Context, int64) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			UserID int64 `json:"user_id"`
		}
		if json.NewDecoder(r.Body).Decode(&body) != nil || body.UserID < 1 {
			reply(w, http.StatusBadRequest, map[string]string{"error": "user_id is required"})
			return
		}
		err := fn(r.Context(), body.UserID)
		switch {
		case err == nil:
			reply(w, http.StatusCreated, map[string]string{"status": "purchased"})
		case errors.Is(err, store.ErrSoldOut):
			reply(w, http.StatusConflict, map[string]string{"error": err.Error()})
		default:
			serverError(w, err)
		}
	}
}

func serverError(w http.ResponseWriter, err error) {
	log.Printf("error: %v", err)
	reply(w, http.StatusInternalServerError, map[string]string{"error": "internal server error"})
}

func reply(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
