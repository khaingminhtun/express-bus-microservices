package service

import (
	"testing"

	"github.com/khaingminhtun/express-bus-microservices/services/auth-admin-service/internal/core/domain"
)

func TestStaffScopeAndRevocation(t *testing.T) {
	for _, role := range []domain.Role{domain.GateOfficer, domain.Driver} {
		t.Run(string(role), func(t *testing.T) {
			ctx := t.Context()
			store := newStore()
			versions := &fakeVersions{}
			s := NewStaffService(store, versions)
			owner := seedUser(t, store, "owner@b.org", domain.GateOwner, "gate")
			admin := seedUser(t, store, "admin@b.org", domain.SuperAdmin, "")
			_, err := s.Create(ctx, owner.ID, "other", "staff@b.org", "Staff", role)
			wantError(t, err, domain.ErrForbidden)
			_, err = s.Create(ctx, owner.ID, "gate", "staff@b.org", "Staff", domain.SuperAdmin)
			wantError(t, err, domain.ErrInvalid)
			staff, err := s.Create(ctx, owner.ID, "gate", "staff@b.org", "Staff", role)
			mustOK(t, err)
			if staff.Role != role || !staff.Active || staff.GateID != "gate" {
				t.Fatal("incorrect staff membership")
			}
			mustOK(t, store.CreateRefresh(domain.RefreshToken{Hash: "staff-token", UserID: staff.ID}))
			wantError(t, s.Revoke(ctx, admin.ID, "other", staff.ID), domain.ErrForbidden)
			wantError(t, s.Revoke(ctx, staff.ID, "gate", staff.ID), domain.ErrForbidden)
			wantError(t, s.Revoke(ctx, admin.ID, "gate", owner.ID), domain.ErrForbidden)
			actor := owner.ID
			if role == domain.Driver {
				actor = admin.ID
			}
			store.failAudit = true
			wantError(t, s.Revoke(ctx, actor, "gate", staff.ID), errInjected)
			if !store.users[staff.ID].Active || !store.tokens["staff-token"].RevokedAt.IsZero() || len(versions.values) != 0 {
				t.Fatal("partial revocation")
			}
			store.failAudit = false
			versions.fail = true
			wantError(t, s.Revoke(ctx, actor, "gate", staff.ID), errInjected)
			if store.users[staff.ID].Active || store.tokens["staff-token"].RevokedAt.IsZero() {
				t.Fatal("revocation did not commit")
			}
			versions.fail = false
			mustOK(t, s.Revoke(ctx, actor, "gate", staff.ID))
			if versions.values[staff.ID] != 2 || store.users[staff.ID].TokenVersion != 2 || len(store.audits) != 1 || len(store.events) != 1 || store.events[0] != "staff_revoked:gate:"+staff.ID+":2" {
				t.Fatal("retry did not synchronize committed revocation")
			}
		})
	}
}
