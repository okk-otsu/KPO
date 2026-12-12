package service

import (
	"testing"

	"vyshmarket/events"
	"vyshmarket/payments-service/internal/model"
)

func TestDecision(t *testing.T) {
	for _, tc := range []struct {
		name           string
		account        *model.Account
		status, reason string
	}{
		{"missing account", nil, events.Cancelled, "ACCOUNT_NOT_FOUND"},
		{"one kopeck short", &model.Account{Balance: 99}, events.Cancelled, "INSUFFICIENT_FUNDS"},
		{"exact balance", &model.Account{Balance: 100}, events.Finished, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := decide(tc.account, 100)
			if got.Status != tc.status || got.Reason != tc.reason {
				t.Fatalf("unexpected decision: %+v", got)
			}
		})
	}
}
