package events

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
)

const MaxAmount int64 = 1_000_000_000_000
const (
	PaymentRequested = "payment.requested"
	PaymentCompleted = "payment.completed"

	Finished  = "FINISHED"
	Cancelled = "CANCELLED"
)

var ErrInvalidEvent = errors.New("invalid event")

type Event struct {
	ID      string `json:"event_id"`
	Type    string `json:"type"`
	OrderID string `json:"order_id"`
	UserID  string `json:"user_id"`
	Amount  int64  `json:"amount"`
	Status  string `json:"status,omitempty"`
	Reason  string `json:"reason,omitempty"`
}

func ID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b[:])
}

func Valid(e Event, kind string) bool {
	if e.ID == "" || e.OrderID == "" || e.UserID == "" || e.Amount <= 0 || e.Amount > MaxAmount || e.Type != kind {
		return false
	}
	if kind == PaymentCompleted {
		return e.Status == Finished || e.Status == Cancelled
	}
	return e.Status == "" && e.Reason == ""
}

const RequestQueue = "market.payment.requested"
const ResultQueue = "market.payment.completed"
