package jwt

import (
	"context"
	"crypto/ed25519"
	"errors"
	"os"

	"github.com/golang-jwt/jwt/v5"
	"github.com/khaingminhtun/express-bus-microservices/pkg/jwtauth"
	"github.com/khaingminhtun/express-bus-microservices/services/auth-admin-service/internal/core/domain"
)

type Signer struct{ key ed25519.PrivateKey }

func FromEnv() (*Signer, error) {
	key := []byte(os.Getenv("JWT_PRIVATE_KEY"))
	if len(key) == 0 {
		path := os.Getenv("JWT_PRIVATE_KEY_PATH")
		if path == "" {
			return nil, errors.New("JWT_PRIVATE_KEY or JWT_PRIVATE_KEY_PATH is required")
		}
		var err error
		key, err = os.ReadFile(path)
		if err != nil {
			return nil, err
		}
	}
	parsed, err := jwt.ParseEdPrivateKeyFromPEM(key)
	if err != nil {
		return nil, err
	}
	private, ok := parsed.(ed25519.PrivateKey)
	if !ok {
		return nil, errors.New("expected Ed25519 private key")
	}
	return &Signer{key: private}, nil
}

func (s *Signer) SignEd25519(ctx context.Context, c domain.AccessClaims) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	roles := make([]string, len(c.Roles))
	for i, role := range c.Roles {
		roles[i] = string(role)
	}
	claims := jwtauth.Claims{
		RegisteredClaims: jwt.RegisteredClaims{Subject: c.Subject, IssuedAt: jwt.NewNumericDate(c.IssuedAt), ExpiresAt: jwt.NewNumericDate(c.ExpiresAt)},
		Roles:            roles,
		GateID:           c.GateID,
		TokenVersion:     &c.TokenVersion,
	}
	return jwt.NewWithClaims(jwt.SigningMethodEdDSA, claims).SignedString(s.key)
}
