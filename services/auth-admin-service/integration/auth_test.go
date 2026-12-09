package integration_test

import (
	"testing"

	"github.com/golang-jwt/jwt/v5"
	"github.com/khaingminhtun/express-bus-microservices/pkg/jwtauth"
	"github.com/stretchr/testify/require"
)

func TestOTPLoginRotationAndReplay(t *testing.T) {
	f := setup(t)
	email := address()
	first := f.login(t, email)
	user := f.me(t, first)
	require.Equal(t, email, user["email"])
	require.Equal(t, "PASSENGER", user["role"])
	exists, err := f.redis.Exists(t.Context(), "otp:"+email).Result()
	require.NoError(t, err)
	require.Zero(t, exists)

	var claims jwtauth.Claims
	_, err = jwt.ParseWithClaims(first.Access, &claims, func(*jwt.Token) (any, error) { return f.publicKey, nil },
		jwt.WithValidMethods([]string{"EdDSA"}), jwt.WithExpirationRequired())
	require.NoError(t, err)
	require.Equal(t, user["id"], claims.Subject)
	require.Equal(t, "PASSENGER", claims.Role)
	require.NotNil(t, claims.TokenVersion)
	require.EqualValues(t, 1, *claims.TokenVersion)

	other := f.login(t, email)
	rotated := decodeSession(t, f.request(t, "POST", "/auth/refresh", "", fields{"refresh_token": first.Refresh}, 200))
	require.NotEqual(t, first.Refresh, rotated.Refresh)
	f.me(t, rotated)
	var active int
	countActive := "SELECT count(*) FROM refresh_tokens WHERE user_id=$1 AND revoked_at IS NULL"
	require.NoError(t, f.db.QueryRow(t.Context(), countActive, user["id"]).Scan(&active))
	require.Equal(t, 2, active)

	f.request(t, "POST", "/auth/refresh", "", fields{"refresh_token": first.Refresh}, 401)
	require.NoError(t, f.db.QueryRow(t.Context(), countActive, user["id"]).Scan(&active))
	require.Zero(t, active)
	for _, s := range []session{first, other, rotated} {
		f.request(t, "GET", "/auth/me", s.Access, nil, 401)
	}
	for _, s := range []session{other, rotated} {
		f.request(t, "POST", "/auth/refresh", "", fields{"refresh_token": s.Refresh}, 401)
	}
}
