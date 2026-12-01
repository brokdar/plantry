# KI-1: WSL drops exec bits
Status: open
Decision: scripts are called through `bash`/`python3`, or committed with the bit set; recorded 2026-10-31
Why: in the WSL checkout `core.fileMode` is false, so a new script loses its exec bit and CI fails with "permission denied".
Do: `git update-index --chmod=+x <script>` for a new executable, or call it as `bash scripts/x.sh` in workflows and the gate.
Rejected: changing `core.fileMode` per checkout (every new clone and worktree would need it again).
