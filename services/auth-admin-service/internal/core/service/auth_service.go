package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"net/mail"
	"strings"
	"time"

	"github.com/khaingminhtun/express-bus-microservices/pkg/httpx"
	"github.com/khaingminhtun/express-bus-microservices/services/auth-admin-service/internal/core/domain"
	"github.com/khaingminhtun/express-bus-microservices/services/auth-admin-service/internal/core/ports"
)

const otpTTL = 5 * time.Minute
const accessTTL = 15 * time.Minute
const refreshTTL = 30 * 24 * time.Hour

type AuthService struct {
	store    ports.Store
	otp      ports.OTPStore
	email    ports.EmailSender
	google   ports.GoogleVerifier
	signer   ports.Signer
	versions ports.Versions
	now      func() time.Time
}

func NewAuthService(store ports.Store, otp ports.OTPStore, email ports.EmailSender, google ports.GoogleVerifier, signer ports.Signer, versions ports.Versions) *AuthService {
	return &AuthService{store, otp, email, google, signer, versions, time.Now}
}

func canonicalEmail(raw string) (string, error) {
	email := strings.ToLower(strings.TrimSpace(raw))
	address, err := mail.ParseAddress(email)
	if err != nil || address.Address != email {
		return "", domain.ValidationField("email", "Enter a valid email address.")
	}
	return email, nil
}

func (s *AuthService) RequestOTP(ctx context.Context, rawEmail string) error {
	email, err := canonicalEmail(rawEmail)
	if err != nil {
		return err
	}
	n, err := rand.Int(rand.Reader, big.NewInt(1000000))
	if err != nil {
		return httpx.Wrap("generate sign-in code", err)
	}
	code := fmt.Sprintf("%06d", n)
	if err := s.otp.StoreOTP(ctx, email, code, otpTTL); err != nil {
		return httpx.Wrap("store sign-in code", err)
	}
	return httpx.Wrap("send sign-in code", s.email.SendOTP(ctx, email, code))
}

func (s *AuthService) VerifyOTP(ctx context.Context, rawEmail, code, fullName, rawPhone string) (domain.Login, error) {
	email, err := canonicalEmail(rawEmail)
	if err != nil {
		return domain.Login{}, err
	}
	phone, err := normalizePhone(rawPhone)
	if err != nil {
		return domain.Login{}, err
	}
	ok, err := s.otp.ConsumeOTP(ctx, email, code)
	if err != nil {
		return domain.Login{}, httpx.Wrap("consume sign-in code", err)
	}
	if !ok {
		return domain.Login{}, domain.ErrOTPInvalid
	}
	return s.login(ctx, email, fullName, phone, "")
}

func (s *AuthService) GoogleLogin(ctx context.Context, idToken string) (domain.Login, error) {
	identity, err := s.google.Verify(ctx, idToken)
	if err != nil {
		return domain.Login{}, httpx.Wrap("verify Google identity", err)
	}
	email, err := canonicalEmail(identity.Email)
	if err != nil || !identity.EmailVerified || identity.Subject == "" {
		return domain.Login{}, domain.ErrUnauthorized
	}
	return s.login(ctx, email, identity.FullName, "", identity.Subject)
}

func (s *AuthService) login(ctx context.Context, email, name, phone, subject string) (domain.Login, error) {
	name = strings.TrimSpace(name)
	var result domain.Login
	var user domain.User
	err := s.store.WithinTx(ctx, func(tx ports.Tx) error {
		var err error
		if subject != "" {
			user, err = tx.UserByGoogleSubject(subject)
		}
		if subject == "" || errors.Is(err, domain.ErrNotFound) {
			user, err = tx.UserByEmail(email)
		}
		if errors.Is(err, domain.ErrNotFound) {
			result.IsNewUser = true
			user, err = tx.CreateUser(domain.User{
				Email: email, FullName: name, Phone: phone, Roles: []domain.Role{domain.Passenger},
				TokenVersion: 1, Active: true, GoogleSub: subject,
			})
		}
		if err != nil {
			return err
		}
		if !user.Active || (subject != "" && user.GoogleSub != "" && subject != user.GoogleSub) {
			return domain.ErrUnauthorized
		}
		if !result.IsNewUser {
			previousName, previousPhone, previousSubject := user.FullName, user.Phone, user.GoogleSub
			fillProfile(&user, name, phone)
			if subject != "" {
				user.GoogleSub = subject
			}
			if user.FullName != previousName || user.Phone != previousPhone || user.GoogleSub != previousSubject {
				if err := tx.SaveUser(user); err != nil {
					return err
				}
			}
		}
		result.Session, err = s.issue(ctx, tx, user)
		return err
	})
	if err != nil {
		return domain.Login{}, httpx.Wrap("complete sign-in transaction", err)
	}
	result.Session, err = s.finish(ctx, user, result.Session)
	if err != nil {
		return domain.Login{}, err
	}
	result.Roles = user.Roles
	result.ProfileCompleted = user.ProfileCompleted()
	return result, nil
}

