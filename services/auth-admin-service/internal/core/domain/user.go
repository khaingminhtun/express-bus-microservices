package domain

import (
	"slices"
	"time"
)

type Role string

const (
	Passenger   Role = "PASSENGER"
	GateOwner   Role = "GATE_OWNER"
	GateOfficer Role = "GATE_OFFICER"
	Driver      Role = "DRIVER"
	SuperAdmin  Role = "SUPER_ADMIN"
)

type User struct {
	ID, Email, FullName, GateID, GoogleSub string
	Phone, AvatarObjectKey                 string
	Roles                                  []Role
	CreatedAt                              time.Time
	Active                                 bool
	TokenVersion                           int64
}

func (u User) HasRole(role Role) bool { return slices.Contains(u.Roles, role) }

func (u *User) AddRole(role Role) {
	if !u.HasRole(role) {
		u.Roles = append(slices.Clone(u.Roles), role)
	}
}

func (u User) ProfileCompleted() bool { return u.FullName != "" && u.Phone != "" }

type Profile struct {
	User
	AvatarURL string
}

type ProfileUpdate struct {
	FullName, Phone, AvatarObjectKey *string
}

type GoogleIdentity struct {
	Subject, Email, FullName string
	EmailVerified            bool
}
