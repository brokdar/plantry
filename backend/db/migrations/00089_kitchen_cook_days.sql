-- +goose Up
-- The days of the week the household cooks on (KIT-1b): one bit per day,
-- bit 0 Monday ... bit 6 Sunday (as plan.shopping_day). 127, every day, is
-- the default and what every existing install keeps; at least one day stays.
ALTER TABLE user_profile ADD COLUMN cook_days INTEGER NOT NULL DEFAULT 127
    CHECK (cook_days BETWEEN 1 AND 127);

-- +goose Down
ALTER TABLE user_profile DROP COLUMN cook_days;
