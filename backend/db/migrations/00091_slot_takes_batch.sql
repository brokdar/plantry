-- +goose Up
-- May a batch of a lunch or dinner dish feed this meal (KR1, SLOT-1): 1, the
-- default and what every existing install keeps, lets the planner fill it with
-- leftovers; 0 keeps a lunch or dinner freshly cooked and a breakfast or snack
-- free of lunch and dinner dishes.
ALTER TABLE time_slots ADD COLUMN takes_batch INTEGER NOT NULL DEFAULT 1
    CHECK (takes_batch IN (0, 1));

-- +goose Down
ALTER TABLE time_slots DROP COLUMN takes_batch;
