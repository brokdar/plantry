-- +goose Up
-- +goose StatementBegin
-- kitchen.leanings was free text nothing ever read; taste preferences live
-- on the taste items. No clean mapping from free text, so the column is dropped.
ALTER TABLE user_profile DROP COLUMN leanings;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE user_profile ADD COLUMN leanings TEXT NOT NULL DEFAULT '[]';
-- +goose StatementEnd
