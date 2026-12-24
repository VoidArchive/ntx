-- +goose Up
-- The last outcome of every scheduled sync step, read by GET /health/sync.
-- since is when the step was first known: runs scheduled before it were not missed.
-- last_error is kept after a later success; it can hold feed detail and is never served.
CREATE TABLE sync_steps (
    name TEXT PRIMARY KEY,
    since TIMESTAMP NOT NULL,
    last_start TIMESTAMP,
    last_success TIMESTAMP,
    last_error_at TIMESTAMP,
    last_error TEXT
);

-- +goose Down
DROP TABLE sync_steps;
