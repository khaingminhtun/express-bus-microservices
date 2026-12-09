package domain

import "time"

type AccessClaims struct {
	Subject             string
	Roles               []Role
	GateID              string
	TokenVersion        int64
	IssuedAt, ExpiresAt time.Time
}

type RefreshToken struct {
	Hash, UserID         string
	ExpiresAt, RevokedAt time.Time
}
type Session struct{ AccessToken, RefreshToken string }

type Login struct {
	Session
	IsNewUser        bool
	Roles            []Role
	ProfileCompleted bool
}
