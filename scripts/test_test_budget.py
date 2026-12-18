"""Unit tests for the single-test load correction in test-budget.py.
Run: python3 -I -m unittest discover -s scripts -p test_test_budget.py"""
import importlib.util
import os
import unittest
from unittest import mock

spec = importlib.util.spec_from_file_location("tb", os.path.join(os.path.dirname(os.path.abspath(__file__)), "test-budget.py"))
tb = importlib.util.module_from_spec(spec)
spec.loader.exec_module(tb)
spec = importlib.util.spec_from_file_location("ce", os.path.join(os.path.dirname(os.path.abspath(__file__)), "cpu-exec.py"))
ce = importlib.util.module_from_spec(spec)
spec.loader.exec_module(ce)
CAP = 10


def over(elapsed):
    return sorted(k for k, v in tb.leaf_wall(elapsed).items() if v > CAP)


class LeafWall(unittest.TestCase):
    def setUp(self):
        tb.PKG_SPEED.clear()
        tb.FACTOR = 1.0
        patch = mock.patch.dict(os.environ)
        patch.start()
        self.addCleanup(patch.stop)
        os.environ.pop("CI", None)

    def test_ci_counts_a_leaf_in_full(self):
        os.environ["CI"] = "1"
        tb.PKG_SPEED["pkg"] = 3.0
        self.assertEqual(over({"pkg.TestWaits": 10.5}), ["pkg.TestWaits"])

    def test_idle_waiting_leaf_in_parallel_package_fails(self):
        el = {f"pkg.TestP{i}": 5.0 for i in range(100)}
        el["pkg.TestWaits"] = 12.0
        tb.PKG_SPEED["pkg"] = 1.05  # 20 CPU-s package, near baseline speed
        self.assertEqual(over(el), ["pkg.TestWaits"])

    def test_cpu_leaf_on_a_5x_slower_machine_passes(self):
        tb.PKG_SPEED["pkg"] = 3.0  # clamped slowdown
        self.assertEqual(over({"pkg.TestCPU": 6.5}), [])

    def test_no_calibration_is_raw_wall_time(self):
        self.assertEqual(over({"pkg.TestSlow": 10.5}), ["pkg.TestSlow"])

    def test_faster_machine_never_stretches_a_time(self):
        tb.PKG_SPEED["pkg"] = 0.5
        self.assertEqual(over({"pkg.TestSlow": 10.5}), ["pkg.TestSlow"])


if __name__ == "__main__":
    unittest.main()


class GoCpu(unittest.TestCase):
    """A binary too short to probe is scaled by the run's typical probed speed, not the idle end-of-run one."""

    def setUp(self):
        tb.PKG_SPEED.clear()
        tb.FACTOR = 1.0
        self.addCleanup(setattr, tb, "base_calib", tb.base_calib)
        tb.base_calib = lambda: 1.0

    def cpu(self, recs):
        import json
        import tempfile

        with tempfile.NamedTemporaryFile("w", suffix=".jsonl", delete=False) as f:
            for pkg, cpu, calib, *probing in recs:
                rec = {"dir": os.path.join(tb.ROOT, "backend", pkg), "cpu_s": cpu}
                if calib:
                    rec["calib_s"] = calib
                if probing:
                    rec["probing"] = True
                f.write(json.dumps(rec) + "\n")
        self.addCleanup(os.unlink, f.name)
        return tb.go_cpu(f.name)

    def test_unprobed_binary_takes_the_median_own_speed(self):
        got = self.cpu([("a", 20.0, 2.0), ("b", 10.0, 1.0), ("c", 12.0, 3.0), ("d", 1.0, None)])
        self.assertEqual({k: round(v, 2) for k, v in got.items()}, {"a": 10.0, "b": 10.0, "c": 4.0, "d": 0.5})

    def test_unprobed_package_has_no_package_speed(self):
        self.cpu([("a", 20.0, 2.0), ("d", 1.0, None)])
        self.assertEqual(set(tb.PKG_SPEED), {"a"})

    def test_probing_without_any_probe_fails_in_ci_and_notes_locally(self):
        tb.failures.clear()
        tb.notes.clear()
        with mock.patch.dict(os.environ, {"CI": "1"}):
            self.cpu([("a", 3.0, None, True)])
        self.assertEqual(len(tb.failures), 1)
        tb.failures.clear()
        with mock.patch.dict(os.environ):
            os.environ.pop("CI", None)
            self.cpu([("a", 3.0, None, True)])
        self.assertEqual((len(tb.failures), len(tb.notes)), (0, 1))
        tb.notes.clear()

    def test_without_any_probe_nothing_is_scaled(self):
        self.assertEqual(self.cpu([("a", 3.0, None)]), {"a": 3.0})


class Speed(unittest.TestCase):
    """cpu-exec.py: the median of the in-run probes, nothing for a binary that ended before the first."""

    def test_no_samples_means_the_runs_typical_speed(self):
        self.assertIsNone(ce.speed([]))

    def test_one_sample(self):
        self.assertEqual(ce.speed([0.7]), 0.7)

    def test_median_not_best(self):
        self.assertEqual(ce.speed([0.4, 1.0, 0.9, 1.1]), 0.95)
        self.assertEqual(ce.speed([0.4, 1.0, 1.1]), 1.0)


class StaleBaseline(unittest.TestCase):
    """A budget entry follows its package: grown far past, it fails until re-baselined."""

    def setUp(self):
        tb.FACTOR = 1.0
        tb.failures.clear()

    def check(self, entry, value, tests, write=False):
        return tb.check_entry("go", "cmd/x", entry, value, tests, 0.25, "cpu_s", write, [])

    def test_grown_far_past_fails_with_the_measured_entry(self):
        self.assertIsNone(self.check({"cpu_s": 0.2, "tests": 6}, 1.4, 19))
        self.assertEqual(len(tb.failures), 1)
        self.assertIn('{"tests": 19, "cpu_s": 1.4}', tb.failures[0])

    def test_a_few_new_tests_are_no_stale_baseline(self):
        self.check({"cpu_s": 1.1, "tests": 19}, 1.2, 22)
        self.assertEqual(tb.failures, [])

    def test_write_rebaselines_a_stale_entry_within_its_allowance(self):
        self.assertEqual(self.check({"cpu_s": 0.2, "tests": 6}, 1.0, 19, write=True), {"tests": 19, "cpu_s": 1.0})
        self.assertEqual(tb.failures, [])
