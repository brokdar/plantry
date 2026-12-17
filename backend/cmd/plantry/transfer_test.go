package main

import (
	"archive/zip"
	"bytes"
	"context"
	"database/sql"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/domain/transfer"
	"github.com/jaltszeimer/plantry/backend/internal/testhelper"
)

const planted = "PLANTED-MARKER-NOT-A-REAL-VALUE"

// The transfer tests write many small files and databases: no fsync, as
// testhelper.DSN for every other test database.
func init() {
	syncFile = func(*os.File) error { return nil }
	transferNoSync = true
}

// site is one server's data: its database and image directory.
type site struct{ db, images string }

func newSite(t *testing.T) site {
	t.Helper()
	dir := t.TempDir()
	s := site{db: filepath.Join(dir, "plantry.db"), images: filepath.Join(dir, "images")}
	raw, err := migratedReportDB()
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(s.db, raw, 0o600))
	return s
}

func (s site) exec(t *testing.T, q string, args ...any) {
	t.Helper()
	c, err := openTransferDB(s.db)
	require.NoError(t, err)
	defer func() { require.NoError(t, c.Close()) }()
	_, err = c.Exec(q, args...)
	require.NoError(t, err)
}

func (s site) image(t *testing.T, rel, body string) {
	t.Helper()
	p := filepath.Join(s.images, rel)
	require.NoError(t, os.MkdirAll(filepath.Dir(p), 0o755))
	require.NoError(t, os.WriteFile(p, []byte(body), 0o644))
}

// source is a server with data worth moving: the report fixture (plates,
// runs, recipes), leaves with FDC and OFF ids, its own keys and settings,
// a waiting Chef job, live signal rows and images.
func source(t *testing.T) site {
	t.Helper()
	s := newSite(t)
	c, err := openTransferDB(s.db)
	require.NoError(t, err)
	testhelper.SeedReport(t, c)
	require.NoError(t, c.Close())
	s.exec(t, `INSERT INTO foods (name, kind, fdc_id, source) VALUES ('oats', 'leaf', '173904', 'fdc');
INSERT INTO foods (name, kind, barcode, source) VALUES ('skyr', 'leaf', '4002671157751', 'off');
INSERT OR REPLACE INTO app_settings (key, value, encrypted) VALUES ('ai.api_key', ?, 1), ('fdc.api_key', ?, 1),
  ('ai.provider', 'anthropic', 0), ('plan.shopping_day', '5', 0), ('chef.monthly_cap', '9', 0);
INSERT INTO chef_jobs (kind, status, created_at, updated_at) VALUES
  ('chef_find', 'queued', '2026-12-01 10:00:00', '2026-12-01 10:00:00'),
  ('chef_find', 'done', '2026-12-01 10:00:00', '2026-12-01 10:00:00');
INSERT INTO live_events (at, source, level, step, class, fp_version, fingerprint, build)
  VALUES ('2026-12-01T10:00:00Z', 'log', 'warn', 'source.only', 'x', 1, 'fp-source', 'b');
INSERT INTO problem_reports (at, build, category, note) VALUES ('2026-12-01T10:00:00Z', 'b', 'other', 'source note')`,
		planted, planted)
	s.image(t, "foods/1.jpg", "food one")
	s.image(t, "suggestions/4.jpg", "suggestion four")
	return s
}

// target is the server that imports: other data, its own keys, settings
// and live signal.
func target(t *testing.T) site {
	t.Helper()
	s := newSite(t)
	s.exec(t, `INSERT INTO foods (name, kind, source) VALUES ('target only', 'leaf', 'manual');
INSERT INTO app_settings (key, value, encrypted) VALUES ('ai.provider', 'openai', 0), ('chef.monthly_cap', '2', 0),
  ('plan.shopping_day', '1', 0);
UPDATE live_meta SET log_id = 'target-log';
INSERT INTO live_events (at, source, level, step, class, fp_version, fingerprint, build)
  VALUES ('2026-12-02T10:00:00Z', 'log', 'warn', 'target.only', 'x', 1, 'fp-target', 'b')`)
	s.image(t, "foods/9.jpg", "target food nine")
	return s
}

