package main

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type BookRequest struct {
	EventID int    `json:"event_id"`
	UserID  string `json:"user_id"`
}

type BookResponse struct {
	Status           string `json:"status"`
	Message          string `json:"message"`
	RemainingTickets int    `json:"remaining_tickets,omitempty"`
}

func main() {
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		dbURL = "postgres://postgres:postgres@localhost:5432/duckgo?sslmode=disable"
	}

	config, err := pgxpool.ParseConfig(dbURL)
	if err != nil {
		log.Fatalf("unable to parse database URL: %v", err)
	}
	config.MaxConns = 25
	config.MinConns = 5

	pool, err := pgxpool.NewWithConfig(context.Background(), config)
	if err != nil {
		log.Fatalf("unable to connect to database: %v", err)
	}
	defer pool.Close()

	mux := http.NewServeMux()

	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"status":"ok"}`))
	})

	mux.HandleFunc("GET /events/{id}", func(w http.ResponseWriter, r *http.Request) {
		var name string
		var available int
		err := pool.QueryRow(r.Context(),
			"SELECT name, available_tickets FROM events WHERE id = $1",
			r.PathValue("id"),
		).Scan(&name, &available)
		if err != nil {
			http.Error(w, `{"error":"event not found"}`, http.StatusNotFound)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"id":                r.PathValue("id"),
			"name":              name,
			"available_tickets": available,
		})
	})

	mux.HandleFunc("POST /book", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()

		idempotencyKey := r.Header.Get("Idempotency-Key")
		if idempotencyKey == "" {
			writeJSON(w, http.StatusBadRequest, BookResponse{
				Status:  "error",
				Message: "Idempotency-Key header is required",
			})
			return
		}

		var req BookRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.EventID == 0 || req.UserID == "" {
			writeJSON(w, http.StatusBadRequest, BookResponse{
				Status:  "error",
				Message: "valid event_id and user_id are required",
			})
			return
		}

		tx, err := pool.Begin(ctx)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, BookResponse{Status: "error", Message: "db transaction failed"})
			return
		}
		defer tx.Rollback(ctx)

		// 1. Check if Idempotency-Key was already processed
		var cachedStatus int
		var cachedBody []byte
		err = tx.QueryRow(ctx,
			"SELECT response_status, response_body FROM idempotency_keys WHERE key = $1",
			idempotencyKey,
		).Scan(&cachedStatus, &cachedBody)
		if err == nil {
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("X-Idempotent-Replay", "true")
			w.WriteHeader(cachedStatus)
			w.Write(cachedBody)
			return
		} else if !errors.Is(err, pgx.ErrNoRows) {
			writeJSON(w, http.StatusInternalServerError, BookResponse{Status: "error", Message: "idempotency lookup failed"})
			return
		}

		// 2. Lock the event row to prevent concurrent race conditions
		var available int
		err = tx.QueryRow(ctx,
			"SELECT available_tickets FROM events WHERE id = $1 FOR UPDATE",
			req.EventID,
		).Scan(&available)
		if err != nil {
			writeJSON(w, http.StatusNotFound, BookResponse{Status: "error", Message: "event not found"})
			return
		}

		var status int
		var resp BookResponse

		if available <= 0 {
			status = http.StatusConflict
			resp = BookResponse{
				Status:           "sold_out",
				Message:          "no tickets remaining",
				RemainingTickets: 0,
			}
		} else {
			_, err = tx.Exec(ctx,
				"UPDATE events SET available_tickets = available_tickets - 1 WHERE id = $1",
				req.EventID,
			)
			if err != nil {
				writeJSON(w, http.StatusInternalServerError, BookResponse{Status: "error", Message: "failed to decrement inventory"})
				return
			}

			_, err = tx.Exec(ctx,
				"INSERT INTO bookings (event_id, user_id) VALUES ($1, $2)",
				req.EventID, req.UserID,
			)
			if err != nil {
				writeJSON(w, http.StatusInternalServerError, BookResponse{Status: "error", Message: "failed to record booking"})
				return
			}

			status = http.StatusOK
			resp = BookResponse{
				Status:           "confirmed",
				Message:          "ticket booked",
				RemainingTickets: available - 1,
			}
		}

		// 3. Persist idempotency record inside the same atomic transaction
		respBytes, _ := json.Marshal(resp)
		_, err = tx.Exec(ctx,
			"INSERT INTO idempotency_keys (key, response_status, response_body) VALUES ($1, $2, $3)",
			idempotencyKey, status, respBytes,
		)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, BookResponse{Status: "error", Message: "failed to save idempotency key"})
			return
		}

		if err := tx.Commit(ctx); err != nil {
			writeJSON(w, http.StatusInternalServerError, BookResponse{Status: "error", Message: "transaction commit failed"})
			return
		}

		writeJSON(w, status, resp)
	})

	log.Println("DuckGo booking engine listening on :8080")
	log.Fatal(http.ListenAndServe(":8080", mux))
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(payload)
}
