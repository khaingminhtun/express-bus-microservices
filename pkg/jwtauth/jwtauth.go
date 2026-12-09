package jwtauth

import (
	"context"
	"crypto/ed25519"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"net/http"
	"os"
	"slices"
	"strings"

	"github.com/golang-jwt/jwt/v5"
	"github.com/khaingminhtun/express-bus-microservices/pkg/httpx"
	"github.com/redis/go-redis/v9"
)

// Claims uses sub for the user ID, roles for authorization, and tv for revocation.
type Claims struct {
	jwt.RegisteredClaims
	Roles        []string `json:"roles"`
	GateID       string   `json:"gate_id"`
	TokenVersion *int64   `json:"tv"`
}

func (c Claims) HasRole(role string) bool {
	return role != "" && slices.Contains(c.Roles, role)
}

func (c Claims) HasAnyRole(roles ...string) bool {
	return slices.ContainsFunc(roles, c.HasRole)
}

type claimsKey struct{}

func WithClaims(ctx context.Context, claims *Claims) context.Context {
	return context.WithValue(ctx, claimsKey{}, claims)
}
func FromContext(ctx context.Context) (*Claims, bool) {
	c, ok := ctx.Value(claimsKey{}).(*Claims)
	return c, ok && c != nil
}

type Verifier struct {
	key       any
	algorithm string
	version   func(context.Context, string) (int64, error)
}

// FromEnv accepts a PEM in JWT_PUBLIC_KEY or a file named by JWT_PUBLIC_KEY_PATH.
func FromEnv(client *redis.Client) (*Verifier, error) {
	key := []byte(os.Getenv("JWT_PUBLIC_KEY"))
	if len(key) == 0 {
		var err error
		key, err = os.ReadFile(os.Getenv("JWT_PUBLIC_KEY_PATH"))
		if err != nil {
			return nil, err
		}
	}
	return New(key, client)
}

func New(publicPEM []byte, client *redis.Client) (*Verifier, error) {
	if client == nil || client.Options().DB != 0 {
		return nil, errors.New("token version checks require Redis DB 0")
	}
	block, _ := pem.Decode(publicPEM)
	if block == nil {
		return nil, errors.New("invalid public key PEM")
	}
	var key any
	var err error
	if block.Type == "RSA PUBLIC KEY" {
		key, err = x509.ParsePKCS1PublicKey(block.Bytes)
	} else {
		key, err = x509.ParsePKIXPublicKey(block.Bytes)
	}
	if err != nil {
		return nil, err
	}
	v := &Verifier{key: key, version: func(ctx context.Context, user string) (int64, error) { return client.Get(ctx, "tv:"+user).Int64() }}
	switch key.(type) {
	case ed25519.PublicKey:
		v.algorithm = "EdDSA"
	case *rsa.PublicKey:
		v.algorithm = "RS256"
	default:
		return nil, errors.New("unsupported JWT public key")
	}
	return v, nil
}

func (v *Verifier) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		scheme, raw, ok := strings.Cut(r.Header.Get("Authorization"), " ")
		if ok && strings.EqualFold(scheme, "Bearer") {
			var claims Claims
			_, err := jwt.ParseWithClaims(raw, &claims, func(*jwt.Token) (any, error) { return v.key, nil }, jwt.WithValidMethods([]string{v.algorithm}), jwt.WithExpirationRequired())
			if err == nil && claims.Subject != "" && claims.TokenVersion != nil {
				version, err := v.version(r.Context(), claims.Subject)
				if err != nil && !errors.Is(err, redis.Nil) {
					httpx.WriteError(w, r, httpx.Wrap("read JWT token version", err))
					return
				}
				if err == nil && version == *claims.TokenVersion {
					next.ServeHTTP(w, r.WithContext(WithClaims(r.Context(), &claims)))
					return
				}
			}
		}
		httpx.WriteError(w, r, httpx.Unauthorized())
	})
}

func RequireRoles(roles ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			claims, ok := FromContext(r.Context())
			if !ok {
				httpx.WriteError(w, r, httpx.Unauthorized())
				return
			}
			if !claims.HasAnyRole(roles...) {
				httpx.WriteError(w, r, httpx.Forbidden())
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
