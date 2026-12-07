package outbox

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"
)

type fakeRows struct {
	pgx.Rows
	read, closed bool
}

func (r *fakeRows) Next() bool {
	if r.read {
		return false
	}
	r.read = true
	return true
}
func (r *fakeRows) Scan(values ...any) error {
	*values[0].(*string) = "id"
	*values[1].(*string) = "topic"
	*values[2].(*[]byte) = []byte("payload")
	return nil
}
func (r *fakeRows) Close()     { r.closed = true }
func (r *fakeRows) Err() error { return nil }

type fakeTx struct {
	pgx.Tx
	rows          fakeRows
	query, update string
	args          []any
	committed     chan struct{}
}

func (tx *fakeTx) Query(_ context.Context, q string, _ ...any) (pgx.Rows, error) {
	tx.query = q
	return &tx.rows, nil
}
func (tx *fakeTx) Exec(_ context.Context, q string, args ...any) (pgconn.CommandTag, error) {
	if !tx.rows.closed {
		return pgconn.CommandTag{}, errors.New("cursor open")
	}
	tx.update = q
	tx.args = args
	return pgconn.CommandTag{}, nil
}
func (tx *fakeTx) Commit(context.Context) error   { close(tx.committed); return nil }
func (tx *fakeTx) Rollback(context.Context) error { return nil }

type fakePublisher struct {
	msg *nats.Msg
	err error
}

func (p *fakePublisher) PublishMsg(_ context.Context, msg *nats.Msg, _ ...jetstream.PublishOpt) (*jetstream.PubAck, error) {
	p.msg = msg
	return nil, p.err
}

type fakeDB struct {
	tx    *fakeTx
	began chan struct{}
}

func (db fakeDB) Begin(context.Context) (pgx.Tx, error) { db.began <- struct{}{}; return db.tx, nil }

func TestRelay(t *testing.T) {
	for _, tc := range []struct {
		name    string
		failure error
		update  string
		args    []any
	}{
		{"ack", nil, "UPDATE outbox_events SET published_at = NOW(), last_error = NULL WHERE id = $1", []any{"id"}},
		{"publish failure", errors.New("offline"), "UPDATE outbox_events SET retry_count = retry_count + 1, last_error = $2 WHERE id = $1", []any{"id", "offline"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tx := &fakeTx{committed: make(chan struct{})}
			pub := &fakePublisher{err: tc.failure}
			db := fakeDB{tx, make(chan struct{}, 1)}
			w := New(db, pub, nil)
			ctx, cancel := context.WithCancel(t.Context())
			done := make(chan struct{})
			go func() { w.Run(ctx); close(done) }()
			select {
			case <-db.began:
			case <-time.After(time.Second):
				t.Fatal("no poll")
			}
			select {
			case <-tx.committed:
			case <-time.After(time.Second):
				t.Fatal("poll did not commit")
			}
			cancel()
			select {
			case <-done:
			case <-time.After(time.Second):
				t.Fatal("worker failed to stop")
			}
			if tx.query != pending || tx.update != tc.update || !reflect.DeepEqual(tx.args, tc.args) {
				t.Fatalf("unexpected transaction: %s, %s %v", tx.query, tx.update, tx.args)
			}
			if pub.msg == nil || pub.msg.Header.Get("Nats-Msg-Id") != "id" || pub.msg.Subject != "topic" || string(pub.msg.Data) != "payload" {
				t.Fatalf("unexpected message: %+v", pub.msg)
			}
		})
	}
}
