package service

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/TimurBattalkhanov/go-musthave-diploma-tpl/internal/repository"
	"golang.org/x/crypto/bcrypt"
)

type stubUserStore struct {
	registerErr error
	hash        string
	hashErr     error
	gotLogin    string
	gotHash     string
}

func (s *stubUserStore) RegisterUser(_ context.Context, login, password string) error {
	s.gotLogin, s.gotHash = login, password
	return s.registerErr
}

func (s *stubUserStore) GetPasswordHash(context.Context, string) (string, error) {
	return s.hash, s.hashErr
}

func TestUserService_Register(t *testing.T) {

	tests := []struct {
		name            string
		login, password string
		storeErr        error
		wantErr         error
	}{
		{"success", "test", "password", nil, nil},
		{"login taken", "test", "password", repository.ErrLoginTaken, repository.ErrLoginTaken},
		{"store failure", "test", "password", errStorage, errStorage},
		{"password too long", "test", strings.Repeat("s", 73), nil, ErrPasswordTooLong},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := &stubUserStore{registerErr: tt.storeErr}
			svc := &UserService{Store: store, Secret: []byte("test-secret")}

			token, err := svc.Register(context.Background(), tt.login, tt.password)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("UserService.Register() error = %v, wantErr %v", err, tt.wantErr)
			}
			if tt.wantErr == nil {
				if token == "" {
					t.Error("token is empty")
				}
				if bcrypt.CompareHashAndPassword([]byte(store.gotHash), []byte(tt.password)) != nil {
					t.Error("stored hash does not match password")
				}
				if store.gotLogin != tt.login {
					t.Errorf("stored login = %q, want %q", store.gotLogin, tt.login)
				}
			}
		})
	}
}

func TestUserService_Login(t *testing.T) {

	tests := []struct {
		name             string
		password, stored string
		storeErr         error
		wantErr          error
	}{
		{"success", "password", "password", nil, nil},
		{"user not found", "password", "password", repository.ErrUserNotFound, ErrInvalidCredentials},
		{"store failure", "password", "password", errStorage, errStorage},
		{"wrong password", "wrong-password", "password", nil, ErrInvalidCredentials},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			hash, _ := bcrypt.GenerateFromPassword([]byte(tt.stored), bcrypt.MinCost)
			store := &stubUserStore{hash: string(hash), hashErr: tt.storeErr}
			svc := &UserService{Store: store, Secret: []byte("test-secret")}

			token, err := svc.Login(context.Background(), "test", tt.password)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if tt.wantErr == nil && token == "" {
				t.Error("token is empty")
			}
		})
	}
}
