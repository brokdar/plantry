'use strict';
// node --test .claude/hooks/pr-body.test.js
const { test } = require('node:test');
const assert = require('node:assert');
const { spawnSync } = require('node:child_process');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');

const HOOK = path.join(__dirname, 'pr-body.js');
const ROOT = path.resolve(__dirname, '..', '..');
const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'pr-body-'));
const good = path.join(dir, 'good.md');
const bad = path.join(dir, 'bad.md');
fs.writeFileSync(good, '## Why\nUndo lost portions.\n\n## What changed\n- Revert restores portions.\n');
fs.writeFileSync(bad, '## Summary\nA comprehensive change.\n');

function run(command) {
  const r = spawnSync('node', [HOOK], {
    input: JSON.stringify({ tool_name: 'Bash', tool_input: { command }, cwd: dir }),
    encoding: 'utf8',
    env: { ...process.env, CLAUDE_PROJECT_DIR: ROOT },
  });
  return r.status;
}

const T = 'GH_TOKEN=$(agent-token) ';
const cases = [
  [0, 'gh pr view 5'],
  [0, `${T}gh pr create --title "plate: undo restores portions" --body-file ${good}`],
  [0, `cd backend && ${T}gh pr create -t 'plate: undo' -F ${good}`],
  [0, `${T}gh pr create --title "x: y" --body "$(cat <<'EOF'\n## Why\nA reason.\n\n## What changed\n- A change.\nEOF\n)"`],
  [0, 'gh pr edit 5 --body-file ' + good],
  [0, `${T}gh pr create --title "scripts: grep -F" --body "$(cat <<'EOF'\n## Why\nThe script now calls grep -F instead of grep -E, and --fill is not used.\n\n## What changed\n- One flag.\nEOF\n)"`],
  [0, 'gh pr edit 5 --add-label bug'],
  [0, 'gh pr edit 5 --title "plate: clearer title"'],
  [2, `gh pr create --title "x: y" --body-file ${good}`], // not as the App
  [2, `${T}gh pr create --title "x: y" --body-file ${bad}`],
  [2, `${T}gh pr create --title "x: y" --fill`],
  [2, `${T}gh pr create --title "x: y"`],
  [2, `${T}gh pr create --title "x: y" --body "$BODY"`],
  [2, `${T}gh pr create --title "x: y" --body-file -`],
  [2, `${T}gh pr create --title "x: y" --body-file ${dir}/missing.md`],
  [2, `${T}gh pr create --title "a title that ends with a period." --body-file ${good}`],
  [2, 'gh pr edit 5 --body "## Why\\nsee 192.168.1.20\\n\\n## What changed\\n- x"'],
];
for (const [want, c] of cases) test(`${want === 0 ? 'allows' : 'blocks'}: ${c.slice(0, 90)}`, () => assert.strictEqual(run(c), want));
