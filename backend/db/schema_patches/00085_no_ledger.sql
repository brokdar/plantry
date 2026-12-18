-- Schema patch: informs sqlc that Go migration 00085 dropped
-- cook_sessions.cooked_at ("Done cooking", plan redesign D4).
-- This file is read by sqlc only; it is NOT a goose migration.
ALTER TABLE cook_sessions DROP COLUMN cooked_at;
