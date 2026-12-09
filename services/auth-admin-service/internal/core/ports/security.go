package ports

import (
	"context"
	"time"

	"github.com/khaingminhtun/express-bus-microservices/services/auth-admin-service/internal/core/domain"
)

type Signer interface {
	// SignEd25519 issues an EdDSA JWT with sub, roles, gate_id, tv, iat and exp.
	SignEd25519(context.Context, domain.AccessClaims) (string, error)
}
type OTPStore interface {
	// StoreOTP enforces the issuance cooldown and can return OTP_RATE_LIMITED.
	StoreOTP(ctx context.Context, email, code string, ttl time.Duration) error
	// ConsumeOTP atomically validates an unexpired code and deletes it on success.
	// It can return OTP_RATE_LIMITED when the attempt budget is exhausted.
	ConsumeOTP(ctx context.Context, email, code string) (bool, error)
}
type Versions interface {
	// SyncVersion sets tv:<user_id> to at least version, never moving it backwards.
	SyncVersion(ctx context.Context, userID string, version int64) error
}
