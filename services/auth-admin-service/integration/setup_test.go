package integration_test

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/khaingminhtun/express-bus-microservices/pkg/jwtauth"
	httpapi "github.com/khaingminhtun/express-bus-microservices/services/auth-admin-service/internal/adapters/inbound/http"
	"github.com/khaingminhtun/express-bus-microservices/services/auth-admin-service/internal/adapters/outbound/email"
	"github.com/khaingminhtun/express-bus-microservices/services/auth-admin-service/internal/adapters/outbound/jwt"
	"github.com/khaingminhtun/express-bus-microservices/services/auth-admin-service/internal/adapters/outbound/postgres"
	authredis "github.com/khaingminhtun/express-bus-microservices/services/auth-admin-service/internal/adapters/outbound/redis"
	"github.com/khaingminhtun/express-bus-microservices/services/auth-admin-service/internal/core/service"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

// Run with the local Compose credentials and goose on PATH. Each fixture runs
// the production migrations in a fresh schema so its outbox and append-only
// audit rows never mix with the local service's data.
type fixture struct {
	db        *pgxpool.Pool
	redis     *redis.Client
	router    http.Handler
	publicKey ed25519.PublicKey
}

func setting(name, fallback string) string {
	if value, ok := os.LookupEnv(name); ok {
		return value
	}
	return fallback
}

func database(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := url.URL{Scheme: "postgres", Host: net.JoinHostPort(setting("PG_CORE_HOST", "127.0.0.1"), setting("PG_CORE_PORT", "5432")), Path: "/auth_db",
		User: url.UserPassword(setting("AUTH_DB_USER", "auth_user"), setting("AUTH_DB_PASSWORD", "auth_dev_pass"))}
	root, err := pgxpool.New(t.Context(), dsn.String())
	require.NoError(t, err)
	t.Cleanup(root.Close)
	schema := "auth_test_" + uuid.Must(uuid.NewV7()).String()
	quoted := pgx.Identifier{schema}.Sanitize()
	_, err = root.Exec(t.Context(), "CREATE SCHEMA "+quoted)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, err := root.Exec(context.Background(), "DROP SCHEMA "+quoted+" CASCADE")
		require.NoError(t, err)
	})
	query := dsn.Query()
	query.Set("search_path", quoted)
	dsn.RawQuery = query.Encode()
	cmd := exec.CommandContext(t.Context(), "goose", "-dir", "../migrations", "up")
	cmd.Env = append(os.Environ(), "GOOSE_DRIVER=postgres", "GOOSE_DBSTRING="+dsn.String())
	output, err := cmd.CombinedOutput()
	require.NoError(t, err, "%s", output)
	db, err := pgxpool.New(t.Context(), dsn.String())
	require.NoError(t, err)
	t.Cleanup(db.Close)
	return db
}

func setup(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{db: database(t)}
	opts, err := redis.ParseURL(setting("REDIS_URL", "redis://127.0.0.1:6379/0"))
	require.NoError(t, err)
	require.Zero(t, opts.DB)
	f.redis = redis.NewClient(opts)
	t.Cleanup(func() { require.NoError(t, f.redis.Close()) })
	require.NoError(t, f.redis.Ping(t.Context()).Err())
	versions, err := authredis.NewAuthStore(f.redis)
	require.NoError(t, err)

	pub, private, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	f.publicKey = pub
	privDER, err := x509.MarshalPKCS8PrivateKey(private)
	require.NoError(t, err)
	t.Setenv("JWT_PRIVATE_KEY", string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: privDER})))
	signer, err := jwt.FromEnv()
	require.NoError(t, err)
	pubDER, err := x509.MarshalPKIXPublicKey(pub)
	require.NoError(t, err)
	verifier, err := jwtauth.New(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pubDER}), f.redis)
	require.NoError(t, err)
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	sender, err := email.NewBrevoSender("", "", logger)
	require.NoError(t, err)
	store := postgres.NewStore(f.db)
	f.router = httpapi.NewRouter(service.NewAuthService(store, versions, sender, nil, signer, versions),
		service.NewGateService(store, nil), service.NewStaffService(store, versions), verifier, logger)
	return f
}

type fields map[string]string

func (f *fixture) request(t *testing.T, method, path, access string, body fields, status int) []byte {
	t.Helper()
	data, err := json.Marshal(body)
	require.NoError(t, err)
	req := httptest.NewRequestWithContext(t.Context(), method, "/api/v1"+path, bytes.NewReader(data))
	req.Header.Set("Content-Type", "application/json")
	if access != "" {
		req.Header.Set("Authorization", "Bearer "+access)
	}
	w := httptest.NewRecorder()
	f.router.ServeHTTP(w, req)
	require.Equal(t, status, w.Code, "%s %s", method, path)
	return w.Body.Bytes()
}

type session struct {
	Access  string `json:"access_token"`
	Refresh string `json:"refresh_token"`
}

func decodeSession(t *testing.T, data []byte) session {
	t.Helper()
	var s session
	require.NoError(t, json.Unmarshal(data, &s))
	require.NotEmpty(t, s.Access)
	require.NotEmpty(t, s.Refresh)
	return s
}

func address() string { return uuid.Must(uuid.NewV7()).String() + "@example.invalid" }

func (f *fixture) login(t *testing.T, email string) session {
	t.Helper()
	otpKey := "otp:" + email
	t.Cleanup(func() { require.NoError(t, f.redis.Del(context.Background(), otpKey).Err()) })
	f.request(t, "POST", "/auth/otp/request", "", fields{"email": email}, 204)
	code, err := f.redis.Get(t.Context(), otpKey).Result()
	require.NoError(t, err)
	s := decodeSession(t, f.request(t, "POST", "/auth/otp/verify", "", fields{"email": email, "code": code}, 200))
	var id string
	require.NoError(t, f.db.QueryRow(t.Context(), "SELECT id FROM users WHERE email=$1", email).Scan(&id))
	t.Cleanup(func() { require.NoError(t, f.redis.Del(context.Background(), "tv:"+id).Err()) })
	return s
}

func (f *fixture) me(t *testing.T, s session) fields {
	t.Helper()
	var user struct{ ID, Email, Role string }
	require.NoError(t, json.Unmarshal(f.request(t, "GET", "/auth/me", s.Access, nil, 200), &user))
	return fields{"id": user.ID, "email": user.Email, "role": user.Role}
}
