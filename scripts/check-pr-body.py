#!/usr/bin/env python3
"""Every PR follows .github/pull_request_template.md, and the text is public.

    python3 -I scripts/check-pr-body.py [--title TITLE] < body.md
    PR_TITLE=... PR_BODY=... python3 -I scripts/check-pr-body.py --env   (CI)

Rules (exit 1 with one line per problem):
- Sections `## Why`, `## What changed` and an optional `## Notes`, in that
  order, no other headings; Why and What changed are not empty; no template
  comment is left.
- Short: each section has a length cap, no pasted logs or gate output (CI is
  the record), no long code blocks.
- Public: no LAN addresses, home or tmp paths, worktree paths or e-mail
  addresses (the repo is public), no generated-by lines, no marketing words.
- Title: at most 72 characters, no trailing period.
Secrets are checked separately (block-hook-bypass.js, GitHub push protection).
"""
import argparse
import os
import re
import sys

SECTIONS = ["Why", "What changed", "Notes"]
REQUIRED = {"Why", "What changed"}
MAX_CHARS = {"Why": 700, "What changed": 2500, "Notes": 1500}

PRIVATE = [
    (re.compile(r"\b(10\.\d{1,3}|192\.168|172\.(1[6-9]|2\d|3[01]))\.\d{1,3}\.\d{1,3}\b"), "a LAN address"),
    (re.compile(r"(/home/|/Users/|[A-Za-z]:\\Users\\|~/)"), "a home path"),
    (re.compile(r"/tmp/\S+"), "a /tmp path"),
    (re.compile(r"\.claude/(worktrees|projects)/"), "a local worktree or session path"),
    (re.compile(r"\b[\w.+-]+@[\w-]+(\.[\w-]+)*\.[A-Za-z]{2,}\b"), "an e-mail address"),
]
FLUFF = [
    (re.compile(r"generated with|co-authored-by|🤖", re.I), "a generated-by line"),
    (re.compile(r"\b(comprehensive|robust|seamless(ly)?|leverag\w*|cutting[- ]edge|state[- ]of[- ]the[- ]art|"
                r"game[- ]chang\w*|delve|elevate)\b", re.I), "a marketing word"),
]
GOOD_SHAPE = "## Why\nx\n\n## What changed\ny\n"
LOG_LINE = re.compile(r"^\s*(PASS|FAIL|ok|---|SKIP|ℹ|✔|✘)\s+\S", re.M)


def sections(body):
    """Split into (heading, text) in order; text before the first heading is ''."""
    out, cur, buf = [], "", []
    for line in body.splitlines():
        m = re.match(r"^(#{1,6})\s+(.*?)\s*$", line)
        if m and not in_fence(buf):
            out.append((cur, "\n".join(buf)))
            cur, buf = (m.group(1), m.group(2)), []
        else:
            buf.append(line)
    out.append((cur, "\n".join(buf)))
    return out


def in_fence(lines):
    return sum(1 for l in lines if l.lstrip().startswith("```")) % 2 == 1


def check(title, body):
    problems = []
    if title is not None:
        if len(title) > 72:
            problems.append(f"title is {len(title)} characters (at most 72)")
        if title.rstrip().endswith("."):
            problems.append("title ends with a period")
    if "<!--" in body:
        problems.append("a template comment (<!-- ... -->) is left: replace or delete it")
    parts = sections(body)
    if parts[0][1].strip():
        problems.append("text before `## Why`: the body starts with `## Why`")
    seen = []
    for head, text in parts[1:]:
        level, name = head
        if level != "##" or name not in SECTIONS:
            problems.append(f"heading `{level} {name}`: only `## Why`, `## What changed` and `## Notes` are allowed")
            continue
        if name in seen:
            problems.append(f"`## {name}` appears twice")
        seen.append(name)
        stripped = text.strip()
        if name in REQUIRED and not stripped:
            problems.append(f"`## {name}` is empty")
        if len(stripped) > MAX_CHARS[name]:
            problems.append(f"`## {name}` is {len(stripped)} characters (at most {MAX_CHARS[name]}): keep what a reviewer needs")
    for name in REQUIRED:
        if name not in seen:
            problems.append(f"`## {name}` is missing")
    order = [s for s in SECTIONS if s in seen]
    if [s for s in seen if s in SECTIONS] != order:
        problems.append("sections are out of order: Why, What changed, Notes")
    if len(LOG_LINE.findall(body)) >= 3:
        problems.append("pasted test or gate output: CI is the record, leave logs out")
    for block in re.findall(r"```.*?```", body, re.S):
        if block.count("\n") > 12:
            problems.append("a code block longer than 10 lines: link to the file instead")
            break
    text = (title or "") + "\n" + body
    for rx, what in PRIVATE + FLUFF:
        m = rx.search(text)
        if m:
            problems.append(f"{what} ({m.group(0)!r}): the PR is public and to the point")
    return problems


def main(argv=None):
    ap = argparse.ArgumentParser()
    ap.add_argument("--title")
    ap.add_argument("--env", action="store_true", help="read PR_TITLE and PR_BODY from the environment")
    ap.add_argument("--title-only", action="store_true", help="check only the title (gh pr edit --title)")
    a = ap.parse_args(argv)
    if a.title_only:
        problems = [p for p in check(a.title, GOOD_SHAPE) if p.startswith("title")]
        for p in problems:
            print("  - " + p)
        return 1 if problems else 0
    if a.env:
        title, body = os.environ.get("PR_TITLE", ""), os.environ.get("PR_BODY", "")
    else:
        title, body = a.title, sys.stdin.read()
    problems = check(title, body.replace("\r\n", "\n"))
    if problems:
        print("PR text does not follow .github/pull_request_template.md:")
        for p in problems:
            print("  - " + p)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