func tokenHash(raw string) string {
	digest := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(digest[:])
}

func (s *AuthService) issue(ctx context.Context, tx ports.Tx, user domain.User) (domain.Session, error) {
	now := s.now().UTC()
	access, err := s.signer.SignEd25519(ctx, domain.AccessClaims{Subject: user.ID, Roles: user.Roles, GateID: user.GateID, TokenVersion: user.TokenVersion, IssuedAt: now, ExpiresAt: now.Add(accessTTL)})
	if err != nil {
		return domain.Session{}, httpx.Wrap("sign access token", err)
	}
	raw := rand.Text()
	err = tx.CreateRefresh(domain.RefreshToken{Hash: tokenHash(raw), UserID: user.ID, ExpiresAt: now.Add(refreshTTL)})
	if err != nil {
		return domain.Session{}, httpx.Wrap("store refresh session", err)
	}
	return domain.Session{AccessToken: access, RefreshToken: raw}, nil
}

func (s *AuthService) finish(ctx context.Context, user domain.User, session domain.Session) (domain.Session, error) {
	if err := s.versions.SyncVersion(ctx, user.ID, user.TokenVersion); err != nil {
		return domain.Session{}, httpx.Wrap("synchronize session token version", err)
	}
	return session, nil
}

func (s *AuthService) Refresh(ctx context.Context, raw string) (domain.Session, error) {
	var user domain.User
	var session domain.Session
	var replay bool
	err := s.store.WithinTx(ctx, func(tx ports.Tx) error {
		token, err := tx.Refresh(tokenHash(raw))
		if errors.Is(err, domain.ErrNotFound) {
			return domain.ErrUnauthorized
		}
		if err != nil {
			return err
		}
		user, err = tx.User(token.UserID)
		if err != nil {
			return err
		}
		now := s.now().UTC()
		if !token.RevokedAt.IsZero() {
			// Return the rejection after committing the revocation.
			replay = true
			user.TokenVersion++
			if err := tx.SaveUser(user); err != nil {
				return err
			}
			return tx.RevokeAllRefresh(user.ID, now)
		}
		if !user.Active || !now.Before(token.ExpiresAt) {
			return domain.ErrUnauthorized
		}
		if err := tx.RevokeRefresh(token.Hash, now); err != nil {
			return err
		}
		session, err = s.issue(ctx, tx, user)
		return err
	})
	if err != nil {
		return domain.Session{}, httpx.Wrap("rotate refresh session", err)
	}
	session, err = s.finish(ctx, user, session)
	if err != nil {
		return domain.Session{}, err
	}
	if replay {
		return domain.Session{}, domain.ErrUnauthorized
	}
	return session, nil
}

func (s *AuthService) Logout(ctx context.Context, raw string) error {
	err := s.store.WithinTx(ctx, func(tx ports.Tx) error {
		token, err := tx.Refresh(tokenHash(raw))
		if errors.Is(err, domain.ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		if !token.RevokedAt.IsZero() {
			return nil
		}
		return tx.RevokeRefresh(token.Hash, s.now().UTC())
	})
	return httpx.Wrap("revoke refresh session", err)
}

func activeUser(tx ports.Tx, id string) (domain.User, error) {
	user, err := tx.User(id)
	if errors.Is(err, domain.ErrNotFound) || (err == nil && !user.Active) {
		return domain.User{}, domain.ErrUnauthorized
	}
	return user, err
}
