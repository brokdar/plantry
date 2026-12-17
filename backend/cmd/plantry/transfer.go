package main

// Data export and import (Settings → Data & system, /api/data/*).
//
// Export: VACUUM INTO a temp file, drop the encrypted settings (API keys,
// which only this server's secret.key can read) and VACUUM again so their
// bytes are gone, then stream a zip of plantry.db and images/.
//
// Import, in two halves:
//   - stageImport (the running app): unpack the upload beside the live data,
//     check it, bring it to this build's schema and leave it as
//     import-<id>.db; the server then restarts in-process.
//   - applyImport (the next start, before the database is opened): back up
//     the current data as an export zip, keep this server's own settings and
//     live signal, skip waiting Chef jobs, swap the image directories and
//     rename the database last. Every step may run again after a crash; a
//     failure puts the old images back and starts on the old data.

import (
	"archive/zip"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/pressly/goose/v3"

	"github.com/jaltszeimer/plantry/backend/db"
	"github.com/jaltszeimer/plantry/backend/internal/domain/discovery"
	settingsdom "github.com/jaltszeimer/plantry/backend/internal/domain/settings"
	"github.com/jaltszeimer/plantry/backend/internal/domain/transfer"
	"github.com/jaltszeimer/plantry/backend/internal/transport/http/handlers"
)

// errRestart ends run so main starts it again: a staged import is applied.
var errRestart = errors.New("restart to apply an import")

const (
	exportDBName      = "plantry.db"
	importBackupsKept = 3
	// Names beside the data (dataDir) and in the image directory.
	stagedPrefix   = "import-"         // dataDir/import-<id>.db
	imagesStaged   = ".import-"        // imagePath/.import-<id>/{foods,suggestions}
	imagesReplaced = ".before-import-" // imagePath/.before-import-<id>/...
	uploadTempDir  = ".upload-"
	exportTempDir  = ".export-"
)

// imageDirs are the image store categories an export carries.
var imageDirs = []string{"foods", discovery.ImageCategory}

// imageEntry is the only image path the store writes.
var imageEntry = regexp.MustCompile(`^images/(foods|suggestions)/[0-9]+\.jpg$`)

// ownSettings stay with the server that imports: its keys, which AI it
// talks to and whether it may spend money on its own. Everything else in
// app_settings comes with the data.
var ownSettings = []string{
	settingsdom.KeyAIProvider, settingsdom.KeyAIModel, settingsdom.KeyAIAPIKey, settingsdom.KeyAIFakeScript,
	settingsdom.KeyAIRateLimit, settingsdom.KeyAIReasoningEffortChat, settingsdom.KeyAIReasoningEffortGenerate,
	settingsdom.KeyAIProgrammaticTools, settingsdom.KeyFDCAPIKey,
	settingsdom.KeyChefEnabled, settingsdom.KeyChefMonthlyCap, settingsdom.KeyDiscoveryDailyEnabled,
}

// ownTables are the live signal of the server that imports; the exporter's
// stay in the export file.
var ownTables = []string{"live_meta", "live_events", "live_request_stats", "problem_reports"}

// gooseMu guards goose's package state: the staged import migrates while
// the app serves /api/diagnostics, which reads the schema version.
var gooseMu sync.Mutex

// dataTransfer serves /api/data/* for one run of the server.
type dataTransfer struct {
	conn      *sql.DB
	dbPath    string
	imagePath string
	now       func() time.Time
	last      transfer.Status // the import this start applied, if any
	busy      sync.Mutex      // one import at a time; kept after staging until the restart
}

var _ handlers.DataTransfer = (*dataTransfer)(nil)

func (t *dataTransfer) Export(ctx context.Context) (handlers.DataExport, error) {
	return prepareExport(ctx, t.conn, t.dbPath, t.imagePath)
}

func (t *dataTransfer) Import(ctx context.Context, body io.Reader) (string, error) {
	if !t.busy.TryLock() {
		return "", transfer.ErrBusy
	}
	id, err := stageImport(ctx, t.dbPath, t.imagePath, t.now(), body)
	if err != nil {
		t.busy.Unlock()
		return "", err
	}
	return id, nil
}

