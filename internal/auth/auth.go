package auth

import (
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func NewToken(login string, secret []byte) (string, error) {
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.RegisteredClaims{
		Subject:   login,
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(1 * time.Hour)),
	})
	return token.SignedString(secret)
}
