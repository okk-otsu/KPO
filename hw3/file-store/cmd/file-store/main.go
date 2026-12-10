package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"file-store/internal/config"
	"file-store/internal/handler"
	"file-store/internal/repository/postgres"
	"file-store/internal/service"
	"file-store/internal/storage/s3"
)

func main() {
	if err := run(); err != nil {
		log.Print(err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	connectCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	db, err := postgres.Open(connectCtx, cfg.DatabaseURL)
	cancel()
	if err != nil {
		return err
	}
	defer db.Close()

	repository := postgres.NewSubmissionRepository(db)
	storage, err := s3.New(cfg.S3)
	if err != nil {
		return err
	}
	submissionService := service.NewSubmissionService(repository, storage)
	submissionHandler := handler.NewSubmissionHandler(submissionService)

	mux := http.NewServeMux()
	mux.HandleFunc("POST /submissions", submissionHandler.Upload)
	mux.HandleFunc("GET /submissions", submissionHandler.List)
	mux.HandleFunc("GET /submissions/{id}", submissionHandler.GetByID)
	mux.HandleFunc("GET /submissions/{id}/file", submissionHandler.Download)
	// Проверка HTTP-сервера; доступность S3 этим маршрутом не проверяется.
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	server := &http.Server{
		Addr: cfg.HTTPAddress, Handler: mux,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      90 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	serverErrors := make(chan error, 1)
	go func() {
		log.Printf("file-store listening on %s", cfg.HTTPAddress)
		serverErrors <- server.ListenAndServe()
	}()

	select {
	case err := <-serverErrors:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return fmt.Errorf("serve HTTP: %w", err)
	case <-ctx.Done():
		stop()
		log.Print("stopping file-store")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			server.Close()
			return fmt.Errorf("shutdown HTTP server: %w", err)
		}
		return nil
	}
}
