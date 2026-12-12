package service

import (
	"context"
	"vyshmarket/events"
	"vyshmarket/payments-service/internal/model"
)

func (s *Service) Pay(ctx context.Context, e events.Event) error {
	return s.repo.Settle(ctx, e, decide)
}
func decide(account *model.Account, amount int64) model.Decision {
	if account == nil {
		return model.Decision{Status: events.Cancelled, Reason: "ACCOUNT_NOT_FOUND"}
	}
	if account.Balance < amount {
		return model.Decision{Status: events.Cancelled, Reason: "INSUFFICIENT_FUNDS"}
	}
	return model.Decision{Status: events.Finished}
}
