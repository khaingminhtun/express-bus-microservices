package domain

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
	Role                                   Role
	Active                                 bool
	TokenVersion                           int64
}

type GoogleIdentity struct {
	Subject, Email, FullName string
	EmailVerified            bool
}
