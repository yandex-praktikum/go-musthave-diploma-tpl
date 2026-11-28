package handler

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	mw "github.com/TimurBattalkhanov/go-musthave-diploma-tpl/internal/middleware"
	"github.com/TimurBattalkhanov/go-musthave-diploma-tpl/internal/models"
	"github.com/TimurBattalkhanov/go-musthave-diploma-tpl/internal/repository"
	"github.com/TimurBattalkhanov/go-musthave-diploma-tpl/internal/service"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"go.uber.org/zap"
)

func NewRouter(store repository.Storage, secret []byte, log *zap.SugaredLogger) http.Handler {
	userService := &service.UserService{
		Store:  store,
		Secret: secret,
	}
	orderService := &service.OrderService{
		Store: store,
	}
	balanceService := &service.BalanceService{
		Store: store,
	}

	r := chi.NewRouter()
	r.Use(mw.HTTPLogging(log))
	r.Use(mw.GzipMiddleware)
	r.Use(middleware.StripSlashes)
	r.Post("/api/user/register", registerHandler(userService, log))
	r.Post("/api/user/login", loginHandler(userService, log))
	r.Group(func(r chi.Router) {
		r.Use(mw.Auth(secret))
		r.Post("/api/user/orders", createOrder(orderService, log))
		r.Get("/api/user/orders", getOrders(orderService, log))
		r.Get("/api/user/balance", getBalance(balanceService, log))
		r.Post("/api/user/balance/withdraw", withdraw(balanceService, log))
		r.Get("/api/user/withdrawals", getWithdrawals(balanceService, log))
	})
	return r
}

func setAuth(w http.ResponseWriter, token string) {
	w.Header().Set("Authorization", "Bearer "+token)
	http.SetCookie(w, &http.Cookie{Name: "token", Value: token, Path: "/", HttpOnly: true})
}

func registerHandler(s *service.UserService, log *zap.SugaredLogger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req models.UserRequest
		dec := json.NewDecoder(r.Body)
		if err := dec.Decode(&req); err != nil {
			log.Debugw("Failed to decode request", "error", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if req.Password == "" || req.Login == "" {
			log.Debugw("credentials are missing")
			w.WriteHeader(http.StatusBadRequest)
			return
		}

		token, err := s.Register(r.Context(), req.Login, req.Password)
		if errors.Is(err, service.ErrPasswordTooLong) {
			log.Debugw("password too long")
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if errors.Is(err, repository.ErrLoginTaken) {
			log.Debugw("Failed to register user", "error", err)
			w.WriteHeader(http.StatusConflict)
			return
		}
		if err != nil {
			log.Errorw("Failed to register user", "error", err)
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		setAuth(w, token)
		w.WriteHeader(http.StatusOK)
	}
}

func loginHandler(s *service.UserService, log *zap.SugaredLogger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req models.UserRequest
		dec := json.NewDecoder(r.Body)
		if err := dec.Decode(&req); err != nil {
			log.Debugw("Failed to decode request", "error", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if req.Password == "" || req.Login == "" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}

		token, err := s.Login(r.Context(), req.Login, req.Password)
		if errors.Is(err, service.ErrInvalidCredentials) {
			log.Debugw("Failed to login", "error", err)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if err != nil {
			log.Errorw("Failed to login", "error", err)
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		setAuth(w, token)
		w.WriteHeader(http.StatusOK)
	}
}

func createOrder(s *service.OrderService, log *zap.SugaredLogger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			log.Debugw("Failed to read body", "error", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		number := strings.TrimSpace(string(body))
		if number == "" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		login, ok := mw.LoginFrom(r.Context())
		if !ok {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}

		err = s.CreateOrder(r.Context(), login, number)
		if errors.Is(err, service.ErrInvalidOrderNumber) {
			w.WriteHeader(http.StatusUnprocessableEntity)
			return
		}
		if errors.Is(err, repository.ErrOrderIsAlreadyExists) {
			w.WriteHeader(http.StatusOK)
			return
		}
		if errors.Is(err, repository.ErrOrderCreatedByAnotherUser) {
			w.WriteHeader(http.StatusConflict)
			return
		}
		if err != nil {
			log.Errorw("Failed to create order", "error", err)
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusAccepted)
	}
}

func getOrders(s *service.OrderService, log *zap.SugaredLogger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		login, ok := mw.LoginFrom(r.Context())
		if !ok {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		orders, err := s.GetOrdersByLogin(r.Context(), login)
		if err != nil {
			log.Errorw("Failed to get orders by login", "error", err)
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		if len(orders) == 0 {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		if err = json.NewEncoder(w).Encode(orders); err != nil {
			log.Errorw("Failed to encode response", "error", err)
		}
	}
}

func getBalance(s *service.BalanceService, log *zap.SugaredLogger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		login, ok := mw.LoginFrom(r.Context())
		if !ok {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}

		balance, err := s.GetBalance(r.Context(), login)
		if err != nil {
			log.Errorw("Failed to get balance", "error", err)
			w.WriteHeader(http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		if err = json.NewEncoder(w).Encode(balance); err != nil {
			log.Errorw("Failed to encode response", "error", err)
		}
	}
}

func withdraw(s *service.BalanceService, log *zap.SugaredLogger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		login, ok := mw.LoginFrom(r.Context())
		if !ok {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}

		var req models.Withdraw
		dec := json.NewDecoder(r.Body)
		if err := dec.Decode(&req); err != nil {
			log.Debugw("Failed to decode request", "error", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}

		err := s.Withdraw(r.Context(), login, req)
		if errors.Is(err, service.ErrInvalidOrderNumber) {
			w.WriteHeader(http.StatusUnprocessableEntity)
			return
		}
		if errors.Is(err, service.ErrInvalidSum) {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if errors.Is(err, repository.ErrInsufficientFunds) {
			w.WriteHeader(http.StatusPaymentRequired)
			return
		}
		if err != nil {
			log.Errorw("Failed to withdraw", "error", err)
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusOK)
	}
}

func getWithdrawals(s *service.BalanceService, log *zap.SugaredLogger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		login, ok := mw.LoginFrom(r.Context())
		if !ok {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		rows, err := s.GetWithdrawHistory(r.Context(), login)
		if err != nil {
			log.Errorw("Failed to get withdrawals", "error", err)
			w.WriteHeader(http.StatusInternalServerError)
			return
		}

		if len(rows) == 0 {
			w.WriteHeader(http.StatusNoContent)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		if err = json.NewEncoder(w).Encode(rows); err != nil {
			log.Errorw("Failed to encode response", "error", err)
		}
	}
}
