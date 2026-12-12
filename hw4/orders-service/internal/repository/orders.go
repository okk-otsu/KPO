package repository

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"vyshmarket/events"
	"vyshmarket/orders-service/internal/model"
	"vyshmarket/platform"
)

type Repository struct {
	db *pgxpool.Pool
}

func New(db *pgxpool.Pool) *Repository {
	return &Repository{db: db}
}

func (s *Repository) CreateOrder(ctx context.Context, key string, order model.Order) (model.Order, bool, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return model.Order{}, false, err
	}
	defer tx.Rollback(ctx)

	created, err := insertOrder(ctx, tx, key, order)
	if err != nil {
		return model.Order{}, false, err
	}

	if created {
		err = platform.Enqueue(ctx, tx, events.Event{
			ID:      events.ID(),
			Type:    events.PaymentRequested,
			OrderID: order.ID,
			UserID:  order.UserID,
			Amount:  order.Amount,
		})
	} else {
		order, err = existingOrder(ctx, tx, key, order)
	}
	if err != nil {
		return model.Order{}, false, err
	}
	return order, created, tx.Commit(ctx)
}

func insertOrder(ctx context.Context, tx pgx.Tx, key string, order model.Order) (bool, error) {
	const query = `
		INSERT INTO orders (id, user_id, amount, description, request_key)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (user_id, request_key) DO NOTHING
	`

	tag, err := tx.Exec(ctx, query, order.ID, order.UserID, order.Amount, order.Description, key)
	return tag.RowsAffected() == 1, err
}

func existingOrder(ctx context.Context, tx pgx.Tx, key string, requested model.Order) (model.Order, error) {
	const query = `
		SELECT id, user_id, amount, description, status, reason
		FROM orders
		WHERE user_id = $1 AND request_key = $2
	`

	order, err := scanOrder(tx.QueryRow(ctx, query, requested.UserID, key))
	if err != nil {
		return model.Order{}, err
	}
	if order.Amount != requested.Amount || order.Description != requested.Description {
		return model.Order{}, platform.ErrConflict
	}
	return order, nil
}

type scanner interface{ Scan(...any) error }

func scanOrder(row scanner) (model.Order, error) {
	var o model.Order
	err := row.Scan(&o.ID, &o.UserID, &o.Amount, &o.Description, &o.Status, &o.Reason)
	return o, err
}

func (s *Repository) Orders(ctx context.Context, user string) ([]model.Order, error) {
	const query = `
		SELECT id, user_id, amount, description, status, reason
		FROM orders
		WHERE user_id = $1
		ORDER BY created_at, id
	`

	rows, err := s.db.Query(ctx, query, user)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := []model.Order{}
	for rows.Next() {
		o, err := scanOrder(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, o)
	}
	return result, rows.Err()
}

func (s *Repository) Order(ctx context.Context, user, id string) (model.Order, error) {
	const query = `
		SELECT id, user_id, amount, description, status, reason
		FROM orders
		WHERE user_id = $1 AND id = $2
	`

	o, err := scanOrder(s.db.QueryRow(ctx, query, user, id))
	if errors.Is(err, pgx.ErrNoRows) {
		err = platform.ErrNotFound
	}
	return o, err
}
