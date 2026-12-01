-- Schema patch: informs sqlc that Go migration 00081 dropped
-- user_profile.preferences (the taste model is the only taste store).
-- This file is read by sqlc only; it is NOT a goose migration.
ALTER TABLE user_profile DROP COLUMN preferences;
