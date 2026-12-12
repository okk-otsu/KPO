package repository

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"vyshmarket/events"
	"vyshmarket/payments-service/internal/model"
	"vyshmarket/platform"
)

func (s *Repository) Settle(ctx context.Context, e events.Event, decide func(*model.Account, int64) model.Decision) error {
	return platform.Receive(ctx, s.db, e, func(ctx context.Context, tx pgx.Tx, e events.Event) error {
		created, err := insertPayment(ctx, tx, e)
		if err != nil {
			return err
		}
		if !created {
			return checkExistingPayment(ctx, tx, e)
		}

		account, err := lockAccount(ctx, tx, e.UserID)
		if err != nil {
			return err
		}
		result := decide(account, e.Amount)
		if result.Status == events.Finished {
			if err := debitAccount(ctx, tx, e.UserID, e.Amount); err != nil {
				return err
			}
		}
		return savePaymentResult(ctx, tx, e, result)
	})
}

func insertPayment(ctx context.Context, tx pgx.Tx, e events.Event) (bool, error) {
	const query = `
		INSERT INTO payments (order_id, user_id, amount, status, reason)
		VALUES ($1, $2, $3, 'CANCELLED', '')
		ON CONFLICT DO NOTHING
	`

	tag, err := tx.Exec(ctx, query, e.OrderID, e.UserID, e.Amount)
	return tag.RowsAffected() == 1, err
}

func checkExistingPayment(ctx context.Context, tx pgx.Tx, e events.Event) error {
	const query = `
		SELECT user_id, amount
		FROM payments
		WHERE order_id = $1
	`

	var user string
	var amount int64
	if err := tx.QueryRow(ctx, query, e.OrderID).Scan(&user, &amount); err != nil {
		return err
	}
	if user != e.UserID || amount != e.Amount {
		return fmt.Errorf("%w: conflicting payment payload", events.ErrInvalidEvent)
	}
	return nil
}

func debitAccount(ctx context.Context, tx pgx.Tx, user string, amount int64) error {
	const query = `
		UPDATE accounts
		SET balance = balance - $2
		WHERE user_id = $1
	`

	_, err := tx.Exec(ctx, query, user, amount)
	return err
}

func savePaymentResult(ctx context.Context, tx pgx.Tx, e events.Event, result model.Decision) error {
	const query = `
		UPDATE payments
		SET status = $2, reason = $3
		WHERE order_id = $1
	`

	_, err := tx.Exec(ctx, query, e.OrderID, result.Status, result.Reason)
	if err != nil {
		return err
	}

	return platform.Enqueue(ctx, tx, events.Event{
		ID:      events.ID(),
		Type:    events.PaymentCompleted,
		OrderID: e.OrderID,
		UserID:  e.UserID,
		Amount:  e.Amount,
		Status:  result.Status,
		Reason:  result.Reason,
	})
}
