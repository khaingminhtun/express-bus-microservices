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
		return "", domain.ErrInvalid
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
		return err
	}
	code := fmt.Sprintf("%06d", n)
	if err := s.otp.StoreOTP(ctx, email, code, otpTTL); err != nil {
		return err
	}
	return s.email.SendOTP(ctx, email, code)
}

func (s *AuthService) VerifyOTP(ctx context.Context, rawEmail, code, fullName string) (domain.Session, error) {
	email, err := canonicalEmail(rawEmail)
	if err != nil {
		return domain.Session{}, err
	}
	ok, err := s.otp.ConsumeOTP(ctx, email, code)
	if err != nil {
		return domain.Session{}, err
	}
	if !ok {
		return domain.Session{}, domain.ErrUnauthorized
	}
	return s.login(ctx, email, fullName, "")
}

func (s *AuthService) GoogleLogin(ctx context.Context, idToken string) (domain.Session, error) {
	identity, err := s.google.Verify(ctx, idToken)
	if err != nil {
		return domain.Session{}, err
	}
	email, err := canonicalEmail(identity.Email)
	if err != nil || !identity.EmailVerified || identity.Subject == "" {
		return domain.Session{}, domain.ErrUnauthorized
	}
	return s.login(ctx, email, identity.FullName, identity.Subject)
}

func (s *AuthService) login(ctx context.Context, email, name, subject string) (domain.Session, error) {
	var session domain.Session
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
			name = strings.TrimSpace(name)
			if name == "" {
				name = email
			}
			user, err = tx.CreateUser(domain.User{Email: email, FullName: name, Role: domain.Passenger, TokenVersion: 1, Active: true, GoogleSub: subject})
		}
		if err != nil {
			return err
		}
		if !user.Active {
			return domain.ErrUnauthorized
		}
		if subject != "" && subject != user.GoogleSub {
			if user.GoogleSub != "" {
				return domain.ErrUnauthorized
			}
			user.GoogleSub = subject
			if err := tx.SaveUser(user); err != nil {
				return err
			}
		}
		session, err = s.issue(ctx, tx, user)
		return err
	})
	if err != nil {
		return domain.Session{}, err
	}
	return s.finish(ctx, user, session)
}

func tokenHash(raw string) string {
	digest := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(digest[:])
}

func (s *AuthService) issue(ctx context.Context, tx ports.Tx, user domain.User) (domain.Session, error) {
	now := s.now().UTC()
	access, err := s.signer.SignEd25519(ctx, domain.AccessClaims{Subject: user.ID, Role: user.Role, TokenVersion: user.TokenVersion, IssuedAt: now, ExpiresAt: now.Add(accessTTL)})
	if err != nil {
		return domain.Session{}, err
	}
	raw := rand.Text()
	err = tx.CreateRefresh(domain.RefreshToken{Hash: tokenHash(raw), UserID: user.ID, ExpiresAt: now.Add(refreshTTL)})
	if err != nil {
		return domain.Session{}, err
	}
	return domain.Session{AccessToken: access, RefreshToken: raw}, nil
}

func (s *AuthService) finish(ctx context.Context, user domain.User, session domain.Session) (domain.Session, error) {
	if err := s.versions.SyncVersion(ctx, user.ID, user.TokenVersion); err != nil {
		return domain.Session{}, err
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
		return domain.Session{}, err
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
	return s.store.WithinTx(ctx, func(tx ports.Tx) error {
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
}

func activeUser(tx ports.Tx, id string) (domain.User, error) {
	user, err := tx.User(id)
	if errors.Is(err, domain.ErrNotFound) || (err == nil && !user.Active) {
		return domain.User{}, domain.ErrUnauthorized
	}
	return user, err
}

func (s *AuthService) Me(ctx context.Context, id string) (domain.User, error) {
	var user domain.User
	err := s.store.WithinTx(ctx, func(tx ports.Tx) error {
		var err error
		user, err = activeUser(tx, id)
		return err
	})
	return user, err
}
