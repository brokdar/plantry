-- name: ListFoodRules :many
SELECT weekdays, slot_id, want, food FROM food_rules ORDER BY position, id;

-- name: AddFoodRule :exec
INSERT INTO food_rules (position, weekdays, slot_id, want, food) VALUES (?, ?, ?, ?, ?);

-- name: DeleteFoodRules :exec
DELETE FROM food_rules;
