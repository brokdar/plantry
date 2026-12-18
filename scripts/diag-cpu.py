#!/usr/bin/env python3
"""TEMPORARY diagnostic for fix/ci-cpu-noise: not part of the final PR."""
import json, os, subprocess, sys, time
BIN, ROOT = sys.argv[1], os.path.abspath(sys.argv[2])
CAL = sys.argv[3]
PK = {"sqlite": "internal/adapters/sqlite", "planning": "internal/domain/planning",
      "handlers": "internal/transport/http/handlers", "plate": "internal/domain/plate"}

def steal():
    f = open("/proc/stat").readline().split()
    return int(f[8]), sum(int(x) for x in f[1:9])

def cal():
    return float(subprocess.check_output([CAL, "1"], text=True))

def run(name, gmp):
    s0, t0 = steal(); w = time.monotonic()
    p = subprocess.Popen([f"{BIN}/{name}.test", "-test.count=1"], cwd=f"{ROOT}/{PK[name]}",
                         env=dict(os.environ, GOMAXPROCS=str(gmp)), stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    _, _, u = os.wait4(p.pid, 0)
    s1, t1 = steal()
    return {"pkg": name, "gmp": gmp, "cpu": round(u.ru_utime + u.ru_stime, 2), "user": round(u.ru_utime, 2),
            "wall": round(time.monotonic() - w, 2), "steal_pct": round(100 * (s1 - s0) / max(t1 - t0, 1), 2)}

model = [l for l in open("/proc/cpuinfo") if l.startswith("model name")][0].strip()
print(json.dumps({"phase": "info", "model": model, "nproc": os.cpu_count()}))
for rep in range(3):
    for name in ["sqlite", "planning", "handlers", "plate"]:
        c0 = cal(); r = run(name, 4); r.update(phase="isolated", rep=rep, cal_before=c0, cal_after=cal())
        print(json.dumps(r), flush=True)
for gmp in (1, 2, 4):
    for rep in range(3):
        c0 = cal(); r = run("sqlite", gmp); r.update(phase="gmp", rep=rep, cal_before=c0, cal_after=cal())
        print(json.dumps(r), flush=True)
