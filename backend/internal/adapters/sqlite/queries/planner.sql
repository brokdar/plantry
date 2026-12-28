-- name: CreateTimeSlot :one
INSERT INTO time_slots (name_key, icon, sort_order, active, kind, band_min_pct, band_max_pct, takes_batch, same_dish_days)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
RETURNING *;

-- name: GetTimeSlot :one
SELECT * FROM time_slots WHERE id = ?;

-- name: UpdateTimeSlot :one
UPDATE time_slots SET
    name_key   = ?,
    icon       = ?,
    sort_order = ?,
    active     = ?,
    kind       = ?,
    band_min_pct = ?,
    band_max_pct = ?,
    takes_batch  = ?,
    same_dish_days = ?
WHERE id = ?
RETURNING *;

-- name: SetTimeSlotBand :exec
UPDATE time_slots SET band_min_pct = ?, band_max_pct = ? WHERE id = ?;

-- name: DeleteTimeSlot :execresult
DELETE FROM time_slots WHERE id = ?;

-- name: ListTimeSlots :many
SELECT * FROM time_slots ORDER BY sort_order, id;

-- name: ListActiveTimeSlots :many
SELECT * FROM time_slots WHERE active = 1 ORDER BY sort_order, id;

-- name: CreatePlate :one
INSERT INTO plates (slot_id, note, date, eaters, state, ai_run_id, reason, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, datetime('now'))
RETURNING *;

-- name: GetPlate :one
SELECT * FROM plates WHERE id = ?;

-- name: UpdatePlate :one
UPDATE plates SET
    slot_id    = ?,
    note       = ?,
    date       = ?,
    eaters     = ?,
    updated_at = datetime('now')
WHERE id = ?
RETURNING *;

-- name: TouchPlate :exec
UPDATE plates SET updated_at = datetime('now') WHERE id = ?;

-- name: GetPlateIDByCell :one
SELECT id FROM plates WHERE date = ? AND slot_id = ?;

-- name: DeletePlate :execresult
DELETE FROM plates WHERE id = ?;

-- name: CreatePlateComponent :one
INSERT INTO plate_components (
    plate_id, food_id, portions, amount, unit, grams, grams_source, cook_session_id, sort_order, position
)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
RETURNING *;

-- name: GetPlateComponent :one
SELECT * FROM plate_components WHERE id = ?;

-- name: UpdatePlateComponent :one
UPDATE plate_components SET
    food_id         = ?,
    portions        = ?,
    amount          = ?,
    unit            = ?,
    grams           = ?,
    grams_source    = ?,
    cook_session_id = ?
WHERE id = ?
RETURNING *;

-- name: DeletePlateComponent :execresult
DELETE FROM plate_components WHERE id = ?;

-- name: ListPlateComponentsByPlate :many
SELECT sqlc.embed(pc), f.name AS food_name, f.kind AS food_kind, f.role AS food_role, f.image_path AS food_image_path, CAST(f.trial = 1 AND f.trial_seen = 0 AS INTEGER) AS food_to_try, f.favorite AS food_favorite
FROM plate_components pc
JOIN foods f ON f.id = pc.food_id
WHERE pc.plate_id = ?
ORDER BY pc.sort_order, pc.id;

-- name: ListPlateComponentsByDateRange :many
SELECT sqlc.embed(pc), f.name AS food_name, f.kind AS food_kind, f.role AS food_role, f.image_path AS food_image_path, CAST(f.trial = 1 AND f.trial_seen = 0 AS INTEGER) AS food_to_try, f.favorite AS food_favorite
FROM plate_components pc
JOIN plates p ON p.id = pc.plate_id
JOIN foods f ON f.id = pc.food_id
WHERE p.date BETWEEN sqlc.arg(from_date) AND sqlc.arg(to_date)
ORDER BY pc.plate_id, pc.sort_order, pc.id;

-- name: CountPlatesUsingTimeSlot :one
SELECT COUNT(*) FROM plates WHERE slot_id = ?;

-- name: ListPlatesByDateRange :many
SELECT * FROM plates WHERE date BETWEEN sqlc.arg(from_date) AND sqlc.arg(to_date) ORDER BY date, slot_id, id;

-- name: CountPlatesByDate :many
SELECT date, COUNT(*) AS plates FROM plates WHERE date BETWEEN sqlc.arg(from_date) AND sqlc.arg(to_date) GROUP BY date ORDER BY date;

-- name: ListPlatesByIDs :many
SELECT * FROM plates WHERE id IN (sqlc.slice(ids)) ORDER BY date, slot_id, id;

-- name: ListPlateComponentsByPlateIDs :many
SELECT sqlc.embed(pc), f.name AS food_name, f.kind AS food_kind, f.role AS food_role, f.image_path AS food_image_path, CAST(f.trial = 1 AND f.trial_seen = 0 AS INTEGER) AS food_to_try, f.favorite AS food_favorite
FROM plate_components pc
JOIN foods f ON f.id = pc.food_id
WHERE pc.plate_id IN (sqlc.slice(ids))
ORDER BY pc.plate_id, pc.sort_order, pc.id;

-- name: SetPlatesState :exec
UPDATE plates SET state = sqlc.arg(state), updated_at = datetime('now') WHERE id IN (sqlc.slice(ids));

-- name: ReinsertPlate :exec
INSERT INTO plates (id, slot_id, note, date, eaters, state, ai_run_id, reason, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, datetime('now'));
