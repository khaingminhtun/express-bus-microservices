package postgres

import (
	"encoding/json"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/khaingminhtun/express-bus-microservices/pkg/events"
	"github.com/khaingminhtun/express-bus-microservices/services/auth-admin-service/internal/adapters/outbound/postgres/sqlc"
)

func (t *transaction) GateApproved(gateID, ownerID string) error {
	return t.enqueue(events.AuthGateApproved, map[string]string{"gate_id": gateID, "owner_user_id": ownerID})
}

func (t *transaction) StaffRevoked(gateID, userID string, version int64) error {
	return t.enqueue(events.AuthStaffRevoked, map[string]any{"gate_id": gateID, "user_id": userID, "token_version": version})
}

func (t *transaction) enqueue(topic string, payload any) error {
	e, err := events.NewEnvelope(topic, payload)
	if err != nil {
		return err
	}
	body, err := json.Marshal(e)
	if err != nil {
		return err
	}
	return t.q.Enqueue(t.ctx, sqlc.EnqueueParams{
		ID:        pgtype.UUID{Bytes: e.EventID, Valid: true},
		Topic:     topic,
		Payload:   body,
		CreatedAt: timestamp(e.OccurredAt),
	})
}