func exportZip(t *testing.T, s site) []byte {
	t.Helper()
	c, err := openTransferDB(s.db)
	require.NoError(t, err)
	defer func() { require.NoError(t, c.Close()) }()
	e, err := prepareExport(context.Background(), c, s.db, s.images)
	require.NoError(t, err)
	defer func() { require.NoError(t, e.Close()) }()
	var buf bytes.Buffer
	require.NoError(t, e.Write(&buf))
	return buf.Bytes()
}

func zipOf(t *testing.T, files map[string][]byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	names := make([]string, 0, len(files))
	for n := range files {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		w, err := z.Create(n)
		require.NoError(t, err)
		_, err = w.Write(files[n])
		require.NoError(t, err)
	}
	require.NoError(t, z.Close())
	return buf.Bytes()
}

func unzip(t *testing.T, raw []byte) map[string][]byte {
	t.Helper()
	z, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	require.NoError(t, err)
	out := map[string][]byte{}
	for _, f := range z.File {
		r, err := f.Open()
		require.NoError(t, err)
		b, err := io.ReadAll(r)
		require.NoError(t, err)
		require.NoError(t, r.Close())
		out[f.Name] = b
	}
	return out
}

// dump reads every row of every table but the FTS shadows, by table.
func dump(t *testing.T, path string, skip ...string) map[string][]string {
	t.Helper()
	c, err := sql.Open("sqlite", "file:"+path+"?mode=ro")
	require.NoError(t, err)
	defer func() { _ = c.Close() }()
	rows, err := c.Query(`SELECT name FROM sqlite_master WHERE type = 'table' AND name NOT LIKE '%fts%' AND name NOT LIKE 'sqlite_%'`)
	require.NoError(t, err)
	var tables []string
	for rows.Next() {
		var n string
		require.NoError(t, rows.Scan(&n))
		tables = append(tables, n)
	}
	require.NoError(t, rows.Close())
	out := map[string][]string{}
	for _, tbl := range tables {
		if contains(skip, tbl) {
			continue
		}
		r, err := c.Query(`SELECT * FROM "` + tbl + `"`)
		require.NoError(t, err)
		cols, err := r.Columns()
		require.NoError(t, err)
		for r.Next() {
			vals := make([]any, len(cols))
			ptrs := make([]any, len(cols))
			for i := range vals {
				ptrs[i] = &vals[i]
			}
			require.NoError(t, r.Scan(ptrs...))
			out[tbl] = append(out[tbl], fmt.Sprint(vals...))
		}
		require.NoError(t, r.Close())
		sort.Strings(out[tbl])
	}
	return out
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func query(t *testing.T, path, q string) []string {
	t.Helper()
	c, err := openTransferDB(path)
	require.NoError(t, err)
	defer func() { require.NoError(t, c.Close()) }()
	rows, err := c.Query(q)
	require.NoError(t, err)
	defer func() { _ = rows.Close() }()
	var out []string
	for rows.Next() {
		var a, b sql.NullString
		require.NoError(t, rows.Scan(&a, &b))
		out = append(out, a.String+"="+b.String)
	}
	require.NoError(t, rows.Err())
	return out
}

func stage(t *testing.T, s site, raw []byte) string {
	t.Helper()
	id, err := stageImport(context.Background(), s.db, s.images, time.Now(), bytes.NewReader(raw))
	require.NoError(t, err)
	return id
}

func readImages(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, d := range imageDirs {
		entries, err := os.ReadDir(filepath.Join(dir, d))
		if os.IsNotExist(err) {
			continue
		}
		require.NoError(t, err)
		for _, e := range entries {
			b, err := os.ReadFile(filepath.Join(dir, d, e.Name()))
			require.NoError(t, err)
			out[d+"/"+e.Name()] = string(b)
		}
	}
	return out
}

// The export holds the whole database and every image, and no byte of a
// stored API key.
func TestExport_WholeDataWithoutKeys(t *testing.T) {
	src := source(t)
	raw := exportZip(t, src)
	assert.NotContains(t, string(raw), planted)
	files := unzip(t, raw)
	names := make([]string, 0, len(files))
	for n, b := range files {
		names = append(names, n)
		assert.NotContains(t, string(b), planted, n)
	}
	sort.Strings(names)
	assert.Equal(t, []string{"images/foods/1.jpg", "images/suggestions/4.jpg", "plantry.db"}, names)

	db := filepath.Join(t.TempDir(), "x.db")
	require.NoError(t, os.WriteFile(db, files["plantry.db"], 0o600))
	_, err := os.Stat(db + "-wal")
	assert.True(t, os.IsNotExist(err), "the export database stands alone")
	want := dump(t, src.db)
	got := dump(t, db)
	want["app_settings"] = filter(want["app_settings"], func(r string) bool { return !strings.Contains(r, planted) })
	assert.Equal(t, want, got)
	assert.Equal(t, []string{"oats=173904", "skyr="}, query(t, db, `SELECT name, fdc_id FROM foods WHERE source IN ('fdc', 'off') ORDER BY name`))
}

func filter(rows []string, keep func(string) bool) []string {
	var out []string
	for _, r := range rows {
		if keep(r) {
			out = append(out, r)
		}
	}
	return out
}

// An import makes the target's data a copy of the source's, ids and
// sources included, but the target keeps its keys, AI and spending
// settings and its live signal; a waiting Chef job is skipped.
func TestImport_CopiesDataKeepsOwnState(t *testing.T) {
	src, dst := source(t), target(t)
	dst.exec(t, `INSERT INTO app_settings (key, value, encrypted) VALUES ('ai.api_key', 'target-cipher', 1)`)
	raw := exportZip(t, src)
	exported := filepath.Join(t.TempDir(), "exported.db")
	require.NoError(t, os.WriteFile(exported, unzip(t, raw)["plantry.db"], 0o600))

	id := stage(t, dst, raw)
	out, err := applyImport(dst.db, dst.images)
	require.NoError(t, err)
	assert.Equal(t, transfer.Status{ID: id, State: transfer.StateDone}, out.Status)

	own := []string{"app_settings", "chef_jobs", "live_meta", "live_events", "live_request_stats", "problem_reports"}
	assert.Equal(t, dump(t, exported, own...), dump(t, dst.db, own...))
	assert.Equal(t, []string{
		"ai.api_key=target-cipher", "ai.provider=openai", "chef.monthly_cap=2", "plan.shopping_day=5",
	}, query(t, dst.db, `SELECT key, value FROM app_settings ORDER BY key`))
	assert.Equal(t, []string{"skipped=imported"}, query(t, dst.db, `SELECT status, error FROM chef_jobs WHERE status IN ('queued', 'running', 'skipped')`))
	assert.Equal(t, []string{"target.only=fp-target"}, query(t, dst.db, `SELECT step, fingerprint FROM live_events`))
	assert.Equal(t, []string{"target-log="}, query(t, dst.db, `SELECT log_id, '' FROM live_meta`))
	assert.Empty(t, query(t, dst.db, `SELECT note, '' FROM problem_reports`))
	assert.Equal(t, map[string]string{"foods/1.jpg": "food one", "suggestions/4.jpg": "suggestion four"}, readImages(t, dst.images))

	// Nothing staged or replaced is left; the backup restores the old data.
	left, err := filepath.Glob(filepath.Join(dst.images, ".*"))
	require.NoError(t, err)
	assert.Empty(t, left)
	backups, err := filepath.Glob(filepath.Join(filepath.Dir(dst.db), "backups", "before-import-*.zip"))
	require.NoError(t, err)
	require.Len(t, backups, 1)
	backup, err := os.ReadFile(backups[0])
	require.NoError(t, err)
	assert.Contains(t, unzip(t, backup), "images/foods/9.jpg")

	stage(t, dst, backup)
	_, err = applyImport(dst.db, dst.images)
	require.NoError(t, err)
	assert.Equal(t, []string{"target only="}, query(t, dst.db, `SELECT name, '' FROM foods WHERE name = 'target only'`))
	assert.Equal(t, map[string]string{"foods/9.jpg": "target food nine"}, readImages(t, dst.images))
}

// A refused upload stages nothing and names why.
func TestStageImport_Refuses(t *testing.T) {
	src := source(t)
	db := unzip(t, exportZip(t, src))["plantry.db"]
	newer := filepath.Join(t.TempDir(), "newer.db")
	require.NoError(t, os.WriteFile(newer, db, 0o600))
	c, err := openTransferDB(newer)
	require.NoError(t, err)
	_, err = c.Exec(`INSERT INTO goose_db_version (version_id, is_applied) VALUES (99999, 1); PRAGMA journal_mode=DELETE`)
	require.NoError(t, err)
	require.NoError(t, c.Close())
	newerRaw, err := os.ReadFile(newer)
	require.NoError(t, err)
	notPlantry := filepath.Join(t.TempDir(), "other.db")
	c, err = openTransferDB(notPlantry)
	require.NoError(t, err)
	_, err = c.Exec(`CREATE TABLE x (a); PRAGMA journal_mode=DELETE`)
	require.NoError(t, err)
	require.NoError(t, c.Close())
	otherRaw, err := os.ReadFile(notPlantry)
	require.NoError(t, err)
	changed := filepath.Join(t.TempDir(), "changed.db")
	require.NoError(t, os.WriteFile(changed, db, 0o600))
	c, err = openTransferDB(changed)
	require.NoError(t, err)
	_, err = c.Exec(`CREATE TABLE extra (a); PRAGMA journal_mode=DELETE`)
	require.NoError(t, err)
	require.NoError(t, c.Close())
	changedRaw, err := os.ReadFile(changed)
	require.NoError(t, err)

	cases := []struct {
		name string
		body []byte
		want error
	}{
		{"not a zip", []byte("nope"), transfer.ErrInvalid},
		{"no database", zipOf(t, map[string][]byte{"images/foods/1.jpg": []byte("x")}), transfer.ErrInvalid},
		{"unknown file", zipOf(t, map[string][]byte{"plantry.db": db, "notes.txt": []byte("x")}), transfer.ErrInvalid},
		{"path outside", zipOf(t, map[string][]byte{"plantry.db": db, "images/../../x.jpg": []byte("x")}), transfer.ErrInvalid},
		{"not a database", zipOf(t, map[string][]byte{"plantry.db": []byte("garbage garbage")}), transfer.ErrInvalid},
		{"not a Plantry database", zipOf(t, map[string][]byte{"plantry.db": otherRaw}), transfer.ErrInvalid},
		{"other schema", zipOf(t, map[string][]byte{"plantry.db": changedRaw}), transfer.ErrInvalid},
		{"newer schema", zipOf(t, map[string][]byte{"plantry.db": newerRaw}), transfer.ErrNewer},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dst := target(t)
			_, err := stageImport(context.Background(), dst.db, dst.images, time.Now(), bytes.NewReader(tc.body))
			require.ErrorIs(t, err, tc.want)
			left, gerr := filepath.Glob(filepath.Join(filepath.Dir(dst.db), "*import*"))
			require.NoError(t, gerr)
			hidden, gerr := filepath.Glob(filepath.Join(dst.images, ".*"))
			require.NoError(t, gerr)
			assert.Empty(t, append(left, hidden...))
		})
	}
}

