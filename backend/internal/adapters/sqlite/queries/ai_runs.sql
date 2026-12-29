-- name: CreateAIRun :one
INSERT INTO ai_runs (kind, started_at, prompt_version, window_start, window_end, instruction, conversation_id, request_id,
    chooser, scope_json, app_version)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
RETURNING id;

-- name: FinishAIRun :execresult
-- prompt_hash resolves to NULL when the hash is not in ai_prompts, so a failed
-- UpsertPrompt never makes this UPDATE fail and leave the run 'running'.
UPDATE ai_runs SET
    status             = ?,
    finished_at        = ?,
    provider           = ?,
    model              = ?,
    prompt_hash        = (SELECT hash FROM ai_prompts WHERE hash = ?),
    iterations         = ?,
    input_tokens       = ?,
    output_tokens      = ?,
    cache_read_tokens  = ?,
    cache_write_tokens = ?,
    web_search_requests = ?,
    reasoning_tokens   = ?,
    duration_ms        = ?,
    error_key          = ?,
    repair_attempts    = ?,
    violations_json    = ?,
    score_json         = ?,
    notes              = ?,
    container_id       = ?,
    cost_usd           = ?,
    scope_json         = COALESCE(sqlc.narg(scope_json), scope_json)
WHERE id = sqlc.arg(id);

-- name: CreateAIRunStep :exec
INSERT INTO ai_run_steps (run_id, seq, type, name, args_json, result_json, is_error, duration_ms, input_tokens, output_tokens,
    request_json, response_json, stop_reason, web_search_requests,
    started_at, ttft_ms, cache_read_tokens, cache_write_tokens, reasoning_tokens, thinking_chars, served_model, provider_request_id,
    caller, caller_tool_id)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: UpdateAIRunStepResult :exec
UPDATE ai_run_steps SET result_json = ?, is_error = ?, duration_ms = ? WHERE run_id = ? AND seq = ?;

-- name: UpsertAIPrompt :exec
INSERT INTO ai_prompts (hash, text) VALUES (?, ?)
ON CONFLICT(hash) DO NOTHING;

-- name: UpsertAIToolSchema :exec
INSERT INTO ai_tool_schemas (hash, json) VALUES (?, ?)
ON CONFLICT(hash) DO NOTHING;

-- name: PruneAIRunSteps :execresult
-- Deletes up to 500 steps of runs started before the cutoff; the runs,
-- prompts and tool schemas stay. The repo repeats it until nothing is left,
-- so no single statement holds the write lock for long.
DELETE FROM ai_run_steps
WHERE id IN (
    SELECT s.id FROM ai_run_steps s
    JOIN ai_runs r ON r.id = s.run_id
    WHERE r.started_at < sqlc.arg(before)
    LIMIT 500
);

-- name: FailInterruptedAIRuns :execrows
-- At startup no run is running: a row still 'running' was cut off by a stop.
UPDATE ai_runs SET status = 'error', error_key = 'error.server', finished_at = sqlc.arg(finished_at)
WHERE status = 'running';

-- name: GetPlanRun :one
-- A generation run as GET /api/plan/runs/{id} shows it (B6).
SELECT id, kind, status, chooser, notes, error_key, scope_json, violations_json, score_json, window_start, window_end
FROM ai_runs WHERE id = ? AND kind IN ('generate', 'regenerate');

-- name: GetWeekNoteRun :one
-- The run whose notes the week starting on window_start shows: it planned the
-- week or its empty meals, and meals it wrote are still on the plan (an undone
-- run has none). The latest first; one that only filled empty meals, without a
-- wish, comes after the runs that planned the whole week.
SELECT r.id, r.finished_at, r.notes, CAST(COALESCE(json_extract(r.scope_json, '$.wish_lines'), 0) AS INTEGER) AS wish_lines
FROM ai_runs r
WHERE r.id IN (SELECT p.ai_run_id FROM plates p WHERE p.date BETWEEN sqlc.arg(from_date) AND sqlc.arg(to_date))
  AND r.window_start = sqlc.arg(window_start)
  AND r.kind IN ('generate', 'regenerate') AND r.status IN ('ok', 'partial')
  AND json_extract(r.scope_json, '$.kind') IN ('window', 'empty_cells')
