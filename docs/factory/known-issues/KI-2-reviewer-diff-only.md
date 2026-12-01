# KI-2: Reviewers never check out in the main checkout
Status: open
Decision: reviewers read `gh pr diff <n>` or `git diff origin/main...origin/<branch>`; orchestrator, 2026-12-01
Why: the pr-reviewer of #275 checked out the PR branch in the main checkout, which holds the owner's uncommitted work; after the squash merge it sat on a detached HEAD.
Do: review from the diff or from the PR's own worktree; after a merge, `git -C <repo> status -b` and restore `main`.
Rejected: switching branches in /home/brokdar/projects/apps/plantry.
