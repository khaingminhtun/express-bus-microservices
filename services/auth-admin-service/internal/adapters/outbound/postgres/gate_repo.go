package postgres

import (
	"github.com/khaingminhtun/express-bus-microservices/services/auth-admin-service/internal/adapters/outbound/postgres/sqlc"
	"github.com/khaingminhtun/express-bus-microservices/services/auth-admin-service/internal/core/domain"
)

func mapGate(row sqlc.Gate) domain.Gate {
	return domain.Gate{
		ID:          row.ID.String(),
		OwnerID:     row.OwnerUserID.String(),
		Status:      domain.GateStatus(row.Status),
		ReviewedBy:  row.ReviewedBy.String(),
		ReviewedAt:  row.ReviewedAt.Time.UTC(),
		Application: domain.Application{Name: row.Name, Phone: row.Phone, Township: row.Township, KYCObjectKey: row.KycObjectKey},
	}
}

func (t *transaction) Gate(value string) (domain.Gate, error) {
	key, err := id(value)
	if err != nil {
		return domain.Gate{}, err
	}
	row, err := t.q.Gate(t.ctx, key)
	return mapGate(row), dbError("read gate", err)
}

func (t *transaction) ListGates() ([]domain.Gate, error) {
	rows, err := t.q.ListGates(t.ctx)
	if err != nil {
		return nil, dbError("list gates", err)
	}
	gates := make([]domain.Gate, 0, len(rows))
	for _, row := range rows {
		gates = append(gates, mapGate(row))
	}
	return gates, nil
}

func (t *transaction) CreateGate(g domain.Gate) (domain.Gate, error) {
	owner, err := id(g.OwnerID)
	if err != nil {
		return domain.Gate{}, err
	}
	row, err := t.q.CreateGate(t.ctx, sqlc.CreateGateParams{
		OwnerUserID:  owner,
		Name:         g.Name,
		Township:     g.Township,
		Phone:        g.Phone,
		KycObjectKey: g.KYCObjectKey,
		Status:       string(g.Status),
	})
	return mapGate(row), dbError("insert gate", err)
}

func (t *transaction) SaveGate(g domain.Gate) error {
	key, err := id(g.ID)
	if err != nil {
		return err
	}
	reviewer, err := optionalID(g.ReviewedBy)
	if err != nil {
		return err
	}
	rows, err := t.q.SaveGate(t.ctx, sqlc.SaveGateParams{
		ID:         key,
		Status:     string(g.Status),
		ReviewedBy: reviewer,
		ReviewedAt: timestamp(g.ReviewedAt),
	})
	return updated("update gate", rows, err)
}
