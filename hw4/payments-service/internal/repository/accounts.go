package repository

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"vyshmarket/events"
	"vyshmarket/payments-service/internal/model"
	"vyshmarket/platform"
)

type Repository struct {
	db *pgxpool.Pool
}

func New(db *pgxpool.Pool) *Repository {
	return &Repository{db: db}
}

func (s *Repository) CreateAccount(ctx context.Context, user string) (bool, error) {
	const query = `
		INSERT INTO accounts (user_id)
		VALUES ($1)
		ON CONFLICT DO NOTHING
	`

	tag, err := s.db.Exec(ctx, query, user)
	return tag.RowsAffected() == 1, err
}

func (s *Repository) Balance(ctx context.Context, user string) (int64, error) {
	const query = `
		SELECT balance
		FROM accounts
		WHERE user_id = $1
	`

	var balance int64
	err := s.db.QueryRow(ctx, query, user).Scan(&balance)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, platform.ErrNotFound
	}
	return balance, err
}

func lockAccount(ctx context.Context, tx pgx.Tx, user string) (*model.Account, error) {
	const query = `
		SELECT balance
		FROM accounts
		WHERE user_id = $1
		FOR UPDATE
	`

	var account model.Account
	err := tx.QueryRow(ctx, query, user).Scan(&account.Balance)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &account, nil
}

func (s *Repository) TopUp(ctx context.Context, user, key string, amount int64) (int64, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)

	account, err := lockAccount(ctx, tx, user)
	if err != nil {
		return 0, err
	}
	if account == nil {
		return 0, platform.ErrNotFound
	}

	repeated, err := checkTopUp(ctx, tx, user, key, amount)
	if err != nil {
		return 0, err
	}
	if repeated {
		return account.Balance, tx.Commit(ctx)
	}
	if amount > events.MaxAmount-account.Balance {
		return 0, platform.ErrLimit
	}

	balance, err := applyTopUp(ctx, tx, user, key, amount)
	if err != nil {
		return 0, err
	}
	return balance, tx.Commit(ctx)
}

func checkTopUp(ctx context.Context, tx pgx.Tx, user, key string, amount int64) (bool, error) {
	const query = `
		SELECT amount
		FROM topups
		WHERE user_id = $1 AND request_key = $2
	`

	var previous int64
	err := tx.QueryRow(ctx, query, user, key).Scan(&previous)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if previous != amount {
		return false, platform.ErrConflict
	}
	return true, nil
}

func applyTopUp(ctx context.Context, tx pgx.Tx, user, key string, amount int64) (int64, error) {
	const insertTopUp = `
		INSERT INTO topups (user_id, request_key, amount)
		VALUES ($1, $2, $3)
	`
	const increaseBalance = `
		UPDATE accounts
		SET balance = balance + $2
		WHERE user_id = $1
		RETURNING balance
	`

	if _, err := tx.Exec(ctx, insertTopUp, user, key, amount); err != nil {
		return 0, err
	}

	var balance int64
	err := tx.QueryRow(ctx, increaseBalance, user, amount).Scan(&balance)
	return balance, err
}