func (t *dataTransfer) ImportStatus(id string) (transfer.Status, bool) {
	if id != "" && t.last.ID == id {
		return t.last, true
	}
	if _, err := os.Stat(stagedPath(t.dbPath, id)); err == nil {
		return transfer.Status{ID: id, State: transfer.StatePending}, true
	}
	return transfer.Status{}, false
}

func stagedPath(dbPath, id string) string {
	return filepath.Join(filepath.Dir(dbPath), stagedPrefix+id+".db")
}

// --- export ---

// exportFile is a stripped copy of the database, ready to be zipped with
// the images.
type exportFile struct {
	dir       string
	db        string
	imagePath string
}

func prepareExport(ctx context.Context, conn *sql.DB, dbPath, imagePath string) (*exportFile, error) {
	dir, err := os.MkdirTemp(filepath.Dir(dbPath), exportTempDir)
	if err != nil {
		return nil, fmt.Errorf("export: %w", err)
	}
	e := &exportFile{dir: dir, db: filepath.Join(dir, exportDBName), imagePath: imagePath}
	if err := vacuumInto(ctx, conn, e.db); err != nil {
		_ = e.Close()
		return nil, fmt.Errorf("export: copy database: %w", err)
	}
	if err := stripSecrets(e.db); err != nil {
		_ = e.Close()
		return nil, fmt.Errorf("export: %w", err)
	}
	return e, nil
}

// stripSecrets deletes the encrypted settings and rewrites the file so no
// page keeps their bytes, in rollback-journal mode so the file stands alone.
func stripSecrets(path string) error {
	c, err := openTransferDB(path)
	if err != nil {
		return err
	}
	_, err = c.Exec(`DELETE FROM app_settings WHERE encrypted = 1; VACUUM; PRAGMA journal_mode=DELETE`)
	return errors.Join(err, c.Close())
}

func (e *exportFile) Close() error { return os.RemoveAll(e.dir) }

// Write streams the zip: plantry.db first, then every stored image.
func (e *exportFile) Write(w io.Writer) error {
	z := zip.NewWriter(w)
	if err := addZipFile(z, exportDBName, e.db, zip.Deflate); err != nil {
		return err
	}
	if e.imagePath != "" {
		for _, d := range imageDirs {
			entries, err := os.ReadDir(filepath.Join(e.imagePath, d))
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			if err != nil {
				return err
			}
			for _, en := range entries {
				name := "images/" + d + "/" + en.Name()
				if !en.Type().IsRegular() || !imageEntry.MatchString(name) {
					continue
				}
				// An image deleted since the listing is simply not exported.
				err := addZipFile(z, name, filepath.Join(e.imagePath, d, en.Name()), zip.Store)
				if err != nil && !errors.Is(err, os.ErrNotExist) {
					return err
				}
			}
		}
	}
	return z.Close()
}

func addZipFile(z *zip.Writer, name, path string, method uint16) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	out, err := z.CreateHeader(&zip.FileHeader{Name: name, Method: method, Modified: info.ModTime()})
	if err != nil {
		return err
	}
	_, err = io.Copy(out, f)
	return err
}

// --- stage ---

