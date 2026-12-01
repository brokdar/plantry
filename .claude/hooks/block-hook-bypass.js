#!/usr/bin/env node
/**
 * PreToolUse hook (Bash): agents never switch off a check. Exact commands only,
 * no guessing from text, so a command that merely mentions a file or a flag in
 * a string, a commit message or a heredoc is never blocked.
 *
 * Blocks:
 *   1. Skipping git hooks: `--no-verify` (or an abbreviation) on any git
 *      command, `git commit -n`, `SKIP=` (also exported), `GIT_CONFIG_*`
 *      overrides, `core.hooksPath` set by `-c` or `git config`, a git alias
 *      that carries `--no-verify` or `hooksPath`, removing or changing files in
 *      `.git/hooks/`, `prek uninstall`.
 *   2. Bypassing review on GitHub: `--admin`, approving a PR (`gh pr review
 *      --approve` / `-a`), `gh ruleset` changes, `gh workflow disable`,
 *      `gh run rerun` (a re-run hides a flaky test), and any
 *      `gh api` write or GraphQL mutation: for agents `gh api` is read-only.
 *   3. Publishing a credential: agents publish only through `gh pr|issue
 *      create|edit|comment`, `gh pr review` and `gh release create|edit`
 *      (`gh gist` is refused). Their text, heredocs and the files of
 *      --body-file / -F / --notes-file are scanned with the raw patterns of
 *      scripts/secret-patterns.txt. A body the hook cannot read is refused:
 *      a variable, a substitution other than a quoted heredoc
 *      (`"$(cat <<'EOF' ... EOF)"`), or an unquoted heredoc (the shell expands
 *      `$VAR` in it). Use --body-file or a quoted heredoc.
 *
 * What it does not do, by design: protect files. Secret-prevention files are
 * under .github/CODEOWNERS and the ruleset requires the owner's review for
 * them; secrets are caught by gitleaks (commit, push), GitHub push protection
 * and the CI scan (CLAUDE.md "Secrets"). A script file that runs a bypass is
 * not seen here; those server-side layers catch what it would publish.
 *
 * Exit 2 = blocked (reason on stderr). Fails closed: an internal error blocks.
 */
'use strict';

const fs = require('fs');
const path = require('path');

function block(msg) {
  process.stderr.write(`Blocked: ${msg}. Do not switch off a check: fix what it flags ` +
    '(a real secret: remove it from the commit and rotate it, see "Secrets" in CLAUDE.md).\n');
  process.exit(2);
}

