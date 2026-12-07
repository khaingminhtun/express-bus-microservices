package jwtauth

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/redis/go-redis/v9"
)

func TestMiddleware(t *testing.T) {
	ed, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	_, other, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	rsaKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	client := redis.NewClient(&redis.Options{})
	t.Cleanup(func() { _ = client.Close() })
	future := jwt.NewNumericDate(time.Now().Add(time.Hour))
	past := jwt.NewNumericDate(time.Now().Add(-time.Hour))
	for _, tc := range []struct {
		name            string
		public, private any
		method          jwt.SigningMethod
		exp             *jwt.NumericDate
		tv              int64
		role            string
		want            int
	}{
		{"EdDSA", ed, private, jwt.SigningMethodEdDSA, future, 2, "admin", 204},
		{"RS256", &rsaKey.PublicKey, rsaKey, jwt.SigningMethodRS256, future, 2, "admin", 204},
		{"expired", ed, private, jwt.SigningMethodEdDSA, past, 2, "admin", 401},
		{"missing expiry", ed, private, jwt.SigningMethodEdDSA, nil, 2, "admin", 401},
		{"signature", ed, other, jwt.SigningMethodEdDSA, future, 2, "admin", 401},
		{"revoked", ed, private, jwt.SigningMethodEdDSA, future, 1, "admin", 401},
		{"role", ed, private, jwt.SigningMethodEdDSA, future, 2, "driver", 403},
	} {
		t.Run(tc.name, func(t *testing.T) {
			der, err := x509.MarshalPKIXPublicKey(tc.public)
			if err != nil {
				t.Fatal(err)
			}
			v, err := New(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}), client)
			if err != nil {
				t.Fatal(err)
			}
			v.version = func(_ context.Context, user string) (int64, error) {
				if user != "user" {
					t.Fatal(user)
				}
				return 2, nil
			}
			raw, err := jwt.NewWithClaims(tc.method, Claims{RegisteredClaims: jwt.RegisteredClaims{Subject: "user", ExpiresAt: tc.exp}, TokenVersion: &tc.tv, Role: tc.role}).SignedString(tc.private)
			if err != nil {
				t.Fatal(err)
			}
			req := httptest.NewRequest("GET", "/", nil)
			req.Header.Set("Authorization", "Bearer "+raw)
			out := httptest.NewRecorder()
			v.Middleware(RequireRoles("admin")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				c, ok := FromContext(r.Context())
				if !ok || c.Subject != "user" {
					t.Fatal("missing claims")
				}
				w.WriteHeader(204)
			}))).ServeHTTP(out, req)
			if out.Code != tc.want {
				t.Errorf("got %d, want %d", out.Code, tc.want)
			}
		})
	}
}
