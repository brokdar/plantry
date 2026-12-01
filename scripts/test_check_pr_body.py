import importlib.util
import os
import unittest

_spec = importlib.util.spec_from_file_location(
    "check_pr_body", os.path.join(os.path.dirname(os.path.abspath(__file__)), "check-pr-body.py"))
assert _spec and _spec.loader
cpb = importlib.util.module_from_spec(_spec)
_spec.loader.exec_module(cpb)

GOOD = """## Why
Plates added from a recipe kept the old portions after an undo.

## What changed
- `plate.Service.Revert` restores the portions of every component.
- Regression test `TestRevert_RestoresPortions`.

## Notes
Test budget: none.
"""


class CheckPRBodyTest(unittest.TestCase):
    def test_good_body_passes(self):
        self.assertEqual(cpb.check("plate: undo restores portions", GOOD), [])
        self.assertEqual(cpb.check(None, GOOD.split("## Notes")[0]), [])  # Notes is optional

    def test_structure(self):
        cases = {
            "## What changed\nx\n": "`## Why` is missing",
            "## Why\n\n## What changed\nx\n": "`## Why` is empty",
            "## Why\nx\n## Summary\ny\n## What changed\nz\n": "only `## Why`",
            "## What changed\nx\n## Why\ny\n": "out of order",
            "Intro\n## Why\nx\n## What changed\ny\n": "text before",
            "## Why\n<!-- fill -->\nx\n## What changed\ny\n": "template comment",
            "## Why\nx\n## What changed\ny\n### Details\nz\n": "only `## Why`",
        }
        for body, want in cases.items():
            with self.subTest(body=body):
                self.assertTrue(any(want in p for p in cpb.check(None, body)), cpb.check(None, body))

    def test_public_and_short(self):
        cases = {
            "tested at 192.168.178.80:8090": "LAN address",
            "see /home/me/notes": "home path",
            "logs in /tmp/plantry-gate-3-x": "/tmp path",
            "worktree .claude/worktrees/factory": "worktree",
            "ask someone@example.com": "e-mail",
            "a comprehensive refactor": "marketing",
            "🤖 Generated with Claude Code": "generated-by",
            "PASS vet (2s)\nPASS lint (3s)\nPASS go-test (29s)": "pasted test or gate output",
        }
        for extra, want in cases.items():
            with self.subTest(extra=extra):
                got = cpb.check(None, GOOD + extra + "\n")
                self.assertTrue(any(want in p for p in got), got)
        long = "## Why\n" + "x" * 701 + "\n## What changed\ny\n"
        self.assertTrue(any("at most 700" in p for p in cpb.check(None, long)))
        self.assertTrue(any("72" in p for p in cpb.check("x" * 73, GOOD)))
        self.assertTrue(any("period" in p for p in cpb.check("fix things.", GOOD)))

    def test_package_versions_are_no_email(self):
        self.assertEqual(cpb.check(None, GOOD + "Bumps vite@6.1.0 and @tanstack/router@1.95.2.\n"), [])

    def test_heading_inside_code_fence_is_text(self):
        body = GOOD.replace("Test budget: none.", "```\n# not a heading\n```")
        self.assertEqual(cpb.check(None, body), [])


if __name__ == "__main__":
    unittest.main()