// A zip that claims more than the unpacked limit is refused before a byte
// is written.
func TestCheckEntries_UnpackedLimit(t *testing.T) {
	files := []*zip.File{
		{FileHeader: zip.FileHeader{Name: "plantry.db", UncompressedSize64: uint64(transfer.UnpackedMax)}},
		{FileHeader: zip.FileHeader{Name: "images/foods/1.jpg", UncompressedSize64: 1}},
	}
	assert.ErrorIs(t, checkEntries(files), transfer.ErrTooLarge)
	assert.NoError(t, checkEntries(files[:1]))
}

// An import that fails while it is applied leaves the old data and images
// as they were, and the start goes on.
func TestApplyImport_FailureKeepsOldData(t *testing.T) {
	cases := map[string]func(t *testing.T, s site){
		// before anything moved: the backup cannot be written
		"backup fails": func(t *testing.T, s site) {
			require.NoError(t, os.WriteFile(filepath.Join(filepath.Dir(s.db), "backups"), nil, 0o600))
		},
		// after the images moved: the old WAL cannot be removed
		"database rename fails": func(t *testing.T, s site) {
			require.NoError(t, os.RemoveAll(s.db+"-wal")) // left by dump's read-only connection
			require.NoError(t, os.MkdirAll(filepath.Join(s.db+"-wal", "x"), 0o755))
		},
	}
	for name, breakIt := range cases {
		t.Run(name, func(t *testing.T) {
			src, dst := source(t), target(t)
			before := dump(t, dst.db)
			id := stage(t, dst, exportZip(t, src))
			breakIt(t, dst)
			out, err := applyImport(dst.db, dst.images)
			require.NoError(t, err)
			assert.Equal(t, transfer.StateFailed, out.Status.State)
			assert.Equal(t, id, out.Status.ID)
			require.Error(t, out.Cause)
			_ = os.RemoveAll(dst.db + "-wal")
			assert.Equal(t, before, dump(t, dst.db))
			assert.Equal(t, map[string]string{"foods/9.jpg": "target food nine"}, readImages(t, dst.images))
			_, err = os.Stat(stagedPath(dst.db, id))
			assert.True(t, os.IsNotExist(err), "the failed import is dropped")
		})
	}
}

