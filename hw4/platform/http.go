package platform

import (
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5/pgxpool"
	"io"
	"log/slog"
	"net/http"
	"strings"
)

func WriteJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if value != nil {
		_ = json.NewEncoder(w).Encode(value)
	}
}

func Fail(w http.ResponseWriter, status int, message string) {
	WriteJSON(w, status, map[string]string{"error": message})
}

func Decode(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		Fail(w, 400, "invalid JSON body")
		return false
	}
	if err := d.Decode(new(any)); err != io.EOF {
		Fail(w, 400, "expected a single JSON object")
		return false
	}
	return true
}

func StoreError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrInput):
		Fail(w, 400, err.Error())
	case errors.Is(err, ErrNotFound):
		Fail(w, 404, err.Error())
	case errors.Is(err, ErrConflict), errors.Is(err, ErrLimit):
		Fail(w, 409, err.Error())
	default:
		slog.Error("request failed", "error", err)
		Fail(w, 500, "internal error")
	}
}

func validKey(key string) bool { return key != "" && len(key) <= 128 && strings.TrimSpace(key) == key }
func RequestKey(w http.ResponseWriter, r *http.Request) (string, bool) {
	key := r.Header.Get("Idempotency-Key")
	if !validKey(key) {
		Fail(w, 400, "Idempotency-Key header is required (1..128 characters)")
		return "", false
	}
	return key, true
}

var ErrConflict = errors.New("idempotency key already used with another payload")
var ErrNotFound = errors.New("not found")
var ErrLimit = errors.New("balance limit exceeded")

func Router(name string, db *pgxpool.Pool, mux *http.ServeMux) http.Handler {
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		if err := db.Ping(r.Context()); err != nil {
			Fail(w, 503, "database unavailable")
			return
		}
		WriteJSON(w, 200, map[string]string{"status": "ok", "service": name})
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/health" && !validKey(r.Header.Get("X-User-ID")) {
			Fail(w, 400, "X-User-ID header is required (1..128 characters)")
			return
		}
		mux.ServeHTTP(w, r)
	})
}

var ErrInput = errors.New("invalid amount or description")
