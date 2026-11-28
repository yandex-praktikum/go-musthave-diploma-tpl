package service

import (
	"context"
	"errors"

	"github.com/TimurBattalkhanov/go-musthave-diploma-tpl/internal/models"
	"github.com/TimurBattalkhanov/go-musthave-diploma-tpl/internal/utils"
)

var ErrInvalidSum = errors.New("invalid sum")

type BalanceStore interface {
	GetBalance(ctx context.Context, login string) (models.Balance, error)
	Withdraw(ctx context.Context, login string, amount models.Withdraw) error
	GetWithdrawHistory(ctx context.Context, login string) ([]models.Withdraw, error)
}
type BalanceService struct {
	Store BalanceStore
}

func (s *BalanceService) GetBalance(ctx context.Context, login string) (models.Balance, error) {
	return s.Store.GetBalance(ctx, login)
}

func (s *BalanceService) Withdraw(ctx context.Context, login string, w models.Withdraw) error {
	if !utils.ValidLuhn(w.OrderID) {
		return ErrInvalidOrderNumber
	}
	if w.Sum <= 0 {
		return ErrInvalidSum
	}
	return s.Store.Withdraw(ctx, login, w)
}

func (s *BalanceService) GetWithdrawHistory(ctx context.Context, login string) ([]models.Withdraw, error) {
	return s.Store.GetWithdrawHistory(ctx, login)
}
