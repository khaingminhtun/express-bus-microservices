package service

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/khaingminhtun/express-bus-microservices/services/auth-admin-service/internal/core/domain"
)

type otpFake struct {
	now, expires             time.Time
	email, stored, delivered string
}

func (o *otpFake) StoreOTP(_ context.Context, email, code string, ttl time.Duration) error {
	o.email, o.stored, o.expires = email, code, o.now.Add(ttl)
	return nil
}

func (o *otpFake) SendOTP(_ context.Context, email, code string) error {
	if email != o.email {
		return fmt.Errorf("unexpected recipient %s", email)
	}
	o.delivered = code
	return nil
}

func (o *otpFake) ConsumeOTP(_ context.Context, email, code string) (bool, error) {
	if email != o.email || code == "" || code != o.stored || !o.now.Before(o.expires) {
		return false, nil
	}
	o.stored = ""
	return true, nil
}

type fakeSigner struct {
	claims domain.AccessClaims
	fail   bool
}

func (s *fakeSigner) SignEd25519(_ context.Context, c domain.AccessClaims) (string, error) {
	if s.fail {
		return "", errInjected
	}
	s.claims = c
	return "signed", nil
}

type fakeGoogle struct{ identity domain.GoogleIdentity }

func (g *fakeGoogle) Verify(_ context.Context, token string) (domain.GoogleIdentity, error) {
	if token != "verified" {
		return domain.GoogleIdentity{}, domain.ErrUnauthorized
	}
	return g.identity, nil
}

func TestOTPAndRefresh(t *testing.T) {
	ctx := t.Context()
	store := newStore()
	otp := &otpFake{now: time.Now()}
	signer := &fakeSigner{}
	versions := &fakeVersions{}
	s := NewAuthService(store, otp, otp, nil, signer, versions)
	err := s.RequestOTP(ctx, " A@Example.org ")
	mustOK(t, err)
	if otp.email != "a@example.org" || len(otp.delivered) != 6 || otp.expires.Sub(otp.now) != 5*time.Minute {
		t.Fatal("incorrect OTP delivery or lifetime")
	}
	_, err = s.VerifyOTP(ctx, otp.email, "wrong", "A", "09 123 456 789")
	wantError(t, err, domain.ErrOTPInvalid)
	otp.now = otp.expires
	_, err = s.VerifyOTP(ctx, otp.email, otp.delivered, "A", "09 123 456 789")
	wantError(t, err, domain.ErrOTPInvalid)
	login := func() domain.Login {
		mustOK(t, s.RequestOTP(ctx, otp.email))
		pair, err := s.VerifyOTP(ctx, otp.email, otp.delivered, "A", "09 123 456 789")
		mustOK(t, err)
		return pair
	}
	first := login()
	_, err = s.VerifyOTP(ctx, otp.email, otp.delivered, "A", "09 123 456 789")
	wantError(t, err, domain.ErrOTPInvalid)
	other := login()
	user, err := store.UserByEmail(otp.email)
	mustOK(t, err)
	if first.AccessToken != "signed" || signer.claims.Subject != user.ID || !slices.Equal(signer.claims.Roles, []domain.Role{domain.Passenger}) || signer.claims.TokenVersion != 1 || !signer.claims.ExpiresAt.After(signer.claims.IssuedAt) || versions.values[user.ID] != 1 {
		t.Fatal("incorrect access claims or version")
	}
	if !first.IsNewUser || other.IsNewUser || !first.ProfileCompleted || user.Phone != "+959123456789" {
		t.Fatal("incorrect OTP onboarding result")
	}
	signer.fail = true
	_, err = s.Refresh(ctx, first.RefreshToken)
	wantError(t, err, errInjected)
	signer.fail = false
	rotated, err := s.Refresh(ctx, first.RefreshToken)
	mustOK(t, err)
	if rotated.RefreshToken == first.RefreshToken {
		t.Fatal("refresh token was reused")
	}
	if _, ok := store.tokens[first.RefreshToken]; ok {
		t.Fatal("stored raw refresh token")
	}
	_, err = s.Refresh(ctx, first.RefreshToken)
	wantError(t, err, domain.ErrUnauthorized)
	for _, raw := range []string{rotated.RefreshToken, other.RefreshToken} {
		token, err := store.Refresh(tokenHash(raw))
		mustOK(t, err)
		if token.RevokedAt.IsZero() {
			t.Fatal("replay left a session active")
		}
	}
	if store.users[user.ID].TokenVersion != 2 || versions.values[user.ID] != 2 {
		t.Fatal("replay left old access version valid")
	}
}

