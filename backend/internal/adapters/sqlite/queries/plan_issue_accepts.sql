-- name: ListPlanIssueAccepts :many
SELECT issue_key, level FROM plan_issue_accepts
WHERE window_start = ?
ORDER BY issue_key;

-- name: PutPlanIssueAccept :exec
INSERT INTO plan_issue_accepts (window_start, issue_key, level) VALUES (?, ?, ?)
ON CONFLICT (window_start, issue_key) DO UPDATE SET level = excluded.level;

-- name: DeletePlanIssueAccept :exec
DELETE FROM plan_issue_accepts WHERE window_start = ? AND issue_key = ?;

-- name: ListPlanIssueAcceptWindows :many
SELECT DISTINCT window_start FROM plan_issue_accepts ORDER BY window_start;
