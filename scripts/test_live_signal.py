"""Tests of scripts/live-signal.py against a fake instance."""
import importlib.util
import os
import pathlib
import subprocess
import tempfile
import unittest
from unittest import mock

spec = importlib.util.spec_from_file_location("live_signal", pathlib.Path(__file__).with_name("live-signal.py"))
ls = importlib.util.module_from_spec(spec)
spec.loader.exec_module(ls)


def event(i, fp="f1", level="error", build="1+old", source="http", **kw):
    return {"id": i, "at": f"2026-12-17T10:00:{i % 60:02d}Z", "source": source, "level": level, "step": "GET /api/foods", "class": "boom",
            "fp_version": 1, "fingerprint": fp, "build": build, "request_id": f"r{i}", "status": 500, "duration_ms": 3,
            "detail": "no such table", "attrs": {"frame": "handlers.Get"}, **kw}


class Fake:
    """Serves the API the collector reads, 2 events a page."""

    def __init__(self):
        self.log_id, self.events, self.reports, self.foods, self.runs, self.calls = "log1", [], [], [], [], []

    def get(self, path):
        self.calls.append(path)
        route, _, query = path.partition("?")
        q = dict(kv.split("=") for kv in query.split("&") if kv)
        if route == "/api/diagnostics":
            return {"log_id": self.log_id, "last_event_id": max([e["id"] for e in self.events], default=0),
                    "events": [e for e in self.events if e["id"] > int(q["since"])][:2],
                    "reports": [r for r in self.reports if r["id"] > int(q["reports_since"])],
                    "requests": [{"hour": "2026-12-17T10:00:00Z", "build": "1+old", "method": "GET", "route": "/api/foods", "status_class": 2,
                                  "requests": 40, "sum_ms": 80, "max_ms": 9, "le_100": 40, "le_300": 40, "le_1000": 40, "le_3000": 40}],
                    "version": "1", "commit": "old", "schema_version": 82, "now": "x",
                    "recorder": {"build": "1+old", "started_at": "x", "dropped": 0, "suppressed": 0},
                    "counts": {"ingredients": 1, "recipes": 1, "plates": 0, "ai_runs": 0}}
        if route == "/api/foods":
            o = int(q["offset"])
            return {"total": len(self.foods), "items": self.foods[o:o + 2]}
        if route.startswith("/api/foods/"):
            return next(f for f in self.foods if f["id"] == int(route.rsplit("/", 1)[1]))
        if route == "/api/ai/runs":
            return {"items": self.runs, "next_cursor": None}
        return {"error_key": "error.ai.refused"}


