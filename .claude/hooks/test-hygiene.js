#!/usr/bin/env node
/**
 * PreToolUse hook: keep tests fast (see "Test speed contract" in CLAUDE.md).
 *
 * Bash:
 *   - `go test -race` outside scripts/gate.sh without -run: the race detector
 *     costs 4-8x; the edit loop runs targeted tests without it.
 *   - `go test -count=1` without -run: it switches off the test cache, which
 *     is what runs only the affected packages.
 *   - a whole suite by hand: `go test ./...` (or ./internal/..., ./cmd/...)
 *     without -run, `vitest run` / `bun run test` / `bun run check` without
 *     files, e2e (`bun run e2e`, `playwright test`) without a spec or grep. A
 *     pipe or redirection does not narrow a run. CI runs the full suite;
 *     `GATE_FULL_REASON="<why>"` before the command allows one (a flake chase,
 *     CI down).
 * Edit/Write/MultiEdit:
 *   - raising a timeout in CI workflows, the gate, Playwright or Vitest config,
 *     or a budget in test-budget.json. A timeout is a symptom: profile the slow
 *     test and fix it. A deliberate raise goes into test-budget.json with a
 *     reason, and that file's raises are checked against origin/main in CI.
 *
 * Exit codes: 0 = allow, 2 = block (reason on stderr, shown to the agent).
 */

'use strict';

const fs = require('fs');
const path = require('path');

const PROFILE =
  'Profile instead: `go test -run X -cpuprofile cpu.out ./pkg` + `go tool pprof -top`, ' +
  'or the per-test times in the gate log. Fix the cause (fixture rebuilt per test, ' +
  'a sweep in a unit test, a query or evaluation inside a loop).';

const TIMEOUT_FILES = [
  /\.github\/workflows\/[^/]+\.ya?ml$/,
  /scripts\/gate\.sh$/,
  /frontend\/playwright\.config\.ts$/,
  /frontend\/vite(st)?\.config\.ts$/,
];

// Timeout-like values in a text, in seconds, keyed by position.
function timeouts(text) {
  const out = [];
  const re = /(timeout-minutes:\s*(\d+))|(-timeout[ =](\d+)([smh]))|(\b(?:timeout|testTimeout|hookTimeout|navigationTimeout|actionTimeout):\s*([\d_]+))/g;
  let m;
  while ((m = re.exec(text))) {
    if (m[2]) out.push(Number(m[2]) * 60);
    else if (m[4]) out.push(Number(m[4]) * { s: 1, m: 60, h: 3600 }[m[5]]);
    else if (m[7]) out.push(Number(m[7].replace(/_/g, '')) / 1000);
  }
  return out;
}

// Budget numbers in test-budget.json text: every "cpu_s"/"wall_s" value and
// every timeouts entry, by key path.
function budgets(text) {
  let j;
  try { j = JSON.parse(text); } catch { return null; }
  const out = {};
  const walk = (v, p) => {
    if (v && typeof v === 'object') {
      for (const [k, x] of Object.entries(v)) walk(x, p ? `${p}.${k}` : k);
    } else if (/\.(cpu_s|wall_s)$/.test(p) || /^timeouts\./.test(p) || /^single_test_max_s/.test(p) || /^tolerance/.test(p)) {
      out[p] = typeof v === 'number' ? v : parseFloat(String(v).replace(/_/g, '')) || 0;
    }
  };
  walk(j, '');
  return out;
}

function block(msg) {
  process.stderr.write(msg + '\n');
  process.exit(2);
}

// Whole-suite runs belong to CI (and the gate tiers), not to the edit loop:
// they cost minutes and re-run what is unchanged. GATE_FULL_REASON=<why> on the
// command allows one (chasing a flake, CI down).
const FULL_HINT = ' Run what your change touches instead (T0 in CLAUDE.md), then ' +
  '`scripts/gate.sh --fast <specs you touched>` once per fix batch; CI runs the full suite. ' +
  'Prefix GATE_FULL_REASON="<why>" only to chase a flake or when CI is down.';