// stageImport checks an uploaded export and leaves it ready for the next
// start: the images under imagePath/.import-<id>, the database, migrated,
// as import-<id>.db, which is written last. Refusals wrap transfer's errors.
func stageImport(ctx context.Context, dbPath, imagePath string, now time.Time, body io.Reader) (id string, err error) {
	dataDir := filepath.Dir(dbPath)
	work, err := os.MkdirTemp(dataDir, uploadTempDir)
	if err != nil {
		return "", err
	}
	defer func() { _ = os.RemoveAll(work) }()

	upload := filepath.Join(work, "upload.zip")
	if _, err := writeNew(upload, body, 0o600); err != nil {
		return "", fmt.Errorf("receive upload: %w", err)
	}
	z, err := zip.OpenReader(upload)
	if err != nil {
		return "", fmt.Errorf("%w: %v", transfer.ErrInvalid, err)
	}
	defer func() { _ = z.Close() }()
	if err := checkEntries(z.File); err != nil {
		return "", err
	}

	id, err = newImportID(now)
	if err != nil {
		return "", err
	}
	images := ""
	if imagePath != "" {
		images = filepath.Join(imagePath, imagesStaged+id)
		defer func() {
			if err != nil {
				_ = os.RemoveAll(images)
			}
		}()
	}
	dbFile := filepath.Join(work, exportDBName)
	if err := unpack(z.File, dbFile, images); err != nil {
		return "", err
	}
	if err := prepareStaged(ctx, dbFile); err != nil {
		return "", err
	}
	staged := stagedPath(dbPath, id)
	if err := os.Rename(dbFile, staged); err != nil {
		return "", err
	}
	if err := syncDir(dataDir); err != nil {
		// The deferred cleanup removes the staged images: a staged
		// database left without them would be applied at the next start.
		return "", errors.Join(err, os.Remove(staged))
	}
	return id, nil
}

// checkEntries refuses a zip that is not an export: an unknown or repeated
// name, no database, or more than transfer.UnpackedMax bytes unpacked.
func checkEntries(files []*zip.File) error {
	seen := make(map[string]bool, len(files))
	var total uint64
	for _, f := range files {
		switch {
		case f.Name == "images/" || f.Name == "images/foods/" || f.Name == "images/suggestions/":
			continue // a re-zipped export may list its folders
		case f.Name != exportDBName && !imageEntry.MatchString(f.Name):
			return fmt.Errorf("%w: unexpected file %q", transfer.ErrInvalid, f.Name)
		case seen[f.Name]:
			return fmt.Errorf("%w: %q twice", transfer.ErrInvalid, f.Name)
		}
		seen[f.Name] = true
		total += f.UncompressedSize64
	}
	if !seen[exportDBName] {
		return fmt.Errorf("%w: no %s", transfer.ErrInvalid, exportDBName)
	}
	if total > uint64(transfer.UnpackedMax) {
		return transfer.ErrTooLarge
	}
	return nil
}

// unpack writes the database to dbFile and the images under images (none
// when images is empty), counting the bytes really read, not the sizes the
// zip claims.
func unpack(files []*zip.File, dbFile, images string) error {
	if images != "" {
		for _, d := range imageDirs {
			if err := os.MkdirAll(filepath.Join(images, d), 0o755); err != nil {
				return err
			}
		}
	}
	left := transfer.UnpackedMax
	for _, f := range files {
		dst, perm := dbFile, os.FileMode(0o600)
		switch {
		case strings.HasSuffix(f.Name, "/"):
			continue
		case f.Name != exportDBName:
			if images == "" {
				continue // this server keeps no images
			}
			dst, perm = filepath.Join(images, strings.TrimPrefix(f.Name, "images/")), 0o644
		}
		r, err := f.Open()
		if err != nil {
			return fmt.Errorf("%w: %v", transfer.ErrInvalid, err)
		}
		n, err := writeNew(dst, io.LimitReader(r, left+1), perm)
		_ = r.Close()
		if err != nil {
			if errors.Is(err, zip.ErrChecksum) || errors.Is(err, zip.ErrFormat) || errors.Is(err, io.ErrUnexpectedEOF) {
				return fmt.Errorf("%w: %s: %v", transfer.ErrInvalid, f.Name, err)
			}
			return err
		}
		if left -= n; left < 0 {
			return transfer.ErrTooLarge
		}
	}
	return nil
}

// writeNew writes r to a new file and syncs it.
func writeNew(path string, r io.Reader, perm os.FileMode) (int64, error) {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm)
	if err != nil {
		return 0, err
	}
	n, err := io.Copy(f, r)
	return n, errors.Join(err, syncFile(f), f.Close())
}

