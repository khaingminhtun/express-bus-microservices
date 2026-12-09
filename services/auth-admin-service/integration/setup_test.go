package integration_test

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/khaingminhtun/express-bus-microservices/pkg/httpx"
	"github.com/khaingminhtun/express-bus-microservices/pkg/jwtauth"
	"github.com/khaingminhtun/express-bus-microservices/pkg/storage"
	httpapi "github.com/khaingminhtun/express-bus-microservices/services/auth-admin-service/internal/adapters/inbound/http"
	"github.com/khaingminhtun/express-bus-microservices/services/auth-admin-service/internal/adapters/outbound/email"
	"github.com/khaingminhtun/express-bus-microservices/services/auth-admin-service/internal/adapters/outbound/jwt"
	"github.com/khaingminhtun/express-bus-microservices/services/auth-admin-service/internal/adapters/outbound/oauth"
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
	logs      bytes.Buffer
}

func setting(name, fallback string) string {
	if value, ok := os.LookupEnv(name); ok {
		return value
	}
	return fallback
}

func database(t *testing.T, migration ...string) *pgxpool.Pool {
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
	if len(migration) == 0 {
		migration = []string{"up"}
	}
	migrate(t, dsn.String(), migration...)
	db, err := pgxpool.New(t.Context(), dsn.String())
	require.NoError(t, err)
	t.Cleanup(db.Close)
	return db
}

func migrate(t *testing.T, dsn string, command ...string) {
	t.Helper()
	args := append([]string{"-dir", "../migrations"}, command...)
	cmd := exec.CommandContext(t.Context(), "goose", args...)
	cmd.Env = append(os.Environ(), "GOOSE_DRIVER=postgres", "GOOSE_DBSTRING="+dsn)
	output, err := cmd.CombinedOutput()
	require.NoError(t, err, "%s", output)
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
	logger := slog.New(slog.NewJSONHandler(&f.logs, nil))
	sender, err := email.NewBrevoSender("", "")
	require.NoError(t, err)
	google, err := oauth.NewGoogleVerifier("integration.apps.googleusercontent.com")
	require.NoError(t, err)
	store := postgres.NewStore(f.db)
	objects := storage.New(aws.Config{
		Region: "us-east-1",
		Credentials: aws.CredentialsProviderFunc(func(context.Context) (aws.Credentials, error) {
			return aws.Credentials{AccessKeyID: "integration", SecretAccessKey: "integration"}, nil
		}),
	}, "http://127.0.0.1:9000")
	f.router = httpapi.NewRouter(service.NewAuthService(store, versions, sender, google, signer, versions),
		service.NewProfileService(store, objects, "user-avatars"), service.NewGateService(store, objects), service.NewStaffService(store, versions), verifier, logger)
	return f
}

type fields map[string]any

type responseEnvelope struct {
	Success bool
	Message string
	Data    json.RawMessage
	Error   *httpx.AppError
	Meta    struct {
		RequestID string `json:"request_id"`
	}
}

func (f *fixture) request(t *testing.T, method, path, access string, body fields, status int, code ...string) []byte {
	t.Helper()
	data, err := json.Marshal(body)
	require.NoError(t, err)
	response := f.send(t, method, "/api/v1"+path, access, data, status)
	if len(code) != 0 {
		require.NotNil(t, response.Error)
		require.Equal(t, code[0], response.Error.Code)
	}
	return response.Data
}

func (f *fixture) send(t *testing.T, method, path, access string, body []byte, status int) responseEnvelope {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), method, path, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(httpx.RequestIDHeader, "integration-request")
	if access != "" {
		req.Header.Set("Authorization", "Bearer "+access)
	}
	w := httptest.NewRecorder()
	f.router.ServeHTTP(w, req)
	require.Equal(t, status, w.Code, "%s %s: %s", method, path, w.Body)
	require.Contains(t, w.Header().Get("Content-Type"), "application/json")
	require.Equal(t, "no-store", w.Header().Get("Cache-Control"))
	require.Equal(t, "integration-request", w.Header().Get(httpx.RequestIDHeader))
	if status == http.StatusMethodNotAllowed {
		require.Contains(t, w.Header().Values("Allow"), http.MethodGet)
	}
	var response responseEnvelope
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &response))
	require.Equal(t, "integration-request", response.Meta.RequestID)
	require.Equal(t, status < 400, response.Success)
	if response.Success {
		require.NotEmpty(t, response.Message)
		require.NotNil(t, response.Data)
		require.Nil(t, response.Error)
	} else {
		require.NotNil(t, response.Error)
		require.NotEmpty(t, response.Error.Code)
		require.NotEmpty(t, response.Error.Message)
		require.Nil(t, response.Data)
	}
	return response
}

type session struct {
	Access           string   `json:"access_token"`
	Refresh          string   `json:"refresh_token"`
	IsNewUser        bool     `json:"is_new_user"`
	Roles            []string `json:"roles"`
	ProfileCompleted bool     `json:"profile_completed"`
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
	return f.loginWithProfile(t, email, "", "")
}

func (f *fixture) loginWithProfile(t *testing.T, email, name, phone string) session {
	t.Helper()
	otpKey := "otp:" + email
	f.cleanupOTP(t, email)
	// Helpers sign in the same account repeatedly without waiting out the
	// production issuance cooldown. Rate limit tests use the endpoint directly.
	require.NoError(t, f.redis.Del(t.Context(), "otp-cooldown:"+email).Err())
	f.request(t, "POST", "/auth/otp/request", "", fields{"email": email}, 200)
	code, err := f.redis.Get(t.Context(), otpKey).Result()
	require.NoError(t, err)
	s := decodeSession(t, f.request(t, "POST", "/auth/otp/verify", "", fields{"email": email, "code": code, "full_name": name, "phone": phone}, 200))
	var id string
	require.NoError(t, f.db.QueryRow(t.Context(), "SELECT id FROM users WHERE email=$1", email).Scan(&id))
	t.Cleanup(func() { require.NoError(t, f.redis.Del(context.Background(), "tv:"+id).Err()) })
	return s
}

func (f *fixture) cleanupOTP(t *testing.T, email string) {
	t.Helper()
	t.Cleanup(func() {
		require.NoError(t, f.redis.Del(context.Background(), "otp:"+email, "otp-attempts:"+email, "otp-cooldown:"+email).Err())
	})
}

type profile struct {
	ID, Email        string
	FullName         string `json:"full_name"`
	Phone            string
	AvatarURL        string `json:"avatar_url"`
	Roles            []string
	GateID           string    `json:"gate_id"`
	ProfileCompleted bool      `json:"profile_completed"`
	CreatedAt        time.Time `json:"created_at"`
}

func (f *fixture) me(t *testing.T, s session) profile {
	t.Helper()
	var user profile
	require.NoError(t, json.Unmarshal(f.request(t, "GET", "/auth/me", s.Access, nil, 200), &user))
	return user
}
