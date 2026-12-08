package ports

import (
	"context"
	"time"

	"github.com/khaingminhtun/express-bus-microservices/services/auth-admin-service/internal/core/domain"
)

type GoogleVerifier interface {
	Verify(context.Context, string) (domain.GoogleIdentity, error)
}
type EmailSender interface {
	SendOTP(ctx context.Context, email, code string) error
}
type Storage interface {
	PresignPutURL(ctx context.Context, bucket, key, contentType string, size int64, ttl time.Duration) (string, error)
	PresignGetURL(ctx context.Context, bucket, key string, ttl time.Duration) (string, error)
}