func TestGoogleLoginAndLogout(t *testing.T) {
	ctx := t.Context()
	store := newStore()
	google := &fakeGoogle{domain.GoogleIdentity{Subject: "sub", Email: "g@test.org", FullName: "G", EmailVerified: true}}
	s := NewAuthService(store, nil, nil, google, &fakeSigner{}, &fakeVersions{})
	user := seedUser(t, store, google.identity.Email, domain.Driver, "gate")
	_, err := s.GoogleLogin(ctx, "bad")
	wantError(t, err, domain.ErrUnauthorized)
	google.identity.EmailVerified = false
	_, err = s.GoogleLogin(ctx, "verified")
	wantError(t, err, domain.ErrUnauthorized)
	google.identity.EmailVerified = true
	session, err := s.GoogleLogin(ctx, "verified")
	mustOK(t, err)
	linked, err := NewProfileService(store, nil, "").Me(ctx, user.ID)
	mustOK(t, err)
	if linked.GoogleSub != "sub" || !linked.HasRole(domain.Driver) || !linked.HasRole(domain.Passenger) || linked.FullName != "G" || session.IsNewUser || session.ProfileCompleted {
		t.Fatal("incorrect account link")
	}
	google.identity.Email = "changed@test.org"
	_, err = s.GoogleLogin(ctx, "verified")
	mustOK(t, err)
	if len(store.users) != 1 {
		t.Fatal("email change created a second Google account")
	}
	google.identity.Email = linked.Email
	google.identity.Subject = "different"
	_, err = s.GoogleLogin(ctx, "verified")
	wantError(t, err, domain.ErrUnauthorized)
	mustOK(t, s.Logout(ctx, session.RefreshToken))
	mustOK(t, s.Logout(ctx, session.RefreshToken))
	if store.tokens[tokenHash(session.RefreshToken)].RevokedAt.IsZero() {
		t.Fatal("logout left refresh token active")
	}
	linked.Active = false
	mustOK(t, store.SaveUser(linked.User))
	_, err = s.GoogleLogin(ctx, "verified")
	wantError(t, err, domain.ErrUnauthorized)
	_, err = NewProfileService(store, nil, "").Me(ctx, user.ID)
	wantError(t, err, domain.ErrUnauthorized)
}

func TestConcurrentRefresh(t *testing.T) {
	ctx := t.Context()
	store := newStore()
	g := &fakeGoogle{domain.GoogleIdentity{Subject: "s", Email: "a@b.org", EmailVerified: true}}
	s := NewAuthService(store, nil, nil, g, &fakeSigner{}, &fakeVersions{})
	pair, err := s.GoogleLogin(ctx, "verified")
	mustOK(t, err)
	results := make(chan error, 2)
	for range 2 {
		go func() { _, err := s.Refresh(ctx, pair.RefreshToken); results <- err }()
	}
	first, second := <-results, <-results
	if first == nil {
		wantError(t, second, domain.ErrUnauthorized)
	} else {
		wantError(t, first, domain.ErrUnauthorized)
		mustOK(t, second)
	}
	for _, token := range store.tokens {
		if token.RevokedAt.IsZero() {
			t.Fatal("concurrent replay left an active token")
		}
	}
}

func TestExpiredRefresh(t *testing.T) {
	ctx := t.Context()
	store := newStore()
	s := NewAuthService(store, nil, nil, &fakeGoogle{domain.GoogleIdentity{Subject: "s", Email: "u@b.org", EmailVerified: true}}, &fakeSigner{}, &fakeVersions{})
	pair, err := s.GoogleLogin(ctx, "verified")
	mustOK(t, err)
	expires := store.tokens[tokenHash(pair.RefreshToken)].ExpiresAt
	s.now = func() time.Time { return expires }
	_, err = s.Refresh(ctx, pair.RefreshToken)
	wantError(t, err, domain.ErrUnauthorized)
}
