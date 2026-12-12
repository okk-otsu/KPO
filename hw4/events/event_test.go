package events

import (
	"testing"
)

func TestEventValidation(t *testing.T) {
	good := Event{ID: "event", Type: PaymentRequested, OrderID: "order", UserID: "user", Amount: 10}
	if !Valid(good, PaymentRequested) {
		t.Fatal("valid request rejected")
	}
	for _, mutate := range []func(*Event){func(e *Event) { e.Amount = 0 }, func(e *Event) { e.Amount = -1 }, func(e *Event) { e.Amount = MaxAmount + 1 }, func(e *Event) { e.UserID = "" }, func(e *Event) { e.ID = "" }, func(e *Event) { e.Type = "unknown" }, func(e *Event) { e.Status = Finished }} {
		e := good
		mutate(&e)
		if Valid(e, PaymentRequested) {
			t.Fatalf("invalid event accepted: %+v", e)
		}
	}
	good.Type = PaymentCompleted
	for _, status := range []string{Finished, Cancelled} {
		good.Status = status
		if !Valid(good, PaymentCompleted) {
			t.Fatal(status)
		}
	}
	good.Status = "NEW"
	if Valid(good, PaymentCompleted) {
		t.Fatal("NEW payment result accepted")
	}
}
