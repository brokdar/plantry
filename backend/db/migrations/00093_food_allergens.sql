-- +goose Up
-- The user's word on what an ingredient holds: per allergen group
-- (gates.AllergenCodes) "holds it" (1) or "does not hold it" (0). It goes
-- before the detection from the names; a group without a row is detected.
-- Leaf foods only (food.Service.SetAllergens): a recipe holds what its
-- ingredients hold.
CREATE TABLE food_allergens (
    food_id INTEGER NOT NULL REFERENCES foods(id) ON DELETE CASCADE,
    code    TEXT NOT NULL CHECK (code <> ''),
    holds   INTEGER NOT NULL CHECK (holds IN (0, 1)),
    PRIMARY KEY (food_id, code)
);

-- +goose Down
DROP TABLE food_allergens;
