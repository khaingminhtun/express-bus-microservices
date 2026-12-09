package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/caarlos0/env/v11"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/khaingminhtun/express-bus-microservices/pkg/events"
	"github.com/khaingminhtun/express-bus-microservices/pkg/jwtauth"
	"github.com/khaingminhtun/express-bus-microservices/pkg/outbox"
	"github.com/khaingminhtun/express-bus-microservices/pkg/storage"
	httpapi "github.com/khaingminhtun/express-bus-microservices/services/auth-admin-service/internal/adapters/inbound/http"
	"github.com/khaingminhtun/express-bus-microservices/services/auth-admin-service/internal/adapters/outbound/email"
	"github.com/khaingminhtun/express-bus-microservices/services/auth-admin-service/internal/adapters/outbound/jwt"
	"github.com/khaingminhtun/express-bus-microservices/services/auth-admin-service/internal/adapters/outbound/oauth"
	"github.com/khaingminhtun/express-bus-microservices/services/auth-admin-service/internal/adapters/outbound/postgres"
	authredis "github.com/khaingminhtun/express-bus-microservices/services/auth-admin-service/internal/adapters/outbound/redis"
	"github.com/khaingminhtun/express-bus-microservices/services/auth-admin-service/internal/core/service"
	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"
	"github.com/redis/go-redis/v9"
)

type config struct {
	PGHost          string `env:"PG_CORE_HOST" envDefault:"127.0.0.1"`
	PGPort          string `env:"PG_CORE_PORT" envDefault:"5432"`
	DBName          string `env:"AUTH_DB_NAME" envDefault:"auth_db"`
	DBUser          string `env:"AUTH_DB_USER" envDefault:"auth_user"`
	DBPassword      string `env:"AUTH_DB_PASSWORD,notEmpty"`
	RedisURL        string `env:"REDIS_URL" envDefault:"redis://127.0.0.1:6379/0"`
	NATSURL         string `env:"NATS_URL" envDefault:"nats://127.0.0.1:4222"`
	AvatarBucket    string `env:"AVATAR_BUCKET,notEmpty" envDefault:"user-avatars"`
	StorageProvider string `env:"STORAGE_PROVIDER" envDefault:"rustfs"`
	RustEndpoint    string `env:"RUSTFS_ENDPOINT"`
	RustAccess      string `env:"RUSTFS_ACCESS_KEY"`
	RustSecret      string `env:"RUSTFS_SECRET_KEY"`
	R2Endpoint      string `env:"R2_ENDPOINT"`
	R2Access        string `env:"R2_ACCESS_KEY_ID"`
	R2Secret        string `env:"R2_SECRET_ACCESS_KEY"`
	GoogleAudience  string `env:"GOOGLE_OAUTH_AUDIENCE,notEmpty"`
	BrevoKey        string `env:"BREVO_API_KEY"`
	BrevoFrom       string `env:"BREVO_SENDER_EMAIL"`
}

