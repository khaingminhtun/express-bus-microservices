package integration_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestStaffRevocationImmediatelyInvalidatesJWT(t *testing.T) {
	f := setup(t)
	ownerEmail := address()
	gate := f.register(t, f.login(t, ownerEmail))
	f.review(t, f.admin(t), gate, "APPROVE", 204)
	// Sign in again to obtain the promoted owner's role claim.
	owner := f.login(t, ownerEmail)
	staffEmail := address()
	var staff struct{ ID, Role string }
	body := fields{"email": staffEmail, "full_name": "Test Driver", "role": "DRIVER"}
	require.NoError(t, json.Unmarshal(f.request(t, "POST", "/gates/"+gate+"/staff", owner.Access, body, 201), &staff))
	require.Equal(t, "DRIVER", staff.Role)
	require.NotEmpty(t, staff.ID)
	s := f.login(t, staffEmail)
	require.Equal(t, staff.ID, f.me(t, s)["id"])
	key := "tv:" + staff.ID
	before, err := f.redis.Get(t.Context(), key).Int64()
	require.NoError(t, err)
	require.EqualValues(t, 1, before)

	f.request(t, "POST", "/gates/"+gate+"/staff/"+staff.ID+"/revoke", owner.Access, nil, 204)
	f.request(t, "GET", "/auth/me", s.Access, nil, 401)
	after, err := f.redis.Get(t.Context(), key).Int64()
	require.NoError(t, err)
	require.Equal(t, before+1, after)
	var version int64
	var active bool
	require.NoError(t, f.db.QueryRow(t.Context(), "SELECT token_version,is_active FROM users WHERE id=$1", staff.ID).Scan(&version, &active))
	require.Equal(t, after, version)
	require.False(t, active)
}
