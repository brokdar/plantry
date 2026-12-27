-- +goose Up
-- What the kitchen minutes count (KIT-1): the preparation time of a recipe
-- (the minutes somebody has to do something, the default) or preparation and
-- cooking time together (what they counted before this column).
ALTER TABLE user_profile ADD COLUMN minutes_count TEXT NOT NULL DEFAULT 'preparation'
    CHECK (minutes_count IN ('preparation', 'total'));

-- +goose Down
ALTER TABLE user_profile DROP COLUMN minutes_count;
