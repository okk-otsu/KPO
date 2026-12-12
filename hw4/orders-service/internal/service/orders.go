package service

import (
	"context"
	"strings"
	"unicode/utf8"
	"vyshmarket/events"
	"vyshmarket/orders-service/internal/model"
	"vyshmarket/orders-service/internal/repository"
	"vyshmarket/platform"
)

type Service struct{ repo *repository.Repository }

func New(repo *repository.Repository) *Service { return &Service{repo: repo} }
func (s *Service) CreateOrder(ctx context.Context, user, key string, amount int64, description string) (model.Order, bool, error) {
	if amount <= 0 || amount > events.MaxAmount || !utf8.ValidString(description) || strings.ContainsRune(description, 0) || len(description) > 2000 {
		return model.Order{}, false, platform.ErrInput
	}
	o := model.Order{ID: events.ID(), UserID: user, Amount: amount, Description: description, Status: model.New}
	return s.repo.CreateOrder(ctx, key, o)
}
func (s *Service) Orders(ctx context.Context, user string) ([]model.Order, error) {
	return s.repo.Orders(ctx, user)
}
func (s *Service) Order(ctx context.Context, user, id string) (model.Order, error) {
	return s.repo.Order(ctx, user, id)
}
func (s *Service) Complete(ctx context.Context, e events.Event) error {
	return s.repo.ApplyResult(ctx, e)
}
