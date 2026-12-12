package handler

import (
	"github.com/jackc/pgx/v5/pgxpool"
	"net/http"
	"vyshmarket/orders-service/internal/service"
	"vyshmarket/platform"
)

func New(s *service.Service, db *pgxpool.Pool) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /orders", func(w http.ResponseWriter, r *http.Request) {
		key, ok := platform.RequestKey(w, r)
		if !ok {
			return
		}
		var body struct {
			Amount      int64  `json:"amount"`
			Description string `json:"description"`
		}
		if !platform.Decode(w, r, &body) {
			return
		}

		o, _, err := s.CreateOrder(r.Context(), r.Header.Get("X-User-ID"), key, body.Amount, body.Description)
		if err != nil {
			platform.StoreError(w, err)
			return
		}
		platform.WriteJSON(w, 202, o)
	})
	mux.HandleFunc("GET /orders", func(w http.ResponseWriter, r *http.Request) {
		orders, err := s.Orders(r.Context(), r.Header.Get("X-User-ID"))
		if err != nil {
			platform.StoreError(w, err)
			return
		}
		platform.WriteJSON(w, 200, orders)
	})
	mux.HandleFunc("GET /orders/{id}", func(w http.ResponseWriter, r *http.Request) {
		o, err := s.Order(r.Context(), r.Header.Get("X-User-ID"), r.PathValue("id"))
		if err != nil {
			platform.StoreError(w, err)
			return
		}
		platform.WriteJSON(w, 200, o)
	})
	return platform.Router("orders", db, mux)
}
