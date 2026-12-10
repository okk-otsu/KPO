package main

import (
	"context"
	"embed"
	"errors"
	"gateway/internal/client"
	"gateway/internal/handler"
	"html/template"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

//go:embed web/templates/*.html
var templates embed.FS

func env(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}
func main() {
	if err := run(); err != nil {
		log.Print(err)
		os.Exit(1)
	}
}
func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	views, err := template.ParseFS(templates, "web/templates/*.html")
	if err != nil {
		return err
	}
	h := &handler.Handler{Templates: views, Client: &client.Client{StoreURL: env("FILE_STORE_URL", "http://localhost:8081"), AnalysisURL: env("FILE_ANALYSIS_URL", "http://localhost:8082"), HTTP: &http.Client{Timeout: 55 * time.Second}}}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /submissions", h.Upload)
	for _, route := range []string{"GET /submissions", "GET /submissions/{id}", "GET /submissions/{id}/file"} {
		mux.HandleFunc(route, h.Proxy("store"))
	}
	for _, route := range []string{"POST /submissions/{id}/analyze", "GET /reports/{id}", "GET /assignments/{id}/reports"} {
		mux.HandleFunc(route, h.Proxy("analysis"))
	}
	mux.HandleFunc("GET /{$}", h.Page)
	mux.HandleFunc("GET /ui/reports/{id}", h.Page)
	mux.HandleFunc("GET /ui/assignments", h.Page)
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) })
	server := &http.Server{Addr: env("HTTP_ADDR", ":8080"), Handler: mux, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 45 * time.Second, WriteTimeout: 120 * time.Second, IdleTimeout: 60 * time.Second}
	done := make(chan error, 1)
	go func() { log.Printf("gateway listening on %s", server.Addr); done <- server.ListenAndServe() }()
	select {
	case err := <-done:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdown); err != nil {
			server.Close()
			return err
		}
		return nil
	}
}
