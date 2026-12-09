package postgres

import (
	"context"

	"errors"
	"github.com/khaingminhtun/express-bus-microservices/pkg/httpx"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/khaingminhtun/express-bus-microservices/services/auth-admin-service/internal/adapters/outbound/postgres/sqlc"
	"github.com/khaingminhtun/express-bus-microservices/services/auth-admin-service/internal/core/domain"
	"github.com/khaingminhtun/express-bus-microservices/services/auth-admin-service/internal/core/ports"
)

type Store struct{ pool *pgxpool.Pool }

func NewStore(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

type transaction struct {
	ctx context.Context
	q   *sqlc.Queries
}

func (s *Store) WithinTx(ctx context.Context, fn func(ports.Tx) error) error {
	err := pgx.BeginTxFunc(ctx, s.pool, pgx.TxOptions{IsoLevel: pgx.ReadCommitted}, func(tx pgx.Tx) error {
		return fn(&transaction{ctx: ctx, q: sqlc.New(tx)})
	})
	return httpx.Wrap("run auth database transaction", err)
}

func dbError(operation string, err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ErrNotFound
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		var public *httpx.AppError
		switch pgErr.ConstraintName {
		case "users_phone_key":
			public = domain.ErrPhoneExists
		case "users_email_key":
			public = httpx.Conflict("EMAIL_ALREADY_EXISTS", "This email address is already in use.", map[string]string{"email": "Use a different email address."})
		case "users_google_sub_key":
			public = httpx.Conflict("GOOGLE_ACCOUNT_ALREADY_LINKED", "This Google account is already linked.", nil)
		}
		if public != nil {
			conflict := *public
			conflict.InternalErr = httpx.Wrap(operation, err)
			return &conflict
		}
	}
	return httpx.Wrap(operation, err)
}

func updated(operation string, rows int64, err error) error {
	if err == nil && rows == 0 {
		return domain.ErrNotFound
	}
	return dbError(operation, err)
}

func id(value string) (pgtype.UUID, error) {
	parsed, err := uuid.Parse(value)
	if err != nil {
		return pgtype.UUID{}, httpx.Wrap("parse auth record ID", err)
	}
	return pgtype.UUID{Bytes: parsed, Valid: true}, nil
}

func optionalID(value string) (pgtype.UUID, error) {
	if value == "" {
		return pgtype.UUID{}, nil
	}
	return id(value)
}

func timestamp(t time.Time) pgtype.Timestamptz {
	return pgtype.Timestamptz{Time: t.UTC(), Valid: !t.IsZero()}
}
