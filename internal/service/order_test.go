package service

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/TimurBattalkhanov/go-musthave-diploma-tpl/internal/models"
)

type stubOrderStore struct {
	orderErr  error
	orders    []models.Order
	gotLogin  string
	gotNumber string
}

func (s *stubOrderStore) CreateOrder(_ context.Context, login, number string) error {
	s.gotLogin, s.gotNumber = login, number
	return s.orderErr
}

func (s *stubOrderStore) GetOrdersByLogin(_ context.Context, login string) ([]models.Order, error) {
	s.gotLogin = login
	return s.orders, s.orderErr
}

func TestOrderService_CreateOrder(t *testing.T) {

	tests := []struct {
		name     string
		login    string
		number   string
		storeErr error
		wantErr  error
	}{
		{"success", "login", "79927398713", nil, nil},
		{"invalid luhn", "login", "79927398714", nil, ErrInvalidOrderNumber},
		{"fail from store", "login", "79927398713", errStorage, errStorage},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stub := &stubOrderStore{orderErr: tt.storeErr}
			svc := &OrderService{Store: stub}

			err := svc.CreateOrder(context.Background(), tt.login, tt.number)
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("CreateOrder() error = %v, wantErr %v", err, tt.wantErr)
			}
			if tt.wantErr == nil && (stub.gotLogin != tt.login || stub.gotNumber != tt.number) {
				t.Errorf("store got (%q, %q), want (%q, %q)", stub.gotLogin, stub.gotNumber, tt.login, tt.number)
			}
		})
	}
}

func TestOrderService_GetOrdersByLogin(t *testing.T) {

	tests := []struct {
		name     string
		login    string
		storeErr error
		wantErr  error
	}{
		{"success", "login", nil, nil},
		{"fail from store", "login", errStorage, errStorage},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			orders := []models.Order{
				{Number: "123", Status: "NEW", Accrual: 1, UploadedAt: time.Now()},
				{Number: "456", Status: "NEW", Accrual: 2, UploadedAt: time.Now()},
			}
			stub := &stubOrderStore{orderErr: tt.storeErr, orders: orders}
			svc := &OrderService{Store: stub}

			orders, err := svc.GetOrdersByLogin(context.Background(), tt.login)
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("GetOrdersByLogin() error = %v, wantErr %v", err, tt.wantErr)
			}
			if tt.wantErr == nil && stub.gotLogin != tt.login {
				t.Errorf("GetOrdersByLogin() gotLogin = %v, want %v", stub.gotLogin, tt.login)
			}
			if tt.wantErr == nil && !reflect.DeepEqual(orders, stub.orders) {
				t.Errorf("GetOrdersByLogin() gotOrders = %v, want %v", orders, stub.orders)
			}
		})
	}
}
