#!/usr/bin/env python3
"""Collects the live signal of a running Plantry and says what is new.

    live-signal.py pull               fetch, group, check the data, print news
    live-signal.py report             the whole picture as Markdown
    live-signal.py set <fp> <status> [--commit SHA] [--note TEXT]

Reads only (GET). The instance is PLANTRY_LIVE_URL or the file `url` in the
state directory (PLANTRY_LIVE_DIR, default ~/.local/share/plantry-live). State,
the raw log (log/<day>.jsonl) and inbox.md stay there: they hold the
household's own data and never go into the repo.

Every bug is one fingerprint with a status: new -> assigned -> fixed, or
known. A hit on a build that contains the fix makes it `reopened`. Only new and
reopened ones are news; refusals the user was told about (level info) never are.
"""
import argparse
import contextlib
import datetime as dt
import json
import os
import pathlib
import re
import sqlite3
import subprocess
import sys
import urllib.error
import urllib.request

REPO = pathlib.Path(__file__).resolve().parent.parent
STATUSES = ("new", "assigned", "fixed", "reopened", "known", "watch")
AGENT = "plantry-live-signal"  # the server leaves these requests out of its counts
SCHEMA = """
CREATE TABLE IF NOT EXISTS meta (key TEXT PRIMARY KEY, value TEXT);
CREATE TABLE IF NOT EXISTS events (
    log_id TEXT, id INTEGER, at TEXT, fingerprint TEXT, level TEXT, build TEXT, request_id TEXT, json TEXT,
    PRIMARY KEY (log_id, id, at));
CREATE INDEX IF NOT EXISTS events_fp ON events (fingerprint);
CREATE TABLE IF NOT EXISTS bugs (
    fingerprint TEXT PRIMARY KEY, fp_version INTEGER, source TEXT, step TEXT, class TEXT, level TEXT,
    status TEXT, fix_commit TEXT, note TEXT DEFAULT '', first_seen TEXT, last_seen TEXT, hits INTEGER DEFAULT 0);
CREATE TABLE IF NOT EXISTS reports (log_id TEXT, id INTEGER, at TEXT, json TEXT, PRIMARY KEY (log_id, id, at));
CREATE TABLE IF NOT EXISTS stats (
    log_id TEXT, hour TEXT, build TEXT, method TEXT, route TEXT, status_class INTEGER, json TEXT,
    PRIMARY KEY (log_id, hour, build, method, route, status_class));
CREATE TABLE IF NOT EXISTS foods (log_id TEXT, id INTEGER, listed TEXT, json TEXT, PRIMARY KEY (log_id, id));
CREATE TABLE IF NOT EXISTS findings (
    log_id TEXT, food_id INTEGER, code TEXT, text TEXT, first_seen TEXT, PRIMARY KEY (log_id, food_id, code));
CREATE TABLE IF NOT EXISTS runs (log_id TEXT, id INTEGER, status TEXT, json TEXT, PRIMARY KEY (log_id, id));
"""


def state_dir():
    return pathlib.Path(os.environ.get("PLANTRY_LIVE_DIR", "~/.local/share/plantry-live")).expanduser()


