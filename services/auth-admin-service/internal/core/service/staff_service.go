package service

import (
	"context"
	"strings"
	"time"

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
	return user.Role == domain.GateOwner && gateID != "" && gateID == user.GateID
}

func (s *StaffService) Create(ctx context.Context, actorID, gateID, rawEmail, name string, role domain.Role) (domain.User, error) {
	email, err := canonicalEmail(rawEmail)
	if err != nil {
		return domain.User{}, err
	}
	name = strings.TrimSpace(name)
	if !staffRole(role) || name == "" {
		return domain.User{}, domain.ErrInvalid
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
		staff, err = tx.CreateUser(domain.User{Email: email, FullName: name, Role: role, GateID: gateID, TokenVersion: 1, Active: true})
		return err
	})
	if err != nil {
		return domain.User{}, err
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
		if !ownsGate(actor, gateID) && actor.Role != domain.SuperAdmin {
			return domain.ErrForbidden
		}
		staff, err := tx.User(userID)
		if err != nil {
			return err
		}
		if gateID == "" || staff.GateID != gateID || !staffRole(staff.Role) {
			return domain.ErrForbidden
		}
		version = staff.TokenVersion
		// A retry after a version-store failure only needs to synchronize again.
		if !staff.Active {
			return nil
		}
		staff.Active = false
		staff.TokenVersion++
		version = staff.TokenVersion
		if err := tx.SaveUser(staff); err != nil {
			return err
		}
		if err := tx.RevokeAllRefresh(userID, time.Now().UTC()); err != nil {
			return err
		}
		if err := tx.Audit(domain.AuditEntry{ActorID: actorID, Action: "STAFF_REVOKED", TargetType: "user", TargetID: userID}); err != nil {
			return err
		}
		return tx.StaffRevoked(gateID, userID, version)
	})
	if err != nil {
		return err
	}
	return s.versions.SyncVersion(ctx, userID, version)
}