// Flags whose value is the next word, so that word is not a file filter.
const VALUE_FLAGS = new Set(['--project', '--reporter', '-c', '--config', '--workers', '-j',
  '--repeat-each', '--retries', '--shard', '--timeout', '--maxWorkers', '--outputFile', '--pool']);

// filtered reports whether the words after index i narrow the run: a file or
// name filter (positional), or a grep.
function filtered(words, i) {
  for (let j = i + 1; j < words.length; j++) {
    const w = words[j];
    if (w === '--' || w === '') continue;
    if (/^(--grep|-g|-t|--testNamePattern)(=|$)/.test(w)) return true;
    if (w.startsWith('-')) { if (VALUE_FLAGS.has(w)) j++; continue; }
    return true;
  }
  return false;
}

function checkFullRun(part) {
  // Only the command itself: a pipe (| tail) or a redirection (2>&1, > log)
  // does not narrow what runs.
  const words = [];
  for (const w of part.split('|')[0].trim().split(/\s+/)) {
    if (/^[0-9]*>>?$|^<$|^&>>?$/.test(w)) break; // a redirection target follows: the command ended
    if (/^[0-9]*>|^&>|^</.test(w)) continue;      // 2>&1, >file, &>file
    words.push(w);
  }
  // ./... and the top-level trees (./internal/..., ./cmd/...) are the whole suite.
  const whole = words.some(w => /^\.\/((internal|cmd)\/)?\.\.\.$/.test(w));
  if (/\bgo\s+test\b/.test(part) && whole && !/\s-run[ =]/.test(part)) {
    block('Blocked: `go test ./...` runs every package. Use `go test ./<pkg> -run <Test>`.' + FULL_HINT);
  }
  const at = (a, b) => words.findIndex((w, k) => w === a && words[k + 1] === b);
  const vitest = Math.max(at('vitest', 'run'), at('vitest', '--run'), at('run', 'test'), at('run', 'check'));
  if (vitest >= 0 && !filtered(words, vitest + 1)) {
    block('Blocked: `vitest run` without files runs the whole unit suite. Use ' +
      '`bunx vitest related --run <changed files>` or `bunx vitest run <file>`.' + FULL_HINT);
  }
  const e2e = Math.max(at('run', 'e2e'), at('playwright', 'test'));
  if (e2e >= 0 && !filtered(words, e2e + 1)) {
    block('Blocked: e2e without a spec runs the whole suite (minutes). Name the specs: ' +
      '`E2E_LANE=N bun run e2e -- <spec>` (add --repeat-each=N to prove a flake fix).' + FULL_HINT);
  }
}

function checkBash(raw) {
  const cmd = raw
    .replace(/<<-?\s*['"]?(\w+)['"]?[^\n]*\n[\s\S]*?\n\s*\1\b/g, '')
    .replace(/'[^']*'/g, "''")
    .replace(/"(?:[^"\\]|\\.)*"/g, '""');
  for (const part of cmd.split(/&&|\|\||;|\n/)) {
    // The reason must prefix this command (an env assignment), not appear elsewhere.
    if (!/^\s*(\w+=\S*\s+)*GATE_FULL_REASON=\S/.test(part)) checkFullRun(part);
    if (/\b(playwright\s+test|bun\s+run\s+e2e|vitest)\b/.test(part) && /\s--retr(?:y|ies)(=|\s+)[1-9]/.test(part)) {
      block('Blocked: --retries / --retry turns a flaky test green and hides it. Reproduce it instead ' +
        '(--repeat-each=30) and fix the root cause now (CLAUDE.md "Flaky tests").');
    }
    if (!/\bgo\s+test\b/.test(part)) continue;
    const narrowed = /\s-run[ =]/.test(part);
    if (/\s-race\b/.test(part) && !narrowed) {
      block('Blocked: `go test -race` without -run. The race tier runs once per PR in scripts/gate.sh ' +
        '(-race -short). In the edit loop run the affected test without -race: ' +
        '`go test ./pkg -run TestX`. Use -race with -run only to chase a data race.');
    }
    if (/\s-count[ =]1\b/.test(part) && !narrowed) {
      block('Blocked: `go test -count=1` without -run. It disables the test cache, which is what ' +
        'runs only the packages your change affects. Drop -count=1 (or narrow with -run to chase a flake).');
    }
  }
}

// retryScore sums the numbers in every `retries:` / `retry:` setting and counts
// a disabled failOnFlakyTests: a retry must never turn a failure green.
function retryScore(text) {
  let n = 0;
  for (const m of text.matchAll(/\bretr(?:y|ies)\s*:([^,\n}]*)/g)) {
    for (const d of m[1].match(/\d+/g) || []) n += Number(d);
  }
  if (/failOnFlakyTests\s*:\s*false/.test(text)) n += 100;
  return n;
}