// prepareStaged checks the unpacked database and brings it to this build's
// schema: intact, a Plantry database no newer than this build, migrated,
// foreign keys whole and the same schema a new install gets.
func prepareStaged(ctx context.Context, path string) error {
	c, err := openTransferDB(path)
	if err != nil {
		return fmt.Errorf("%w: %v", transfer.ErrInvalid, err)
	}
	defer func() { _ = c.Close() }()
	var ok string
	if err := c.QueryRowContext(ctx, `PRAGMA integrity_check`).Scan(&ok); err != nil || ok != "ok" {
		return fmt.Errorf("%w: integrity check: %q %v", transfer.ErrInvalid, ok, err)
	}
	var plantry bool
	if err := c.QueryRowContext(ctx,
		`SELECT count(*) > 0 FROM sqlite_master WHERE type = 'table' AND name = 'goose_db_version'`).Scan(&plantry); err != nil {
		return fmt.Errorf("%w: %v", transfer.ErrInvalid, err)
	}
	if !plantry {
		return fmt.Errorf("%w: no schema version", transfer.ErrInvalid)
	}

	gooseMu.Lock()
	defer gooseMu.Unlock()
	have, want, err := schemaVersions(c)
	if err != nil {
		return fmt.Errorf("%w: %v", transfer.ErrInvalid, err)
	}
	switch {
	case have == 0:
		return fmt.Errorf("%w: empty schema", transfer.ErrInvalid)
	case have > want:
		return fmt.Errorf("%w: schema %d, this build knows %d", transfer.ErrNewer, have, want)
	}
	if err := migrate(c); err != nil {
		return fmt.Errorf("%w: migrate: %v", transfer.ErrInvalid, err)
	}
	var broken int
	if err := c.QueryRowContext(ctx, `SELECT count(*) FROM pragma_foreign_key_check`).Scan(&broken); err != nil || broken > 0 {
		return fmt.Errorf("%w: %d broken foreign keys %v", transfer.ErrInvalid, broken, err)
	}
	got, err := schemaOf(ctx, c)
	if err != nil {
		return err
	}
	newInstall, err := freshSchema(ctx, filepath.Dir(path))
	if err != nil {
		return err
	}
	if got != newInstall {
		return fmt.Errorf("%w: schema differs from a new install", transfer.ErrInvalid)
	}
	_, err = c.ExecContext(ctx, `PRAGMA journal_mode=DELETE`)
	return err
}

// schemaVersions returns the version of c and the newest this build knows.
// The caller holds gooseMu.
func schemaVersions(c *sql.DB) (have, want int64, err error) {
	goose.SetBaseFS(db.Migrations)
	if err := goose.SetDialect("sqlite3"); err != nil {
		return 0, 0, err
	}
	if have, err = goose.GetDBVersion(c); err != nil {
		return 0, 0, err
	}
	all, err := goose.CollectMigrations("migrations", 0, goose.MaxVersion)
	if err != nil {
		return 0, 0, err
	}
	return have, all[len(all)-1].Version, nil
}

