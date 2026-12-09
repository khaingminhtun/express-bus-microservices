package redis

import (
	"context"
	"errors"
	"time"

	"github.com/khaingminhtun/express-bus-microservices/pkg/httpx"
	"github.com/khaingminhtun/express-bus-microservices/services/auth-admin-service/internal/core/domain"
	"github.com/redis/go-redis/v9"
)

type AuthStore struct{ client *redis.Client }

func NewAuthStore(client *redis.Client) (*AuthStore, error) {
	if client == nil || client.Options().DB != 0 {
		return nil, errors.New("auth store requires Redis DB 0")
	}
	return &AuthStore{client: client}, nil
}

const otpCooldown = time.Minute
const maxOTPAttempts = 5

var storeOTP = redis.NewScript(`
if not redis.call('SET', KEYS[2], '1', 'PX', ARGV[3], 'NX') then
    return 0
end
redis.call('SET', KEYS[1], ARGV[1], 'PX', ARGV[2])
redis.call('DEL', KEYS[3])
return 1`)

func (s *AuthStore) StoreOTP(ctx context.Context, email, code string, ttl time.Duration) error {
	if ttl < time.Millisecond {
		return errors.New("OTP lifetime must be at least one millisecond")
	}
	keys := []string{"otp:" + email, "otp-cooldown:" + email, "otp-attempts:" + email}
	n, err := storeOTP.Run(ctx, s.client, keys, code, ttl.Milliseconds(), otpCooldown.Milliseconds()).Int()
	if err != nil {
		return httpx.Wrap("write Redis sign-in code", err)
	}
	if n == 0 {
		return domain.ErrOTPRateLimited
	}
	return nil
}

var consumeOTP = redis.NewScript(`
local code = redis.call('GET', KEYS[1])
if not code then
    return 0
end
local attempts = tonumber(redis.call('GET', KEYS[2]) or '0')
local limit = tonumber(ARGV[2])
if attempts >= limit then
    return -1
end
if code == ARGV[1] then
    redis.call('DEL', KEYS[1], KEYS[2])
    return 1
end
attempts = redis.call('INCR', KEYS[2])
if attempts == 1 then
    redis.call('PEXPIRE', KEYS[2], math.max(redis.call('PTTL', KEYS[1]), 1))
end
if attempts >= limit then
    return -1
end
return 0`)

func (s *AuthStore) ConsumeOTP(ctx context.Context, email, code string) (bool, error) {
	keys := []string{"otp:" + email, "otp-attempts:" + email}
	n, err := consumeOTP.Run(ctx, s.client, keys, code, maxOTPAttempts).Int()
	if err != nil {
		return false, httpx.Wrap("read Redis sign-in code", err)
	}
	if n < 0 {
		return false, domain.ErrOTPRateLimited
	}
	return n == 1, nil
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
	return httpx.Wrap("update Redis token version", syncVersion.Run(ctx, s.client, []string{"tv:" + userID}, version).Err())
}
