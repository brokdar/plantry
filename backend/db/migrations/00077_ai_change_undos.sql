-- +goose Up
-- Per-cell undo of an assistant change: one row per undo of one or more
-- groups of cells of an ai_changes row. cells_json lists the cell keys
-- ("date|slot_id") of every undone group, plate_ids_json and
-- session_ids_json the rows those groups touched. ai_changes.undone_at is
-- set when every group is undone and the change has no light requests.
CREATE TABLE ai_change_undos (
    id               INTEGER PRIMARY KEY AUTOINCREMENT,
    change_id        INTEGER NOT NULL REFERENCES ai_changes(id) ON DELETE CASCADE,
    cells_json       TEXT    NOT NULL,
    plate_ids_json   TEXT    NOT NULL,
    session_ids_json TEXT    NOT NULL,
    undone_at        TEXT    NOT NULL
);
CREATE INDEX idx_ai_change_undos_change ON ai_change_undos(change_id);

-- +goose Down
DROP TABLE ai_change_undos;