// A start that stopped inside the apply (here after the backup and the
// first image directory) finishes it at the next start.
func TestApplyImport_ResumesAfterCrash(t *testing.T) {
	src, dst := source(t), target(t)
	spentThisMonth(t, dst, 1.25)
	id := stage(t, dst, exportZip(t, src))
	require.NoError(t, backupBeforeImport(dst.db, dst.images, id))
	require.NoError(t, keepOwnState(stagedPath(dst.db, id), dst.db, time.Now()))
	require.NoError(t, os.Rename(filepath.Join(dst.images, "foods"), filepath.Join(dst.images, imagesReplaced+id+"-foods")))
	require.NoError(t, os.MkdirAll(filepath.Join(dst.images, imagesReplaced+id), 0o755))
	require.NoError(t, os.Rename(filepath.Join(dst.images, imagesReplaced+id+"-foods"), filepath.Join(dst.images, imagesReplaced+id, "foods")))
	require.NoError(t, os.Rename(filepath.Join(dst.images, imagesStaged+id, "foods"), filepath.Join(dst.images, "foods")))

	out, err := applyImport(dst.db, dst.images)
	require.NoError(t, err)
	assert.Equal(t, transfer.StateDone, out.Status.State)
	assert.Equal(t, map[string]string{"foods/1.jpg": "food one", "suggestions/4.jpg": "suggestion four"}, readImages(t, dst.images))
	assert.Equal(t, []string{"oats=173904"}, query(t, dst.db, `SELECT name, fdc_id FROM foods WHERE name = 'oats'`))
	assert.Equal(t, []string{"ai.provider=openai"}, query(t, dst.db, `SELECT key, value FROM app_settings WHERE key = 'ai.provider'`))
	assert.Equal(t, []string{"chef_find=1.25"}, query(t, dst.db, `SELECT kind, cost_usd FROM ai_runs WHERE cost_usd = 1.25`),
		"the target's spend of the month is kept once")
}

