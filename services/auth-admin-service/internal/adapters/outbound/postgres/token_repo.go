package postgres

import (
	"time"

	"github.com/khaingminhtun/express-bus-microservices/services/auth-admin-service/internal/adapters/outbound/postgres/sqlc"
	"github.com/khaingminhtun/express-bus-microservices/services/auth-admin-service/internal/core/domain"
)

func (t *transaction) Refresh(hash string) (domain.RefreshToken, error) {
	// Staff revocation also locks the user first. Read the token in a fresh
	// statement after that lock so a concurrent rotation's revocation is visible.
	if _, err := t.q.LockRefreshOwner(t.ctx, hash); err != nil {
		return domain.RefreshToken{}, dbError("lock refresh session owner", err)
	}
	row, err := t.q.Refresh(t.ctx, hash)
	if err != nil {
		return domain.RefreshToken{}, dbError("read refresh session", err)
	}
	return domain.RefreshToken{
		Hash:      row.TokenHash,
		UserID:    row.UserID.String(),
		ExpiresAt: row.ExpiresAt.Time.UTC(),
		RevokedAt: row.RevokedAt.Time.UTC(),
	}, nil
}

func (t *transaction) CreateRefresh(r domain.RefreshToken) error {
	user, err := id(r.UserID)
	if err != nil {
		return err
	}
	return dbError("insert refresh session", t.q.CreateRefresh(t.ctx, sqlc.CreateRefreshParams{
		UserID:    user,
		TokenHash: r.Hash,
		ExpiresAt: timestamp(r.ExpiresAt),
	}))
}

func (t *transaction) RevokeRefresh(hash string, at time.Time) error {
	rows, err := t.q.RevokeRefresh(t.ctx, sqlc.RevokeRefreshParams{TokenHash: hash, RevokedAt: timestamp(at)})
	return updated("revoke refresh session", rows, err)
}

func (t *transaction) RevokeAllRefresh(userID string, at time.Time) error {
	user, err := id(userID)
	if err != nil {
		return err
	}
	return dbError("revoke all refresh sessions", t.q.RevokeAllRefresh(t.ctx, sqlc.RevokeAllRefreshParams{UserID: user, RevokedAt: timestamp(at)}))
}

func (t *transaction) DeleteActiveRefresh(userID string) error {
	user, err := id(userID)
	if err != nil {
		return err
	}
	return dbError("delete active refresh sessions", t.q.DeleteActiveRefresh(t.ctx, user))
}
