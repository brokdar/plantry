import importlib.util
import os
import tempfile
import unittest

_spec = importlib.util.spec_from_file_location(
    "gate_stats", os.path.join(os.path.dirname(os.path.abspath(__file__)), "gate-stats.py"))
assert _spec and _spec.loader
gs = importlib.util.module_from_spec(_spec)
_spec.loader.exec_module(gs)

ROWS = """\
2026-12-01T10:00:00+01:00,full,aaa,100,1
2026-12-01T10:05:00+01:00,full,aaa,120,0
2026-12-01T10:10:00+01:00,full,aaa,110,0
2026-12-01T11:00:00+01:00,fast,bbb,50,0,k1,0,-,implementer
2026-12-01T11:01:00+01:00,fast,bbb,0,0,k1,1,-,orchestrator
2026-12-01T11:02:00+01:00,fast,bbb,60,1,k2,0,e,implementer
2026-12-01T11:03:00+01:00,fast,bbb,55,0,k2,0,e,implementer
2026-11-01T11:03:00+01:00,fast,old,55,0
"""


class GateStatsTest(unittest.TestCase):
    def setUp(self):
        fd, self.path = tempfile.mkstemp(suffix=".csv")
        with os.fdopen(fd, "w") as f:
            f.write(ROWS)

    def tearDown(self):
        os.unlink(self.path)

    def test_counts_failures_repeats_flakes_and_cache_hits(self):
        s = gs.stats(gs.parse(self.path, "2026-11-28"))
        full, fast = s["full"], s["fast"]
        # old rows: keyed by sha; fail -> pass is a flake, the third run a repeat
        self.assertEqual((full["runs"], full["failed"], full["flakes"], full["repeats"]), (3, 1, 1, 1))
        # new rows: the cached run is no repeat and no work; k2 failed then passed
        self.assertEqual((fast["runs"], fast["cache_hits"], fast["repeats"], fast["flakes"]), (4, 1, 0, 1))
        self.assertEqual(fast["by_caller"], {"implementer": 3})
        self.assertEqual(fast["p95_s"], 55)


if __name__ == "__main__":
    unittest.main()
