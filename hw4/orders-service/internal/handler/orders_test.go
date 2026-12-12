package handler

import (
	"net/http/httptest"
	"strings"
	"testing"
	"vyshmarket/orders-service/internal/service"
)

func TestHTTPValidation(t *testing.T) {
	s := service.New(nil)
	cases := []struct {
		method, path, body, user, key string
		want                          int
	}{
		{"GET", "/orders", "", "", "", 400},
		{"POST", "/orders", `{"amount":1}`, "user", "", 400},
		{"POST", "/orders", `{"amount":0}`, "user", "key", 400},
		{"POST", "/orders", `{"amount":-1}`, "user", "key", 400},
		{"POST", "/orders", `{"amount":1.5}`, "user", "key", 400},
		{"POST", "/orders", `{"amount":1000000000001}`, "user", "key", 400},
		{"POST", "/orders", `{"amount":1,"unknown":true}`, "user", "key", 400},
		{"POST", "/orders", `{"amount":1} {}`, "user", "key", 400},
		{"POST", "/orders", `null`, "user", "key", 400},
		{"POST", "/orders", strings.Repeat(" ", 17000) + `{}`, "user", "key", 400},
	}

	for _, tc := range cases {
		r := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
		r.Header.Set("X-User-ID", tc.user)
		r.Header.Set("Idempotency-Key", tc.key)
		w := httptest.NewRecorder()
		New(s, nil).ServeHTTP(w, r)
		if w.Code != tc.want {
			t.Fatalf("%s: %d != %d", tc.body, w.Code, tc.want)
		}
	}
}
