package postgres

import (
	"errors"
	"math"

	"github.com/khaingminhtun/express-bus-microservices/pkg/httpx"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/khaingminhtun/express-bus-microservices/services/auth-admin-service/internal/adapters/outbound/postgres/sqlc"
	"github.com/khaingminhtun/express-bus-microservices/services/auth-admin-service/internal/core/domain"
)

func mapUser(row sqlc.User) domain.User {
	roles := make([]domain.Role, len(row.Roles))
	for i, role := range row.Roles {
		roles[i] = domain.Role(role)
	}
	return domain.User{
		ID:              row.ID.String(),
		Email:           row.Email,
		FullName:        row.FullName,
		Roles:           roles,
		Phone:           row.Phone.String,
		AvatarObjectKey: row.AvatarObjectKey.String,
		CreatedAt:       row.CreatedAt.Time.UTC(),
		GateID:          row.GateID.String(),
		Active:          row.IsActive,
		GoogleSub:       row.GoogleSub.String,
		TokenVersion:    int64(row.TokenVersion),
	}
}

func (t *transaction) User(value string) (domain.User, error) {
	key, err := id(value)
	if err != nil {
		return domain.User{}, err
	}
	row, err := t.q.UserByID(t.ctx, key)
	return mapUser(row), dbError("read user by ID", err)
}

// Lock the lookup key even when no row exists yet. A waiting login sees the
// committed creation in the following READ COMMITTED statement.
func (t *transaction) UserByEmail(email string) (domain.User, error) {
	if err := t.q.LockIdentity(t.ctx, "email:"+email); err != nil {
		return domain.User{}, httpx.Wrap("lock email identity", err)
	}
	row, err := t.q.UserByEmail(t.ctx, email)
	return mapUser(row), dbError("read user by email", err)
}

func (t *transaction) UserByGoogleSubject(subject string) (domain.User, error) {
	if err := t.q.LockIdentity(t.ctx, "google:"+subject); err != nil {
		return domain.User{}, httpx.Wrap("lock Google subject identity", err)
	}
	row, err := t.q.UserByGoogleSubject(t.ctx, pgtype.Text{String: subject, Valid: true})
	return mapUser(row), dbError("read user by Google subject", err)
}

func userParams(u domain.User) (sqlc.CreateUserParams, error) {
	gate, err := optionalID(u.GateID)
	if err != nil {
		return sqlc.CreateUserParams{}, err
	}
	if u.TokenVersion < 1 || u.TokenVersion > math.MaxInt32 {
		return sqlc.CreateUserParams{}, errors.New("token version exceeds the supported range")
	}
	roles := make([]string, len(u.Roles))
	for i, role := range u.Roles {
		roles[i] = string(role)
	}
	return sqlc.CreateUserParams{
		Email:           u.Email,
		FullName:        u.FullName,
		Roles:           roles,
		Phone:           pgtype.Text{String: u.Phone, Valid: u.Phone != ""},
		AvatarObjectKey: pgtype.Text{String: u.AvatarObjectKey, Valid: u.AvatarObjectKey != ""},
		GateID:          gate,
		TokenVersion:    int32(u.TokenVersion),
		IsActive:        u.Active,
		GoogleSub:       pgtype.Text{String: u.GoogleSub, Valid: u.GoogleSub != ""},
	}, nil
}

func (t *transaction) CreateUser(u domain.User) (domain.User, error) {
	p, err := userParams(u)
	if err != nil {
		return domain.User{}, err
	}
	row, err := t.q.CreateUser(t.ctx, p)
	return mapUser(row), dbError("insert user", err)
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
	rows, err := t.q.SaveUser(t.ctx, sqlc.SaveUserParams{
		ID:              key,
		FullName:        p.FullName,
		Roles:           p.Roles,
		Phone:           p.Phone,
		AvatarObjectKey: p.AvatarObjectKey,
		GateID:          p.GateID,
		TokenVersion:    p.TokenVersion,
		IsActive:        p.IsActive,
		GoogleSub:       p.GoogleSub,
	})
	return updated("update user", rows, err)
}
