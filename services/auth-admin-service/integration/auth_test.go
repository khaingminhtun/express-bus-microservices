package integration_test

import (
	"encoding/json"
	"net/url"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/golang-jwt/jwt/v5"
	"github.com/khaingminhtun/express-bus-microservices/pkg/jwtauth"
	"github.com/stretchr/testify/require"
)

func TestOTPLoginRotationAndReplay(t *testing.T) {
	f := setup(t)
	email := address()
	first := f.login(t, email)
	user := f.me(t, first)
	require.Equal(t, email, user.Email)
	require.Equal(t, []string{"PASSENGER"}, user.Roles)
	require.True(t, first.IsNewUser)
	require.False(t, first.ProfileCompleted)
	require.Equal(t, []string{"PASSENGER"}, first.Roles)
	exists, err := f.redis.Exists(t.Context(), "otp:"+email).Result()
	require.NoError(t, err)
	require.Zero(t, exists)

	var claims jwtauth.Claims
	_, err = jwt.ParseWithClaims(first.Access, &claims, func(*jwt.Token) (any, error) { return f.publicKey, nil },
		jwt.WithValidMethods([]string{"EdDSA"}), jwt.WithExpirationRequired())
	require.NoError(t, err)
	require.Equal(t, user.ID, claims.Subject)
	require.Equal(t, []string{"PASSENGER"}, claims.Roles)
	require.NotNil(t, claims.TokenVersion)
	require.EqualValues(t, 1, *claims.TokenVersion)

	other := f.login(t, email)
	require.False(t, other.IsNewUser)
	rotated := decodeSession(t, f.request(t, "POST", "/auth/refresh", "", fields{"refresh_token": first.Refresh}, 200))
	require.NotEqual(t, first.Refresh, rotated.Refresh)
	f.me(t, rotated)
	var active int
	countActive := "SELECT count(*) FROM refresh_tokens WHERE user_id=$1 AND revoked_at IS NULL"
	require.NoError(t, f.db.QueryRow(t.Context(), countActive, user.ID).Scan(&active))
	require.Equal(t, 2, active)

	f.request(t, "POST", "/auth/refresh", "", fields{"refresh_token": first.Refresh}, 401, "UNAUTHORIZED")
	require.NoError(t, f.db.QueryRow(t.Context(), countActive, user.ID).Scan(&active))
	require.Zero(t, active)
	for _, s := range []session{first, other, rotated} {
		f.request(t, "GET", "/auth/me", s.Access, nil, 401, "UNAUTHORIZED")
	}
	for _, s := range []session{other, rotated} {
		f.request(t, "POST", "/auth/refresh", "", fields{"refresh_token": s.Refresh}, 401, "UNAUTHORIZED")
	}
}

func TestProfileManagement(t *testing.T) {
	f := setup(t)
	uploadPath := "/auth/profile/avatar-upload-url"
	patchPath := "/auth/profile"
	f.request(t, "POST", uploadPath, "", fields{"content_type": "image/png", "content_length": 1000}, 401, "UNAUTHORIZED")
	f.request(t, "PATCH", patchPath, "", fields{"full_name": "Unauthorized"}, 401, "UNAUTHORIZED")
	owner := f.loginWithProfile(t, address(), "  Existing Passenger ", "09 (555) 123-456")
	require.True(t, owner.ProfileCompleted)
	require.Equal(t, "Existing Passenger", f.me(t, owner).FullName)

	for _, role := range []string{"PASSENGER", "DRIVER", "GATE_OFFICER", "GATE_OWNER", "SUPER_ADMIN"} {
		t.Run(role, func(t *testing.T) {
			email := address()
			if role != "PASSENGER" {
				_, err := f.db.Exec(t.Context(), "INSERT INTO users (email, roles) VALUES ($1,$2)", email, []string{"PASSENGER", role})
				require.NoError(t, err)
			}
			session := f.login(t, email)
			before := f.me(t, session)
			require.Contains(t, before.Roles, role)
			require.Empty(t, before.AvatarURL)
			require.False(t, before.ProfileCompleted)
			require.False(t, before.CreatedAt.IsZero())

			f.request(t, "POST", uploadPath, session.Access, fields{"content_type": "image/svg+xml", "content_length": 1000}, 400, "VALIDATION_ERROR")
			f.request(t, "POST", uploadPath, session.Access, fields{"content_type": "image/png", "content_length": 5*1024*1024 + 1}, 400, "VALIDATION_ERROR")
			var upload struct {
				URL       string
				ObjectKey string `json:"object_key"`
			}
			require.NoError(t, json.Unmarshal(f.request(t, "POST", uploadPath, session.Access, fields{"content_type": "image/png", "content_length": 1000}, 200), &upload))
			prefix := "avatars/" + before.ID + "/"
			require.True(t, strings.HasPrefix(upload.ObjectKey, prefix))
			_, err := uuid.Parse(strings.TrimPrefix(upload.ObjectKey, prefix))
			require.NoError(t, err)
			put, err := url.Parse(upload.URL)
			require.NoError(t, err)
			require.Equal(t, "/user-avatars/"+upload.ObjectKey, put.Path)
			require.Equal(t, "600", put.Query().Get("X-Amz-Expires"))

			f.request(t, "PATCH", patchPath, session.Access, fields{"avatar_object_key": "avatars/" + f.me(t, owner).ID + "/other"}, 400, "INVALID_AVATAR_KEY")
			f.request(t, "PATCH", patchPath, session.Access, fields{"phone": "+95 9 555123456", "full_name": "Rejected"}, 409, "PHONE_ALREADY_EXISTS")
			require.Empty(t, f.me(t, session).FullName)
			f.request(t, "PATCH", patchPath, session.Access, fields{"full_name": " Updated ", "phone": "00 1 555 123 4567", "avatar_object_key": upload.ObjectKey}, 200)
			after := f.me(t, session)
			require.Equal(t, "Updated", after.FullName)
			require.Equal(t, "+15551234567", after.Phone)
			require.Equal(t, before.Roles, after.Roles)
			require.Equal(t, before.CreatedAt, after.CreatedAt)
			require.True(t, after.ProfileCompleted)
			get, err := url.Parse(after.AvatarURL)
			require.NoError(t, err)
			require.Equal(t, put.Path, get.Path)
			require.Equal(t, "600", get.Query().Get("X-Amz-Expires"))

			f.request(t, "PATCH", patchPath, session.Access, fields{"phone": ""}, 200)
			require.False(t, f.me(t, session).ProfileCompleted)
		})
	}
}