ORDER BY (json_extract(r.scope_json, '$.kind') = 'window' OR TRIM(COALESCE(r.instruction, '')) <> '') DESC, r.id DESC
LIMIT 1;

-- name: CountPlanRunRows :one
-- What a generation run wrote that still exists (B6). A recipe made without
-- heat (planning.NoHeat: "needs no cooking", else a cooking time of 0) makes
-- no cook day, as on the board.
SELECT
    (SELECT COUNT(*) FROM plates p WHERE p.ai_run_id = sqlc.arg(id)) AS plates,
    (SELECT COUNT(*) FROM cook_sessions s WHERE s.ai_run_id = sqlc.arg(id)) AS sessions,
    (SELECT COUNT(DISTINCT s.cook_date) FROM cook_sessions s JOIN foods f ON f.id = s.food_id
     WHERE s.ai_run_id = sqlc.arg(id)
       AND NOT (f.kind = 'composed' AND COALESCE(f.no_cook, f.cook_minutes = 0, 0) = 1)) AS cook_days;

-- name: SpendAIRuns :one
-- The summed cost_usd of the runs started in [from_ts, to_ts) whose kind is
-- in kinds; all kinds when all_kinds is 1. Unpriced runs add nothing.
SELECT CAST(COALESCE(SUM(cost_usd), 0) AS REAL) AS usd
FROM ai_runs
WHERE started_at >= sqlc.arg(from_ts) AND started_at < sqlc.arg(to_ts)
  AND (CAST(sqlc.arg(all_kinds) AS INTEGER) = 1 OR kind IN (sqlc.slice(kinds)));

-- name: ListAIRuns :many
-- Runs newest first (by id), optionally filtered by kind, a started_at range
-- [from_ts, to_ts) and a cursor (ids below before_id). lim -1 lists all.
SELECT id, kind, started_at, finished_at, status, provider, model, prompt_version, chooser,
       input_tokens, output_tokens, cache_read_tokens, cache_write_tokens, web_search_requests,
       reasoning_tokens, duration_ms,
       score_json, violations_json, outcome
FROM ai_runs
WHERE (CAST(sqlc.narg(kind) AS TEXT) IS NULL OR kind = sqlc.narg(kind))
  AND (CAST(sqlc.narg(from_ts) AS TEXT) IS NULL OR started_at >= sqlc.narg(from_ts))
  AND (CAST(sqlc.narg(to_ts) AS TEXT) IS NULL OR started_at < sqlc.narg(to_ts))
  AND (CAST(sqlc.narg(before_id) AS INTEGER) IS NULL OR id < sqlc.narg(before_id))
ORDER BY id DESC
LIMIT sqlc.arg(lim);

-- name: GetAIRunDetail :one
SELECT r.id, r.kind, r.started_at, r.finished_at, r.status, r.provider, r.model, r.prompt_version, r.chooser,
       r.input_tokens, r.output_tokens, r.cache_read_tokens, r.cache_write_tokens, r.web_search_requests,
       r.reasoning_tokens, r.duration_ms,
       r.score_json, r.violations_json, r.outcome,
       r.scope_json, r.instruction, r.notes, r.error_key, r.repair_attempts, r.app_version, r.container_id, p.text AS prompt_text
FROM ai_runs r
LEFT JOIN ai_prompts p ON p.hash = r.prompt_hash
WHERE r.id = ?;

-- name: ListAIRunStepViews :many
-- A run's steps in seq order. A tool step's args and result are returned
-- whole (AddStep already caps them at 256 KiB); an llm_call's request_json
-- and response_json are cut to 8192 characters, the *_cut flags say they
-- were longer.
SELECT seq, type, name, is_error, duration_ms, input_tokens, output_tokens, web_search_requests,
       started_at, ttft_ms, cache_read_tokens, cache_write_tokens, reasoning_tokens, thinking_chars, served_model, provider_request_id, caller, caller_tool_id,
       CAST(COALESCE(args_json, substr(request_json, 1, 8192), '') AS TEXT) AS args,
       CAST(args_json IS NULL AND COALESCE(length(request_json), 0) > 8192 AS INTEGER) AS args_cut,
       CAST(COALESCE(result_json, substr(response_json, 1, 8192), '') AS TEXT) AS result,
       CAST(result_json IS NULL AND COALESCE(length(response_json), 0) > 8192 AS INTEGER) AS result_cut
