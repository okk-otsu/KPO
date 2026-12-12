package main

import (
	"github.com/jackc/pgx/v5/pgxpool"
	"log/slog"
	"net/http"
	"os"
	"vyshmarket/events"
	"vyshmarket/orders-service/internal/handler"
	"vyshmarket/orders-service/internal/messaging"
	"vyshmarket/orders-service/internal/repository"
	"vyshmarket/orders-service/internal/service"
	"vyshmarket/platform"
)

func main() {
	schema, err := os.ReadFile(platform.Env("SCHEMA_FILE", "migrations/001_init.sql"))
	if err != nil {
		slog.Error("cannot read schema", "error", err)
		os.Exit(1)
	}
	platform.Run("orders", string(schema), events.RequestQueue, setup)
}

func setup(db *pgxpool.Pool) (http.Handler, platform.Consumer) {
	repo := repository.New(db)
	app := service.New(repo)
	return handler.New(app, db), messaging.Consumer(app)
}
