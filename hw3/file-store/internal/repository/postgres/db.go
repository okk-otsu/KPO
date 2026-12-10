package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Open проверяет подключение. Вызывающий код должен закрыть базу через Close.
func Open(ctx context.Context, connectionString string) (*pgxpool.Pool, error) {
	db, err := pgxpool.New(ctx, connectionString)
	if err != nil {
		return nil, fmt.Errorf("open postgres: %w", err)
	}
	if err := db.Ping(ctx); err != nil {
		db.Close()
		return nil, fmt.Errorf("connect to postgres: %w", err)
	}
	return db, nil
}
