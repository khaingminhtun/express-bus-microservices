package redis

import (
	"context"
	"errors"
	"time"

	"github.com/redis/go-redis/v9"
)

type AuthStore struct{ client *redis.Client }

func NewAuthStore(client *redis.Client) (*AuthStore, error) {
	if client == nil || client.Options().DB != 0 {
		return nil, errors.New("auth store requires Redis DB 0")
	}
	return &AuthStore{client: client}, nil
}

func (s *AuthStore) StoreOTP(ctx context.Context, email, code string, ttl time.Duration) error {
	if ttl <= 0 {
		return errors.New("OTP lifetime must be positive")
	}
	return s.client.Set(ctx, "otp:"+email, code, ttl).Err()
}

var consumeOTP = redis.NewScript(`
if redis.call('GET', KEYS[1]) == ARGV[1] then
    return redis.call('DEL', KEYS[1])
end
return 0`)

func (s *AuthStore) ConsumeOTP(ctx context.Context, email, code string) (bool, error) {
	n, err := consumeOTP.Run(ctx, s.client, []string{"otp:" + email}, code).Int()
	return n == 1, err
}

// Compare positive decimal strings without losing int64 precision in Lua.
// Repeating a sync after a connection failure or a later commit is safe.
var syncVersion = redis.NewScript(`
local old = redis.call('GET', KEYS[1])
local new = ARGV[1]
if not old or #old < #new or (#old == #new and old < new) then
    redis.call('SET', KEYS[1], new)
end
return 1`)

func (s *AuthStore) SyncVersion(ctx context.Context, userID string, version int64) error {
	if version < 1 {
		return errors.New("token version must be positive")
	}
	return syncVersion.Run(ctx, s.client, []string{"tv:" + userID}, version).Err()
}
