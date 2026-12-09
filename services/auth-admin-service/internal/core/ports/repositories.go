package ports

import (
	"context"
	"time"

	"github.com/khaingminhtun/express-bus-microservices/services/auth-admin-service/internal/core/domain"
)

// Store commits the callback's writes together. An error rolls them all back.
// Reads used for a decision must be serialized with competing writes, including
// concurrent first logins and refresh rotations for the same identity.
type Store interface {
	WithinTx(context.Context, func(Tx) error) error
}

// Tx is bound to the callback context and lifetime. Missing rows return
// domain.ErrNotFound. Duplicate emails, phones, and Google subjects return a public conflict code.
type Tx interface {
	User(id string) (domain.User, error)
	UserByGoogleSubject(subject string) (domain.User, error)
	UserByEmail(email string) (domain.User, error)
	CreateUser(domain.User) (domain.User, error)
	SaveUser(domain.User) error
	Refresh(hash string) (domain.RefreshToken, error)
	CreateRefresh(domain.RefreshToken) error
	RevokeRefresh(hash string, at time.Time) error
	RevokeAllRefresh(userID string, at time.Time) error
	DeleteActiveRefresh(userID string) error
	CreateGate(domain.Gate) (domain.Gate, error)
	Gate(id string) (domain.Gate, error)
	ListGates() ([]domain.Gate, error)
	SaveGate(domain.Gate) error
	Audit(domain.AuditEntry) error
	// These methods enqueue outbox events within this transaction.
	GateApproved(gateID, ownerID string) error
	StaffRevoked(gateID, userID string, version int64) error
	HasStaffRevocation(gateID, userID string, version int64) (bool, error)
}
