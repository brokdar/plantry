#!/usr/bin/env node
/**
 * PreToolUse hook (Bash): every PR follows .github/pull_request_template.md.
 *
 * On `gh pr create` and `gh pr edit` it resolves the title and body (--body-file
 * / -F <file>, --body / -b '<text>' or "<text>", or a "$(cat <<'EOF' ... EOF)"
 * heredoc) and runs scripts/check-pr-body.py on them: sections Why, What changed
 * and an optional Notes, short, nothing private (the repo is public).
 * `gh pr create` must run as the agents' GitHub App (`GH_TOKEN=$(agent-token)`),
 * so the owner can approve the PR. A body the hook cannot read (a variable,
 * --fill, stdin) is refused: write it to a file and pass --body-file.
 *
 * CI checks the same rules on every PR (.github/workflows/pr.yml); this hook
 * catches them before anything is published. Fails closed: any error exits 2.
 */
'use strict';

const fs = require('fs');
const path = require('path');
const { spawnSync } = require('child_process');

function block(msg) {
  process.stderr.write(msg + '\n');
  process.exit(2);
}

// value after a flag: a single- or double-quoted string, a heredoc
// substitution, or a bare word. Returns {value, resolved}.
// blank replaces quoted text and heredoc bodies with '_' of the same length, so
// a flag is only found where the shell sees one, never inside the body text,
// and indexes still point into the original command.
function blank(cmd) {
  return cmd
    .replace(/<<-?\s*(['"]?)(\w+)\1[^\n]*\n[\s\S]*?\n\s*\2(?=\s|$)/g, s => s.replace(/[^\n]/g, '_'))
    .replace(/'[^']*'|"(?:[^"\\]|\\.)*"/g, s => '_'.repeat(s.length));
}

function valueAfter(cmd, flags) {
  const scan = blank(cmd);
  for (const flag of flags) {
    const re = new RegExp(`(?:^|\\s)${flag}(?:=|\\s+)`, 'g');
    let m;
    while ((m = re.exec(scan))) {
      const rest = cmd.slice(m.index + m[0].length);
      const here = rest.match(/^"\$\(cat\s+<<-?\s*['"]?(\w+)['"]?\s*\n([\s\S]*?)\n\s*\1\s*\n?\s*\)"/);
      if (here) return { value: here[2], resolved: true };
      if (rest.startsWith("'")) {
        const end = rest.indexOf("'", 1);
        if (end > 0) return { value: rest.slice(1, end), resolved: true };
      }
      if (rest.startsWith('"')) {
        let i = 1, out = '';
        for (; i < rest.length && rest[i] !== '"'; i++) {
          if (rest[i] === '\\' && i + 1 < rest.length) { out += rest[++i]; continue; }
          out += rest[i];
        }
        if (/\$[({A-Za-z_]|`/.test(out)) return { value: out, resolved: false };
        return { value: out, resolved: true };
      }
      const word = rest.match(/^[^\s;&|]+/);
      if (word) return { value: word[0], resolved: !/[$`]/.test(word[0]) };
    }
  }
  return null;
}

function root(cwd) {
  if (process.env.CLAUDE_PROJECT_DIR) return process.env.CLAUDE_PROJECT_DIR;
  const r = spawnSync('git', ['rev-parse', '--show-toplevel'], { cwd, encoding: 'utf8' });
  return r.status === 0 ? r.stdout.trim() : cwd;
}

function check(cwd, title, body, titleOnly) {
  const script = path.join(root(cwd), 'scripts', 'check-pr-body.py');
  if (!fs.existsSync(script)) return; // a checkout without the rule (an old branch)
  const args = ['-I', script];
  if (title !== null) args.push('--title', title);
  if (titleOnly) args.push('--title-only');
  const r = spawnSync('python3', args, { input: body || '', encoding: 'utf8' });
  if (r.error) block(`pr-body hook: could not run ${script}: ${r.error.message}`);
  if (r.status !== 0) {
    block(`Blocked: ${(r.stdout || r.stderr).trim()}\nTemplate: .github/pull_request_template.md ` +
      '(## Why, ## What changed, optional ## Notes). Write the body to a file and pass --body-file.');
  }
}

function main(input) {
  if (input.tool_name !== 'Bash') return;
  const raw = (input.tool_input && input.tool_input.command) || '';
  const cwd = input.cwd || process.cwd();
  const m = raw.match(/\bgh\s+pr\s+(create|edit)\b/);
  if (!m) return;
  const verb = m[1];
  // the gh command's own segment (heredoc bodies span lines, so keep the rest)
  const start = raw.lastIndexOf('\n', m.index) + 1;
  const segStart = Math.max(raw.lastIndexOf('&&', m.index), raw.lastIndexOf(';', m.index), start - 1) + 1;
  const prefix = raw.slice(segStart, m.index);
  const cmd = raw.slice(m.index);

  if (verb === 'create' && !/\bGH_TOKEN="?\$\(agent-token\)"?\s/.test(prefix)) {
    block('Blocked: open PRs as the agents\' GitHub App so the owner can approve them: ' +
      '`GH_TOKEN=$(agent-token) gh pr create --title "<title>" --body-file <file>`.');
  }
  if (verb === 'create' && /\s--fill(-first|-verbose)?\b/.test(blank(cmd))) {
    block('Blocked: --fill skips the PR template. Write the body (Why, What changed, optional Notes) to a file and pass --body-file.');
  }
  const t = valueAfter(cmd, ['--title', '-t']);
  if (t && !t.resolved) block('Blocked: the PR title must be literal text, not a variable or substitution.');
  const title = t ? t.value : null;

  let body = null;
  const f = valueAfter(cmd, ['--body-file', '-F']);
  if (f) {
    if (!f.resolved || f.value === '-') block('Blocked: --body-file needs a literal file path (not stdin or a variable).');
    try {
      body = fs.readFileSync(path.resolve(cwd, f.value), 'utf8');
    } catch (e) {
      block(`Blocked: cannot read the PR body file ${f.value}: ${e.message}`);
    }
  } else {
    const b = valueAfter(cmd, ['--body', '-b']);
    if (b && !b.resolved) block('Blocked: the PR body is a variable or substitution the hook cannot read. Write it to a file and pass --body-file.');
    if (b) body = b.value;
  }

  if (body === null) {
    if (verb === 'create') block('Blocked: gh pr create needs a body that follows .github/pull_request_template.md: pass --body-file <file>.');
    if (title !== null) check(cwd, title, '', true); // a title-only edit
    return;
  }
  check(cwd, title, body, false);
}

let data = '';
process.stdin.setEncoding('utf8');
process.stdin.on('data', c => { data += c; });
process.stdin.on('end', () => {
  try {
    main(JSON.parse(data || '{}'));
  } catch (e) {
    block(`pr-body hook error (${e && e.message}); blocking to be safe.`);
  }
  process.exit(0);
});