// spentThisMonth records a priced Chef run started now on s.
func spentThisMonth(t *testing.T, s site, usd float64) {
	t.Helper()
	s.exec(t, fmt.Sprintf(`INSERT INTO ai_runs (kind, started_at, status, cost_usd) VALUES ('chef_find', '%s', 'ok', %g)`,
		time.Now().UTC().Format("2006-01-02 15:04:05"), usd))
}

// The Chef's monthly limit still counts what the target's own key spent
// this month: its priced runs come along, the copy's runs stay, and an
// older run of the target does not.
func TestKeepOwnState_KeepsMonthSpend(t *testing.T) {
	src, dst := source(t), target(t)
	spentThisMonth(t, src, 0.5)
	spentThisMonth(t, dst, 1.25)
	dst.exec(t, `INSERT INTO ai_runs (kind, started_at, status, cost_usd) VALUES ('chef_find', '2020-01-05 10:00:00', 'ok', 9)`)
	stage(t, dst, exportZip(t, src))

	out, err := applyImport(dst.db, dst.images)
	require.NoError(t, err)
	require.Equal(t, transfer.StateDone, out.Status.State)
	assert.Equal(t, []string{"chef_find=0.5", "chef_find=1.25"},
		query(t, dst.db, `SELECT kind, cost_usd FROM ai_runs WHERE cost_usd IN (0.5, 1.25, 9) ORDER BY cost_usd`))
}

