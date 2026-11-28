package service

import (
	"context"
	"errors"
	"testing"

	"github.com/TimurBattalkhanov/go-musthave-diploma-tpl/internal/models"
)

type stubBalanceStore struct {
	balanceErr      error
	balanceResp     models.Balance
	withdraw        models.Withdraw
	withdrawHistory []models.Withdraw
	gotLogin        string
}

func (s *stubBalanceStore) GetBalance(_ context.Context, login string) (models.Balance, error) {
	s.gotLogin = login
	return s.balanceResp, s.balanceErr
}

func (s *stubBalanceStore) Withdraw(_ context.Context, login string, withdraw models.Withdraw) error {
	s.gotLogin = login
	s.withdraw = withdraw
	return s.balanceErr
}

func (s *stubBalanceStore) GetWithdrawHistory(_ context.Context, login string) ([]models.Withdraw, error) {
	s.gotLogin = login
	return s.withdrawHistory, s.balanceErr
}

var errStorage = errors.New("storage error")

func TestBalanceService_GetBalance(t *testing.T) {
	tests := []struct {
		name     string
		login    string
		storeErr error
		wantErr  error
	}{
		{"success", "login", nil, nil},
		{"failure", "login", errStorage, errStorage},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			balance := models.Balance{Current: 1, Withdrawn: 1}
			stub := &stubBalanceStore{
				balanceErr: tt.storeErr, balanceResp: balance,
			}
			svc := BalanceService{
				Store: stub,
			}

			balance, err := svc.GetBalance(context.Background(), tt.login)
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("GetBalance() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestBalanceService_Withdraw(t *testing.T) {
	tests := []struct {
		name            string
		login           string
		orderID         string
		sum             float64
		storeErr        error
		wantErr         error
		wantStoreCalled bool
	}{
		{"success", "login", "79927398713", 1, nil, nil, true},
		{"invalid order number", "login", "79927398714", 1, nil, ErrInvalidOrderNumber, false},
		{"invalid sum when sum = 0", "login", "79927398713", 0, nil, ErrInvalidSum, false},
		{"invalid sum when sum negative", "login", "79927398713", -1, nil, ErrInvalidSum, false},
		{"failure", "login", "79927398713", 1, errStorage, errStorage, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stub := &stubBalanceStore{
				balanceErr: tt.storeErr,
			}
			svc := BalanceService{
				Store: stub,
			}

			err := svc.Withdraw(context.Background(), tt.login, models.Withdraw{OrderID: tt.orderID, Sum: tt.sum})
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("Withdraw() error = %v, wantErr %v", err, tt.wantErr)
			}
			if tt.wantErr == nil && tt.storeErr == nil {
				if stub.withdraw.OrderID != tt.orderID {
					t.Errorf("Withdraw() orderID = %v, want %v", stub.withdraw.OrderID, tt.orderID)
				}
				if stub.withdraw.Sum != tt.sum {
					t.Errorf("Withdraw() sum = %v, want %v", stub.withdraw.Sum, tt.sum)
				}
			}
			if !tt.wantStoreCalled && stub.gotLogin != "" {
				t.Error("store must not be called")
			}
			if tt.wantStoreCalled && stub.gotLogin != tt.login {
				t.Errorf("store got login %v, want %v", stub.gotLogin, tt.login)
			}
		})
	}
}

func TestBalanceService_GetWithdrawHistory(t *testing.T) {
	tests := []struct {
		name     string
		login    string
		storeErr error
		wantErr  error
	}{
		{"success", "login", nil, nil},
		{"failure", "login", errStorage, errStorage},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stub := &stubBalanceStore{
				balanceErr: tt.storeErr,
			}
			svc := BalanceService{
				Store: stub,
			}

			_, err := svc.GetWithdrawHistory(context.Background(), tt.login)
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("GetWithdrawHistory() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}
