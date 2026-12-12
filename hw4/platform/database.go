package platform

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"vyshmarket/events"
)

func Open(ctx context.Context, dsn, schema string) (*pgxpool.Pool, error) {
	db, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return nil, err
	}
	if err := applySchema(ctx, db, schema); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

func applySchema(ctx context.Context, db *pgxpool.Pool, schema string) error {
	const lockSchema = `SELECT pg_advisory_xact_lock(404)`

	tx, err := db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(context.Background())

	if _, err := tx.Exec(ctx, lockSchema); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, schema); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func Enqueue(ctx context.Context, tx pgx.Tx, e events.Event) error {
	b, err := json.Marshal(e)
	if err != nil {
		return err
	}

	const insertEvent = `
		INSERT INTO outbox (id, payload)
		VALUES ($1, $2)
	`

	_, err = tx.Exec(ctx, insertEvent, e.ID, b)
	return err
}

func Receive(ctx context.Context, db *pgxpool.Pool, e events.Event, apply func(context.Context, pgx.Tx, events.Event) error) error {
	tx, err := db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	const registerEvent = `
		INSERT INTO inbox (event_id)
		VALUES ($1)
		ON CONFLICT DO NOTHING
	`

	tag, err := tx.Exec(ctx, registerEvent, e.ID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return tx.Commit(ctx)
	}
	err = apply(ctx, tx, e)
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}
