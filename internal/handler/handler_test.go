package handler

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/TimurBattalkhanov/go-musthave-diploma-tpl/internal/auth"
	"github.com/TimurBattalkhanov/go-musthave-diploma-tpl/internal/models"
	"github.com/TimurBattalkhanov/go-musthave-diploma-tpl/internal/repository"
	"go.uber.org/zap"
	"golang.org/x/crypto/bcrypt"
)

var errStore = errors.New("store error")

type stubStore struct {
	repository.Storage

	storeErr    error
	hash        string
	orders      []models.Order
	balance     models.Balance
	withdraw    models.Withdraw
	withdrawals []models.Withdraw
	gotLogin    string
	gotNumber   string
}

func (s *stubStore) RegisterUser(context.Context, string, string) error {
	return s.storeErr
}

func (s *stubStore) GetPasswordHash(context.Context, string) (string, error) {
	return s.hash, s.storeErr
}

func (s *stubStore) CreateOrder(_ context.Context, login, number string) error {
	s.gotLogin = login
	s.gotNumber = number
	return s.storeErr
}

func (s *stubStore) GetOrdersByLogin(_ context.Context, login string) ([]models.Order, error) {
	s.gotLogin = login
	return s.orders, s.storeErr
}

func (s *stubStore) GetBalance(_ context.Context, login string) (models.Balance, error) {
	s.gotLogin = login
	return s.balance, s.storeErr
}

func (s *stubStore) Withdraw(_ context.Context, login string, w models.Withdraw) error {
	s.gotLogin = login
	s.withdraw = w
	return s.storeErr
}

func (s *stubStore) GetWithdrawHistory(_ context.Context, login string) ([]models.Withdraw, error) {
	s.gotLogin = login
	return s.withdrawals, s.storeErr
}

func prepareServerAndRequest(storage repository.Storage, method string, path string, body io.Reader, headers map[string]string) *http.Response {
	req := httptest.NewRequest(method, path, body)
	for k, v := range headers {
		req.Header.Add(k, v)
	}
	rec := httptest.NewRecorder()

	logger := zap.NewNop().Sugar()

	NewRouter(storage, []byte("secret"), logger).ServeHTTP(rec, req)

	return rec.Result()
}

func checkAuthHeaders(t *testing.T, res *http.Response) {
	t.Helper()
	authHeader := res.Header.Get("Authorization")
	cookie := res.Header.Get("Set-Cookie")
	if res.StatusCode != http.StatusOK {
		if authHeader != "" || cookie != "" {
			t.Errorf("headers should be empty")
		}
	} else {
		if authHeader == "" || !strings.HasPrefix(authHeader, "Bearer ") || cookie == "" {
			t.Errorf("headers should not be empty")
		}
	}
}

func prepareHeaders(t *testing.T, authorized bool) map[string]string {
	t.Helper()
	headers := map[string]string{}
	if authorized {
		token, err := auth.NewToken("login", []byte("secret"))
		if err != nil {
			t.Fatal(err)
		}
		headers["Authorization"] = "Bearer " + token
	}
	return headers
}

func assertJSONEq(t *testing.T, got, want string) {
	t.Helper()
	var w, g any
	if err := json.Unmarshal([]byte(want), &w); err != nil {
		t.Fatalf("bad expected JSON: %v", err)
	}
	if err := json.Unmarshal([]byte(got), &g); err != nil {
		t.Fatalf("response is not valid JSON: %v\n%s", err, got)
	}
	if !reflect.DeepEqual(w, g) {
		t.Errorf("body mismatch:\n got: %s\nwant: %s", got, want)
	}
}

func TestRegisterHandler(t *testing.T) {
	tests := []struct {
		name       string
		body       string
		storeErr   error
		wantStatus int
	}{
		{"success", `{"login": "login", "password": "password"}`, nil, http.StatusOK},
		{"invalid body", `{"login": "login", "password": "password"`, nil, http.StatusBadRequest},
		{"empty login", `{"login": "", "password": "password"}`, nil, http.StatusBadRequest},
		{"empty password", `{"login": "login", "password": ""}`, nil, http.StatusBadRequest},
		{"password too long", `{"login": "login", "password": "` + strings.Repeat("a", 73) + `"}`, nil, http.StatusBadRequest},
		{"login taken", `{"login": "login", "password": "password"}`, repository.ErrLoginTaken, http.StatusConflict},
		{"db error", `{"login": "login", "password": "password"}`, errStore, http.StatusInternalServerError},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stub := &stubStore{storeErr: tt.storeErr}
			reqBody := strings.NewReader(tt.body)
			res := prepareServerAndRequest(stub, http.MethodPost, "/api/user/register", reqBody, nil)
			defer res.Body.Close()

			if res.StatusCode != tt.wantStatus {
				t.Errorf("want status %d, got %d", tt.wantStatus, res.StatusCode)
			}
			checkAuthHeaders(t, res)
		})
	}
}