// A failed build of the new-install schema is tried again by the next
// import instead of failing every import until a restart.
func TestFreshSchema_RetriesAfterFailure(t *testing.T) {
	gooseMu.Lock()
	defer gooseMu.Unlock()
	saved := fresh
	fresh = ""
	t.Cleanup(func() { fresh = saved })

	_, err := freshSchema(context.Background(), filepath.Join(t.TempDir(), "missing"))
	require.Error(t, err)
	got, err := freshSchema(context.Background(), t.TempDir())
	require.NoError(t, err)
	assert.NotEmpty(t, got)
}

// An export of an old install (the committed Phase 2 database) is
// migrated on import.
func TestImport_OldSchemaIsMigrated(t *testing.T) {
	old, err := os.ReadFile(filepath.Join("..", "..", "internal", "adapters", "sqlite", "testdata", "phase2.db"))
	require.NoError(t, err)
	dst := target(t)
	stage(t, dst, zipOf(t, map[string][]byte{"plantry.db": old}))
	out, err := applyImport(dst.db, dst.images)
	require.NoError(t, err)
	assert.Equal(t, transfer.StateDone, out.Status.State)
	c, err := openTransferDB(dst.db)
	require.NoError(t, err)
	defer func() { require.NoError(t, c.Close()) }()
	have, want, err := schemaVersions(c)
	require.NoError(t, err)
	assert.Equal(t, want, have)
}

// Only the newest backups stay.
func TestBackupBeforeImport_KeepsNewest(t *testing.T) {
	s := target(t)
	for i := range importBackupsKept + 2 {
		require.NoError(t, backupBeforeImport(s.db, s.images, fmt.Sprintf("20261201-00000%d-00000000", i)))
	}
	got, err := filepath.Glob(filepath.Join(filepath.Dir(s.db), "backups", "*"))
	require.NoError(t, err)
	for i := range got {
		got[i] = filepath.Base(got[i])
	}
	assert.Equal(t, []string{
		"before-import-20261201-000002-00000000.zip",
		"before-import-20261201-000003-00000000.zip",
		"before-import-20261201-000004-00000000.zip",
	}, got)
}
