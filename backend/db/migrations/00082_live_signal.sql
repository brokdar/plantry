-- +goose Up
-- +goose StatementBegin
-- The live signal: what went wrong or was odd while the app ran, kept so a
-- developer can read it over GET /api/diagnostics (the container's log is
-- lost when the container is recreated).
--
-- live_meta: log_id names this database's event log, so a collector notices
-- a new database whose ids start again.
CREATE TABLE live_meta (
    id     INTEGER PRIMARY KEY CHECK (id = 1),
    log_id TEXT NOT NULL
);
INSERT INTO live_meta (id, log_id) VALUES (1, lower(hex(randomblob(8))));

-- live_events: one normalised, scrubbed record per event. step is the route,
-- log message or screen, class the kind of error; fingerprint groups the
-- events of one cause. detail and attrs_json hold no typed text.
CREATE TABLE live_events (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    at          TEXT    NOT NULL,
    source      TEXT    NOT NULL CHECK (source IN ('http', 'log', 'client', 'report', 'server')),
    level       TEXT    NOT NULL CHECK (level IN ('info', 'warn', 'error')),
    step        TEXT    NOT NULL,
    class       TEXT    NOT NULL,
    fp_version  INTEGER NOT NULL,
    fingerprint TEXT    NOT NULL,
    build       TEXT    NOT NULL,
    request_id  TEXT    NOT NULL DEFAULT '',
    status      INTEGER NOT NULL DEFAULT 0,
    duration_ms INTEGER NOT NULL DEFAULT 0,
    detail      TEXT    NOT NULL DEFAULT '',
    attrs_json  TEXT    NOT NULL DEFAULT '{}'
);
CREATE INDEX idx_live_events_at ON live_events (at);

-- live_request_stats: how many requests each route served, the denominator
-- of every failure rate. The le_ columns count requests by duration in ms.
CREATE TABLE live_request_stats (
    hour         TEXT    NOT NULL,
    build        TEXT    NOT NULL,
    method       TEXT    NOT NULL,
    route        TEXT    NOT NULL,
    status_class INTEGER NOT NULL,
    requests     INTEGER NOT NULL,
    sum_ms       INTEGER NOT NULL,
    max_ms       INTEGER NOT NULL,
    le_100       INTEGER NOT NULL,
    le_300       INTEGER NOT NULL,
    le_1000      INTEGER NOT NULL,
    le_3000      INTEGER NOT NULL,
    PRIMARY KEY (hour, build, method, route, status_class)
);

-- problem_reports: "Something's wrong", written by the user. note is their
-- own text and stays here: no event or log line repeats it.
CREATE TABLE problem_reports (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    at          TEXT NOT NULL,
    build       TEXT NOT NULL,
    category    TEXT NOT NULL CHECK (category IN ('wrong_data', 'wrong_plan', 'not_working', 'confusing', 'other')),
    note        TEXT NOT NULL DEFAULT '',
    path        TEXT NOT NULL DEFAULT '',
    route       TEXT NOT NULL DEFAULT '',
    viewport    TEXT NOT NULL DEFAULT '',
    bundle      TEXT NOT NULL DEFAULT '',
    errors_json TEXT NOT NULL DEFAULT '[]'
);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE problem_reports;
DROP TABLE live_request_stats;
DROP TABLE live_events;
DROP TABLE live_meta;
-- +goose StatementEnd