// freshSchema is the schema a new install gets, built once per process in
// a temp directory under dir; a failed build is tried again next time. The
// caller holds gooseMu.
func freshSchema(ctx context.Context, dir string) (string, error) {
	if fresh != "" {
		return fresh, nil
	}
	tmp, err := os.MkdirTemp(dir, uploadTempDir)
	if err != nil {
		return "", err
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	c, err := openTransferDB(filepath.Join(tmp, "fresh.db"))
	if err != nil {
		return "", err
	}
	defer func() { _ = c.Close() }()
	if err := migrate(c); err != nil {
		return "", err
	}
	schema, err := schemaOf(ctx, c)
	if err != nil {
		return "", err
	}
	fresh = schema
	return fresh, nil
}

// fresh caches freshSchema; gooseMu guards it.
var fresh string

// schemaOf lists every table, index, trigger and view with its columns:
// what queries depend on, not how a migration happened to spell it.
func schemaOf(ctx context.Context, c *sql.DB) (string, error) {
	rows, err := c.QueryContext(ctx, `
SELECT m.type, m.name, m.tbl_name,
       coalesce(c.cid, -1), coalesce(c.name, ''), coalesce(c.type, ''), coalesce(c."notnull", 0),
       coalesce(c.dflt_value, ''), coalesce(c.pk, 0)
FROM sqlite_master m
LEFT JOIN pragma_table_xinfo(m.name) c ON m.type = 'table'
WHERE m.name NOT LIKE 'sqlite_%'
ORDER BY m.type, m.name, c.cid`)
	if err != nil {
		return "", err
	}
	defer func() { _ = rows.Close() }()
	var b strings.Builder
	for rows.Next() {
		var typ, name, tbl, col, ctype, dflt string
		var cid, notNull, pk int
		if err := rows.Scan(&typ, &name, &tbl, &cid, &col, &ctype, &notNull, &dflt, &pk); err != nil {
			return "", err
		}
		fmt.Fprintf(&b, "%s %s %s %d %s %s %d %s %d\n", typ, name, tbl, cid, col, ctype, notNull, dflt, pk)
	}
	return b.String(), rows.Err()
}

func newImportID(now time.Time) (string, error) {
	var b [4]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return now.UTC().Format("20060102-150405") + "-" + hex.EncodeToString(b[:]), nil
}

func syncDir(dir string) error {
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	return errors.Join(syncFile(d), d.Close())
}

// syncFile and openTransferDB are what the transfer writes through; the
// tests switch fsync off in both (as testhelper.DSN does), the app never.
var (
	syncFile       = (*os.File).Sync
	transferNoSync = false
)

// openTransferDB opens a database the transfer works on (an export copy, a
// staged import, the database it applies to).
func openTransferDB(path string) (*sql.DB, error) {
	c, err := openDB(path)
	if err != nil || !transferNoSync {
		return c, err
	}
	if _, err := c.Exec(`PRAGMA synchronous=OFF`); err != nil {
		return nil, errors.Join(err, c.Close())
	}
	return c, nil
}

// --- apply ---

// importOutcome is what applyImport did at this start.
type importOutcome struct {
	Status transfer.Status // zero when nothing was staged
	Cause  error           // why a failed import was not applied
}

// applyImport applies a staged import before the database is opened. A
// failure undoes it and the start goes on with the old data (the outcome
// says so); only an import that can be neither applied nor undone is an
// error.
func applyImport(dbPath, imagePath string) (importOutcome, error) {
	dataDir := filepath.Dir(dbPath)
	staged, err := filepath.Glob(filepath.Join(dataDir, stagedPrefix+"*.db"))
	if err != nil {
		return importOutcome{}, err
	}
	if len(staged) == 0 {
		cleanLeftovers(dataDir, imagePath)
		return importOutcome{}, nil
	}
	// Ids start with the time: the newest wins, an older one is stale.
	slices.Sort(staged)
	for _, s := range staged[:len(staged)-1] {
		_ = os.Remove(s)
	}
	path := staged[len(staged)-1]
	id := strings.TrimSuffix(strings.TrimPrefix(filepath.Base(path), stagedPrefix), ".db")

	if cause := applyStaged(dbPath, imagePath, path, id); cause != nil {
		if err := undoImport(imagePath, path, id); err != nil {
			return importOutcome{}, fmt.Errorf("import %s failed (%v) and could not be undone: %w", id, cause, err)
		}
		cleanLeftovers(dataDir, imagePath)
		return importOutcome{Status: transfer.Status{ID: id, State: transfer.StateFailed}, Cause: cause}, nil
	}
	cleanLeftovers(dataDir, imagePath)
	return importOutcome{Status: transfer.Status{ID: id, State: transfer.StateDone}}, nil
}

// applyStaged runs the steps in an order that may start again at any point:
// back up, keep this server's own state, swap the images, rename the
// database. Until the last rename the old database is untouched.
func applyStaged(dbPath, imagePath, staged, id string) error {
	if err := backupBeforeImport(dbPath, imagePath, id); err != nil {
		return fmt.Errorf("backup: %w", err)
	}
	if err := keepOwnState(staged, dbPath, time.Now()); err != nil {
		return fmt.Errorf("keep own settings: %w", err)
	}
	if imagePath != "" {
		if err := swapImages(imagePath, id); err != nil {
			return fmt.Errorf("swap images: %w", err)
		}
	}
	// The old database was closed cleanly above; a WAL left beside it
	// would be read into the new file.
	for _, suffix := range []string{"-wal", "-shm"} {
		if err := os.Remove(dbPath + suffix); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	if err := os.Rename(staged, dbPath); err != nil {
		return err
	}
	// The import is in place: undoing it now would pair the new database
	// with the old images. A failed directory sync only risks the rename
	// itself on a power loss, which the next start finishes or repeats.
	_ = syncDir(filepath.Dir(dbPath))
	return nil
}

// backupBeforeImport writes the current data as an export zip to
// backups/before-import-<id>.zip (an import of it restores them) and keeps
// the newest importBackupsKept.
func backupBeforeImport(dbPath, imagePath, id string) error {
	dir := filepath.Join(filepath.Dir(dbPath), "backups")
	dst := filepath.Join(dir, "before-import-"+id+".zip")
	if _, err := os.Stat(dst); err == nil {
		return nil // written before a crash
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if _, err := os.Stat(dbPath); errors.Is(err, os.ErrNotExist) {
		return nil // nothing to keep yet
	}
	conn, err := openTransferDB(dbPath)
	if err != nil {
		return err
	}
	e, err := prepareExport(context.Background(), conn, dbPath, imagePath)
	if err = errors.Join(err, conn.Close()); err != nil {
		if e != nil {
			_ = e.Close()
		}
		return err
	}
	defer func() { _ = e.Close() }()
	tmp, err := os.CreateTemp(dir, ".before-import-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }() // no-op after the rename
	if err := errors.Join(e.Write(tmp), syncFile(tmp), tmp.Close()); err != nil {
		return err
	}
	if err := os.Rename(tmp.Name(), dst); err != nil {
		return err
	}
	old, err := filepath.Glob(filepath.Join(dir, "before-import-*.zip"))
	if err != nil {
		return err
	}
	slices.Sort(old)
	for len(old) > importBackupsKept {
		_ = os.Remove(old[0])
		old = old[1:]
	}
	return syncDir(dir)
}

// keepOwnState copies this server's own settings and live signal into the
// staged database and skips the Chef jobs that were waiting there: they
// would spend this server's money on the exporter's behalf. It also copies
// this month's priced AI runs (new ids, no prompt link), so the Chef's
// monthly limit still counts what this server's key spent; the copy's own
// runs count too, which only makes the limit stricter.
func keepOwnState(staged, dbPath string, now time.Time) error {
	c, err := openTransferDB(staged)
	if err != nil {
		return err
	}
	defer func() { _ = c.Close() }()
	ctx := context.Background()
	if _, err := c.ExecContext(ctx, `ATTACH ? AS cur`, dbPath); err != nil {
		return err
	}
	tx, err := c.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	keys := "'" + strings.Join(ownSettings, "','") + "'"
	copies := []struct{ table, where string }{{"app_settings", "key IN (" + keys + ")"}}
	for _, t := range ownTables {
		copies = append(copies, struct{ table, where string }{t, "1"})
	}
	for _, cp := range copies {
		cols, err := columns(ctx, tx, cp.table)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM main.`+cp.table+` WHERE `+cp.where); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO main.`+cp.table+` (`+cols+`) SELECT `+cols+
			` FROM cur.`+cp.table+` WHERE `+cp.where); err != nil {
			return err
		}
	}
	if err := keepMonthSpend(ctx, tx, now); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE main.chef_jobs SET status = 'skipped', error = 'imported',
		updated_at = datetime('now') WHERE status IN ('queued', 'running')`); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	_, err = c.ExecContext(ctx, `DETACH cur; PRAGMA journal_mode=DELETE`)
	return err
}

// keepMonthSpend copies the current database's priced runs started since
// the first of now's month (ai_runs.started_at is UTC "2006-01-02 15:04:05",
// as the spend query reads it). A run already there (same kind, start and
// cost: a re-run after a crash, or a copy of this server) is not copied.
func keepMonthSpend(ctx context.Context, tx *sql.Tx, now time.Time) error {
	cols, err := columns(ctx, tx, "ai_runs")
	if err != nil {
		return err
	}
	var keep []string
	for _, c := range strings.Split(cols, ", ") {
		if c != `"id"` && c != `"prompt_hash"` {
			keep = append(keep, c)
		}
	}
	list := strings.Join(keep, ", ")
	from := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location()).UTC().Format("2006-01-02 15:04:05")
	_, err = tx.ExecContext(ctx, `INSERT INTO main.ai_runs (`+list+`) SELECT `+list+
		` FROM cur.ai_runs r WHERE started_at >= ? AND cost_usd > 0 AND NOT EXISTS (SELECT 1 FROM main.ai_runs m
		WHERE m.kind = r.kind AND m.started_at = r.started_at AND m.cost_usd = r.cost_usd) ORDER BY id`, from)
	return err
}

func columns(ctx context.Context, tx *sql.Tx, table string) (string, error) {
	rows, err := tx.QueryContext(ctx, `SELECT name FROM pragma_table_info(?)`, table)
	if err != nil {
		return "", err
	}
	defer func() { _ = rows.Close() }()
	var cols []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			return "", err
		}
		cols = append(cols, `"`+n+`"`)
	}
	if err := rows.Err(); err != nil {
		return "", err
	}
	if len(cols) == 0 {
		return "", fmt.Errorf("no table %s", table)
	}
	return strings.Join(cols, ", "), nil
}

// swapImages moves each current image directory aside and the staged one
// into its place. The staged directory sits inside imagePath, so both are
// renames on one file system even when imagePath is its own mount.
func swapImages(imagePath, id string) error {
	for _, d := range imageDirs {
		staged := filepath.Join(imagePath, imagesStaged+id, d)
		if _, err := os.Stat(staged); errors.Is(err, os.ErrNotExist) {
			continue // swapped before a crash
		}
		cur := filepath.Join(imagePath, d)
		if _, err := os.Stat(cur); err == nil {
			keep := filepath.Join(imagePath, imagesReplaced+id, d)
			if err := os.MkdirAll(filepath.Dir(keep), 0o755); err != nil {
				return err
			}
			if err := os.Rename(cur, keep); err != nil {
				return err
			}
		}
		if err := os.Rename(staged, cur); err != nil {
			return err
		}
	}
	return syncDir(imagePath)
}

// undoImport puts the replaced image directories back, then drops the
// staged import; the database was never touched.
func undoImport(imagePath, staged, id string) error {
	if imagePath != "" {
		for _, d := range imageDirs {
			keep := filepath.Join(imagePath, imagesReplaced+id, d)
			if _, err := os.Stat(keep); errors.Is(err, os.ErrNotExist) {
				continue
			}
			cur := filepath.Join(imagePath, d)
			if err := os.RemoveAll(cur); err != nil {
				return err
			}
			if err := os.Rename(keep, cur); err != nil {
				return err
			}
		}
		if err := errors.Join(
			os.RemoveAll(filepath.Join(imagePath, imagesReplaced+id)),
			os.RemoveAll(filepath.Join(imagePath, imagesStaged+id)),
		); err != nil {
			return err
		}
	}
	if err := os.Remove(staged); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// cleanLeftovers removes what a finished or crashed transfer left: temp
// directories beside the data, staged and replaced image directories.
func cleanLeftovers(dataDir, imagePath string) {
	patterns := []string{
		filepath.Join(dataDir, uploadTempDir+"*"),
		filepath.Join(dataDir, exportTempDir+"*"),
	}
	if imagePath != "" {
		patterns = append(patterns,
			filepath.Join(imagePath, imagesStaged+"*"),
			filepath.Join(imagePath, imagesReplaced+"*"))
	}
	for _, p := range patterns {
		matches, _ := filepath.Glob(p)
		for _, m := range matches {
			_ = os.RemoveAll(m)
		}
	}
}
