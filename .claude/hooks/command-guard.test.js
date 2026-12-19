'use strict';
const test = require('node:test');
const assert = require('node:assert');
const { spawnSync } = require('child_process');
const path = require('path');
const run = command => spawnSync('node', [path.join(__dirname, 'command-guard.js')],
  { input: JSON.stringify({ tool_input: { command } }) }).status;

const BLOCK = [
  'until gh pr checks 1; do sleep 30; done',
  'while pgrep -f vite; do sleep 1; done',
  'while true; do :; done',
  'timeout 900 true; until false; do sleep 5; done',
  "bash -c 'until false; do sleep 5; done'",
  'bash -c "cd backend && go test ./..."',
  "timeout 600 bash -c 'bunx vitest run'",
  'go -C backend test ./...',
  'go test ./backend/...',
  'bunx vitest',
  'cd backend && go test ./...',
  'go test ./internal/... 2>&1 | tail -5',
  'bunx vitest run',
  'bun run test > out.log',
  'E2E_LANE=3 bun run e2e',
  'bunx playwright test --reporter=list',
];
const ALLOW = [
  'timeout 900 bash -c x; timeout 60 sh -c y',
  "timeout 900 bash -c 'until curl -s x; do sleep 5; done'",
  'bun run e2e -- --last-failed',
  'bunx vitest src/a.test.ts',
  'bunx vitest --version',
  'which vitest',
  'go -C backend test ./internal/domain/plate',
  'go test ./internal/domain/...',
  "bash -c 'cd backend && go test ./internal/domain/plate'",
  'for f in a b; do :; done',
  'while read -r l; do echo $l; done < f',
  'go test ./internal/domain/plate -run TestX',
  'go test ./... -run TestX',
  'bunx vitest run src/a.test.ts',
  'bunx vitest related --run src/a.ts',
  'E2E_LANE=3 bun run e2e -- plan-board --repeat-each=10',
  'bunx playwright test -g title',
  'FULL_REASON=flake go test ./...',
  'echo "go test ./... and while true; do sleep 1; done"',
  "cat > x <<'EOF'\ngo test ./...\nEOF\n",
  "cat > x.md <<'EOF'\nbash -c 'go test ./...'\nEOF\n",
  'scripts/check.sh plan-board',
];
for (const c of BLOCK) test('blocks ' + c, () => assert.strictEqual(run(c), 2));
for (const c of ALLOW) test('allows ' + c.split('\n')[0], () => assert.strictEqual(run(c), 0));
