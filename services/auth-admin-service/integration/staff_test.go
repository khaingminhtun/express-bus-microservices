package integration_test

import (
	"encoding/json"
	"testing"

	"github.com/golang-jwt/jwt/v5"
	"github.com/khaingminhtun/express-bus-microservices/pkg/jwtauth"
	"github.com/stretchr/testify/require"
)

func TestStaffRevocationImmediatelyInvalidatesJWT(t *testing.T) {
	f := setup(t)
	ownerEmail := address()
	gate := f.register(t, f.login(t, ownerEmail))
	f.review(t, f.admin(t), gate, "APPROVE", 200)
	// Sign in again to obtain the promoted owner's role claim.
	owner := f.login(t, ownerEmail)
	staffEmail := address()
	var staff struct {
		ID    string
		Roles []string
	}
	body := fields{"email": staffEmail, "full_name": "Test Driver", "phone": "09 555 456 789", "role": "DRIVER"}
	require.NoError(t, json.Unmarshal(f.request(t, "POST", "/gates/"+gate+"/staff", owner.Access, body, 201), &staff))
	require.Equal(t, []string{"PASSENGER", "DRIVER"}, staff.Roles)
	require.NotEmpty(t, staff.ID)
	s := f.login(t, staffEmail)
	require.Equal(t, staff.ID, f.me(t, s).ID)
	require.False(t, s.IsNewUser)
	require.True(t, s.ProfileCompleted)
	require.Equal(t, staff.Roles, s.Roles)
	key := "tv:" + staff.ID
	before, err := f.redis.Get(t.Context(), key).Int64()
	require.NoError(t, err)
	require.EqualValues(t, 1, before)

	f.request(t, "POST", "/gates/"+gate+"/staff/"+staff.ID+"/revoke", owner.Access, nil, 200)
	f.request(t, "GET", "/auth/me", s.Access, nil, 401, "UNAUTHORIZED")
	after, err := f.redis.Get(t.Context(), key).Int64()
	require.NoError(t, err)
	require.Equal(t, before+1, after)
	var version int64
	var active bool
	require.NoError(t, f.db.QueryRow(t.Context(), "SELECT token_version,is_active FROM users WHERE id=$1", staff.ID).Scan(&version, &active))
	require.Equal(t, after, version)
	require.True(t, active)
	f.request(t, "POST", "/auth/refresh", "", fields{"refresh_token": s.Refresh}, 401, "UNAUTHORIZED")
	var tokens, audits, outbox int
	require.NoError(t, f.db.QueryRow(t.Context(), "SELECT count(*) FROM refresh_tokens WHERE user_id=$1", staff.ID).Scan(&tokens))
	require.Zero(t, tokens)
	require.NoError(t, f.db.QueryRow(t.Context(), "SELECT count(*) FROM auth_audit_logs WHERE target_id=$1 AND action='STAFF_REVOKED'", staff.ID).Scan(&audits))
	require.Equal(t, 1, audits)
	require.NoError(t, f.db.QueryRow(t.Context(), "SELECT count(*) FROM outbox_events WHERE payload->'payload'->>'user_id'=$1 AND payload->'payload'->>'gate_id'=$2", staff.ID, gate).Scan(&outbox))
	require.Equal(t, 1, outbox)
	passenger := f.login(t, staffEmail)
	require.Equal(t, []string{"PASSENGER"}, passenger.Roles)
	require.True(t, passenger.ProfileCompleted)
}

func TestExistingPassengerReceivesBothStaffRoles(t *testing.T) {
	f := setup(t)
	ownerEmail := address()
	gate := f.register(t, f.login(t, ownerEmail))
	f.review(t, f.admin(t), gate, "APPROVE", 200)
	owner := f.login(t, ownerEmail)
	require.Equal(t, []string{"PASSENGER", "GATE_OWNER"}, owner.Roles)

	staffEmail := address()
	initial := f.loginWithProfile(t, staffEmail, "Existing Name", "")
	id := f.me(t, initial).ID
	path := "/gates/" + gate + "/staff"
	body := fields{"email": staffEmail, "full_name": "Staff Name", "phone": "09 555 456 789", "role": "DRIVER"}
	f.request(t, "POST", path, owner.Access, body, 201)
	f.request(t, "GET", "/auth/me", initial.Access, nil, 401, "UNAUTHORIZED")
	body["role"] = "GATE_OFFICER"
	f.request(t, "POST", path, owner.Access, body, 201)
	staff := decodeSession(t, f.request(t, "POST", "/auth/refresh", "", fields{"refresh_token": initial.Refresh}, 200))
	p := f.me(t, staff)
	require.Equal(t, id, p.ID)
	require.Equal(t, gate, p.GateID)
	require.Equal(t, "Existing Name", p.FullName)
	require.Equal(t, "+959555456789", p.Phone)
	require.Equal(t, []string{"PASSENGER", "DRIVER", "GATE_OFFICER"}, p.Roles)
	var claims jwtauth.Claims
	_, err := jwt.ParseWithClaims(staff.Access, &claims, func(*jwt.Token) (any, error) { return f.publicKey, nil }, jwt.WithValidMethods([]string{"EdDSA"}))
	require.NoError(t, err)
	require.Equal(t, p.Roles, claims.Roles)
	require.Equal(t, gate, claims.GateID)
	require.EqualValues(t, 3, *claims.TokenVersion)
}

func TestStaffGateConflictEnvelope(t *testing.T) {
	f := setup(t)
	admin := f.admin(t)
	createGate := func() (session, string) {
		t.Helper()
		email := address()
		gate := f.register(t, f.login(t, email))
		f.review(t, admin, gate, "APPROVE", 200)
		return f.login(t, email), gate
	}
	owner, first := createGate()
	otherOwner, second := createGate()
	staffEmail := address()
	body := fields{"email": staffEmail, "full_name": "Test Driver", "phone": "09 555 456 789", "role": "DRIVER"}
	f.request(t, "POST", "/gates/"+first+"/staff", owner.Access, body, 201)
	f.request(t, "POST", "/gates/"+second+"/staff", otherOwner.Access, body, 409, "STAFF_GATE_CONFLICT")
}
