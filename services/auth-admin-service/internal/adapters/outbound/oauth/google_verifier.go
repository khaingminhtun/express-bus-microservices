package oauth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/khaingminhtun/express-bus-microservices/pkg/httpx"
	"github.com/khaingminhtun/express-bus-microservices/services/auth-admin-service/internal/core/domain"
	"google.golang.org/api/idtoken"
	"google.golang.org/api/option"
)

type GoogleVerifier struct {
	audience  string
	validator *idtoken.Validator
}

type googleCertTransport struct{}

func (googleCertTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	resp, err := http.DefaultTransport.RoundTrip(r)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		_ = resp.Body.Close()
		return nil, fmt.Errorf("google certificates returned HTTP %d", resp.StatusCode)
	}
	return resp, nil
}

func NewGoogleVerifier(clientID string) (*GoogleVerifier, error) {
	if strings.TrimSpace(clientID) == "" {
		return nil, errors.New("missing Google OAuth client ID")
	}
	client := &http.Client{Transport: googleCertTransport{}, Timeout: 10 * time.Second}
	validator, err := idtoken.NewValidator(context.Background(), option.WithHTTPClient(client))
	if err != nil {
		return nil, httpx.Wrap("initialize Google identity verifier", err)
	}
	return &GoogleVerifier{audience: clientID, validator: validator}, nil
}

func (v *GoogleVerifier) Verify(ctx context.Context, raw string) (domain.GoogleIdentity, error) {
	// idtoken.Validate skips its audience check when passed an empty string.
	if v.audience == "" || v.validator == nil {
		return domain.GoogleIdentity{}, errors.New("missing Google OAuth client ID")
	}
	p, err := v.validator.Validate(ctx, raw, v.audience)
	if err != nil {
		var transport *url.Error
		var malformed *json.SyntaxError
		var invalidType *json.UnmarshalTypeError
		if ctx.Err() != nil || errors.As(err, &transport) || errors.As(err, &malformed) ||
			errors.As(err, &invalidType) || errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
			return domain.GoogleIdentity{}, httpx.Wrap("retrieve Google signing certificates", err)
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
