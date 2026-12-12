package main

import (
	"github.com/jackc/pgx/v5/pgxpool"
	"log/slog"
	"net/http"
	"os"
	"vyshmarket/events"
	"vyshmarket/payments-service/internal/handler"
	"vyshmarket/payments-service/internal/messaging"
	"vyshmarket/payments-service/internal/repository"
	"vyshmarket/payments-service/internal/service"
	"vyshmarket/platform"
)

func main() {
	schema, err := os.ReadFile(platform.Env("SCHEMA_FILE", "migrations/001_init.sql"))
	if err != nil {
		slog.Error("cannot read schema", "error", err)
		os.Exit(1)
	}
	platform.Run("payments", string(schema), events.ResultQueue, setup)
}

func setup(db *pgxpool.Pool) (http.Handler, platform.Consumer) {
	repo := repository.New(db)
	app := service.New(repo)
	return handler.New(app, db), messaging.Consumer(app)
}