def now():
    return dt.datetime.now(dt.timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")


def open_state(directory):
    directory.mkdir(parents=True, exist_ok=True, mode=0o700)
    db = sqlite3.connect(directory / "state.db")
    db.row_factory = sqlite3.Row
    db.executescript(SCHEMA)
    return db


def meta(db, key, default=""):
    row = db.execute("SELECT value FROM meta WHERE key = ?", (key,)).fetchone()
    return row["value"] if row else default


def set_meta(db, key, value):
    db.execute("INSERT INTO meta VALUES (?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value", (key, str(value)))


class Instance:
    """The running Plantry; writes every answer to the raw log."""

    def __init__(self, url, log_dir):
        self.url, self.log_dir = url.rstrip("/"), log_dir

    def get(self, path):
        req = urllib.request.Request(self.url + path, headers={"User-Agent": AGENT})
        with urllib.request.urlopen(req, timeout=30) as res:
            body = json.load(res)
        self.log_dir.mkdir(exist_ok=True, mode=0o700)
        stamp = now()
        with open(self.log_dir / f"{stamp[:10]}.jsonl", "a", encoding="utf-8") as f:
            f.write(json.dumps({"fetched_at": stamp, "path": path, "body": body}, ensure_ascii=False) + "\n")
        return body


def contains(build, fix, repo=REPO):
    """Whether build ("version+commit") contains the commit fix; None when unknown."""
    commit = build.rsplit("+", 1)[-1]
    if not fix or not commit:
        return None
    if commit.startswith(fix) or fix.startswith(commit):
        return True
    r = subprocess.run(["git", "-C", str(repo), "merge-base", "--is-ancestor", fix, commit], capture_output=True, check=False)
    return {0: True, 1: False}.get(r.returncode)


def take_event(db, log_id, e, contains_fix):
    """Stores one event; returns "new" or "reopened" when it is news."""
    cur = db.execute(
        "INSERT OR IGNORE INTO events VALUES (?, ?, ?, ?, ?, ?, ?, ?)",
        (log_id, e["id"], e["at"], e["fingerprint"], e["level"], e["build"], e["request_id"], json.dumps(e, ensure_ascii=False)),
    )
    if cur.rowcount == 0:
        return None
    bug = db.execute("SELECT * FROM bugs WHERE fingerprint = ?", (e["fingerprint"],)).fetchone()
    if bug is None:
        # A report is news as a report; info is kept but never news.
        status = "watch" if e["level"] == "info" or e["source"] == "report" else "new"
        db.execute(
            "INSERT INTO bugs (fingerprint, fp_version, source, step, class, level, status, first_seen, last_seen, hits)"
            " VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, 1)",
            (e["fingerprint"], e["fp_version"], e["source"], e["step"], e["class"], e["level"], status, e["at"], e["at"]),
        )
        return "new" if status == "new" else None
    db.execute("UPDATE bugs SET hits = hits + 1, last_seen = max(last_seen, ?) WHERE fingerprint = ?", (e["at"], e["fingerprint"]))
    if bug["status"] == "fixed" and contains_fix(e["build"], bug["fix_commit"]):
        db.execute("UPDATE bugs SET status = 'reopened' WHERE fingerprint = ?", (e["fingerprint"],))
        return "reopened"
    return None


def pull_signal(db, inst, contains_fix):
    """Reads everything after the cursors. Returns (news, new reports, head)."""
    news, reports = {}, []
    while True:
        since, rsince = int(meta(db, "since", "0")), int(meta(db, "reports_since", "0"))
        page = inst.get(f"/api/diagnostics?since={since}&reports_since={rsince}")
        # Another database, or an older backup of it: its ids start again.
        if meta(db, "log_id") != page["log_id"] or page["last_event_id"] < since:
            if since or rsince:
                set_meta(db, "since", 0)
                set_meta(db, "reports_since", 0)
                set_meta(db, "log_id", page["log_id"])
                continue
            set_meta(db, "log_id", page["log_id"])
        for e in page["events"]:
            kind = take_event(db, page["log_id"], e, contains_fix)
            if kind:
                news[e["fingerprint"]] = kind
            set_meta(db, "since", e["id"])
        for r in page["reports"]:
            cur = db.execute("INSERT OR IGNORE INTO reports VALUES (?, ?, ?, ?)",
                             (page["log_id"], r["id"], r["at"], json.dumps(r, ensure_ascii=False)))
            if cur.rowcount:
                reports.append(r)
            set_meta(db, "reports_since", r["id"])
        for s in page["requests"]:
            db.execute("INSERT OR REPLACE INTO stats VALUES (?, ?, ?, ?, ?, ?, ?)",
                       (page["log_id"], s["hour"], s["build"], s["method"], s["route"], s["status_class"], json.dumps(s)))
        db.commit()
        if not page["events"] and not page["reports"]:
            break
    set_meta(db, "head", json.dumps({k: page[k] for k in ("version", "commit", "schema_version", "recorder", "counts", "now")}))
    set_meta(db, "pulled_at", now())
    db.commit()
    return news, reports, page


def check_food(f):
    """What looks wrong with one ingredient or recipe: [(code, text)]."""
    out = []
    if f["kind"] == "leaf":
        kcal = f.get("kcal_100g")
        if kcal is None:
            return [("no_nutrition", "no calories")]
        p, fat, c, fib = (f.get(k) or 0 for k in ("protein_100g", "fat_100g", "carbs_100g", "fiber_100g"))
        if kcal > 902:
            out.append(("kcal_high", f"{kcal:g} kcal per 100 g, more than pure fat"))
        if p + fat + c > 105:
            out.append(("macros_over_100", f"{p + fat + c:g} g of macros in 100 g"))
        # Carbs may or may not include fibre; alcohol and polyols also differ.
        low, high = 4 * p + 9 * fat + 4 * max(c - fib, 0), 4 * p + 9 * fat + 4 * c + 2 * fib
        # Alcohol (7 kcal/g) is in no macro (and not in the food data): up to a
        # spirit's 35 g per 100 g for a drink named as alcoholic.
        if alcoholic(f):
            high += 7 * 35
        if kcal > high * 1.25 + 30 or kcal < low * 0.75 - 30:
            out.append(("kcal_vs_macros", f"{kcal:g} kcal, but its macros give {low:.0f} to {high:.0f}"))
        return out
    lines = f.get("children") or []
    if not lines:
        out.append(("no_ingredients", "a recipe without ingredients"))
    if not f.get("instructions"):
        out.append(("no_steps", "a recipe without steps"))
    per = f.get("per_portion") or {}
    if lines and not per.get("complete", True):
        out.append(("nutrition_incomplete", "nutrition is incomplete"))
    elif lines and f.get("role") == "main" and not 150 <= per.get("kcal", 0) <= 1500:
        out.append(("portion_kcal", f"{per.get('kcal', 0):.0f} kcal per portion for a main dish"))
    portions = f.get("reference_portions") or 0
    for ln in lines:
        if ln.get("to_taste"):
            continue
        if ln["grams"] <= 0:
            out.append((f"no_weight:{ln['child_id']}", f"{ln['child_name']}: no weight for {ln['amount']:g} {ln['unit']}"))
        elif portions and ln["grams"] / portions > 1000:
            out.append((f"heavy_line:{ln['child_id']}", f"{ln['child_name']}: {ln['grams'] / portions:.0f} g per portion"))
    return out


ALCOHOL_WORDS = {"wine", "beer", "ale", "lager", "cider", "liqueur", "rum", "vodka", "whisky", "whiskey", "gin", "brandy", "cognac",
                 "sherry", "port", "champagne", "prosecco", "spirits", "alcoholic", "sekt", "bier", "likör", "schnaps", "weinbrand",
                 "wodka", "grappa", "sake", "tequila", "mezcal", "ouzo", "absinth", "absinthe", "aperol", "campari", "vermouth", "wermut"}


def alcoholic(f):
    """Whether a food's names call it an alcoholic drink: a word of
    ALCOHOL_WORDS or a German word ending in -wein, -bier or -likör (not
    Schwein)."""
    names = [f.get("name") or "", *(f.get("names") or {}).values()]
    for w in re.findall(r"[^\W\d_]+", " ".join(names).lower()):
        if w in ALCOHOL_WORDS or w.endswith(("bier", "likör")) or (w.endswith("wein") and not w.endswith("schwein")):
            return True
    return False


def pull_foods(db, inst, log_id):
    """Checks every new or changed food. Returns the new findings."""
    seen, offset = set(), 0
    known = {r["id"]: r["listed"] for r in db.execute("SELECT id, listed FROM foods WHERE log_id = ?", (log_id,))}
    new = []
    while True:
        page = inst.get(f"/api/foods?limit=200&offset={offset}")
        for item in page["items"]:
            fid = item["id"]
            seen.add(fid)
            # The list entry holds a recipe's nutrition, so it also changes
            # when one of its ingredients does.
            listed = json.dumps(item, sort_keys=True)
            if known.get(fid) == listed:
                continue
            f = {**inst.get(f"/api/foods/{fid}"), "per_portion": item.get("per_portion")} if item["kind"] != "leaf" else item
            db.execute("INSERT OR REPLACE INTO foods VALUES (?, ?, ?, ?)", (log_id, fid, listed, json.dumps(f, ensure_ascii=False)))
            had = {r["code"] for r in db.execute("SELECT code FROM findings WHERE log_id = ? AND food_id = ?", (log_id, fid))}
            found = dict(check_food(f))
            for code in had - set(found):
                db.execute("DELETE FROM findings WHERE log_id = ? AND food_id = ? AND code = ?", (log_id, fid, code))
            for code, text in found.items():
                if code not in had:
                    new.append((f["name"], text))
                db.execute("INSERT INTO findings VALUES (?, ?, ?, ?, ?) ON CONFLICT DO UPDATE SET text = excluded.text",
                           (log_id, fid, code, f"{f['name']}: {text}", now()))
        offset += len(page["items"])
        if not page["items"] or offset >= page["total"]:
            break
    for fid in set(known) - seen:
        db.execute("DELETE FROM foods WHERE log_id = ? AND id = ?", (log_id, fid))
        db.execute("DELETE FROM findings WHERE log_id = ? AND food_id = ?", (log_id, fid))
    db.commit()
    return new


def pull_runs(db, inst, log_id):
    """Keeps the AI run list and the full steps of failed runs. Returns new failures."""
    failed, cursor = [], ""
    while True:
        page = inst.get("/api/ai/runs" + (f"?cursor={cursor}" if cursor else ""))
        fresh = False
        for run in page["items"]:
            old = db.execute("SELECT status FROM runs WHERE log_id = ? AND id = ?", (log_id, run["id"])).fetchone()
            if old and old["status"] == run["status"]:
                continue
            fresh = True
            if run["status"] not in ("ok", "running", "cancelled"):
                run = {**run, "detail": inst.get(f"/api/ai/runs/{run['id']}")}
                failed.append(run)
            db.execute("INSERT OR REPLACE INTO runs VALUES (?, ?, ?, ?)", (log_id, run["id"], run["status"], json.dumps(run, ensure_ascii=False)))
        cursor = page["next_cursor"]
        if not cursor or not fresh:
            break
    db.commit()
    return failed


def rate(db, bug):
    """(requests served, builds) behind an HTTP bug's route."""
    if bug["source"] != "http" or " " not in bug["step"]:
        return 0
    method, route = bug["step"].split(" ", 1)
    rows = db.execute("SELECT json FROM stats WHERE method = ? AND route = ?", (method, route))
    return sum(json.loads(r["json"])["requests"] for r in rows)


def bug_line(db, bug):
    text = f"`{bug['fingerprint']}` **{bug['step']}** {bug['class']} ({bug['level']}, {bug['hits']}x"
    served = rate(db, bug)
    if served:
        text += f" of {served} requests"
    text += f", last {bug['last_seen']})"
    last = db.execute("SELECT json FROM events WHERE fingerprint = ? ORDER BY at DESC, id DESC LIMIT 1", (bug["fingerprint"],)).fetchone()
    e = json.loads(last["json"])
    if e["detail"]:
        text += f"\n  - {e['detail']}"
    where = [f"{k}={v}" for k, v in sorted((e["attrs"] or {}).items())]
    if e["request_id"]:
        where.append(f"request_id={e['request_id']}")
    if where:
        text += "\n  - " + "; ".join(where)
    return text


def bug_lines(db, bugs):
    """One entry per cause (group_bugs), its lead first."""
    lines = []
    for lead, *rest in group_bugs(db, bugs):
        text = bug_line(db, lead)
        if lead["note"]:
            text += f"\n  - note: {lead['note']}"
        for b in rest:
            text += f"\n  - also logged as `{b['fingerprint']}` {b['step']} {b['class']} ({b['hits']}x)"
            if b["note"]:
                text += f", note: {b['note']}"
        lines.append(text)
    return lines


def group_bugs(db, bugs):
    """Groups bugs by cause. A failure is logged at several levels: entries
    whose error text holds the other's are one cause, and an entry without a
    text belongs to one of the same request. Two different texts stay apart
    even in one request, so a second failure is never hidden."""
    seen = {}  # fingerprint -> (error text, request ids)
    for b in bugs:
        rows = db.execute("SELECT request_id, json FROM events WHERE fingerprint = ? ORDER BY at, id", (b["fingerprint"],)).fetchall()
        seen[b["fingerprint"]] = (json.loads(rows[-1]["json"])["detail"], {r["request_id"] for r in rows} - {""})
    groups = []
    for b in sorted(bugs, key=lambda b: -len(seen[b["fingerprint"]][0])):
        text, requests = seen[b["fingerprint"]]
        for g in groups:
            together = any(requests & seen[x["fingerprint"]][1] for x in g)
            # A short text ("EOF") says too little to join other requests.
            if text in seen[g[0]["fingerprint"]][0] and (together or len(text) >= 12):
                g.append(b)
                break
        else:
            groups.append([b])
    order = [b["fingerprint"] for b in bugs]
    groups.sort(key=lambda g: min(order.index(b["fingerprint"]) for b in g))
    return groups


def cause_of(db, fingerprint):
    """The fingerprints of one cause: the group fingerprint belongs to among
    the bugs of its own status, as the report groups them per status section.
    A status is set on the whole cause, so a member never comes back as new on
    its own; a bug in another status (a fixed one being watched) is left as it
    is, and a later failure with another text is another cause and stays new."""
    bugs = db.execute("SELECT * FROM bugs WHERE status = (SELECT status FROM bugs WHERE fingerprint = ?)",
                      (fingerprint,)).fetchall()
    for g in group_bugs(db, bugs):
        fps = [b["fingerprint"] for b in g]
        if fingerprint in fps:
            return fps
    return []


def failed_runs(failed):
    """Failed AI runs, one line per kind and error."""
    groups = {}
    for r in failed:
        groups.setdefault((r["kind"], r["detail"].get("error_key") or r["status"]), []).append(r["id"])
    return [f"{len(ids)}x {kind}: {err} (run {min(ids)}" + (f" to {max(ids)})" if len(ids) > 1 else ")")
            for (kind, err), ids in groups.items()]


def report_line(r):
    text = f"{r['at']} **{r['category']}** on {r['path'] or r['route']} ({r['viewport']}, build {r['build']})"
    if r["note"]:
        text += "\n  > " + r["note"].replace("\n", "\n  > ")
    for e in r["errors"]:
        text += f"\n  - before: {e['at']} {e['method']} {e['path']} {e['status']} {e['message_key']} request_id={e['request_id']}"
    return text


def section(title, lines):
    return f"\n## {title}\n\n" + "\n".join(f"- {x}" for x in lines) + "\n" if lines else ""


def render_news(db, news, reports, findings, failed):
    bugs = [db.execute("SELECT * FROM bugs WHERE fingerprint = ?", (fp,)).fetchone() for fp in news]
    bugs.sort(key=lambda b: (b["level"] != "error", -b["hits"]))
    return (section("Reported by the user", [report_line(r) for r in reports])
            + section("Reopened: back on a build that has the fix", bug_lines(db, [b for b in bugs if news[b["fingerprint"]] == "reopened"]))
            + section("New problems", bug_lines(db, [b for b in bugs if news[b["fingerprint"]] == "new"]))
            + section("Failed AI runs", failed_runs(failed))
            + section("Data that looks wrong", [f"{name}: {text}" for name, text in findings]))


def render_report(db):
    log_id, head = meta(db, "log_id"), json.loads(meta(db, "head", "{}"))
    if not head:
        return "Nothing pulled yet.\n"
    rec, counts = head["recorder"], head["counts"]
    out = [f"# Live signal\n\nPulled {meta(db, 'pulled_at')}. Build {rec['build']}, schema {head['schema_version']}, running since {rec['started_at']}.\n",
           f"Holds {counts['ingredients']} ingredients, {counts['recipes']} recipes, {counts['plates']} plates, {counts['ai_runs']} AI runs.\n"]
    if rec["dropped"] or rec["suppressed"]:
        out.append(f"\nNot stored since the start: {rec['dropped']} dropped, {rec['suppressed']} repeats over the hourly cap.\n")
    for status, title in (("reopened", "Reopened"), ("new", "New"), ("assigned", "In work"), ("fixed", "Fixed, watching"), ("known", "Known")):
        bugs = db.execute("SELECT * FROM bugs WHERE status = ? ORDER BY level = 'error' DESC, hits DESC", (status,)).fetchall()
        out.append(section(title, bug_lines(db, bugs)))
    out.append(section("Refusals and lifecycle (not problems by themselves)", [
        f"{b['step']} {b['class']}: {b['hits']}x" for b in db.execute("SELECT * FROM bugs WHERE status = 'watch' AND source != 'report' ORDER BY hits DESC LIMIT 20")]))
    out.append(section("User reports", [report_line(json.loads(r["json"])) for r in db.execute("SELECT json FROM reports ORDER BY at DESC LIMIT 30")]))
    out.append(section("Data that looks wrong", [r["text"] for r in db.execute("SELECT text FROM findings WHERE log_id = ? ORDER BY food_id", (log_id,))]))
    routes = {}
    for r in db.execute("SELECT json FROM stats WHERE log_id = ?", (log_id,)):
        s = json.loads(r["json"])
        t = routes.setdefault(f"{s['method']} {s['route']}", {"n": 0, "bad": 0, "ms": 0, "max": 0, "slow": 0})
        t["n"] += s["requests"]
        t["bad"] += s["requests"] if s["status_class"] == 5 else 0
        t["ms"] += s["sum_ms"]
        t["max"] = max(t["max"], s["max_ms"])
        t["slow"] += s["requests"] - s["le_1000"]
    if routes:
        out.append("\n## Requests\n\n| Route | Requests | Server errors | Mean ms | Max ms | Over 1 s |\n|---|---:|---:|---:|---:|---:|\n")
        for name, t in sorted(routes.items(), key=lambda kv: (-kv[1]["bad"], -kv[1]["n"])):
            out.append(f"| {name} | {t['n']} | {t['bad']} | {t['ms'] / t['n']:.0f} | {t['max']} | {t['slow']} |\n")
    return "".join(out)


def instance_url(directory):
    if os.environ.get("PLANTRY_LIVE_URL"):
        return os.environ["PLANTRY_LIVE_URL"]
    with contextlib.suppress(FileNotFoundError):
        return (directory / "url").read_text().strip()
    sys.exit(f"no instance: set PLANTRY_LIVE_URL or write it to {directory / 'url'}")


def pull(db, inst, contains_fix=contains):
    """One collector run. Returns the news as Markdown, "" when there is none."""
    news, reports, page = pull_signal(db, inst, contains_fix)
    failed = pull_runs(db, inst, page["log_id"])
    findings = pull_foods(db, inst, page["log_id"])
    return render_news(db, news, reports, findings, failed)


def main(argv=None):
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    sub = ap.add_subparsers(dest="cmd", required=True)
    sub.add_parser("pull")
    sub.add_parser("report")
    st = sub.add_parser("set")
    st.add_argument("fingerprint")
    st.add_argument("status", choices=STATUSES)
    st.add_argument("--commit", help="the commit that fixes it (with status fixed)")
    st.add_argument("--note")
    a = ap.parse_args(argv)
    directory = state_dir()
    db = open_state(directory)
    if a.cmd == "report":
        print(render_report(db), end="")
        return 0
    if a.cmd == "set":
        if a.status == "fixed" and not a.commit:
            ap.error("fixed needs --commit, or a comeback cannot be noticed")
        cause = cause_of(db, a.fingerprint)
        if not cause:
            sys.exit(f"unknown fingerprint {a.fingerprint}")
        for fp in cause:
            db.execute("UPDATE bugs SET status = ?, fix_commit = COALESCE(?, fix_commit), note = COALESCE(?, note) WHERE fingerprint = ?",
                       (a.status, a.commit, a.note if fp == a.fingerprint else None, fp))
        db.commit()
        if len(cause) > 1:
            print("also set: " + ", ".join(fp for fp in cause if fp != a.fingerprint))
        return 0
    try:
        text = pull(db, Instance(instance_url(directory), directory / "log"))
    except urllib.error.HTTPError as e:
        sys.exit(f"{now()} {e.url}: HTTP {e.code}" + (" (a build without the live signal?)" if e.code == 404 else ""))
    except OSError as e:  # URLError, timeouts
        sys.exit(f"{now()} instance not reachable: {e}")
    if text:
        with open(directory / "inbox.md", "a", encoding="utf-8") as f:
            f.write(f"\n# {now()}\n{text}")
        print(text, end="")
    else:
        print(f"{now()} nothing new")
    return 0


if __name__ == "__main__":
    sys.exit(main())