class Collector(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.db = ls.open_state(pathlib.Path(self.tmp.name))
        self.addCleanup(self.db.close)
        self.app = Fake()

    def pull(self, fixed_builds=()):
        return ls.pull(self.db, self.app, lambda build, fix: build in fixed_builds)

    def status(self, fp):
        return self.db.execute("SELECT status, hits FROM bugs WHERE fingerprint = ?", (fp,)).fetchone()

    def test_news_once_then_silence(self):
        self.app.events = [event(i) for i in range(1, 6)] + [event(6, "f2", "warn"), event(7, "f3", "info")]
        text = self.pull()
        self.assertIn("5x of 40 requests", text)
        self.assertIn("f2", text)
        self.assertNotIn("f3", text)
        self.assertEqual(self.pull(), "")
        self.app.events.append(event(8))
        self.assertEqual(self.pull(), "", "a known bug is not news again")
        self.assertEqual(tuple(self.status("f1")), ("new", 6))

    def test_pulling_the_same_range_twice_counts_once(self):
        self.app.events = [event(1), event(2)]
        self.pull()
        ls.set_meta(self.db, "since", 0)
        self.assertEqual(self.pull(), "")
        self.assertEqual(self.status("f1")["hits"], 2)

    def test_reopens_only_on_a_build_with_the_fix(self):
        self.app.events = [event(1)]
        self.pull()
        self.db.execute("UPDATE bugs SET status = 'fixed', fix_commit = 'abc'")
        self.app.events.append(event(2))
        self.assertEqual(self.pull(("1+new",)), "", "the old build still has the bug")
        self.assertEqual(self.status("f1")["status"], "fixed")
        self.app.events.append(event(3, build="1+new"))
        self.assertIn("Reopened", self.pull(("1+new",)))
        self.assertEqual(self.status("f1")["status"], "reopened")

    def test_a_new_database_is_read_from_its_start(self):
        self.app.events = [event(i) for i in range(1, 5)]
        self.pull()
        self.app.log_id, self.app.events = "log2", [event(1, "f9")]
        self.assertIn("f9", self.pull())

    def test_a_restored_backup_is_read_again(self):
        self.app.events = [event(i) for i in range(1, 5)]
        self.pull()
        self.app.events = [event(1), event(2, "f8", at="2026-12-18T00:00:00Z")]
        self.assertIn("f8", self.pull())
        self.assertEqual(self.status("f1")["hits"], 4)

    def test_user_reports_and_failed_runs(self):
        self.app.reports = [{"id": 1, "at": "t", "build": "1+old", "category": "wrong_data", "note": "9000 kcal?", "path": "/recipes/12",
                             "route": "/recipes/$id", "viewport": "1x1", "bundle": "b",
                             "errors": [{"at": "t", "method": "GET", "path": "/foods/12", "status": 500, "message_key": "error.server", "request_id": "r1"}]}]
        self.app.runs = [{"id": 3, "kind": "chat", "status": "error"}, {"id": 2, "kind": "chat", "status": "ok"}]
        text = self.pull()
        for want in ("9000 kcal?", "/recipes/12", "request_id=r1", "1x chat: error.ai.refused (run 3)"):
            self.assertIn(want, text)
        self.assertEqual(self.pull(), "")

    def test_one_cause_is_one_entry(self):
        self.app.events = [
            event(1, "call", source="log", step="ai.llm.call", detail="401 invalid api key", request_id="r1"),
            event(2, "end", source="log", step="ai.run.end", detail="", request_id="r1"),
            event(3, "other", source="log", step="off search", detail="status 503", request_id="r1"),
            event(4, "http", step="POST /extract", detail="extract: 401 invalid api key", request_id="r2"),
        ]
        text = self.pull()
        self.assertEqual(2, text.count("\n- `"), text)
        self.assertIn("\n- `http`", text)
        self.assertIn("also logged as `call`", text)
        self.assertIn("\n- `other`", text)  # its own failure, though in the same request

    def test_a_short_text_joins_only_within_a_request(self):
        self.app.events = [
            event(1, "long", step="POST /a", detail="reading body: unexpected EOF", request_id="r1"),
            event(2, "short", step="POST /b", detail="EOF", request_id="r2"),
        ]
        self.assertIn("\n- `short`", self.pull())

    def test_a_status_on_a_cause_covers_all_its_entries(self):
        key = "anthropic: 401 authentication_error: invalid x-api-key"
        self.app.events = [
            event(1, "head", step="POST /extract", detail=f"import fallback: {key}", request_id="r1"),
            event(2, "call", source="log", step="match: call", detail=key, request_id="r2"),
            event(3, "llm", source="log", step="ai.llm.call", detail="", request_id="r2"),
            event(4, "other", step="POST /plan", detail="plan: database is locked", request_id="r2"),
        ]
        self.pull()
        with mock.patch.dict(os.environ, {"PLANTRY_LIVE_DIR": self.tmp.name}):
            self.assertEqual(0, ls.main(["set", "head", "known", "--note", "expired key"]))
        self.assertEqual(["known", "known", "known", "new"], [self.status(fp)["status"] for fp in ("head", "call", "llm", "other")])
        report = ls.render_report(self.db)
        new = report.split("## New")[1].split("##")[0]
        self.assertIn("`other`", new)  # another cause in a shared request stays new
        self.assertNotIn("`call`", new)
        self.assertNotIn("`llm`", new)

    def test_a_status_leaves_a_cause_of_another_status_alone(self):
        key = "anthropic: 401 authentication_error: invalid x-api-key"
        self.app.events = [event(1, "old", step="POST /extract", detail=f"import fallback: {key}", request_id="r1")]
        self.pull()
        with mock.patch.dict(os.environ, {"PLANTRY_LIVE_DIR": self.tmp.name}):
            self.assertEqual(0, ls.main(["set", "old", "fixed", "--commit", "abc1234"]))
        self.app.events.append(event(2, "again", source="log", step="match: call", detail=key, request_id="r2"))
        self.pull()
        with mock.patch.dict(os.environ, {"PLANTRY_LIVE_DIR": self.tmp.name}):
            self.assertEqual(0, ls.main(["set", "again", "known"]))
        self.assertEqual(["fixed", "known"], [self.status(fp)["status"] for fp in ("old", "again")])

    def test_food_findings_appear_and_go(self):
        leaf = {"id": 1, "kind": "leaf", "name": "Butter", "updated_at": "a", "kcal_100g": 74, "fat_100g": 82, "protein_100g": 1, "carbs_100g": 1}
        self.app.foods = [leaf]
        self.assertIn("Butter: 74 kcal, but its macros give", self.pull())
        self.assertEqual(self.pull(), "")
        self.app.foods = [{**leaf, "kcal_100g": 741, "updated_at": "b"}]
        self.assertEqual(self.pull(), "")
        self.assertEqual(self.db.execute("SELECT count(*) FROM findings").fetchone()[0], 0)
        self.app.foods = []
        self.pull()
        self.assertEqual(self.db.execute("SELECT count(*) FROM foods").fetchone()[0], 0)

    def test_report_renders(self):
        self.assertIn("Nothing pulled", ls.render_report(self.db))
        self.app.events = [event(1)]
        self.pull()
        text = ls.render_report(self.db)
        self.assertIn("## New", text)
        self.assertIn("| GET /api/foods | 40 | 0 |", text)


class Checks(unittest.TestCase):
    def codes(self, **f):
        return [c for c, _ in ls.check_food({"kind": "leaf", "name": "x", **f})]

    def test_ingredients(self):
        self.assertEqual(self.codes(), ["no_nutrition"])
        self.assertEqual(self.codes(kcal_100g=52, carbs_100g=14, protein_100g=0.3, fat_100g=0.2, fiber_100g=2.4), [])
        self.assertEqual(self.codes(kcal_100g=884, fat_100g=100), [])
        self.assertEqual(self.codes(kcal_100g=0), [])
        self.assertEqual(self.codes(kcal_100g=3700, carbs_100g=80), ["kcal_high", "kcal_vs_macros"])

    def test_alcohol_is_energy_the_macros_do_not_hold(self):
        wine = {"kcal_100g": 82, "protein_100g": 0.07, "carbs_100g": 2.6}
        self.assertEqual(self.codes(name="Weißwein", **wine), [])
        self.assertEqual(self.codes(name="Vin blanc", names={"en": "White wine"}, **wine), [])
        self.assertEqual(self.codes(name="Rum", kcal_100g=231), [])
        self.assertEqual(self.codes(name="Wodka", kcal_100g=231), [])
        self.assertEqual(self.codes(name="Eierlikör", kcal_100g=280, protein_100g=4, fat_100g=6, carbs_100g=20), [])
        self.assertEqual(self.codes(name="Zorbel", **wine), ["kcal_vs_macros"])
        self.assertEqual(self.codes(name="Schwein", kcal_100g=300, protein_100g=20, fat_100g=5), ["kcal_vs_macros"])

    def test_recipes(self):
        line = {"child_id": 5, "child_name": "Salz", "amount": 1, "unit": "pinch", "grams": 0, "to_taste": True}
        good = {"kind": "composed", "role": "main", "instructions": [1], "reference_portions": 2, "per_portion": {"kcal": 600, "complete": True}}
        self.assertEqual(self.codes(**good, children=[line]), [])
        self.assertEqual(self.codes(**good, children=[{**line, "to_taste": False}]), ["no_weight:5"])
        self.assertEqual(self.codes(**good, children=[{**line, "to_taste": False, "grams": 5000}]), ["heavy_line:5"])
        self.assertEqual(self.codes(kind="composed"), ["no_ingredients", "no_steps"])


class Contains(unittest.TestCase):
    def test_git_ancestry(self):
        with tempfile.TemporaryDirectory() as d:
            def git(*a):
                return subprocess.run(["git", "-C", d, "-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "core.hooksPath=/dev/null", *a],
                                      check=True, capture_output=True, text=True).stdout.strip()
            git("init", "-q")
            git("commit", "-q", "--allow-empty", "-m", "a")
            first = git("rev-parse", "HEAD")
            git("commit", "-q", "--allow-empty", "-m", "b")
            second = git("rev-parse", "HEAD")
            self.assertTrue(ls.contains("1+" + second, first, d))
            self.assertIs(ls.contains("1+" + first, second, d), False)
            self.assertTrue(ls.contains("1+" + first[:8], first, d))
            self.assertIsNone(ls.contains("1+0123abcd", first, d))


if __name__ == "__main__":
    unittest.main()