func TestUserProfileMigrationPreservesLegacyRoles(t *testing.T) {
	db := database(t, "up-to", "2")
	for _, role := range []string{"PASSENGER", "DRIVER", "GATE_OFFICER", "GATE_OWNER", "SUPER_ADMIN"} {
		_, err := db.Exec(t.Context(), "INSERT INTO users (email, full_name, role) VALUES ($1, $2, $3)", role+"@example.org", "Legacy Name", role)
		require.NoError(t, err)
	}
	migrate(t, db.Config().ConnConfig.ConnString(), "up")
	for _, role := range []string{"PASSENGER", "DRIVER", "GATE_OFFICER", "GATE_OWNER", "SUPER_ADMIN"} {
		var roles []string
		var name string
		require.NoError(t, db.QueryRow(t.Context(), "SELECT roles, full_name FROM users WHERE email=$1", role+"@example.org").Scan(&roles, &name))
		expected := []string{"PASSENGER"}
		if role != "PASSENGER" {
			expected = append(expected, role)
		}
		require.Equal(t, expected, roles)
		require.Equal(t, "Legacy Name", name)
	}
	_, err := db.Exec(t.Context(), "UPDATE users SET roles=ARRAY['DRIVER'] WHERE email='DRIVER@example.org'")
	require.Error(t, err)
}

func TestHTTPErrorContract(t *testing.T) {
	f := setup(t)
	f.send(t, "GET", "/healthz", "", nil, 200)
	missing := f.send(t, "GET", "/api/v1/missing", "", nil, 404)
	require.Equal(t, "NOT_FOUND", missing.Error.Code)
	method := f.send(t, "DELETE", "/healthz", "", nil, 405)
	require.Equal(t, "METHOD_NOT_ALLOWED", method.Error.Code)

	malformed := f.send(t, "POST", "/api/v1/auth/otp/request", "", []byte(`{"email":"a@example.org","secret-name":"private-unknown-value"}`), 400)
	require.Equal(t, "INVALID_JSON", malformed.Error.Code)
	require.NotContains(t, malformed.Error.Message, "secret-name")
	invalid := f.send(t, "POST", "/api/v1/auth/otp/request", "", []byte(`{"email":"bad-email"}`), 400)
	require.Equal(t, "VALIDATION_ERROR", invalid.Error.Code)
	require.Contains(t, invalid.Error.Details, "email")
	f.request(t, "POST", "/auth/google", "", fields{"id_token": "private-google-token"}, 401, "UNAUTHORIZED")

	session := f.login(t, address())
	f.request(t, "GET", "/admin/gates/", session.Access, nil, 403, "FORBIDDEN")
	f.request(t, "PATCH", "/auth/profile", session.Access, fields{"phone": "private-invalid-phone"}, 400, "VALIDATION_ERROR")
	f.request(t, "POST", "/gates", session.Access, fields{
		"name": "Gate", "township": "Township", "phone": "0912345678", "kyc_object_key": "another-user/private-key",
	}, 400, "INVALID_KYC_KEY")
	f.request(t, "POST", "/auth/logout", "", fields{"refresh_token": session.Refresh}, 200)

	for _, secret := range []string{"secret-name", "private-unknown-value", "private-google-token", "private-invalid-phone", "another-user/private-key", session.Access, session.Refresh} {
		require.NotContains(t, f.logs.String(), secret)
	}
	require.Contains(t, f.logs.String(), `"request_id":"integration-request"`)
}

func TestOTPRateLimits(t *testing.T) {
	f := setup(t)
	email := address()
	f.cleanupOTP(t, email)
	otp := fields{"email": email, "code": "123456"}
	f.request(t, "POST", "/auth/otp/verify", "", otp, 401, "OTP_INVALID_OR_EXPIRED")
	data := f.request(t, "POST", "/auth/otp/request", "", fields{"email": email}, 200)
	require.JSONEq(t, "null", string(data))
	f.request(t, "POST", "/auth/otp/request", "", fields{"email": email}, 429, "OTP_RATE_LIMITED")
	code, err := f.redis.Get(t.Context(), "otp:"+email).Result()
	require.NoError(t, err)
	if code == otp["code"] {
		otp["code"] = "654321"
	}
	for range 4 {
		f.request(t, "POST", "/auth/otp/verify", "", otp, 401, "OTP_INVALID_OR_EXPIRED")
	}
	f.request(t, "POST", "/auth/otp/verify", "", otp, 429, "OTP_RATE_LIMITED")
	otp["code"] = code
	f.request(t, "POST", "/auth/otp/verify", "", otp, 429, "OTP_RATE_LIMITED")
	require.NotContains(t, f.logs.String(), code)
}
