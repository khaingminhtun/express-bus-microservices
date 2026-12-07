package outbox

import (
	"context"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"
)

const pending = `SELECT id, topic, payload FROM outbox_events WHERE published_at IS NULL ORDER BY created_at ASC LIMIT 50 FOR UPDATE SKIP LOCKED`

type database interface {
	Begin(context.Context) (pgx.Tx, error)
}
type publisher interface {
	PublishMsg(context.Context, *nats.Msg, ...jetstream.PublishOpt) (*jetstream.PubAck, error)
}

type Worker struct {
	db  database
	js  publisher
	log *slog.Logger
}

func New(db database, js publisher, logger *slog.Logger) *Worker {
	if logger == nil {
		logger = slog.Default()
	}
	return &Worker{db, js, logger}
}

// Run polls immediately and then every 500ms until ctx is canceled.
func (w *Worker) Run(ctx context.Context) {
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	for ctx.Err() == nil {
		if err := pgx.BeginFunc(ctx, w.db, func(tx pgx.Tx) error { return w.relay(ctx, tx) }); err != nil && ctx.Err() == nil {
			w.log.ErrorContext(ctx, "outbox poll failed", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

type event struct {
	id, topic string
	payload   []byte
}

func (w *Worker) relay(ctx context.Context, tx pgx.Tx) error {
	rows, err := tx.Query(ctx, pending)
	if err != nil {
		return err
	}
	// Drain and close the cursor before issuing updates on this connection.
	batch, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (event, error) {
		var e event
		err := r.Scan(&e.id, &e.topic, &e.payload)
		return e, err
	})
	if err != nil {
		return err
	}
	for _, e := range batch {
		msg := nats.NewMsg(e.topic)
		msg.Data = e.payload
		msg.Header.Set("Nats-Msg-Id", e.id)
		publishCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		_, publishErr := w.js.PublishMsg(publishCtx, msg)
		cancel()
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if publishErr != nil {
			w.log.WarnContext(ctx, "outbox publish failed", "event_id", e.id, "error", publishErr)
			_, err = tx.Exec(ctx, "UPDATE outbox_events SET retry_count = retry_count + 1, last_error = $2 WHERE id = $1", e.id, publishErr.Error())
		} else {
			_, err = tx.Exec(ctx, "UPDATE outbox_events SET published_at = NOW(), last_error = NULL WHERE id = $1", e.id)
		}
		if err != nil {
			return err
		}
	}
	return nil
}
