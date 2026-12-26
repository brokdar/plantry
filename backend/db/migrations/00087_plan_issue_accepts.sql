-- +goose Up
-- The breaks of a rule the user accepted on the plan (Keep on the notice of
-- a hand edit), per plan window. issue_key is planning.AcceptKey: the rule
-- and its cause (date, meal, food), no row id. level is how bad the break
-- was when accepted (planning.Badness; NULL for a rule that is either broken
-- or not): a break that got worse than that asks again.
CREATE TABLE plan_issue_accepts (
    window_start TEXT NOT NULL,
    issue_key    TEXT NOT NULL,
    level        REAL,
    PRIMARY KEY (window_start, issue_key)
);

-- +goose Down
DROP TABLE plan_issue_accepts;
