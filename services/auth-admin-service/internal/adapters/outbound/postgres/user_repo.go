package postgres

import (
	"math"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/khaingminhtun/express-bus-microservices/services/auth-admin-service/internal/adapters/outbound/postgres/sqlc"
	"github.com/khaingminhtun/express-bus-microservices/services/auth-admin-service/internal/core/domain"
)

func mapUser(row sqlc.User, err error) (domain.User, error) {
	if err != nil {
		return domain.User{}, dbError(err)
	}
	return domain.User{
		ID:           row.ID.String(),
		Email:        row.Email,
		FullName:     row.FullName,
		Role:         domain.Role(row.Role),
		GateID:       row.GateID.String(),
		Active:       row.IsActive,
		GoogleSub:    row.GoogleSub.String,
		TokenVersion: int64(row.TokenVersion),
	}, nil
}

func (t *transaction) User(value string) (domain.User, error) {
	key, err := id(value)
	if err != nil {
		return domain.User{}, err
	}
	return mapUser(t.q.UserByID(t.ctx, key))
}

// Lock the lookup key even when no row exists yet. A waiting login sees the
// committed creation in the following READ COMMITTED statement.
func (t *transaction) UserByEmail(email string) (domain.User, error) {
	if err := t.q.LockIdentity(t.ctx, "email:"+email); err != nil {
		return domain.User{}, err
	}
	return mapUser(t.q.UserByEmail(t.ctx, email))
}

func (t *transaction) UserByGoogleSubject(subject string) (domain.User, error) {
	if err := t.q.LockIdentity(t.ctx, "google:"+subject); err != nil {
		return domain.User{}, err
	}
	return mapUser(t.q.UserByGoogleSubject(t.ctx, pgtype.Text{String: subject, Valid: true}))
}

func userParams(u domain.User) (sqlc.CreateUserParams, error) {
	gate, err := optionalID(u.GateID)
	if err != nil {
		return sqlc.CreateUserParams{}, err
	}
	if u.TokenVersion < 1 || u.TokenVersion > math.MaxInt32 {
		return sqlc.CreateUserParams{}, domain.ErrInvalid
	}
	return sqlc.CreateUserParams{
		Email:        u.Email,
		FullName:     u.FullName,
		Role:         string(u.Role),
		GateID:       gate,
		TokenVersion: int32(u.TokenVersion),
		IsActive:     u.Active,
		GoogleSub:    pgtype.Text{String: u.GoogleSub, Valid: u.GoogleSub != ""},
	}, nil
}

func (t *transaction) CreateUser(u domain.User) (domain.User, error) {
	p, err := userParams(u)
	if err != nil {
		return domain.User{}, err
	}
	return mapUser(t.q.CreateUser(t.ctx, p))
}

func (t *transaction) SaveUser(u domain.User) error {
	key, err := id(u.ID)
	if err != nil {
		return err
	}
	p, err := userParams(u)
	if err != nil {
		return err
	}
	return updated(t.q.SaveUser(t.ctx, sqlc.SaveUserParams{
		ID:           key,
		FullName:     p.FullName,
		Role:         p.Role,
		GateID:       p.GateID,
		TokenVersion: p.TokenVersion,
		IsActive:     p.IsActive,
		GoogleSub:    p.GoogleSub,
	}))
}
