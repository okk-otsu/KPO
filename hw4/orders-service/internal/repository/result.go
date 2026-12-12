package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"vyshmarket/events"
	"vyshmarket/platform"
)

func (s *Repository) ApplyResult(ctx context.Context, e events.Event) error {
	return platform.Receive(ctx, s.db, e, complete)
}

func complete(ctx context.Context, tx pgx.Tx, e events.Event) error {
	const query = `
		UPDATE orders
		SET status = $4, reason = $5
		WHERE id = $1
		  AND user_id = $2
		  AND amount = $3
		  AND status = 'NEW'
	`

	tag, err := tx.Exec(ctx, query, e.OrderID, e.UserID, e.Amount, e.Status, e.Reason)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 1 {
		return nil
	}
	return checkOrderStatus(ctx, tx, e)
}

func checkOrderStatus(ctx context.Context, tx pgx.Tx, e events.Event) error {

	const query = `
		SELECT status
		FROM orders
		WHERE id = $1
		  AND user_id = $2
		  AND amount = $3
	`

	var status string
	err := tx.QueryRow(ctx, query, e.OrderID, e.UserID, e.Amount).Scan(&status)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("%w: result does not match an order", events.ErrInvalidEvent)
		}
		return err
	}
	if status != e.Status {
		return fmt.Errorf("%w: conflicting terminal status: %s vs %s", events.ErrInvalidEvent, status, e.Status)
	}
	return nil
}
