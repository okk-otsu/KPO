package platform

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"

	"vyshmarket/events"
)

type Consumer struct {
	Queue, Kind string
	Handle      func(context.Context, events.Event) error
}

func (s *Consumer) ConsumeLoop(ctx context.Context, url string) {
	for ctx.Err() == nil {
		err := s.consumeSession(ctx, url)
		if ctx.Err() != nil {
			return
		}
		slog.Warn("consumer interrupted", "error", err)
		if !pause(ctx, time.Second) {
			return
		}
	}
}

func (s *Consumer) consumeSession(ctx context.Context, url string) error {
	conn, ch, err := brokerChannel(ctx, url)
	if err != nil {
		return err
	}
	defer conn.Close()
	defer ch.Close()
	if err = ch.Qos(16, 0, false); err != nil {
		return err
	}
	deliveries, err := ch.Consume(s.Queue, "", false, false, false, false, nil)
	if err != nil {
		return err
	}
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case d, ok := <-deliveries:
			if !ok {
				return fmt.Errorf("delivery channel closed")
			}
			if err := s.handleDelivery(ctx, d); err != nil {
				return err
			}
		}
	}
}

func (s *Consumer) handleDelivery(ctx context.Context, d amqp.Delivery) error {
	var e events.Event
	err := json.Unmarshal(d.Body, &e)
	if err != nil || !events.Valid(e, s.Kind) || (d.MessageId != "" && d.MessageId != e.ID) {
		slog.Error("invalid event moved to dead-letter queue", "message_id", d.MessageId)
		return d.Reject(false)
	}

	err = s.Handle(ctx, e)
	if err == nil {
		return d.Ack(false)
	}
	if errors.Is(err, events.ErrInvalidEvent) {
		slog.Error("conflicting event moved to dead-letter queue", "event_id", e.ID, "error", err)
		return d.Reject(false)
	}

	slog.Error("processing failed; event will be retried", "event_id", e.ID, "error", err)
	if err := d.Nack(false, true); err != nil {
		return err
	}
	if !pause(ctx, time.Second) {
		return ctx.Err()
	}
	return nil
}