// commands splits a command line into commands of words ({t: text, q: quoted}).
// Heredoc bodies are data and dropped; the raw text is scanned for credentials
// separately. `$(...)` stays part of its word; |, ;, &, ( and ) end a command.
function commands(src) {
  const text = src.replace(/<<-?\s*(['"]?)(\w+)\1[^\n]*\n[\s\S]*?\n\s*\2\s*(\n|$)/g, ' __HEREDOC__\n');
  const out = [[]];
  let w = null;
  const end = () => { if (w) { out[out.length - 1].push(w); w = null; } };
  for (let i = 0; i < text.length; i++) {
    const c = text[i];
    if (c === "'" || c === '"') {
      const j = text.indexOf(c, i + 1);
      w = w || { t: '', q: false };
      w.t += j < 0 ? text.slice(i + 1) : text.slice(i + 1, j);
      w.q = true;
      i = j < 0 ? text.length : j;
    } else if (c === '$' && text[i + 1] === '(') {
      let depth = 0, j = i + 1;
      for (; j < text.length; j++) {
        if (text[j] === '(') depth++;
        else if (text[j] === ')' && --depth === 0) break;
      }
      w = w || { t: '', q: false };
      w.t += text.slice(i, j + 1);
      i = j;
    } else if (c === '\\' && i + 1 < text.length) {
      w = w || { t: '', q: false };
      w.t += text[++i];
    } else if (/\s/.test(c)) {
      end();
      if (c === '\n') out.push([]);
    } else if ('|;&()'.includes(c)) {
      end(); out.push([]);
    } else {
      w = w || { t: '', q: false };
      w.t += c;
    }
  }
  end();
  return out.filter(cmd => cmd.length);
}

// split peels leading VAR=value words and wrappers (env, sudo, xargs, ...).
const WRAPPERS = new Set(['env', 'sudo', 'time', 'nohup', 'command', 'exec', 'timeout', 'nice', 'xargs', 'mise', 'x']);
function split(cmd) {
  const env = [];
  let i = 0;
  for (; i < cmd.length; i++) {
    const t = cmd[i].t;
    if (/^[A-Za-z_][A-Za-z0-9_]*=/.test(t)) { env.push(t.split('=')[0]); continue; }
    if (WRAPPERS.has(path.basename(t)) || t === '--') continue;
    break;
  }
  return { env, name: cmd[i] ? path.basename(cmd[i].t) : '', args: cmd.slice(i + 1) };
}

const HOOK_ENV = name => name === 'SKIP' || name.startsWith('GIT_CONFIG_');
const NO_VERIFY = t => t.length >= 5 && t.startsWith('--no-v') && '--no-verify'.startsWith(t.split('=')[0]);
const COMMIT_VALUE_FLAGS = 'mFCct'; // short options of git commit that take a value
const HOOKS_DIR = /(^|\/)\.git\/hooks(\/|$)/;

function checkGit({ env, args }) {
  if (env.some(HOOK_ENV)) block('SKIP= and GIT_CONFIG_* switch off the git hooks');
  const flags = args.map(a => a.t); // git reads an option the same quoted or not
  let k = 0;
  while (k < flags.length && flags[k].startsWith('-')) {
    const f = flags[k];
    if ((f === '-c' && /^core\.hookspath=/i.test(flags[k + 1] || '')) || /^-ccore\.hookspath=/i.test(f) ||
        /^--config-env=core\.hookspath/i.test(f)) block('core.hooksPath switches off the git hooks');
    k += ['-C', '-c', '--git-dir', '--work-tree', '--namespace'].includes(f) ? 2 : 1;
  }
  const sub = flags[k] || '';
  const rest = flags.slice(k + 1);
  if (flags.some(NO_VERIFY)) block('--no-verify skips the git hooks');
  if (sub === 'commit') {
    for (const f of rest) {
      if (!/^-[A-Za-z]+$/.test(f)) continue;
      for (const ch of f.slice(1)) {
        if (ch === 'n') block('git commit -n skips the git hooks');
        if (COMMIT_VALUE_FLAGS.includes(ch)) break;
      }
    }
  }
  if (sub === 'config') {
    if (rest.some(a => a.startsWith('--unset'))) return; // unsetting restores the default
    const i = rest.findIndex(a => /^core\.hookspath$/i.test(a));
    if (i >= 0 && rest[i + 1] !== undefined) block('core.hooksPath switches off the git hooks');
    const al = rest.findIndex(a => /^alias\./i.test(a));
    if (al >= 0 && /no-v|hookspath/i.test(rest.slice(al + 1).join(' '))) block('a git alias that skips the hooks');
  }
}

const APPROVE = 'an approval is the owner\'s code-owner review, never an agent\'s';
const PUBLISH = { pr: ['create', 'edit', 'comment', 'review'], issue: ['create', 'edit', 'comment'], release: ['create', 'edit'] };
const TEXT_FLAGS = new Set(['--body', '-b', '--title', '-t', '--notes', '-n']);
const FILE_FLAGS = new Set(['--body-file', '-F', '--notes-file']);
const QUOTED_HEREDOC_SUB = /^\$\(\s*cat\s+__HEREDOC__\s*\)$/;

function checkGh({ args }, raw, cwd) {
  const a = args.map(x => x.t);
  let i = 0;
  while (i < a.length && a[i].startsWith('-')) i += (a[i] === '-R' || a[i] === '--repo') ? 2 : 1;
  const group = a[i] || '', sub = a[i + 1] || '';
  const rest = a.slice(i + 2);
  if (a.includes('--admin')) block('gh --admin bypasses the merge requirements');
  if (group === 'pr' && sub === 'review' &&
      rest.some(t => /^--approve(=|$)/.test(t) || /^-[A-Za-z]*a[A-Za-z]*$/.test(t))) block(APPROVE);
  if (group === 'ruleset' && !['list', 'view', 'check'].includes(sub)) block('gh ruleset changes the branch rules');
  if (group === 'workflow' && sub === 'disable') block('gh workflow disable switches off a CI check');
  if (group === 'gist') block('agents do not publish gists');
  if (group === 'run' && sub === 'rerun') block('a CI re-run turns a flaky test green and hides it: fix its root cause and push (CLAUDE.md "Flaky tests")');
  if (group === 'api') {
    const all = a.slice(i + 1);
    const m = all.findIndex(t => t === '-X' || t === '--method');
    const method = (m >= 0 ? all[m + 1] || '' : (all.find(t => /^(-X|--method=)./.test(t)) || '').replace(/^(-X|--method=)/, '')).toUpperCase();
    const fields = all.some(t => /^(-f|-F|--field|--raw-field|--input)(=|$)/.test(t));
    const readOnly = 'gh api is read-only for agents: write through gh pr, gh issue or gh release';
    if (all.some(t => /^graphql$/i.test(t))) {
      // GraphQL always POSTs: a query is a read, a mutation (or a query the hook cannot read) is not
      if (/\bmutation\b/i.test(all.join(' ')) || all.some(t => t === '--input' || /=@/.test(t))) block(readOnly);
    } else if ((method && method !== 'GET') || (!method && fields)) {
      block(readOnly);
    }
  }
  if ((PUBLISH[group] || []).includes(sub)) {
    const heredocs = [...raw.matchAll(/<<-?\s*(['"]?)(\w+)\1/g)];
    if (heredocs.some(h => !h[1])) block('an unquoted heredoc expands $VAR in the published text: quote it (<<\'EOF\')');
    let text = raw;
    for (let k = 0; k < args.length; k++) {
      const t = args[k].t;
      const eq = t.indexOf('=');
      const flag = eq > 0 ? t.slice(0, eq) : t;
      const val = eq > 0 ? { t: t.slice(eq + 1) } : args[k + 1];
      if (!val || !(TEXT_FLAGS.has(flag) || FILE_FLAGS.has(flag))) continue;
      if (FILE_FLAGS.has(flag)) {
        if (val.t === '-' || /[$`]/.test(val.t)) block(`${flag} needs a literal file path`);
        try { text += '\n' + fs.readFileSync(path.resolve(cwd, val.t), 'utf8'); } catch (e) { block(`cannot read ${val.t}: ${e.code || e.message}`); }
      } else if (/\$[({A-Za-z_]|`/.test(val.t) && !QUOTED_HEREDOC_SUB.test(val.t.trim())) {
        block(`the ${flag} text is a variable or substitution the hook cannot read: write it to a file and pass --body-file`);
      }
    }
    const hit = secretIn(text);
    if (hit) block(`the text of gh ${group} ${sub} matches a credential pattern (${hit})`);
  }
}

const HOOK_FILE_CMDS = new Set(['rm', 'mv', 'cp', 'ln', 'chmod', 'chown', 'truncate', 'tee', 'install', 'unlink', 'shred']);

let patterns = null;
function secretIn(text) {
  if (!patterns) {
    patterns = [];
    const f = path.join(__dirname, '..', '..', 'scripts', 'secret-patterns.txt');
    for (const line of fs.readFileSync(f, 'utf8').split('\n')) {
      const [scope, pat] = line.split('\t');
      if (scope === 'raw' && pat) patterns.push(new RegExp(pat));
    }
  }
  const re = patterns.find(r => r.test(text));
  return re ? re.source.slice(0, 40) : null;
}

function decide(input) {
  if (input.tool_name !== 'Bash') return;
  const raw = (input.tool_input && input.tool_input.command) || '';
  const cwd = input.cwd || process.cwd();
  if (/>\s*\S*\.git\/hooks\//.test(raw.replace(/<<-?\s*(['"]?)(\w+)\1[^\n]*\n[\s\S]*?\n\s*\2\s*(\n|$)/g, ''))) {
    block('writing into .git/hooks/ changes the git hooks');
  }
  // `bash -c '...'` (also -lc, -ec, ...) and `eval '...'` run their string: check it too
  const lines = [raw];
  for (const cmd of commands(raw)) {
    const s = split(cmd);
    if (['bash', 'sh', 'zsh', 'dash'].includes(s.name)) {
      const c = s.args.findIndex(x => /^-[a-z]*c[a-z]*$/.test(x.t));
      if (c >= 0 && s.args[c + 1]) lines.push(s.args[c + 1].t);
    }
    if (s.name === 'eval') lines.push(s.args.map(x => x.t).join(' '));
  }
  for (const line of lines) {
    for (const cmd of commands(line)) {
      const s = split(cmd);
      if (s.name === 'export' && s.args.some(x => HOOK_ENV(x.t.split('=')[0]))) block('exporting SKIP or GIT_CONFIG_* switches off the git hooks');
      if (HOOK_FILE_CMDS.has(s.name) && s.args.some(x => HOOKS_DIR.test(x.t))) block('changing .git/hooks/ switches off the git hooks');
      if (s.name === 'git') checkGit(s);
      else if (s.name === 'prek') {
        if (s.env.some(HOOK_ENV)) block('SKIP= skips prek hooks');
        if (s.args[0] && s.args[0].t === 'uninstall') block('prek uninstall removes the git hooks');
      } else if (s.name === 'gh') checkGh(s, raw, cwd);
    }
  }
}

let data = '';
process.stdin.setEncoding('utf8');
process.stdin.on('data', c => { data += c; });
process.stdin.on('end', () => {
  try {
    decide(JSON.parse(data || '{}'));
  } catch (e) {
    process.stderr.write(`block-hook-bypass error (${e && e.message}); blocking to be safe.\n`);
    process.exit(2);
  }
  process.exit(0);
});
