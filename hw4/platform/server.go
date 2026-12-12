package platform

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func Env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func Run(name, schema, outgoing string, setup func(*pgxpool.Pool) (http.Handler, Consumer)) {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	db := waitForDatabase(ctx, schema)
	if db == nil {
		return
	}
	defer db.Close()
	handler, consumer := setup(db)
	publisher := Publisher{DB: db}
	url := Env("AMQP_URL", "amqp://market:market@localhost:5672/")
	var workers sync.WaitGroup
	workers.Go(func() { publisher.PublishLoop(ctx, url, outgoing) })
	workers.Go(func() { consumer.ConsumeLoop(ctx, url) })

	server := &http.Server{
		Addr:              Env("HTTP_ADDR", ":8080"),
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	workers.Go(func() {
		<-ctx.Done()
		shutdown, done := context.WithTimeout(context.Background(), 10*time.Second)
		defer done()
		_ = server.Shutdown(shutdown)
	})
	slog.Info("service started", "service", name, "address", server.Addr)
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		slog.Error("HTTP server failed", "error", err)
	}
	cancel()
	workers.Wait()
}

func waitForDatabase(ctx context.Context, schema string) *pgxpool.Pool {
	dsn := Env("DATABASE_URL", "postgres://market:market@localhost:5432/market?sslmode=disable")
	for ctx.Err() == nil {
		attempt, done := context.WithTimeout(ctx, 5*time.Second)
		db, err := Open(attempt, dsn, schema)
		done()
		if err == nil {
			return db
		}
		slog.Warn("waiting for database", "error", err)
		if !pause(ctx, time.Second) {
			return nil
		}
	}
	return nil
}
