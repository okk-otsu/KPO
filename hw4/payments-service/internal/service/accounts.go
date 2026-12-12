package service

import (
	"context"
	"vyshmarket/events"
	"vyshmarket/payments-service/internal/repository"
	"vyshmarket/platform"
)

type Service struct{ repo *repository.Repository }

func New(repo *repository.Repository) *Service { return &Service{repo: repo} }
func (s *Service) CreateAccount(ctx context.Context, user string) (bool, error) {
	return s.repo.CreateAccount(ctx, user)
}
func (s *Service) Balance(ctx context.Context, user string) (int64, error) {
	return s.repo.Balance(ctx, user)
}
func (s *Service) TopUp(ctx context.Context, user, key string, amount int64) (int64, error) {
	if amount <= 0 || amount > events.MaxAmount {
		return 0, platform.ErrInput
	}
	return s.repo.TopUp(ctx, user, key, amount)
}
