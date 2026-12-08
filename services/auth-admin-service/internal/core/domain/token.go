package domain

import "time"

type AccessClaims struct {
	Subject             string
	Role                Role
	TokenVersion        int64
	IssuedAt, ExpiresAt time.Time
}

type RefreshToken struct {
	Hash, UserID         string
	ExpiresAt, RevokedAt time.Time
}
type Session struct{ AccessToken, RefreshToken string }
