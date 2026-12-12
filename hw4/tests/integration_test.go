package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	amqp "github.com/rabbitmq/amqp091-go"

	"vyshmarket/events"
	"vyshmarket/platform"
)

type Order struct {
	ID          string `json:"id"`
	UserID      string `json:"user_id"`
	Amount      int64  `json:"amount"`
	Description string `json:"description"`
	Status      string `json:"status"`
	Reason      string `json:"reason,omitempty"`
}

func TestIntegration(t *testing.T) {
	if os.Getenv("RUN_INTEGRATION") != "1" {
		t.Skip("run docker compose --profile test run --rm tests")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	orders, err := pgxpool.New(ctx, os.Getenv("ORDERS_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	defer orders.Close()
	payments, err := pgxpool.New(ctx, os.Getenv("PAYMENTS_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	defer payments.Close()
	api := testClient{
		ctx:    ctx,
		base:   platform.Env("GATEWAY_URL", "http://gateway:8080"),
		client: &http.Client{Timeout: 10 * time.Second},
	}
	user := "test-" + events.ID()
	order := api.checkOrderFlow(t, user)

	t.Run("broker duplicate and new event ID", func(t *testing.T) {
		api.checkDuplicates(t, orders, payments, user, order)
	})

	t.Run("concurrent topups and payments", func(t *testing.T) {
		api.checkConcurrentUpdates(t, user)
	})

	t.Run("insufficient balance under concurrent debits", func(t *testing.T) {
		api.checkLimitedBalance(t, payments)
	})

	t.Run("transaction rollback", func(t *testing.T) {
		api.checkRollback(t, orders, user)
	})
}

type testClient struct {
	ctx    context.Context
	base   string
	client *http.Client
}

func (api testClient) send(method, path, user, key string, body any, want int) ([]byte, error) {
	b, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	r, err := http.NewRequestWithContext(api.ctx, method, api.base+path, bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-User-ID", user)
	if key != "" {
		r.Header.Set("Idempotency-Key", key)
	}
	response, err := api.client.Do(r)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	data, err := io.ReadAll(response.Body)
	if err != nil {
		return nil, err
	}
	if response.StatusCode != want {
		return nil, fmt.Errorf("%s %s: %d want %d: %s", method, path, response.StatusCode, want, data)
	}
	return data, nil
}

func (api testClient) request(t *testing.T, method, path, user, key string, body any, want int) []byte {
	t.Helper()
	data, err := api.send(method, path, user, key, body, want)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func (api testClient) submit(user, key string, amount int64, description string) (Order, error) {
	var o Order
	data, err := api.send("POST", "/orders", user, key, map[string]any{"amount": amount, "description": description}, 202)
	if err != nil {
		return o, err
	}
	err = json.Unmarshal(data, &o)
	return o, err
}

func (api testClient) create(t *testing.T, user, key string, amount int64) Order {
	t.Helper()
	o, err := api.submit(user, key, amount, "test")
	if err != nil {
		t.Fatal(err)
	}
	return o
}

func (api testClient) await(t *testing.T, user, id string, statuses ...string) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		var o Order
		data := api.request(t, "GET", "/orders/"+id, user, "", nil, 200)
		if err := json.Unmarshal(data, &o); err != nil {
			t.Fatal(err)
		}
		if slices.Contains(statuses, o.Status) {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("order %s did not reach any of %v", id, statuses)
}

func (api testClient) balance(t *testing.T, user string) int64 {
	t.Helper()
	var v struct {
		Balance int64 `json:"balance"`
	}
	data := api.request(t, "GET", "/accounts/balance", user, "", nil, 200)
	if err := json.Unmarshal(data, &v); err != nil {
		t.Fatal(err)
	}
	return v.Balance
}

func (api testClient) checkOrderFlow(t *testing.T, user string) Order {
	api.request(t, "POST", "/accounts", user, "", nil, 201)
	api.request(t, "POST", "/accounts", user, "", nil, 200)
	api.request(t, "POST", "/accounts/topups", user, "fund", map[string]int64{"amount": 10000}, 200)
	api.request(t, "POST", "/accounts/topups", user, "fund", map[string]int64{"amount": 10000}, 200)
	api.request(t, "POST", "/accounts/topups", user, "fund", map[string]int64{"amount": 1}, 409)
	if api.balance(t, user) != 10000 {
		t.Fatal("top-up idempotency failed")
	}
	o := api.create(t, user, "order-1", 2500)
	replay := api.create(t, user, "order-1", 2500)
	if replay.ID != o.ID {
		t.Fatal("order idempotency failed")
	}
	api.request(t, "POST", "/orders", user, "order-1", map[string]any{"amount": 1, "description": "test"}, 409)
	api.await(t, user, o.ID, events.Finished)
	if api.balance(t, user) != 7500 {
		t.Fatal("incorrect debit")
	}
	api.request(t, "GET", "/orders/"+o.ID, "other-user", "", nil, 404)
	api.request(t, "GET", "/orders", user, "", nil, 200)
	failed := api.create(t, user, "too-expensive", 8000)
	api.await(t, user, failed.ID, events.Cancelled)
	missing := api.create(t, "missing-"+events.ID(), "no-account", 1)
	api.await(t, missing.UserID, missing.ID, events.Cancelled)
	if api.balance(t, user) != 7500 {
		t.Fatal("cancelled order changed balance")
	}

	return o
}

func (api testClient) checkDuplicates(t *testing.T, orders, payments *pgxpool.Pool, user string, o Order) {
	var raw []byte
	const orderPayload = `
		SELECT payload
		FROM outbox
		WHERE payload ->> 'order_id' = $1
	`

	err := orders.QueryRow(api.ctx, orderPayload, o.ID).Scan(&raw)
	if err != nil {
		t.Fatal(err)
	}
	var event events.Event
	if err = json.Unmarshal(raw, &event); err != nil {
		t.Fatal(err)
	}
	api.publishDuplicates(t, event)
	marker := api.create(t, user, "marker", 1)
	api.await(t, user, marker.ID, events.Finished)
	if api.balance(t, user) != 7499 {
		t.Fatal("duplicate event debited money twice")
	}

	const paymentCount = `
		SELECT count(*)
		FROM payments
		WHERE order_id = $1
	`

	var count int
	err = payments.QueryRow(api.ctx, paymentCount, o.ID).Scan(&count)
	if err != nil || count != 1 {
		t.Fatalf("payments count=%d, err=%v", count, err)
	}
}

func (api testClient) checkConcurrentUpdates(t *testing.T, user string) {
	var wg sync.WaitGroup
	errs := make(chan error, 80)
	for i := 0; i < 30; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, err := api.send("POST", "/accounts/topups", user, fmt.Sprintf("parallel-%d", i), map[string]int{"amount": 100}, 200)
			errs <- err
		}(i)
	}
	ids := make(chan string, 30)
	for i := 0; i < 30; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			order, err := api.submit(user, fmt.Sprintf("parallel-order-%d", i), 100, "parallel")
			if err == nil {
				ids <- order.ID
			}
			errs <- err
		}(i)
	}
	wg.Wait()
	close(errs)
	close(ids)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	for id := range ids {
		api.await(t, user, id, events.Finished)
	}
	if got := api.balance(t, user); got != 7499 {
		t.Fatalf("lost update: got %d want 7499", got)
	}
}

func (api testClient) checkLimitedBalance(t *testing.T, payments *pgxpool.Pool) {
	u := "race-" + events.ID()
	api.request(t, "POST", "/accounts", u, "", nil, 201)
	api.request(t, "POST", "/accounts/topups", u, "fund", map[string]int64{"amount": 100}, 200)
	var wg sync.WaitGroup
	errs := make(chan error, 20)
	ids := make(chan string, 20)
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			o, err := api.submit(u, fmt.Sprintf("limited-%d", i), 10, "limited")
			if err == nil {
				ids <- o.ID
			}
			errs <- err
		}(i)
	}
	wg.Wait()
	close(errs)
	close(ids)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	for id := range ids {
		api.await(t, u, id, events.Finished, events.Cancelled)
	}

	const paymentTotals = `
		SELECT
		    count(*) FILTER (WHERE status = 'FINISHED'),
		    count(*) FILTER (WHERE status = 'CANCELLED')
		FROM payments
		WHERE user_id = $1
	`

	var success, failed int
	err := payments.QueryRow(api.ctx, paymentTotals, u).Scan(&success, &failed)
	if err != nil || success != 10 || failed != 10 || api.balance(t, u) != 0 {
		t.Fatalf("success=%d failed=%d err=%v", success, failed, err)
	}
}

func (api testClient) checkRollback(t *testing.T, orders *pgxpool.Pool, user string) {
	e := events.Event{
		ID:      events.ID(),
		Type:    events.PaymentCompleted,
		OrderID: events.ID(),
		UserID:  user,
		Amount:  1,
		Status:  events.Finished,
	}
	if err := platform.Receive(api.ctx, orders, e, func(context.Context, pgx.Tx, events.Event) error { return events.ErrInvalidEvent }); err == nil {
		t.Fatal("expected error")
	}

	const inboxCount = `
		SELECT count(*)
		FROM inbox
		WHERE event_id = $1
	`

	var n int
	err := orders.QueryRow(api.ctx, inboxCount, e.ID).Scan(&n)
	if err != nil || n != 0 {
		t.Fatal("inbox was not rolled back", err)
	}
}

func (api testClient) publishDuplicates(t *testing.T, event events.Event) {
	conn, err := amqp.Dial(os.Getenv("AMQP_URL"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	ch, err := conn.Channel()
	if err != nil {
		t.Fatal(err)
	}
	defer ch.Close()
	if err = ch.Confirm(false); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 20; i++ {
		if i == 10 {
			event.ID = events.ID()
		}
		b, err := json.Marshal(event)
		if err != nil {
			t.Fatal(err)
		}
		confirm, err := ch.PublishWithDeferredConfirmWithContext(api.ctx, "", events.RequestQueue, true, false, amqp.Publishing{
			DeliveryMode: amqp.Persistent,
			MessageId:    event.ID,
			Body:         b,
		})
		if err != nil {
			t.Fatal(err)
		}
		ok, err := confirm.WaitContext(api.ctx)
		if err != nil || !ok {
			t.Fatalf("publish: %v", err)
		}
	}
}
