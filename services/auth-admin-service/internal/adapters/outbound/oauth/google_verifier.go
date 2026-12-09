package oauth

import (
	"context"
	"errors"
	"strings"

	"github.com/khaingminhtun/express-bus-microservices/services/auth-admin-service/internal/core/domain"
	"google.golang.org/api/idtoken"
)

type GoogleVerifier struct{ audience string }

func NewGoogleVerifier(clientID string) (*GoogleVerifier, error) {
	if strings.TrimSpace(clientID) == "" {
		return nil, errors.New("missing Google OAuth client ID")
	}
	return &GoogleVerifier{audience: clientID}, nil
}

func (v *GoogleVerifier) Verify(ctx context.Context, raw string) (domain.GoogleIdentity, error) {
	// idtoken.Validate skips its audience check when passed an empty string.
	if v.audience == "" {
		return domain.GoogleIdentity{}, errors.New("missing Google OAuth client ID")
	}
	p, err := idtoken.Validate(ctx, raw, v.audience)
	if err != nil {
		if ctx.Err() != nil {
			return domain.GoogleIdentity{}, ctx.Err()
		}
		return domain.GoogleIdentity{}, domain.ErrUnauthorized
	}
	if p.Issuer != "accounts.google.com" && p.Issuer != "https://accounts.google.com" {
		return domain.GoogleIdentity{}, domain.ErrUnauthorized
	}
	email, _ := p.Claims["email"].(string)
	verified, _ := p.Claims["email_verified"].(bool)
	name, _ := p.Claims["name"].(string)
	return domain.GoogleIdentity{Subject: p.Subject, Email: email, EmailVerified: verified, FullName: name}, nil
}