FROM ai_run_steps
WHERE run_id = ?
ORDER BY seq;

-- name: AIRunCorrections :many
-- D24/D12 per run with ids in [min_id, max_id]: the plates the run created
-- (a generator or agent create event), and how many of them got a correction
-- before the plate's first accept or confirm event: a user update or delete,
-- or an agent or generator update or delete made by another run (the plan
-- stands, D1: a later re-plan that replaces the plate rejects it).
SELECT CAST(g.run_id AS INTEGER) AS run_id,
       COUNT(*) AS generated_plates,
       CAST(SUM(EXISTS (
           SELECT 1 FROM plate_events u
           WHERE u.plate_id = g.plate_id AND u.action IN ('update', 'delete')
             AND (u.actor = 'user' OR (u.actor IN ('agent', 'generator') AND u.ai_run_id IS NOT g.run_id))
             AND u.id > g.created_id
             AND u.id < COALESCE((SELECT MIN(a.id) FROM plate_events a
                                  WHERE a.plate_id = g.plate_id AND a.id > g.created_id
                                    AND a.action IN ('accept', 'confirm')), 9223372036854775807)
       )) AS INTEGER) AS corrected_plates
FROM (
    SELECT e.ai_run_id AS run_id, e.plate_id, MIN(e.id) AS created_id
    FROM plate_events e
    WHERE e.actor IN ('generator', 'agent') AND e.action = 'create' AND e.plate_id IS NOT NULL
      AND e.ai_run_id >= sqlc.arg(min_id) AND e.ai_run_id <= sqlc.arg(max_id)
    GROUP BY e.ai_run_id, e.plate_id
) g
GROUP BY g.run_id;


-- name: AIRunChangeCounts :many
-- Plan redesign D1 per run with ids in [min_id, max_id]: the assistant
-- changes the run made, how many the user undid in full, and how many they
-- undid in full or in part (a per-cell undo).
SELECT c.run_id,
       COUNT(*) AS changes,
       CAST(SUM(c.undone_at IS NOT NULL) AS INTEGER) AS undone,
       CAST(SUM(c.undone_at IS NOT NULL
                OR EXISTS (SELECT 1 FROM ai_change_undos u WHERE u.change_id = c.id)) AS INTEGER) AS touched
FROM ai_changes c
WHERE c.run_id >= sqlc.arg(min_id) AND c.run_id <= sqlc.arg(max_id)
GROUP BY c.run_id;

-- name: AIRunWrites :many
-- Plan redesign D1 per run with ids in [min_id, max_id], for runs that
-- created no plate (a side swap): the plates the run created or updated (a
-- generator or agent event), and how many of them the user changed after
-- the run's last write and before the plate was pinned, as AIRunCorrections
-- counts a correction.
SELECT CAST(g.run_id AS INTEGER) AS run_id,
       COUNT(*) AS plates,
       CAST(SUM(EXISTS (
           SELECT 1 FROM plate_events u
           WHERE u.plate_id = g.plate_id AND u.action IN ('update', 'delete')
             AND (u.actor = 'user' OR (u.actor IN ('agent', 'generator') AND u.ai_run_id IS NOT g.run_id))
             AND u.id > g.last_id
             AND u.id < COALESCE((SELECT MIN(a.id) FROM plate_events a
                                  WHERE a.plate_id = g.plate_id AND a.id > g.last_id
                                    AND a.action IN ('accept', 'confirm')), 9223372036854775807)
       )) AS INTEGER) AS corrected_plates
FROM (
    SELECT e.ai_run_id AS run_id, e.plate_id, MAX(e.id) AS last_id
    FROM plate_events e
    WHERE e.actor IN ('generator', 'agent') AND e.action IN ('create', 'update') AND e.plate_id IS NOT NULL
      AND e.ai_run_id >= sqlc.arg(min_id) AND e.ai_run_id <= sqlc.arg(max_id)
    GROUP BY e.ai_run_id, e.plate_id
) g
GROUP BY g.run_id;
