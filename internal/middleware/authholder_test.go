package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/TimurBattalkhanov/go-musthave-diploma-tpl/internal/auth"
	"github.com/golang-jwt/jwt/v5"
)

const testLogin = "user"

var testSecret = []byte("test-secret")

func signToken(t *testing.T, method jwt.SigningMethod, subject string, expiresAt time.Time, secret []byte) string {
	t.Helper()
	token := jwt.NewWithClaims(method, jwt.RegisteredClaims{
		Subject:   subject,
		ExpiresAt: jwt.NewNumericDate(expiresAt),
	})
	signed, err := token.SignedString(secret)
	if err != nil {
		t.Fatalf("sign token: %v", err)
	}
	return signed
}

func withHeader(token string) func(*http.Request) {
	return func(r *http.Request) {
		r.Header.Set("Authorization", "Bearer "+token)
	}
}

func withCookie(token string) func(*http.Request) {
	return func(r *http.Request) {
		r.AddCookie(&http.Cookie{Name: "token", Value: token})
	}
}

func TestAuth(t *testing.T) {
	valid, err := auth.NewToken(testLogin, testSecret)
	if err != nil {
		t.Fatalf("auth.NewToken: %v", err)
	}

	inHour := time.Now().Add(time.Hour)
	hourAgo := time.Now().Add(-time.Hour)

	tests := []struct {
		name       string
		setup      func(*http.Request)
		wantStatus int
		wantLogin  string
	}{
		{
			name:       "valid token in Authorization header",
			setup:      withHeader(valid),
			wantStatus: http.StatusOK,
			wantLogin:  testLogin,
		},
		{
			name:       "valid token in cookie",
			setup:      withCookie(valid),
			wantStatus: http.StatusOK,
			wantLogin:  testLogin,
		},
		{
			name:       "no token",
			setup:      func(*http.Request) {},
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:       "token signed with another secret",
			setup:      withHeader(signToken(t, jwt.SigningMethodHS256, testLogin, inHour, []byte("other-secret"))),
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:       "expired token",
			setup:      withHeader(signToken(t, jwt.SigningMethodHS256, testLogin, hourAgo, testSecret)),
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:       "token without subject",
			setup:      withHeader(signToken(t, jwt.SigningMethodHS256, "", inHour, testSecret)),
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:       "unexpected signing method",
			setup:      withHeader(signToken(t, jwt.SigningMethodHS512, testLogin, inHour, testSecret)),
			wantStatus: http.StatusUnauthorized,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			called := 0
			var gotLogin string
			var gotOK bool
			next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				called++
				gotLogin, gotOK = LoginFrom(r.Context())
				w.WriteHeader(http.StatusOK)
			})

			req := httptest.NewRequest(http.MethodGet, "/api/user/orders", nil)
			tt.setup(req)
			rec := httptest.NewRecorder()

			Auth(testSecret)(next).ServeHTTP(rec, req)

			if rec.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d", rec.Code, tt.wantStatus)
			}

			if tt.wantLogin == "" {
				if called != 0 {
					t.Errorf("next handler called %d times, want 0", called)
				}
				return
			}

			if called != 1 {
				t.Fatalf("next handler called %d times, want 1", called)
			}
			if !gotOK || gotLogin != tt.wantLogin {
				t.Errorf("LoginFrom() = (%q, %v), want (%q, true)", gotLogin, gotOK, tt.wantLogin)
			}
		})
	}
}
