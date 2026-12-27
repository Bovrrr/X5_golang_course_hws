// Package auth issues and checks JWT access tokens.
package auth

import (
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

var (
	ErrInvalidCredentials = errors.New("invalid credentials")
	ErrInvalidToken       = errors.New("invalid token")
)

// Authenticator knows the single API client configured through the environment.
type Authenticator struct {
	login    string
	password string
	secret   []byte
	ttl      time.Duration
	now      func() time.Time
}

func New(login, password, secret string, ttl time.Duration, now func() time.Time) *Authenticator {
	return &Authenticator{login: login, password: password, secret: []byte(secret), ttl: ttl, now: now}
}

// Issue returns a signed token if the login and password are correct.
func (a *Authenticator) Issue(login, password string) (string, error) {
	// Both comparisons run always and take the same time for any input.
	loginOK := equal(login, a.login)
	passwordOK := equal(password, a.password)
	if !loginOK || !passwordOK {
		return "", ErrInvalidCredentials
	}

	now := a.now()
	return jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.RegisteredClaims{
		Subject:   login,
		IssuedAt:  jwt.NewNumericDate(now),
		ExpiresAt: jwt.NewNumericDate(now.Add(a.ttl)),
	}).SignedString(a.secret)
}

// Verify checks the signature, the algorithm and the expiry of the token and
// returns the user it was issued to.
func (a *Authenticator) Verify(token string) (string, error) {
	var claims jwt.RegisteredClaims
	_, err := jwt.ParseWithClaims(token, &claims,
		func(*jwt.Token) (any, error) { return a.secret, nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithExpirationRequired(),
		jwt.WithTimeFunc(a.now),
	)
	if err != nil || claims.Subject == "" {
		return "", ErrInvalidToken
	}
	return claims.Subject, nil
}

func equal(got, want string) bool {
	gotHash, wantHash := sha256.Sum256([]byte(got)), sha256.Sum256([]byte(want))
	return subtle.ConstantTimeCompare(gotHash[:], wantHash[:]) == 1
}
