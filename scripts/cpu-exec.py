#!/usr/bin/env python3
"""go test -exec wrapper: runs one test binary and records its CPU time.

    go test -exec "$PWD/../scripts/cpu-exec.py" ./...

Appends {"dir": <package dir>, "cpu_s": <user+sys>} to $GO_TEST_CPU_LOG.
go test runs each binary in its package directory, so the working directory
names the package. CPU time, unlike wall time, does not depend on how many
cores the machine has or what else runs, which makes it the budget unit of
scripts/test-budget.py.
"""
import json
import os
import statistics
import subprocess
import sys
import time

# CI's runner has 4 vCPUs and is the reference machine. On a many-core machine
# under load every test binary otherwise starts one scheduler thread per core;
# the idle ones spin and the CPU seconds grow with the machine's load.
env = dict(os.environ)
env.setdefault("GOMAXPROCS", "4")
# CPU seconds depend on the machine's speed while the binary ran: GitHub's
# runners are four CPU generations (the same test binary costs 6 to 11 CPU-s
# on them, in isolation) and every vCPU is a hyperthread, so a binary sharing
# its core with another one costs up to 1.8x. With CALIB_BIN set
# (scripts/calibrate.go, built once by the gate) the speed is probed DURING
# the run, under the load the tests ran in (one probe of ~0.4 CPU-s every
# PROBE_EVERY seconds from PROBE_FROM on), and scripts/test-budget.py scales
# that package by it. The MEDIAN of the probes counts: they are single-thread
# samples of a core whose sibling thread comes and goes, so the best of them
# is a moment the tests never saw (it made the same agent package measure
# 15 % apart) and the median is the speed they ran at. A run that ends before
# the first probe takes the run's typical speed (scripts/test-budget.py).
PROBE_FROM, PROBE_EVERY = 2.0, 4.0
calib_bin = os.environ.get("CALIB_BIN")


def probe():
    try:
        return float(subprocess.check_output([calib_bin, "1"], text=True))
    except (OSError, ValueError, subprocess.CalledProcessError):
        return None


def speed(samples):
    """The speed a binary ran at: the median of its in-run probes, None when it
    ended before the first one (its record then takes the run's typical speed:
    a probe after the run would read an unloaded machine)."""
    return statistics.median(samples) if samples else None


def main():
    proc = subprocess.Popen(sys.argv[1:], env=env)
    # wait4 on the test binary alone: its rusage does not include the probes.
    start, next_probe, samples = time.monotonic(), PROBE_FROM, []
    while True:
        pid, status, use = os.wait4(proc.pid, os.WNOHANG)
        if pid:
            break
        if calib_bin and time.monotonic() - start >= next_probe:
            v = probe()
            if v:
                samples.append(v)
            next_probe += PROBE_EVERY
        else:
            time.sleep(0.1)
    rc = os.waitstatus_to_exitcode(status)
    cpu = round(use.ru_utime + use.ru_stime, 2)
    calib = speed(samples)
    log = os.environ.get("GO_TEST_CPU_LOG")
    if log:
        with open(log, "a", encoding="utf-8") as f:
            rec = {"dir": os.getcwd(), "cpu_s": cpu}
            if calib:
                rec["calib_s"] = calib
            if calib_bin:
                rec["probing"] = True  # scripts/test-budget.py fails when no record got a probe
            f.write(json.dumps(rec) + "\n")
    sys.exit(rc)


if __name__ == "__main__":
    main()
