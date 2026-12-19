#!/usr/bin/env node
/**
 * PreToolUse hook (Bash). Two rules, each from a measured loss:
 *  1. No polling loop without `timeout`: it never ends or burns the machine.
 *  2. No whole test suite by hand: CI runs it on every PR, and parallel suites
 *     crashed WSL twice. FULL_REASON="<why>" before the command allows one.
 * Exit 0 = allow, 2 = block (reason on stderr reaches the agent).
 */
'use strict';

const VALUE_FLAGS = new Set(['--project', '--reporter', '-c', '--config', '--workers', '-j',
  '--repeat-each', '--shard', '--timeout', '--maxWorkers', '--outputFile', '--pool']);

function block(msg) { process.stderr.write('Blocked: ' + msg + '\n'); process.exit(2); }

// narrowed: a file, spec or name filter follows word i.
function narrowed(words, i) {
  for (let j = i + 1; j < words.length; j++) {
    const w = words[j];
    if (/^(--grep|-g|-t|--testNamePattern|--last-failed|--changed|--version|--help)(=|$)/.test(w)) return true;
    if (w === '--') continue;
    if (w.startsWith('-')) { if (VALUE_FLAGS.has(w)) j++; continue; }
    return true;
  }
  return false;
}

function check(text, bounded) {
  const raw = text.replace(/<<-?\s*['"]?(\w+)['"]?[^\n]*\n[\s\S]*?\n\s*\1\b/g, ''); // heredoc bodies
  // The script of `bash -c '...'` is code too; `timeout N bash -c` bounds its loops.
  for (const m of raw.matchAll(/(\btimeout\s+(?:-\S+\s+)*\d\S*\s+)?\b(?:ba|z)?sh\s+-\w*c\s+(?:'([^']*)'|"((?:[^"\\]|\\.)*)")/g)) {
    check(m[2] !== undefined ? m[2] : m[3], bounded || !!m[1]);
  }
  // Only code the shell runs: drop quoted text.
  const cmd = raw
    .replace(/'[^']*'/g, "''").replace(/"(?:[^"\\]|\\.)*"/g, '""');

  const loop = /(^|[;&|\n(]\s*|\bdo\s+)(while|until)\b[\s\S]*?\bdo\b[\s\S]*?\bdone\b/.exec(cmd);
  if (loop && !bounded &&
      /\bsleep\b|\b(pgrep|pidof)\b|\bps\b[^;|]*\|\s*grep\b|\bdo\s+(:|true)\s*;?\s*done\b/.test(loop[0])) {
    block('polling loop without a bound. Run the job with run_in_background (you are notified), `wait` on its PID, or use `timeout <secs> bash -c \'...\'`.');
  }

  for (const part of cmd.split(/&&|\|\||[;|\n]/)) {
    if (/^\s*(\w+=\S*\s+)*FULL_REASON=\S/.test(part)) continue;
    const words = [];
    for (const w of part.trim().split(/\s+/)) {
      if (/^[0-9&]*>>?$|^<$/.test(w)) break;
      if (!/^[0-9&]*[<>]/.test(w)) words.push(w);
    }
    const pair = (a, b) => words.findIndex((w, k) => w === a && words[k + 1] === b);
    const at = (...pairs) => Math.max(...pairs.map(p => pair(...p)));
    const go = words.findIndex((w, k) => w === 'go' && words[words[k + 1] === '-C' ? k + 3 : k + 1] === 'test');
    if (go >= 0 && words.some(w => /^(\.\/)?((backend|internal|cmd)\/){0,2}\.\.\.$/.test(w)) && !/\s-run[ =]/.test(part)) {
      block('`go test ./...` is the whole suite. Use `go test ./<pkg> -run <Test>`, then scripts/check.sh.');
    }
    const bare = words.findIndex((w, k) => w === 'vitest' && !/^[a-z]/.test(words[k + 1] || '') && (k === 0 || /^(bunx|npx|x|\w+=\S*)$/.test(words[k - 1])));
    const unit = at(['vitest', 'run'], ['vitest', '--run'], ['run', 'test'], ['run', 'check']);
    if ((unit >= 0 && !narrowed(words, unit + 1)) ||
        (bare >= 0 && !words.includes('--run') && !narrowed(words, bare))) block('whole unit suite. Name the files, then scripts/check.sh.');
    const e2e = at(['run', 'e2e'], ['playwright', 'test']);
    if (e2e >= 0 && !narrowed(words, e2e + 1)) block('whole e2e suite. Name the specs; CI runs all of them on the PR.');
  }
}

let data = '';
process.stdin.setEncoding('utf8');
process.stdin.on('data', c => { data += c; });
process.stdin.on('end', () => {
  let input = {};
  try { input = JSON.parse(data); } catch {}
  check((input.tool_input && input.tool_input.command) || '');
});
