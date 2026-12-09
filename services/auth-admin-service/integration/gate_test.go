package integration_test

import (
	"encoding/json"
	"github.com/khaingminhtun/express-bus-microservices/pkg/events"
	"github.com/stretchr/testify/require"
	"strings"
	"testing"
)

func (f *fixture) admin(t *testing.T) session {
	t.Helper()
	email := address()
	_, err := f.db.Exec(t.Context(), "INSERT INTO users (email,full_name,roles) VALUES ($1,'Test Admin',ARRAY['PASSENGER','SUPER_ADMIN'])", email)
	require.NoError(t, err)
	return f.login(t, email)
}

func (f *fixture) register(t *testing.T, owner session) string {
	t.Helper()
	id := f.me(t, owner).ID
	body := fields{"name": "Test gate", "township": "Yangon", "phone": "0912345678", "kyc_object_key": id + "/document"}
	var gate struct{ ID, Status string }
	require.NoError(t, json.Unmarshal(f.request(t, "POST", "/gates", owner.Access, body, 201), &gate))
	require.NotEmpty(t, gate.ID)
	require.Equal(t, "PENDING", gate.Status)
	return gate.ID
}

func (f *fixture) review(t *testing.T, admin session, gate, decision string, status int) {
	t.Helper()
	var code []string
	if status == 500 {
		code = []string{"INTERNAL_ERROR"}
	}
	f.request(t, "POST", "/admin/gates/"+gate+"/approve", admin.Access, fields{"decision": decision}, status, code...)
}

func TestGateDecisions(t *testing.T) {
	f := setup(t)
	admin := f.admin(t)
	adminID := f.me(t, admin).ID

	for _, decision := range []string{"APPROVE", "REJECT"} {
		t.Run(decision, func(t *testing.T) {
			owner := f.login(t, address())
			ownerID := f.me(t, owner).ID
			gate := f.register(t, owner)
			check := func(status string, roles []string, ownerGate, reviewer string, audits, outbox int) {
				t.Helper()
				var gotStatus, gotGate string
				var gotReviewer string
				var gotRoles []string
				var reviewed bool
				require.NoError(t, f.db.QueryRow(t.Context(), `SELECT g.status,u.roles,coalesce(u.gate_id::text,''),coalesce(g.reviewed_by::text,''),g.reviewed_at IS NOT NULL
FROM gates g JOIN users u ON u.id=g.owner_user_id WHERE g.id=$1 AND u.id=$2`, gate, ownerID).Scan(&gotStatus, &gotRoles, &gotGate, &gotReviewer, &reviewed))
				require.Equal(t, status, gotStatus)
				require.Equal(t, roles, gotRoles)
				require.Equal(t, ownerGate, gotGate)
				require.Equal(t, reviewer, gotReviewer)
				require.Equal(t, reviewer != "", reviewed)
				var count, matching int
				require.NoError(t, f.db.QueryRow(t.Context(), `SELECT count(*),count(*) FILTER (WHERE actor_id=$2 AND action=$3 AND target_type='gate') FROM auth_audit_logs WHERE target_id=$1`, gate, adminID, "GATE_"+status).Scan(&count, &matching))
				require.Equal(t, audits, count)
				require.Equal(t, audits, matching)
				require.NoError(t, f.db.QueryRow(t.Context(), `SELECT count(*),count(*) FILTER (WHERE topic=$2 AND payload->'payload'->>'owner_user_id'=$3) FROM outbox_events WHERE payload->'payload'->>'gate_id'=$1`, gate, events.AuthGateApproved, ownerID).Scan(&count, &matching))
				require.Equal(t, outbox, count)
				require.Equal(t, outbox, matching)
			}
			if decision == "APPROVE" {
				// The audit insert is the final write, after promotion, outbox and gate update.
				_, err := f.db.Exec(t.Context(), "ALTER TABLE auth_audit_logs ADD CONSTRAINT fail_review CHECK (action <> 'GATE_APPROVED')")
				require.NoError(t, err)
				f.review(t, admin, gate, decision, 500)
				require.Contains(t, f.logs.String(), `"sqlstate":"23514"`)
				require.Contains(t, f.logs.String(), "insert auth audit log")
				require.NotContains(t, f.logs.String(), "fail_review")
				require.Equal(t, 1, strings.Count(f.logs.String(), `"level":"ERROR"`))
				check("PENDING", []string{"PASSENGER"}, "", "", 0, 0)
				_, err = f.db.Exec(t.Context(), "ALTER TABLE auth_audit_logs DROP CONSTRAINT fail_review")
				require.NoError(t, err)
				f.review(t, admin, gate, decision, 200)
				check("APPROVED", []string{"PASSENGER", "GATE_OWNER"}, gate, adminID, 1, 1)
			} else {
				f.review(t, admin, gate, decision, 200)
				check("REJECTED", []string{"PASSENGER"}, "", adminID, 1, 0)
			}
		})
	}
}
