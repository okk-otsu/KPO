package platform

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	amqp "github.com/rabbitmq/amqp091-go"
)

type Publisher struct{ DB *pgxpool.Pool }

func (s *Publisher) PublishLoop(ctx context.Context, url, queue string) {
	for ctx.Err() == nil {
		err := s.publishSession(ctx, url, queue)
		if ctx.Err() != nil {
			return
		}
		slog.Warn("outbox connection interrupted", "error", err)
		if !pause(ctx, time.Second) {
			return
		}
	}
}

func (s *Publisher) publishSession(ctx context.Context, url, queue string) error {
	conn, ch, err := brokerChannel(ctx, url)
	if err != nil {
		return err
	}
	defer conn.Close()
	defer ch.Close()
	if err = ch.Confirm(false); err != nil {
		return err
	}
	returned := ch.NotifyReturn(make(chan amqp.Return, 1))
	for ctx.Err() == nil {
		sent, err := s.publishOne(ctx, ch, returned, queue)
		if err != nil {
			return err
		}
		if !sent && !pause(ctx, 200*time.Millisecond) {
			return ctx.Err()
		}
	}
	return ctx.Err()
}

func (s *Publisher) publishOne(ctx context.Context, ch *amqp.Channel, returned <-chan amqp.Return, queue string) (bool, error) {
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)

	const nextEvent = `
		SELECT id, payload
		FROM outbox
		WHERE published_at IS NULL
		ORDER BY created_at, id
		FOR UPDATE SKIP LOCKED
		LIMIT 1
	`

	var id string
	var payload []byte
	err = tx.QueryRow(ctx, nextEvent).Scan(&id, &payload)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}

	if err := publishAndConfirm(ctx, ch, returned, queue, id, payload); err != nil {
		return false, err
	}

	const markPublished = `
		UPDATE outbox
		SET published_at = now()
		WHERE id = $1
	`

	_, err = tx.Exec(ctx, markPublished, id)
	if err != nil {
		return false, err
	}
	return true, tx.Commit(ctx)
}

func publishAndConfirm(ctx context.Context, ch *amqp.Channel, returned <-chan amqp.Return, queue, id string, payload []byte) error {
	publishCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	message := amqp.Publishing{
		ContentType:  "application/json",
		DeliveryMode: amqp.Persistent,
		MessageId:    id,
		Body:         payload,
	}
	confirm, err := ch.PublishWithDeferredConfirmWithContext(publishCtx, "", queue, true, false, message)
	if err != nil {
		return err
	}
	accepted, err := confirm.WaitContext(publishCtx)
	if err != nil {
		return err
	}
	if !accepted {
		return fmt.Errorf("broker rejected event %s", id)
	}
	select {
	case ret := <-returned:
		return fmt.Errorf("unroutable event: %s", ret.ReplyText)
	default:
		return nil
	}
}
