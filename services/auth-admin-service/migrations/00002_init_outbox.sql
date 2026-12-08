-- +goose Up
CREATE TABLE outbox_events (
    id UUID PRIMARY KEY DEFAULT uuidv7(),
    topic TEXT NOT NULL,
    payload JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    published_at TIMESTAMPTZ,
    retry_count INT NOT NULL DEFAULT 0,
    last_error TEXT
);

CREATE INDEX outbox_events_unpublished_created_at_idx
    ON outbox_events (created_at ASC)
    WHERE published_at IS NULL;

-- +goose Down
DROP TABLE outbox_events;
