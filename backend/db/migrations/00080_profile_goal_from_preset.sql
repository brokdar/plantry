-- +goose Up
-- The settings page used to offer frontend-only Cut/Maintain/Bulk presets
-- that wrote the kcal target and macro split but never the goal, so a
-- household that picked Cut or Bulk kept goal = 'maintain'. Where the stored
-- numbers still equal a preset exactly, set the goal it meant. The numbers
-- stay as they are.
UPDATE user_profile SET goal = 'lose'
WHERE goal = 'maintain'
  AND kcal_target = 1800 AND protein_pct = 35 AND fat_pct = 30 AND carbs_pct = 35;
UPDATE user_profile SET goal = 'gain'
WHERE goal = 'maintain'
  AND kcal_target = 2700 AND protein_pct = 25 AND fat_pct = 25 AND carbs_pct = 50;

-- +goose Down
-- Irreversible by design: a goal set from a preset cannot be told apart from
-- one the household chose later.
SELECT 1;
