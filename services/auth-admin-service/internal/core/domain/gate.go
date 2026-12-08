package domain

import "time"

type GateStatus string

const (
	Pending   GateStatus = "PENDING"
	Approved  GateStatus = "APPROVED"
	Rejected  GateStatus = "REJECTED"
	Suspended GateStatus = "SUSPENDED"
)

type Decision string

const (
	Approve Decision = "APPROVE"
	Reject  Decision = "REJECT"
)

type Application struct{ Name, Township, Phone, KYCObjectKey string }
type Gate struct {
	Application
	ID, OwnerID, ReviewedBy string
	Status                  GateStatus
	ReviewedAt              time.Time
}
type GateReview struct {
	Gate    Gate
	ReadURL string
}
type Upload struct{ ObjectKey, URL string }
type AuditEntry struct{ ActorID, Action, TargetType, TargetID string }