func (c config) storageClient() (*storage.Client, error) {
	var endpoint, access, secret, region string
	switch c.StorageProvider {
	case "rustfs":
		endpoint, access, secret, region = c.RustEndpoint, c.RustAccess, c.RustSecret, "us-east-1"
	case "r2":
		endpoint, access, secret, region = c.R2Endpoint, c.R2Access, c.R2Secret, "auto"
	default:
		return nil, errors.New("STORAGE_PROVIDER must be rustfs or r2")
	}
	u, err := url.Parse(endpoint)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") || access == "" || secret == "" {
		return nil, fmt.Errorf("invalid endpoint or missing credentials for %s", c.StorageProvider)
	}
	credentials := aws.CredentialsProviderFunc(func(context.Context) (aws.Credentials, error) {
		return aws.Credentials{AccessKeyID: access, SecretAccessKey: secret}, nil
	})
	return storage.New(aws.Config{Region: region, Credentials: credentials}, endpoint), nil
}

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, log); err != nil {
		log.Error("auth-admin service stopped", "error", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, log *slog.Logger) error {
	var cfg config
	if err := env.Parse(&cfg); err != nil {
		return err
	}
	signer, err := jwt.FromEnv()
	if err != nil {
		return fmt.Errorf("load JWT signer: %w", err)
	}
	google, err := oauth.NewGoogleVerifier(cfg.GoogleAudience)
	if err != nil {
		return err
	}
	sender, err := email.NewBrevoSender(cfg.BrevoKey, cfg.BrevoFrom)
	if err != nil {
		return err
	}
	objects, err := cfg.storageClient()
	if err != nil {
		return err
	}

	startup, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	dsn := url.URL{Scheme: "postgres", Host: net.JoinHostPort(cfg.PGHost, cfg.PGPort), Path: "/" + cfg.DBName, User: url.UserPassword(cfg.DBUser, cfg.DBPassword)}
	pool, err := pgxpool.New(startup, dsn.String())
	if err != nil {
		return errors.New("invalid auth database configuration")
	}
	defer pool.Close()
	if err := pool.Ping(startup); err != nil {
		return fmt.Errorf("connect to auth database: %w", err)
	}

	options, err := redis.ParseURL(cfg.RedisURL)
	if err != nil {
		return errors.New("invalid REDIS_URL")
	}
	client := redis.NewClient(options)
	defer func() { _ = client.Close() }()
	authStore, err := authredis.NewAuthStore(client)
	if err != nil {
		return err
	}
	if err := client.Ping(startup).Err(); err != nil {
		return fmt.Errorf("connect to Redis: %w", err)
	}
	verifier, err := jwtauth.FromEnv(client)
	if err != nil {
		return fmt.Errorf("load JWT verifier: %w", err)
	}

	nc, err := nats.Connect(cfg.NATSURL, nats.Name("auth-admin-service"), nats.Timeout(5*time.Second))
	if err != nil {
		return fmt.Errorf("connect to NATS: %w", err)
	}
	defer nc.Close()
	js, err := jetstream.New(nc)
	if err != nil {
		return err
	}
	if _, err = js.Stream(startup, events.StreamName); errors.Is(err, jetstream.ErrStreamNotFound) {
		_, err = js.CreateStream(startup, jetstream.StreamConfig{Name: events.StreamName, Subjects: []string{events.StreamWildcard}})
	}
	if err != nil {
		return fmt.Errorf("ensure %s stream: %w", events.StreamName, err)
	}
	cancel()

	store := postgres.NewStore(pool)
	router := httpapi.NewRouter(
		service.NewAuthService(store, authStore, sender, google, signer, authStore),
		service.NewProfileService(store, objects, cfg.AvatarBucket),
		service.NewGateService(store, objects), service.NewStaffService(store, authStore), verifier, log,
	)
	server := &http.Server{Addr: ":4001", Handler: router, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 30 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second, ErrorLog: slog.NewLogLogger(log.Handler(), slog.LevelError)}
	return serve(ctx, server, outbox.New(pool, js, log), log)
}

func serve(ctx context.Context, server *http.Server, worker *outbox.Worker, log *slog.Logger) error {
	listener, err := net.Listen("tcp", server.Addr)
	if err != nil {
		return err
	}
	workerCtx, stopWorker := context.WithCancel(ctx)
	workerDone := make(chan struct{})
	go func() { defer close(workerDone); worker.Run(workerCtx) }()
	defer func() { stopWorker(); <-workerDone }()

	serverDone := make(chan error, 1)
	go func() { serverDone <- server.Serve(listener) }()
	log.Info("auth-admin listening", "addr", listener.Addr().String())
	select {
	case err := <-serverDone:
		return err
	case <-ctx.Done():
	}
	shutdown, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdown); err != nil {
		_ = server.Close()
		return fmt.Errorf("HTTP shutdown: %w", err)
	}
	if err := <-serverDone; !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
