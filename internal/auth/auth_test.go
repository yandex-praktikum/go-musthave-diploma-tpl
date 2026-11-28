package auth

import (
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func parseToken(token string, secret []byte) (jwt.RegisteredClaims, error) {
	var claims jwt.RegisteredClaims
	_, err := jwt.ParseWithClaims(token, &claims,
		func(*jwt.Token) (any, error) { return secret, nil },
		jwt.WithValidMethods([]string{"HS256"}))
	return claims, err
}

func TestIssueToken(t *testing.T) {
	const login = "test"
	secret := []byte("test-secret")

	issuedAt := time.Now()
	token, err := NewToken(login, secret)
	if err != nil {
		t.Fatalf("NewToken returned unexpected error: %v", err)
	}

	claims, err := parseToken(token, secret)
	if err != nil {
		t.Fatalf("failed to parse issued token: %v", err)
	}

	if claims.Subject != login {
		t.Errorf("Subject = %q, want %q", claims.Subject, login)
	}

	if claims.ExpiresAt == nil {
		t.Fatalf("ExpiresAt not set")
	}
	wantExp := issuedAt.Add(time.Hour)
	if diff := claims.ExpiresAt.Time.Sub(wantExp); diff < -5*time.Second || diff > 5*time.Second {
		t.Errorf("ExpiresAt = %v, want about %v", claims.ExpiresAt.Time, wantExp)
	}
}

func TestIssueToken_WrongSecretFailsVerification(t *testing.T) {
	token, err := NewToken("test", []byte("right-secret"))
	if err != nil {
		t.Fatalf("NewToken returned unexpected error: %v", err)
	}

	if _, err := parseToken(token, []byte("wrong-secret")); err == nil {
		t.Fatalf("token signed with another secret must not pass verification")
	}
}
