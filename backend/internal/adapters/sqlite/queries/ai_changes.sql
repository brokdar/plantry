-- name: CreateAIChange :one
INSERT INTO ai_changes (
    run_id, step_seq, tool, text_key, params_json, run_ids_json, dates_json,
    plate_ids_json, session_ids_json, first_event_id, last_event_id, availability_before_json, light_before_json
)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
RETURNING *;

-- name: GetAIChange :one
SELECT * FROM ai_changes WHERE id = ?;

-- name: ListAIChangesByConversation :many
SELECT c.* FROM ai_changes c
JOIN ai_runs r ON r.id = c.run_id
WHERE r.conversation_id = ?
ORDER BY c.id;

-- name: ListUndoneAIChangesAfter :many
SELECT * FROM ai_changes
WHERE undone_at IS NOT NULL AND first_event_id > ?
ORDER BY id;

-- name: MarkAIChangeUndone :execresult
UPDATE ai_changes SET undone_at = ? WHERE id = ? AND undone_at IS NULL;

-- name: CreateAIChangeUndo :exec
INSERT INTO ai_change_undos (change_id, cells_json, plate_ids_json, session_ids_json, undone_at)
VALUES (?, ?, ?, ?, ?);

-- name: ListAIChangeUndos :many
SELECT * FROM ai_change_undos WHERE change_id = ? ORDER BY id;

-- name: ListAIChangeUndosByConversation :many
SELECT u.* FROM ai_change_undos u
JOIN ai_changes c ON c.id = u.change_id
JOIN ai_runs r ON r.id = c.run_id
WHERE r.conversation_id = ?
ORDER BY u.id;

-- name: ListAIChangeUndosAfter :many
SELECT u.* FROM ai_change_undos u
JOIN ai_changes c ON c.id = u.change_id
WHERE c.first_event_id > ?
ORDER BY u.id;