function checkEdit(input) {
  const file = input.file_path || '';
  const isBudget = /(^|\/)test-budget\.json$/.test(file);
  const isTimeoutFile = TIMEOUT_FILES.some(r => r.test(file));
  const isFrontendTs = /(^|\/)frontend\/.*\.[cm]?[jt]sx?$/.test(file);
  if (!isBudget && !isTimeoutFile && !isFrontendTs) return;

  let before = '';
  try { before = fs.readFileSync(file, 'utf8'); } catch { return; } // a new file is fine
  let after = before;
  if (typeof input.content === 'string') after = input.content;
  else if (Array.isArray(input.edits)) {
    for (const e of input.edits) after = after.split(e.old_string).join(e.new_string);
  } else if (typeof input.old_string === 'string') {
    after = input.replace_all
      ? after.split(input.old_string).join(input.new_string)
      : after.replace(input.old_string, input.new_string);
  }

  if (isFrontendTs && (retryScore(after) > retryScore(before) ||
      (/failOnFlakyTests/.test(before) && !/failOnFlakyTests/.test(after)))) {
    block('Blocked: this edit adds or raises a test retry (or switches off failOnFlakyTests). A retry turns a flaky ' +
      'test green and hides it: find the root cause and fix it now (CLAUDE.md "Flaky tests").');
  }
  if (!isBudget && !isTimeoutFile) return;
  if (isTimeoutFile) {
    const a = timeouts(before), b = timeouts(after);
    const raised = b.some((v, i) => i >= a.length ? false : v > a[i]) || b.length > a.length;
    if (raised) {
      block(`Blocked: this edit raises a timeout in ${path.basename(file)}. A timeout is a tripwire for hangs, ` +
        'never the fix for slow tests. ' + PROFILE +
        ' If a raise is truly needed, record it in test-budget.json "timeouts" with reasons["timeouts:<file>"] ' +
        'saying why it is slow and why it cannot be faster, and tell the user.');
    }
  }
  if (isBudget) {
    const a = budgets(before), b = budgets(after);
    if (!a || !b) return;
    const ra = (() => { try { return JSON.parse(before).reasons || {}; } catch { return {}; } })();
    const rb = (() => { try { return JSON.parse(after).reasons || {}; } catch { return {}; } })();
    const newReason = Object.keys(rb).some(k => (rb[k] || '').trim() && rb[k] !== ra[k]);
    const raised = Object.keys(b).filter(k => k in a && b[k] > a[k]);
    if (raised.length && !newReason) {
      block(`Blocked: this edit raises ${raised.join(', ')} in test-budget.json without a new reason. ` +
        'Tests may get slower only in proportion to the tests added. ' + PROFILE +
        ' A justified raise adds reasons["<section>:<name>"]: why it costs this much and why it cannot be faster.');
    }
  }
}

let data = '';
process.stdin.setEncoding('utf8');
process.stdin.on('data', c => { data += c; });
process.stdin.on('end', () => {
  let input = {};
  try { input = JSON.parse(data); } catch {}
  const ti = (input && input.tool_input) || {};
  if (input.tool_name === 'Bash') checkBash(ti.command || '');
  else checkEdit(ti);
  process.exit(0);
});
