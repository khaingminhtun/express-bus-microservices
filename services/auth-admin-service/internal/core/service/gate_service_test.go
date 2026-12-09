package service

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/khaingminhtun/express-bus-microservices/services/auth-admin-service/internal/core/domain"
)

type fakeStorage struct {
	put, get    string
	size        int64
	contentType string
}

func (s *fakeStorage) PresignPutURL(_ context.Context, bucket, key, contentType string, size int64, _ time.Duration) (string, error) {
	s.put = bucket + "/" + key
	s.size = size
	s.contentType = contentType
	return "upload", nil
}

func (s *fakeStorage) PresignGetURL(_ context.Context, bucket, key string, _ time.Duration) (string, error) {
	s.get = bucket + "/" + key
	return "download", nil
}

func TestGateReview(t *testing.T) {
	for _, decision := range []domain.Decision{domain.Approve, domain.Reject} {
		t.Run(string(decision), func(t *testing.T) {
			ctx := t.Context()
			store := newStore()
			storage := &fakeStorage{}
			s := NewGateService(store, storage)
			owner := seedUser(t, store, "owner@b.org", domain.Passenger, "")
			admin := seedUser(t, store, "admin@b.org", domain.SuperAdmin, "")
			upload, err := s.UploadURL(ctx, owner.ID, "application/pdf", 512)
			mustOK(t, err)
			if storage.put != "kyc-docs/"+upload.ObjectKey || storage.contentType != "application/pdf" || storage.size != 512 || upload.URL != "upload" {
				t.Fatal("incorrect presigned upload")
			}
			app := domain.Application{Name: "Gate", Township: "Township", Phone: "123", KYCObjectKey: admin.ID + "/doc"}
			_, err = s.Register(ctx, owner.ID, app)
			wantError(t, err, domain.ErrInvalidKYCKey)
			app.KYCObjectKey = upload.ObjectKey
			gate, err := s.Register(ctx, owner.ID, app)
			mustOK(t, err)
			if gate.Status != domain.Pending || gate.OwnerID != owner.ID {
				t.Fatal("incorrect pending gate")
			}
			_, err = s.List(ctx, owner.ID)
			wantError(t, err, domain.ErrForbidden)
			reviews, err := s.List(ctx, admin.ID)
			mustOK(t, err)
			if len(reviews) != 1 || reviews[0].Gate.ID != gate.ID || reviews[0].ReadURL != "download" || storage.get != storage.put {
				t.Fatal("incorrect KYC review")
			}
			wantError(t, s.Review(ctx, owner.ID, gate.ID, decision), domain.ErrForbidden)
			wantError(t, s.Review(ctx, admin.ID, gate.ID, "UNKNOWN"), domain.Validation(nil))
			store.failAudit = true
			wantError(t, s.Review(ctx, admin.ID, gate.ID, decision), errInjected)
			if store.gates[gate.ID].Status != domain.Pending || !reflect.DeepEqual(store.users[owner.ID], owner) || len(store.events) != 0 {
				t.Fatal("partial review committed")
			}
			store.failAudit = false
			mustOK(t, s.Review(ctx, admin.ID, gate.ID, decision))
			reviewed := store.gates[gate.ID]
			if reviewed.ReviewedBy != admin.ID || reviewed.ReviewedAt.IsZero() || len(store.audits) != 1 || store.audits[0].TargetID != gate.ID {
				t.Fatal("review metadata missing")
			}
			if decision == domain.Approve {
				if reviewed.Status != domain.Approved || !store.users[owner.ID].HasRole(domain.GateOwner) || !store.users[owner.ID].HasRole(domain.Passenger) || store.users[owner.ID].GateID != gate.ID || len(store.events) != 1 || store.events[0] != "gate_approved:"+gate.ID+":"+owner.ID {
					t.Fatal("incomplete approval")
				}
			} else if reviewed.Status != domain.Rejected || !reflect.DeepEqual(store.users[owner.ID], owner) || len(store.events) != 0 {
				t.Fatal("incorrect rejection")
			}
			wantError(t, s.Review(ctx, admin.ID, gate.ID, decision), domain.ErrConflict)
		})
	}
}
