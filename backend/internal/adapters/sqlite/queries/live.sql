-- name: InsertLiveEvent :exec
INSERT INTO live_events (at, source, level, step, class, fp_version, fingerprint, build, request_id, status, duration_ms, detail, attrs_json)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: ListLiveEvents :many
SELECT * FROM live_events WHERE id > sqlc.arg(since) ORDER BY id LIMIT sqlc.arg(max_rows);

-- name: LiveLog :one
SELECT m.log_id, CAST(COALESCE((SELECT MAX(id) FROM live_events), 0) AS INTEGER) AS last_event_id
FROM live_meta m;

-- name: LastServerEvent :one
SELECT class FROM live_events WHERE source = 'server' AND class IN ('start', 'stop') ORDER BY id DESC LIMIT 1;

-- name: PruneLiveEvents :exec
DELETE FROM live_events WHERE at < ?;

-- name: CapLiveEvents :exec
DELETE FROM live_events WHERE id <= CAST(sqlc.arg(newest) AS INTEGER) - CAST(sqlc.arg(keep) AS INTEGER);

-- name: PruneLiveRequestStats :exec
DELETE FROM live_request_stats WHERE hour < ?;

-- name: AddLiveRequestStat :exec
INSERT INTO live_request_stats (hour, build, method, route, status_class, requests, sum_ms, max_ms, le_100, le_300, le_1000, le_3000)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (hour, build, method, route, status_class) DO UPDATE SET
    requests = requests + excluded.requests,
    sum_ms   = sum_ms + excluded.sum_ms,
    max_ms   = MAX(max_ms, excluded.max_ms),
    le_100   = le_100 + excluded.le_100,
    le_300   = le_300 + excluded.le_300,
    le_1000  = le_1000 + excluded.le_1000,
    le_3000  = le_3000 + excluded.le_3000;

-- name: ListLiveRequestStats :many
SELECT * FROM live_request_stats WHERE hour >= ? ORDER BY hour, method, route, status_class, build;

-- name: InsertProblemReport :one
INSERT INTO problem_reports (at, build, category, note, path, route, viewport, bundle, errors_json)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
RETURNING id;

-- name: ListProblemReports :many
SELECT * FROM problem_reports WHERE id > ? ORDER BY id LIMIT 200;

-- name: LiveCounts :one
SELECT
    (SELECT COUNT(*) FROM foods WHERE kind = 'leaf')     AS ingredients,
    (SELECT COUNT(*) FROM foods WHERE kind = 'composed') AS recipes,
    (SELECT COUNT(*) FROM plates)                        AS plates,
    (SELECT COUNT(*) FROM ai_runs)                       AS ai_runs,
    (SELECT COUNT(*) FROM chef_jobs WHERE status = 'failed') AS failed_jobs;
