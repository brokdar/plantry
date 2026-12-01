#!/usr/bin/env python3
"""Iteration-speed report from ~/.local/share/plantry-dev/gate-times.csv.

    python3 -I scripts/gate-stats.py [--since YYYY-MM-DD] [--csv FILE] [--prs N]

Rows: time,mode,sha,seconds,status[,key,cached,skips,caller]. The first five
columns are the old format; key, cached, skips and caller came with the
content-keyed pass cache. Old rows have no key, so their repeats and flakes are
counted per commit sha (a dirty tree on the same sha looks like a repeat).

Prints, per mode: runs, cache hits, failures and their hours, p50/p95 of the
runs that did work, repeats (a run on content that had already passed) and
flakes (the same content failed, then passed). With the merged-PR count
(--prs, or `gh` when it is available) it prints runs per PR. The goals: no
local T2 (CI runs it), no repeats, few failed runs, falling minutes per PR.
"""
import argparse
import csv
import datetime as dt
import json
import os
import subprocess
import sys
from collections import Counter


def parse(path, since):
    rows = []
    with open(path, newline="") as f:
        for r in csv.reader(f):
            if len(r) < 5 or r[0] < since:
                continue
            key = r[5] if len(r) > 5 and r[5] else ""
            rows.append({
                "ts": r[0], "mode": r[1], "sha": r[2], "secs": int(r[3] or 0),
                "status": int(r[4] or 0), "key": key or "sha:" + r[2],
                "keyed": bool(key), "cached": len(r) > 6 and r[6] == "1",
                "skips": r[7] if len(r) > 7 else "", "caller": r[8] if len(r) > 8 else "unknown",
            })
    return rows


def pct(xs, p):
    if not xs:
        return 0
    xs = sorted(xs)
    return xs[min(len(xs) - 1, max(0, (len(xs) * p + 99) // 100 - 1))]


def stats(rows):
    out = {}
    for mode in ("fast", "full"):
        rs = [r for r in rows if r["mode"] == mode]
        work = [r for r in rs if not r["cached"]]
        fails = [r for r in work if r["status"] != 0]
        passed, failed_before = set(), set()
        repeats = flakes = 0
        for r in rs:
            k = r["key"]
            if not r["cached"] and k in passed:
                repeats += 1
            if r["status"] == 0:
                if k in failed_before and k not in passed:
                    flakes += 1
                passed.add(k)
            else:
                failed_before.add(k)
        ok = [r["secs"] for r in work if r["status"] == 0]
        out[mode] = {
            "runs": len(rs), "cache_hits": len(rs) - len(work), "failed": len(fails),
            "failed_h": round(sum(r["secs"] for r in fails) / 3600, 2),
            "total_h": round(sum(r["secs"] for r in work) / 3600, 2),
            "p50_s": pct(ok, 50), "p95_s": pct(ok, 95), "repeats": repeats, "flakes": flakes,
            "by_caller": dict(Counter(r["caller"] for r in work)),
        }
    return out


def merged_prs(since):
    try:
        res = subprocess.run(["gh", "pr", "list", "--state", "merged", "--search", f"merged:>={since}",
                              "-L", "500", "--json", "number"], capture_output=True, text=True, timeout=30)
        return len(json.loads(res.stdout)) if res.returncode == 0 else None
    except (OSError, ValueError, subprocess.TimeoutExpired):
        return None


def main(argv=None):
    ap = argparse.ArgumentParser()
    ap.add_argument("--csv", default=os.path.expanduser("~/.local/share/plantry-dev/gate-times.csv"))
    ap.add_argument("--since", default=(dt.date.today() - dt.timedelta(days=7)).isoformat())
    ap.add_argument("--prs", type=int, help="merged PRs in the window (default: ask gh)")
    ap.add_argument("--json", action="store_true")
    a = ap.parse_args(argv)
    s = stats(parse(a.csv, a.since))
    prs = a.prs if a.prs is not None else merged_prs(a.since)
    if a.json:
        print(json.dumps({"since": a.since, "merged_prs": prs, **s}, indent=2))
        return 0
    print(f"gate runs since {a.since}" + (f", {prs} merged PRs" if prs else ""))
    for mode, m in s.items():
        per_pr = f", {m['runs'] - m['cache_hits']} / {prs} = {(m['runs'] - m['cache_hits']) / prs:.1f} runs per PR" if prs else ""
        print(f"  {mode}: {m['runs']} runs ({m['cache_hits']} cached){per_pr}; {m['total_h']} h of work, "
              f"p50 {m['p50_s']} s, p95 {m['p95_s']} s")
        print(f"        failed {m['failed']} ({m['failed_h']} h), repeats {m['repeats']}, flakes {m['flakes']}, "
              f"by caller {m['by_caller']}")
    return 0


if __name__ == "__main__":
    sys.exit(main())
