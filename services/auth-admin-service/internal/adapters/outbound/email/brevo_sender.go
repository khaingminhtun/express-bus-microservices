package email

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/khaingminhtun/express-bus-microservices/pkg/httpx"
)

type BrevoSender struct {
	apiKey, from string
	client       *http.Client
}

func NewBrevoSender(apiKey, from string) (*BrevoSender, error) {
	if apiKey != "" && from == "" {
		return nil, errors.New("missing Brevo sender email")
	}
	return &BrevoSender{
		apiKey: apiKey,
		from:   from,
		client: &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
	}, nil
}

func (s *BrevoSender) SendOTP(ctx context.Context, email, code string) error {
	if s.apiKey == "" {
		slog.InfoContext(ctx, "local dev OTP", "email", email, "code", code)
		return nil
	}
	type address struct {
		Email string `json:"email"`
	}
	body, err := json.Marshal(map[string]any{
		"sender":      address{s.from},
		"to":          []address{{email}},
		"subject":     "Your sign-in code",
		"textContent": "Your sign-in code is " + code + ".",
	})
	if err != nil {
		return httpx.Wrap("encode email payload", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.brevo.com/v3/smtp/email", bytes.NewReader(body))
	if err != nil {
		return httpx.Wrap("build Brevo email request", err)
	}
	req.Header.Set("api-key", s.apiKey)
	req.Header.Set("Content-Type", "application/json")
	resp, err := s.client.Do(req)
	if err != nil {
		return httpx.Wrap("send Brevo email request", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("email delivery through Brevo returned HTTP %d", resp.StatusCode)
	}
	return nil
}
