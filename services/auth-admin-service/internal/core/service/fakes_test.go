package service

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/khaingminhtun/express-bus-microservices/pkg/httpx"
	"github.com/khaingminhtun/express-bus-microservices/services/auth-admin-service/internal/core/domain"
	"github.com/khaingminhtun/express-bus-microservices/services/auth-admin-service/internal/core/ports"
)

var errInjected = errors.New("injected failure")

type memoryTx struct {
	users     map[string]domain.User
	gates     map[string]domain.Gate
	tokens    map[string]domain.RefreshToken
	audits    []domain.AuditEntry
	events    []string
	failAudit bool
}
type memoryStore struct {
	mu sync.Mutex
	*memoryTx
}

func newStore() *memoryStore {
	return &memoryStore{memoryTx: &memoryTx{users: map[string]domain.User{}, gates: map[string]domain.Gate{}, tokens: map[string]domain.RefreshToken{}}}
}

func (s *memoryStore) WithinTx(_ context.Context, fn func(ports.Tx) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := *s.memoryTx
	next.users = maps.Clone(next.users)
	next.gates = maps.Clone(next.gates)
	next.tokens = maps.Clone(next.tokens)
	next.audits = slices.Clone(next.audits)
	next.events = slices.Clone(next.events)
	if err := fn(&next); err != nil {
		return err
	}
	s.memoryTx = &next
	return nil
}

func (m *memoryTx) User(id string) (domain.User, error) {
	u, ok := m.users[id]
	if !ok {
		return u, domain.ErrNotFound
	}
	return u, nil
}

func (m *memoryTx) UserByGoogleSubject(subject string) (domain.User, error) {
	for _, u := range m.users {
		if u.GoogleSub == subject {
			return u, nil
		}
	}
	return domain.User{}, domain.ErrNotFound
}

func (m *memoryTx) UserByEmail(email string) (domain.User, error) {
	for _, u := range m.users {
		if u.Email == email {
			return u, nil
		}
	}
	return domain.User{}, domain.ErrNotFound
}

func (m *memoryTx) CreateUser(u domain.User) (domain.User, error) {
	if _, err := m.UserByEmail(u.Email); err == nil {
		return domain.User{}, domain.ErrConflict
	}
	u.ID = fmt.Sprintf("user-%d", len(m.users)+1)
	return u, m.SaveUser(u)
}

func (m *memoryTx) SaveUser(u domain.User) error { m.users[u.ID] = u; return nil }
func (m *memoryTx) Refresh(hash string) (domain.RefreshToken, error) {
	r, ok := m.tokens[hash]
	if !ok {
		return r, domain.ErrNotFound
	}
	return r, nil
}

func (m *memoryTx) CreateRefresh(r domain.RefreshToken) error { m.tokens[r.Hash] = r; return nil }
func (m *memoryTx) RevokeRefresh(hash string, at time.Time) error {
	r, err := m.Refresh(hash)
	if err != nil {
		return err
	}
	r.RevokedAt = at
	m.tokens[hash] = r
	return nil
}

func (m *memoryTx) RevokeAllRefresh(id string, at time.Time) error {
	for hash, r := range m.tokens {
		if r.UserID == id && r.RevokedAt.IsZero() {
			r.RevokedAt = at
			m.tokens[hash] = r
		}
	}
	return nil
}

func (m *memoryTx) DeleteActiveRefresh(id string) error {
	for hash, token := range m.tokens {
		if token.UserID == id && token.RevokedAt.IsZero() {
			delete(m.tokens, hash)
		}
	}
	return nil
}

func (m *memoryTx) HasStaffRevocation(gate, user string, version int64) (bool, error) {
	return slices.Contains(m.events, fmt.Sprintf("staff_revoked:%s:%s:%d", gate, user, version)), nil
}

func (m *memoryTx) CreateGate(g domain.Gate) (domain.Gate, error) {
	g.ID = fmt.Sprintf("gate-%d", len(m.gates)+1)
	return g, m.SaveGate(g)
}

func (m *memoryTx) Gate(id string) (domain.Gate, error) {
	g, ok := m.gates[id]
	if !ok {
		return g, domain.ErrNotFound
	}
	return g, nil
}

func (m *memoryTx) ListGates() ([]domain.Gate, error) {
	return slices.Collect(maps.Values(m.gates)), nil
}

func (m *memoryTx) SaveGate(g domain.Gate) error { m.gates[g.ID] = g; return nil }
func (m *memoryTx) Audit(a domain.AuditEntry) error {
	if m.failAudit {
		return errInjected
	}
	m.audits = append(m.audits, a)
	return nil
}

func (m *memoryTx) GateApproved(gate, owner string) error {
	m.events = append(m.events, "gate_approved:"+gate+":"+owner)
	return nil
}

func (m *memoryTx) StaffRevoked(gate, user string, version int64) error {
	m.events = append(m.events, fmt.Sprintf("staff_revoked:%s:%s:%d", gate, user, version))
	return nil
}

type fakeVersions struct {
	mu     sync.Mutex
	values map[string]int64
	fail   bool
}

func (v *fakeVersions) SyncVersion(_ context.Context, id string, version int64) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.fail {
		return errInjected
	}
	if v.values == nil {
		v.values = map[string]int64{}
	}
	v.values[id] = max(v.values[id], version)
	return nil
}

func mustOK(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func wantError(t *testing.T, err, target error) {
	t.Helper()
	if errors.Is(err, target) {
		return
	}
	var actual, expected *httpx.AppError
	if errors.As(err, &actual) && errors.As(target, &expected) && actual.Code == expected.Code {
		return
	}
	t.Fatalf("got %v, want %v", err, target)
}

func seedUser(t *testing.T, s *memoryStore, email string, role domain.Role, gate string) domain.User {
	t.Helper()
	user := domain.User{Email: email, Roles: []domain.Role{domain.Passenger}, GateID: gate, TokenVersion: 1, Active: true}
	user.AddRole(role)
	u, err := s.CreateUser(user)
	mustOK(t, err)
	return u
}
