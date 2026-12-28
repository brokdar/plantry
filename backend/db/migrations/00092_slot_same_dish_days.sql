-- +goose Up
-- For how many days in a row this lunch or dinner eats the same dish from one
-- batch (KR1, SLOT-1): 0, the default and what every existing install keeps,
-- leaves it to the planner; 2 to 5 is the household's wish. One day is no run.
ALTER TABLE time_slots ADD COLUMN same_dish_days INTEGER NOT NULL DEFAULT 0
    CHECK (same_dish_days = 0 OR same_dish_days BETWEEN 2 AND 5);

-- +goose Down
ALTER TABLE time_slots DROP COLUMN same_dish_days;
