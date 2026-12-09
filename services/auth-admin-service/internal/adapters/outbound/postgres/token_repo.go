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
		return domain.RefreshToken{}, dbError(err)
	}
	row, err := t.q.Refresh(t.ctx, hash)
	if err != nil {
		return domain.RefreshToken{}, dbError(err)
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
	return dbError(t.q.CreateRefresh(t.ctx, sqlc.CreateRefreshParams{
		UserID:    user,
		TokenHash: r.Hash,
		ExpiresAt: timestamp(r.ExpiresAt),
	}))
}

func (t *transaction) RevokeRefresh(hash string, at time.Time) error {
	return updated(t.q.RevokeRefresh(t.ctx, sqlc.RevokeRefreshParams{TokenHash: hash, RevokedAt: timestamp(at)}))
}

func (t *transaction) RevokeAllRefresh(userID string, at time.Time) error {
	user, err := id(userID)
	if err != nil {
		return err
	}
	return t.q.RevokeAllRefresh(t.ctx, sqlc.RevokeAllRefreshParams{UserID: user, RevokedAt: timestamp(at)})
}
