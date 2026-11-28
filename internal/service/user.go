package service

import (
	"context"
	"errors"
	"fmt"

	"github.com/TimurBattalkhanov/go-musthave-diploma-tpl/internal/auth"
	"github.com/TimurBattalkhanov/go-musthave-diploma-tpl/internal/repository"
	"golang.org/x/crypto/bcrypt"
)

var ErrInvalidCredentials = errors.New("invalid credentials")
var ErrPasswordTooLong = errors.New("password too long")

type UserStore interface {
	RegisterUser(ctx context.Context, login, password string) error
	GetPasswordHash(ctx context.Context, login string) (string, error)
}

type UserService struct {
	Store  UserStore
	Secret []byte
}

func (s *UserService) Register(ctx context.Context, login, password string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if errors.Is(err, bcrypt.ErrPasswordTooLong) {
		return "", ErrPasswordTooLong
	}
	if err != nil {
		return "", err
	}
	err = s.Store.RegisterUser(ctx, login, string(hash))
	if err != nil {
		return "", err
	}
	return auth.NewToken(login, s.Secret)
}

func (s *UserService) Login(ctx context.Context, login, password string) (string, error) {
	hash, err := s.Store.GetPasswordHash(ctx, login)
	if errors.Is(err, repository.ErrUserNotFound) {
		return "", ErrInvalidCredentials
	}
	if err != nil {
		return "", fmt.Errorf("get password hash: %w", err)
	}
	if err = bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)); err != nil {
		return "", ErrInvalidCredentials
	}
	return auth.NewToken(login, s.Secret)
}