func TestLoginHandler(t *testing.T) {
	tests := []struct {
		name       string
		body       string
		storeErr   error
		wantStatus int
	}{
		{"success", `{"login": "login", "password": "password"}`, nil, http.StatusOK},
		{"invalid body", `{"login": "login", "password": "password"`, nil, http.StatusBadRequest},
		{"empty login", `{"login": "", "password": "password"}`, nil, http.StatusBadRequest},
		{"empty password", `{"login": "login", "password": ""}`, nil, http.StatusBadRequest},
		{"user not found", `{"login": "login", "password": "password"}`, repository.ErrUserNotFound, http.StatusUnauthorized},
		{"invalid credentials", `{"login": "login", "password": "wrong-password"}`, nil, http.StatusUnauthorized},
		{"db error", `{"login": "login", "password": "password"}`, errStore, http.StatusInternalServerError},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			hash, err := bcrypt.GenerateFromPassword([]byte("password"), bcrypt.MinCost)
			if err != nil {
				t.Fatal(err)
			}
			stub := &stubStore{storeErr: tt.storeErr, hash: string(hash)}
			reqBody := strings.NewReader(tt.body)
			res := prepareServerAndRequest(stub, http.MethodPost, "/api/user/login", reqBody, nil)
			defer res.Body.Close()

			if res.StatusCode != tt.wantStatus {
				t.Errorf("want status %d, got %d", tt.wantStatus, res.StatusCode)
			}
			checkAuthHeaders(t, res)
		})
	}
}

func TestCreateOrder(t *testing.T) {
	tests := []struct {
		name            string
		body            string
		storeErr        error
		wantStatus      int
		wantStoreCalled bool
		authorized      bool
	}{
		{"success", `79927398713`, nil, http.StatusAccepted, true, true},
		{"order already exist", `79927398713`, repository.ErrOrderIsAlreadyExists, http.StatusOK, true, true},
		{"order created by another user", `79927398713`, repository.ErrOrderCreatedByAnotherUser, http.StatusConflict, true, true},
		{"invalid number", `79927398714`, nil, http.StatusUnprocessableEntity, false, true},
		{"empty body", ``, nil, http.StatusBadRequest, false, true},
		{"db error", `79927398713`, errStore, http.StatusInternalServerError, true, true},
		{"no auth token", `79927398713`, nil, http.StatusUnauthorized, false, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stub := &stubStore{storeErr: tt.storeErr}
			reqBody := strings.NewReader(tt.body)
			headers := prepareHeaders(t, tt.authorized)

			res := prepareServerAndRequest(stub, http.MethodPost, "/api/user/orders", reqBody, headers)
			defer res.Body.Close()

			if res.StatusCode != tt.wantStatus {
				t.Errorf("want status %d, got %d", tt.wantStatus, res.StatusCode)
			}
			if tt.wantStoreCalled {
				if stub.gotLogin != "login" || stub.gotNumber != tt.body {
					t.Errorf("store got (%q, %q), want (%q, %q)", stub.gotLogin, stub.gotNumber, "login", tt.body)
				}
			} else if stub.gotNumber != "" {
				t.Error("store must not be called")
			}
		})
	}
}

func TestGetOrders(t *testing.T) {
	tests := []struct {
		name        string
		storeErr    error
		wantStatus  int
		ordersEmpty bool
		authorized  bool
	}{
		{"success", nil, http.StatusOK, false, true},
		{"unauthorized", nil, http.StatusUnauthorized, false, false},
		{"db error", errStore, http.StatusInternalServerError, true, true},
		{"empty response from db", nil, http.StatusNoContent, true, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			orders := []models.Order{
				{Number: "79927398713", Status: "NEW", Accrual: 1, UploadedAt: time.Date(2026, time.November, 29, 0, 0, 0, 0, time.UTC)},
				{Number: "12345678903", Status: "PROCESSING", UploadedAt: time.Date(2026, time.November, 29, 0, 0, 0, 0, time.UTC)}}
			if tt.ordersEmpty {
				orders = []models.Order{}
			}
			stub := &stubStore{storeErr: tt.storeErr, orders: orders}
			headers := prepareHeaders(t, tt.authorized)

			res := prepareServerAndRequest(stub, http.MethodGet, "/api/user/orders", nil, headers)
			defer res.Body.Close()

			if res.StatusCode != tt.wantStatus {
				t.Errorf("want status %d, got %d", tt.wantStatus, res.StatusCode)
			}
			if tt.authorized && stub.gotLogin != "login" {
				t.Errorf("store got %q, want %q", stub.gotLogin, "login")
			}
			if tt.wantStatus == http.StatusOK {
				ctHeader := res.Header.Get("Content-Type")
				if ctHeader != "application/json" {
					t.Errorf("want application/json, got %s", ctHeader)
				}

				body, err := io.ReadAll(res.Body)
				if err != nil {
					t.Fatal(err)
				}
				assertJSONEq(t, string(body), `[
{"number": "79927398713", "status": "NEW", "accrual": 1, "uploaded_at": "2026-11-29T00:00:00Z"},
{"number": "12345678903", "status": "PROCESSING", "uploaded_at": "2026-11-29T00:00:00Z"}
]`)
			}
		})
	}
}

