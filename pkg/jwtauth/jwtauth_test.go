package jwtauth

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/khaingminhtun/express-bus-microservices/pkg/httpx"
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
		roles           []string
		want            int
	}{
		{"EdDSA", ed, private, jwt.SigningMethodEdDSA, future, 2, []string{"passenger", "admin"}, 204},
		{"RS256", &rsaKey.PublicKey, rsaKey, jwt.SigningMethodRS256, future, 2, []string{"passenger", "admin"}, 204},
		{"expired", ed, private, jwt.SigningMethodEdDSA, past, 2, []string{"passenger", "admin"}, 401},
		{"missing expiry", ed, private, jwt.SigningMethodEdDSA, nil, 2, []string{"passenger", "admin"}, 401},
		{"signature", ed, other, jwt.SigningMethodEdDSA, future, 2, []string{"passenger", "admin"}, 401},
		{"revoked", ed, private, jwt.SigningMethodEdDSA, future, 1, []string{"passenger", "admin"}, 401},
		{"Redis down", ed, private, jwt.SigningMethodEdDSA, future, 2, []string{"admin"}, 500},
		{"missing roles", ed, private, jwt.SigningMethodEdDSA, future, 2, nil, 403},
		{"role", ed, private, jwt.SigningMethodEdDSA, future, 2, []string{"passenger", "driver"}, 403},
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
				if tc.name == "Redis down" {
					return 0, errors.New("redis driver details")
				}
				if user != "user" {
					t.Fatal(user)
				}
				return 2, nil
			}
			raw, err := jwt.NewWithClaims(tc.method, Claims{RegisteredClaims: jwt.RegisteredClaims{Subject: "user", ExpiresAt: tc.exp}, TokenVersion: &tc.tv, Roles: tc.roles, GateID: "gate"}).SignedString(tc.private)
			if err != nil {
				t.Fatal(err)
			}
			req := httptest.NewRequest("GET", "/", nil)
			req.Header.Set("Authorization", "Bearer "+raw)
			out := httptest.NewRecorder()
			httpx.RequestID(v.Middleware(RequireRoles("officer", "admin")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				c, ok := FromContext(r.Context())
				if !ok || c.Subject != "user" || c.GateID != "gate" || !c.HasRole("passenger") || c.HasRole("driver") {
					t.Fatal("missing claims")
				}
				w.WriteHeader(204)
			})))).ServeHTTP(out, req)
			if out.Code != tc.want {
				t.Fatalf("got %d, want %d", out.Code, tc.want)
			}
			if tc.want >= 400 {
				var response struct {
					Success bool
					Error   struct{ Code string }
					Meta    struct {
						RequestID string `json:"request_id"`
					}
				}
				codes := map[int]string{401: "UNAUTHORIZED", 403: "FORBIDDEN", 500: "INTERNAL_ERROR"}
				if err := json.Unmarshal(out.Body.Bytes(), &response); err != nil || response.Success ||
					response.Error.Code != codes[tc.want] || response.Meta.RequestID == "" ||
					response.Meta.RequestID != out.Header().Get(httpx.RequestIDHeader) {
					t.Fatalf("unexpected error response: %s", out.Body.String())
				}
			}
		})
	}
}
