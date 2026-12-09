package service

import (
	"context"
	"crypto/rand"
	"strings"
	"time"

	"github.com/khaingminhtun/express-bus-microservices/pkg/httpx"
	"github.com/khaingminhtun/express-bus-microservices/services/auth-admin-service/internal/core/domain"
	"github.com/khaingminhtun/express-bus-microservices/services/auth-admin-service/internal/core/ports"
)

const kycBucket = "kyc-docs"
const presignTTL = 10 * time.Minute

type GateService struct {
	store   ports.Store
	storage ports.Storage
}

func NewGateService(store ports.Store, storage ports.Storage) *GateService {
	return &GateService{store, storage}
}

func (s *GateService) UploadURL(ctx context.Context, actorID, contentType string, size int64) (domain.Upload, error) {
	if contentType == "" {
		return domain.Upload{}, domain.ValidationField("content_type", "Specify the upload content type.")
	}
	if size <= 0 {
		return domain.Upload{}, domain.ValidationField("content_length", "Enter a number greater than zero.")
	}
	err := s.store.WithinTx(ctx, func(tx ports.Tx) error {
		_, err := activeUser(tx, actorID)
		return err
	})
	if err != nil {
		return domain.Upload{}, httpx.Wrap("check KYC upload access", err)
	}
	key := actorID + "/" + rand.Text()
	url, err := s.storage.PresignPutURL(ctx, kycBucket, key, contentType, size, presignTTL)
	if err != nil {
		return domain.Upload{}, httpx.Wrap("presign KYC upload", err)
	}
	return domain.Upload{ObjectKey: key, URL: url}, nil
}

func (s *GateService) Register(ctx context.Context, actorID string, app domain.Application) (domain.Gate, error) {
	owner, object, ok := strings.Cut(app.KYCObjectKey, "/")
	if !ok || owner != actorID || object == "" || strings.ContainsAny(object, "/\\\x00") || object == "." || object == ".." {
		return domain.Gate{}, domain.ErrInvalidKYCKey
	}
	fields := make(map[string]string)
	for field, value := range map[string]string{"name": app.Name, "township": app.Township, "phone": app.Phone} {
		if strings.TrimSpace(value) == "" {
			fields[field] = "This field is required."
		}
	}
	if len(fields) > 0 {
		return domain.Gate{}, domain.Validation(fields)
	}
	var gate domain.Gate
	err := s.store.WithinTx(ctx, func(tx ports.Tx) error {
		user, err := activeUser(tx, actorID)
		if err != nil {
			return err
		}
		if !user.HasRole(domain.Passenger) || user.GateID != "" {
			return domain.ErrForbidden
		}
		gate, err = tx.CreateGate(domain.Gate{Application: app, OwnerID: user.ID, Status: domain.Pending})
		return err
	})
	if err != nil {
		return domain.Gate{}, httpx.Wrap("register gate application", err)
	}
	return gate, nil
}

func requireAdmin(tx ports.Tx, id string) error {
	user, err := activeUser(tx, id)
	if err != nil {
		return err
	}
	if !user.HasRole(domain.SuperAdmin) {
		return domain.ErrForbidden
	}
	return nil
}

func (s *GateService) List(ctx context.Context, actorID string) ([]domain.GateReview, error) {
	var gates []domain.Gate
	err := s.store.WithinTx(ctx, func(tx ports.Tx) error {
		if err := requireAdmin(tx, actorID); err != nil {
			return err
		}
		var err error
		gates, err = tx.ListGates()
		return err
	})
	if err != nil {
		return nil, httpx.Wrap("list gate applications", err)
	}
	reviews := make([]domain.GateReview, 0, len(gates))
	for _, gate := range gates {
		url, err := s.storage.PresignGetURL(ctx, kycBucket, gate.KYCObjectKey, presignTTL)
		if err != nil {
			return nil, httpx.Wrap("presign KYC download", err)
		}
		reviews = append(reviews, domain.GateReview{Gate: gate, ReadURL: url})
	}
	return reviews, nil
}

func (s *GateService) Review(ctx context.Context, actorID, gateID string, decision domain.Decision) error {
	if decision != domain.Approve && decision != domain.Reject {
		return domain.ValidationField("decision", "Choose APPROVE or REJECT.")
	}
	err := s.store.WithinTx(ctx, func(tx ports.Tx) error {
		if err := requireAdmin(tx, actorID); err != nil {
			return err
		}
		gate, err := tx.Gate(gateID)
		if err != nil {
			return err
		}
		if gate.Status != domain.Pending {
			return domain.ErrConflict
		}
		gate.ReviewedBy = actorID
		gate.ReviewedAt = time.Now().UTC()
		gate.Status = domain.Rejected
		if decision == domain.Approve {
			owner, err := tx.User(gate.OwnerID)
			if err != nil {
				return err
			}
			if !owner.Active || !owner.HasRole(domain.Passenger) || owner.GateID != "" {
				return domain.ErrConflict
			}
			owner.AddRole(domain.GateOwner)
			owner.GateID = gate.ID
			if err := tx.SaveUser(owner); err != nil {
				return err
			}
			gate.Status = domain.Approved
			if err := tx.GateApproved(gate.ID, owner.ID); err != nil {
				return err
			}
		}
		if err := tx.SaveGate(gate); err != nil {
			return err
		}
		return tx.Audit(domain.AuditEntry{ActorID: actorID, Action: "GATE_" + string(gate.Status), TargetType: "gate", TargetID: gate.ID})
	})
	return httpx.Wrap("review gate application", err)
}