func TestGetBalance(t *testing.T) {
	tests := []struct {
		name       string
		storeErr   error
		wantStatus int
		authorized bool
	}{
		{"success", nil, http.StatusOK, true},
		{"unauthorized", nil, http.StatusUnauthorized, false},
		{"db error", errStore, http.StatusInternalServerError, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stub := &stubStore{storeErr: tt.storeErr, balance: models.Balance{Current: 10.5, Withdrawn: 9.5}}
			headers := prepareHeaders(t, tt.authorized)
			res := prepareServerAndRequest(stub, http.MethodGet, "/api/user/balance", nil, headers)
			defer res.Body.Close()

			if res.StatusCode != tt.wantStatus {
				t.Errorf("want status %d, got %d", tt.wantStatus, res.StatusCode)
			}
			if tt.authorized && stub.gotLogin != "login" {
				t.Errorf("store got %q, want %q", stub.gotLogin, "login")
			}
			if tt.wantStatus == http.StatusOK {
				ctHeader := res.Header.Get("Content-Type")
				if ctHeader != "application/json" {
					t.Errorf("want application/json, got %s", ctHeader)
				}

				body, err := io.ReadAll(res.Body)
				if err != nil {
					t.Fatal(err)
				}
				assertJSONEq(t, string(body), `{"current":10.5, "withdrawn":9.5}`)
			}
		})
	}
}

func TestWithdraw(t *testing.T) {
	tests := []struct {
		name       string
		storeErr   error
		body       string
		wantStatus int
		authorized bool
	}{
		{"success", nil, `{"order": "79927398713", "sum": 10.5}`, http.StatusOK, true},
		{"invalid body", nil, `{`, http.StatusBadRequest, true},
		{"unauthorized", nil, `{"order": "79927398713", "sum": 10.5}`, http.StatusUnauthorized, false},
		{"invalid number", nil, `{"order": "79927398714", "sum": 10.5}`, http.StatusUnprocessableEntity, true},
		{"negative sum", nil, `{"order": "79927398713", "sum": -10.5}`, http.StatusBadRequest, true},
		{"zero sum", nil, `{"order": "79927398713", "sum": 0}`, http.StatusBadRequest, true},
		{"insufficient funds", repository.ErrInsufficientFunds, `{"order": "79927398713", "sum": 10.5}`, http.StatusPaymentRequired, true},
		{"db error", errStore, `{"order": "79927398713", "sum": 10.5}`, http.StatusInternalServerError, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stub := &stubStore{storeErr: tt.storeErr}
			headers := prepareHeaders(t, tt.authorized)
			reqBody := strings.NewReader(tt.body)
			res := prepareServerAndRequest(stub, http.MethodPost, "/api/user/balance/withdraw", reqBody, headers)
			defer res.Body.Close()

			if res.StatusCode != tt.wantStatus {
				t.Errorf("want status %d, got %d", tt.wantStatus, res.StatusCode)
			}
			if res.StatusCode == http.StatusOK {
				if stub.gotLogin != "login" {
					t.Errorf("store got %q, want %q", stub.gotLogin, "login")
				}
				if stub.withdraw.OrderID != "79927398713" {
					t.Errorf("store got order %q, want %q", stub.withdraw.OrderID, "79927398713")
				}
				if stub.withdraw.Sum != 10.5 {
					t.Errorf("store got sum %v, want %v", stub.withdraw.Sum, 10.5)
				}
			}
		})
	}
}

func TestGetWithdrawals(t *testing.T) {
	tests := []struct {
		name       string
		storeErr   error
		wantStatus int
		authorized bool
		emptyDb    bool
	}{
		{"success", nil, http.StatusOK, true, false},
		{"unauthorized", nil, http.StatusUnauthorized, false, false},
		{"db error", errStore, http.StatusInternalServerError, true, false},
		{"empty response from db", nil, http.StatusNoContent, true, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			withdrawals := []models.Withdraw{{OrderID: "79927398713", Sum: 10.5, ProcessedAt: time.Date(2026, time.November, 29, 0, 0, 0, 0, time.UTC)}}
			if tt.emptyDb {
				withdrawals = []models.Withdraw{}
			}
			stub := &stubStore{storeErr: tt.storeErr, withdrawals: withdrawals}
			headers := prepareHeaders(t, tt.authorized)
			res := prepareServerAndRequest(stub, http.MethodGet, "/api/user/withdrawals", nil, headers)
			defer res.Body.Close()

			if res.StatusCode != tt.wantStatus {
				t.Errorf("want status %d, got %d", tt.wantStatus, res.StatusCode)
			}
			if tt.authorized && stub.gotLogin != "login" {
				t.Errorf("store got %q, want %q", stub.gotLogin, "login")
			}
			if tt.wantStatus == http.StatusOK {
				ctHeader := res.Header.Get("Content-Type")
				if ctHeader != "application/json" {
					t.Errorf("want application/json, got %s", ctHeader)
				}
				body, err := io.ReadAll(res.Body)
				if err != nil {
					t.Fatal(err)
				}
				assertJSONEq(t, string(body), `[{"order":"79927398713","sum":10.5,"processed_at":"2026-11-29T00:00:00Z"}]`)
			}
		})
	}
}
