package handler

import (
	"net/http"
	"vyshmarket/payments-service/internal/service"
	"vyshmarket/platform"

	"github.com/jackc/pgx/v5/pgxpool"
)

func New(s *service.Service, db *pgxpool.Pool) http.Handler {
	mux := http.NewServeMux()
	type amountRequest struct {
		Amount int64 `json:"amount"`
	}

	mux.HandleFunc("POST /accounts", func(w http.ResponseWriter, r *http.Request) {
		created, err := s.CreateAccount(r.Context(), r.Header.Get("X-User-ID"))
		if err != nil {
			platform.StoreError(w, err)
			return
		}
		status := 200
		if created {
			status = 201
		}
		platform.WriteJSON(w, status, map[string]string{"user_id": r.Header.Get("X-User-ID")})
	})
	mux.HandleFunc("GET /accounts/balance", func(w http.ResponseWriter, r *http.Request) {
		balance, err := s.Balance(r.Context(), r.Header.Get("X-User-ID"))
		if err != nil {
			platform.StoreError(w, err)
			return
		}
		platform.WriteJSON(w, 200, map[string]int64{"balance": balance})
	})
	mux.HandleFunc("POST /accounts/topups", func(w http.ResponseWriter, r *http.Request) {
		key, ok := platform.RequestKey(w, r)
		if !ok {
			return
		}
		var body amountRequest
		if !platform.Decode(w, r, &body) {
			return
		}

		balance, err := s.TopUp(r.Context(), r.Header.Get("X-User-ID"), key, body.Amount)
		if err != nil {
			platform.StoreError(w, err)
			return
		}
		platform.WriteJSON(w, 200, map[string]int64{"balance": balance})
	})
	return platform.Router("payments", db, mux)
}
