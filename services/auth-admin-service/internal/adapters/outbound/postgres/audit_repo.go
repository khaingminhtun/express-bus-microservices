package postgres

import (
	"github.com/khaingminhtun/express-bus-microservices/services/auth-admin-service/internal/adapters/outbound/postgres/sqlc"
	"github.com/khaingminhtun/express-bus-microservices/services/auth-admin-service/internal/core/domain"
)

func (t *transaction) Audit(a domain.AuditEntry) error {
	actor, err := optionalID(a.ActorID)
	if err != nil {
		return err
	}
	target, err := optionalID(a.TargetID)
	if err != nil {
		return err
	}
	return dbError("insert auth audit log", t.q.Audit(t.ctx, sqlc.AuditParams{ActorID: actor, TargetID: target, Action: a.Action, TargetType: a.TargetType}))
}
