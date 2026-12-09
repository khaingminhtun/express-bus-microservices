package postgres

import (
	"encoding/json"
	"strconv"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/khaingminhtun/express-bus-microservices/pkg/events"
	"github.com/khaingminhtun/express-bus-microservices/pkg/httpx"
	"github.com/khaingminhtun/express-bus-microservices/services/auth-admin-service/internal/adapters/outbound/postgres/sqlc"
)

func (t *transaction) GateApproved(gateID, ownerID string) error {
	return t.enqueue(events.AuthGateApproved, map[string]string{"gate_id": gateID, "owner_user_id": ownerID})
}

func (t *transaction) StaffRevoked(gateID, userID string, version int64) error {
	return t.enqueue(events.AuthStaffRevoked, map[string]any{"gate_id": gateID, "user_id": userID, "token_version": version})
}

func (t *transaction) HasStaffRevocation(gateID, userID string, version int64) (bool, error) {
	exists, err := t.q.HasStaffRevocation(t.ctx, sqlc.HasStaffRevocationParams{
		Topic: events.AuthStaffRevoked, GateID: gateID, UserID: userID, TokenVersion: strconv.FormatInt(version, 10),
	})
	return exists, dbError("check staff revocation event", err)
}

func (t *transaction) enqueue(topic string, payload any) error {
	e, err := events.NewEnvelope(topic, payload)
	if err != nil {
		return httpx.Wrap("build auth event envelope", err)
	}
	body, err := json.Marshal(e)
	if err != nil {
		return httpx.Wrap("encode auth event envelope", err)
	}
	return dbError("enqueue auth outbox event", t.q.Enqueue(t.ctx, sqlc.EnqueueParams{
		ID:        pgtype.UUID{Bytes: e.EventID, Valid: true},
		Topic:     topic,
		Payload:   body,
		CreatedAt: timestamp(e.OccurredAt),
	}))
}
