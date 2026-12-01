'use strict';
// node --test .claude/hooks/test-hygiene.test.js
const { test } = require('node:test');
const assert = require('node:assert');
const { spawnSync } = require('node:child_process');
const path = require('node:path');

const HOOK = path.join(__dirname, 'test-hygiene.js');

function run(command) {
  const r = spawnSync('node', [HOOK], {
    input: JSON.stringify({ tool_name: 'Bash', tool_input: { command } }),
    encoding: 'utf8',
  });
  return r.status;
}

const blocked = [
  'go test ./...',
  'cd backend && GOWORK=off go test ./...',
  'go test -count=1 ./internal/eval',
  'go test -race ./internal/eval',
  'bunx vitest run',
  'cd frontend && bun run test',
  'bunx vitest run --reporter=dot',
  'E2E_LANE=2 bun run e2e',
  'bun run e2e -- --reporter=list,json',
  'bun run e2e -- --project chromium',
  'bunx playwright test',
  'bunx vitest --run',
  'cd frontend && bun run check',
  'go test ./internal/...',
  'go test ./cmd/... ./internal/...',
  'echo GATE_FULL_REASON=x; go test ./...',
  'cd frontend && bun run test 2>&1 | tail -20',
  'bunx vitest run > /tmp/v.log',
  'E2E_LANE=2 bun run e2e 2>&1 | tail -30',
  'go test ./... 2>&1 | tail -5',
];

const allowed = [
  'go test ./internal/domain/plate -run TestService',
  'go test ./... -run TestOnlyThis',
  'go test ./internal/domain/...',
  'go test -count=1 ./internal/eval -run TestFlaky',
  'bunx vitest related --run src/lib/units.ts',
  'bunx vitest run src/lib/units.test.ts',
  'E2E_LANE=2 bun run e2e -- assistant-panel.spec.ts',
  'E2E_LANE=2 bun run e2e -- assistant-panel --repeat-each=20',
  'bun run e2e -- --project chromium plan-board',
  'bun run e2e -- -g "keeps the draft"',
  'GATE_FULL_REASON="chasing flake in plan-wizard" bun run e2e',
  'E2E_LANE=2 GATE_FULL_REASON="CI down" bun run e2e',
  'go test ./internal/domain/plate/...',
  'bunx vitest run src/lib/units.test.ts 2>&1 | tail -5',
  'E2E_LANE=2 bun run e2e -- plan-board.spec.ts > /tmp/e.log 2>&1',
  'scripts/gate.sh --fast plan-board.spec.ts',
  'echo "go test ./..." > notes.txt',
];

for (const c of blocked) test(`blocks: ${c}`, () => assert.strictEqual(run(c), 2));
for (const c of allowed) test(`allows: ${c}`, () => assert.strictEqual(run(c), 0));

// Retries never turn a failure green (CLAUDE.md "Flaky tests").
const fs = require('node:fs');
const os = require('node:os');
const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'hygiene-'));
const cfg = path.join(dir, 'frontend', 'playwright.config.ts');
fs.mkdirSync(path.dirname(cfg), { recursive: true });
fs.writeFileSync(cfg, 'export default {\n  retries: process.env.CI ? 1 : 0,\n  failOnFlakyTests: !!process.env.CI,\n}\n');
const spec = path.join(dir, 'frontend', 'e2e', 'a.spec.ts');
fs.mkdirSync(path.dirname(spec), { recursive: true });
fs.writeFileSync(spec, "test('a', async () => {})\n");

function edit(file, old_string, new_string) {
  const r = spawnSync('node', [HOOK], {
    input: JSON.stringify({ tool_name: 'Edit', tool_input: { file_path: file, old_string, new_string } }),
    encoding: 'utf8',
  });
  return r.status;
}

test('blocks: bun run e2e -- a.spec.ts --retries=3', () => assert.strictEqual(run('bun run e2e -- a.spec.ts --retries=3'), 2));
test('blocks: bunx vitest run x.test.ts --retry 2', () => assert.strictEqual(run('bunx vitest run x.test.ts --retry 2'), 2));
test('allows: bun run e2e -- a.spec.ts --repeat-each=30', () => assert.strictEqual(run('bun run e2e -- a.spec.ts --repeat-each=30'), 0));
test('blocks: raising retries in playwright.config.ts', () => assert.strictEqual(edit(cfg, 'CI ? 1 : 0', 'CI ? 2 : 0'), 2));
test('blocks: dropping failOnFlakyTests', () => assert.strictEqual(edit(cfg, '  failOnFlakyTests: !!process.env.CI,\n', ''), 2));
test('blocks: a retry in a spec', () => assert.strictEqual(edit(spec, "test('a'", "test.describe.configure({ retries: 2 })\ntest('a'"), 2));
test('allows: lowering retries', () => assert.strictEqual(edit(cfg, 'CI ? 1 : 0', 'CI ? 0 : 0'), 0));
test('allows: an unrelated spec edit', () => assert.strictEqual(edit(spec, "test('a'", "test('b'"), 0));
