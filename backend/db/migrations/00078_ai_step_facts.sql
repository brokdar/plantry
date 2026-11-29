-- +goose Up
-- One small row per chat tool call, written beside its ai_run_steps row:
-- what the call did in plain, translatable parts (text_key + params), so the
-- assistant can list its steps and show "How I got here" in either language.
-- Unlike ai_run_steps (pruned after ai.run_retention_days) these rows live as
-- long as their run. params_json holds display data only (dates, counts, the
-- user's own query text); issues_json the plan-check delta of a write.
CREATE TABLE ai_step_facts (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    run_id      INTEGER NOT NULL REFERENCES ai_runs(id) ON DELETE CASCADE,
    seq         INTEGER NOT NULL,
    tool_use_id TEXT    NOT NULL,
    tool        TEXT    NOT NULL,
    kind        TEXT    NOT NULL CHECK (kind IN ('read', 'check', 'write', 'other')),
    text_key    TEXT    NOT NULL,
    params_json TEXT    NOT NULL,
    status      TEXT    NOT NULL CHECK (status IN ('ok', 'partial', 'error', 'preview')),
    message_key TEXT,
    issues_json TEXT,
    change_id   INTEGER,
    duration_ms INTEGER NOT NULL,
    created_at  TEXT    NOT NULL DEFAULT (datetime('now'))
);
CREATE INDEX idx_ai_step_facts_run ON ai_step_facts(run_id);

-- +goose Down
DROP TABLE ai_step_facts;
