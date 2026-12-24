-- name: AddSyncStep :exec
INSERT INTO sync_steps (name, since) VALUES (?, ?)
ON CONFLICT(name) DO NOTHING;

-- name: RecordSyncStart :exec
UPDATE sync_steps SET last_start = ? WHERE name = ?;

-- name: RecordSyncSuccess :exec
UPDATE sync_steps SET last_success = ? WHERE name = ?;

-- name: RecordSyncError :exec
UPDATE sync_steps SET last_error_at = ?, last_error = ? WHERE name = ?;

-- name: ListSyncSteps :many
SELECT * FROM sync_steps;
