package service

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/khaingminhtun/express-bus-microservices/pkg/httpx"
	"github.com/khaingminhtun/express-bus-microservices/services/auth-admin-service/internal/core/domain"
	"github.com/khaingminhtun/express-bus-microservices/services/auth-admin-service/internal/core/ports"
)

type StaffService struct {
	store    ports.Store
	versions ports.Versions
}

func NewStaffService(store ports.Store, versions ports.Versions) *StaffService {
	return &StaffService{store, versions}
}

func staffRole(role domain.Role) bool { return role == domain.GateOfficer || role == domain.Driver }
func ownsGate(user domain.User, gateID string) bool {
	return user.HasRole(domain.GateOwner) && gateID != "" && gateID == user.GateID
}

func (s *StaffService) Create(ctx context.Context, actorID, gateID, rawEmail, name, rawPhone string, role domain.Role) (domain.User, error) {
	email, err := canonicalEmail(rawEmail)
	if err != nil {
		return domain.User{}, err
	}
	name = strings.TrimSpace(name)
	phone, err := normalizePhone(rawPhone)
	if err != nil {
		return domain.User{}, err
	}
	fields := make(map[string]string)
	if phone == "" {
		fields["phone"] = "This field is required."
	}
	if name == "" {
		fields["full_name"] = "This field is required."
	}
	if !staffRole(role) {
		fields["role"] = "Choose DRIVER or GATE_OFFICER."
	}
	if len(fields) > 0 {
		return domain.User{}, domain.Validation(fields)
	}
	var staff domain.User
	err = s.store.WithinTx(ctx, func(tx ports.Tx) error {
		actor, err := activeUser(tx, actorID)
		if err != nil {
			return err
		}
		if !ownsGate(actor, gateID) {
			return domain.ErrForbidden
		}
		staff, err = tx.UserByEmail(email)
		if errors.Is(err, domain.ErrNotFound) {
			staff, err = tx.CreateUser(domain.User{
				Email: email, FullName: name, Phone: phone, Roles: []domain.Role{domain.Passenger, role},
				GateID: gateID, TokenVersion: 1, Active: true,
			})
			return err
		}
		if err != nil {
			return err
		}
		if staff.GateID != "" && staff.GateID != gateID {
			return domain.ErrStaffGateConflict
		}
		if !staff.Active || staff.HasRole(domain.GateOwner) {
			return domain.ErrConflict
		}
		nameBefore, phoneBefore := staff.FullName, staff.Phone
		fillProfile(&staff, name, phone)
		if staff.GateID == gateID && staff.HasRole(role) && staff.FullName == nameBefore && staff.Phone == phoneBefore {
			// A repeated assignment can repair a failed Redis sync.
			return nil
		}
		staff.GateID = gateID
		staff.AddRole(role)
		staff.TokenVersion++
		return tx.SaveUser(staff)
	})
	if err != nil {
		return domain.User{}, httpx.Wrap("assign gate staff", err)
	}
	if err := s.versions.SyncVersion(ctx, staff.ID, staff.TokenVersion); err != nil {
		return domain.User{}, httpx.Wrap("synchronize staff token version", err)
	}
	return staff, nil
}

func (s *StaffService) Revoke(ctx context.Context, actorID, gateID, userID string) error {
	var version int64
	err := s.store.WithinTx(ctx, func(tx ports.Tx) error {
		actor, err := activeUser(tx, actorID)
		if err != nil {
			return err
		}
		if !ownsGate(actor, gateID) && !actor.HasRole(domain.SuperAdmin) {
			return domain.ErrForbidden
		}
		staff, err := tx.User(userID)
		if err != nil {
			return err
		}
		version = staff.TokenVersion
		if gateID == "" || staff.GateID != gateID || (!staff.HasRole(domain.Driver) && !staff.HasRole(domain.GateOfficer)) {
			if gateID != "" && staff.GateID == "" {
				// The same gate can retry Redis synchronization after a committed revocation.
				revoked, err := tx.HasStaffRevocation(gateID, staff.ID, version)
				if err != nil || revoked {
					return err
				}
			}
			return domain.ErrForbidden
		}
		staff.Roles = slices.DeleteFunc(slices.Clone(staff.Roles), staffRole)
		staff.GateID = ""
		staff.TokenVersion++
		version = staff.TokenVersion
		if err := tx.SaveUser(staff); err != nil {
			return err
		}
		if err := tx.DeleteActiveRefresh(userID); err != nil {
			return err
		}
		if err := tx.Audit(domain.AuditEntry{ActorID: actorID, Action: "STAFF_REVOKED", TargetType: "user", TargetID: userID}); err != nil {
			return err
		}
		return tx.StaffRevoked(gateID, userID, version)
	})
	if err != nil {
		return httpx.Wrap("revoke gate staff", err)
	}
	return httpx.Wrap("synchronize staff token version", s.versions.SyncVersion(ctx, userID, version))
}
