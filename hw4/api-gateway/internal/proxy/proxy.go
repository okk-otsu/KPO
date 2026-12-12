package proxy

import (
	"log/slog"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"time"
)

func New(orders, payments string) http.Handler {
	mux := http.NewServeMux()
	routes := map[string]string{
		"/orders":   orders,
		"/accounts": payments,
	}

	for prefix, target := range routes {
		u, err := url.Parse(target)
		if err != nil || u.Host == "" {
			slog.Error("invalid service URL", "url", target)
			os.Exit(1)
		}
		proxy := httputil.NewSingleHostReverseProxy(u)
		proxy.Transport = &http.Transport{ResponseHeaderTimeout: 10 * time.Second, MaxIdleConnsPerHost: 32}
		proxy.ErrorHandler = func(w http.ResponseWriter, r *http.Request, err error) {
			slog.Warn("upstream unavailable", "error", err)
			http.Error(w, `{"error":"service unavailable"}`, http.StatusBadGateway)
		}
		mux.Handle(prefix, proxy)
		mux.Handle(prefix+"/", proxy)
	}
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok","service":"gateway"}`))
	})
	return mux
}
