package fsread

import (
	"bytes"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite" // registers the "sqlite" database/sql driver
)

const (
	// copyAttempts is the first copy plus up to 3 retries.
	copyAttempts = 4
	// copyPrefix names the private folders CopySQLite creates under tempDir.
	copyPrefix = "sq-"
	// sqlitePendingByte is SQLite's PENDING_BYTE (1 GiB). The 512 bytes from
	// here (PENDING, RESERVED and the SHARED range) are what SQLite locks with
	// LockFileEx; they sit on the "lock-byte page", which never holds data.
	sqlitePendingByte = 0x40000000
	sqliteLockSize    = 512
	copyChunk         = 1 << 20

	// One attempt refreshes its copy until the files belong together (see
	// syncCopy): minPasses times, and with a -wal until copyBudget is spent.
	minPasses  = 3
	copyBudget = 2 * time.Second
)

// CopySQLite copies db and its -wal and -shm files (those that exist) into a new
// folder under tempDir, verifies the copy with PRAGMA quick_check (retrying the
// copy up to 3 times), and returns the path of the copied db plus a cleanup func.
// The copy is opened by callers with OpenSQLiteCopy. The original is never opened by SQLite.
//
// Details:
//   - Files are read through the share-everything Open; a hot -journal is copied
//     too, so an in-flight rollback-mode transaction is rolled back on the copy.
//     A -shm that cannot be read (a writer's lock) is skipped: SQLite rebuilds
//     it from the -wal anyway.
//   - The copy is opened read-write (it is private) so SQLite replays the -wal,
//     then it is converted to a self-contained rollback-journal database: no
//     sidecar files remain and OpenSQLiteCopy can use immutable=1 safely.
//   - The db and its -wal (or -journal) must belong together: see syncCopy. A
//     copy where they may not is retried; if that never succeeds, the last copy
//     that passed quick_check is returned.
//   - tempDir "" means os.TempDir(); a tempDir inside db's folder is refused.
//
// The returned cleanup is never nil; close any *sql.DB on the copy before calling it.
func CopySQLite(db, tempDir string) (copyPath string, cleanup func(), err error) {
	noop := func() {}
	if err := checkTempDir(db, tempDir); err != nil {
		return "", noop, err
	}
	if _, err := os.Stat(db); err != nil {
		return "", noop, err
	}
	if tempDir != "" {
		if err := os.MkdirAll(tempDir, 0o700); err != nil {
			return "", noop, err
		}
	}

	var lastErr error
	var fallbackDir, fallbackPath string
	for attempt := 0; attempt < copyAttempts; attempt++ {
		if attempt > 0 {
			time.Sleep(time.Duration(attempt) * 100 * time.Millisecond)
		}
		dir, path, stable, err := copyAndVerify(db, tempDir)
		if err != nil {
			lastErr = err
			if _, serr := os.Stat(db); errors.Is(serr, fs.ErrNotExist) {
				break // the agent deleted it meanwhile; retrying cannot help
			}
			continue
		}
		if fallbackDir != "" {
			os.RemoveAll(fallbackDir)
		}
		if stable {
			return path, removeAllFunc(dir), nil
		}
		fallbackDir, fallbackPath = dir, path
		lastErr = errors.New("database changed while it was being copied")
	}
	if fallbackDir != "" {
		return fallbackPath, removeAllFunc(fallbackDir), nil
	}
	return "", noop, fmt.Errorf("fsread: copy SQLite %s: %w", db, lastErr)
}

// OpenSQLiteCopy opens a database made by CopySQLite read-only with
// mode=ro&immutable=1 (no locks, no -wal/-shm files). It refuses paths that are
// not inside a CopySQLite folder, so an agent database is never opened in place.
func OpenSQLiteCopy(copyPath string) (*sql.DB, error) {
	if !strings.HasPrefix(filepath.Base(filepath.Dir(copyPath)), copyPrefix) {
		return nil, fmt.Errorf("fsread: %s is not a CopySQLite copy; agent databases are never opened in place", copyPath)
	}
	if _, err := os.Stat(copyPath); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", sqliteURI(copyPath, "mode=ro&immutable=1"))
	if err != nil {
		return nil, err
	}
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

func removeAllFunc(dir string) func() {
	return func() { os.RemoveAll(dir) }
}

// copyAndVerify makes one copy attempt in a fresh folder. stable reports that
// the copied files belong together (see syncCopy).
// On error the folder is removed.
func copyAndVerify(db, tempDir string) (dir, copyPath string, stable bool, err error) {
	folder, err := os.MkdirTemp(tempDir, copyPrefix)
	if err != nil {
		return "", "", false, err
	}
	defer func() {
		if err != nil {
			os.RemoveAll(folder)
		}
	}()
	copyPath = filepath.Join(folder, filepath.Base(db))

	if stable, err = syncCopy(copyPath, db); err != nil {
		return "", "", false, err
	}
	// Best effort: SQLite discards and rebuilds a -shm it opens first, and a
	// writer's exclusive lock can make it unreadable on Windows.
	if e := copyDBFile(copyPath+"-shm", db+"-shm", -1); e != nil {
		os.Remove(copyPath + "-shm")
	}
	if err = verifyCopy(copyPath); err != nil {
		return "", "", false, err
	}
	// After a clean close in journal_mode=DELETE, SQLite has removed its -wal
	// and -shm and rolled back any hot journal. What can remain is a copied
	// journal SQLite ignored as not hot (an agent's unsynced, in-flight
	// transaction); drop it so the copy is self-contained.
	for _, suffix := range []string{"-journal", "-wal", "-shm"} {
		if err = os.Remove(copyPath + suffix); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return "", "", false, err
		}
		err = nil
	}
	return folder, copyPath, stable, nil
}

// afterDBPass is called after the db file is copied and before its -journal
// and -wal are. Tests replace it to write to the source at that moment.
var afterDBPass = func() {}

// syncCopy copies db, its -journal and its -wal to copyPath and repeats until
// the copies belong together, which it reports as stable.
//
// A checkpoint moves pages from the -wal into the db, and the next write then
// starts the -wal over. If both happen between copying the db and copying the
// -wal, the moved pages are in neither copy. Repeating is cheap because
// copyInto only writes what changed, so a later pass takes a fraction of the
// time of the first and fits between two restarts of the -wal. Without a -wal
// a busy agent changes the db with every commit and more passes rarely help:
// the caller falls back on quick_check.
func syncCopy(copyPath, db string) (stable bool, err error) {
	start := time.Now()
	for pass := 1; ; pass++ {
		stable, err := syncPass(copyPath, db)
		if stable && err == nil {
			return true, nil
		}
		// Windows refuses to open a -journal or -wal that is being deleted:
		// that is a change like any other, unless it lasts.
		if err != nil && !errors.Is(err, fs.ErrPermission) {
			return false, err
		}
		if pass >= minPasses && (!hasWAL(db) || time.Since(start) >= copyBudget) {
			return false, err
		}
	}
}

func hasWAL(db string) bool {
	size, _, err := Stat(db + "-wal")
	return err == nil && size > 0
}

// syncPass is one pass of syncCopy. Opening a file can take longer than
// reading it (virus scanners), so what can be opened before the first state is
// read is.
func syncPass(copyPath, db string) (stable bool, err error) {
	src, err := openFile(db)
	if err != nil {
		return false, err
	}
	defer src.Close()
	dst, err := os.OpenFile(copyPath, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return false, err
	}
	defer closeInto(dst, &err)
	wal, err := openFile(db + "-wal")
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return false, err
	}
	if wal == nil || err != nil {
		return syncPassJournal(copyPath, db, src, dst)
	}
	defer wal.Close()
	walDst, err := os.OpenFile(copyPath+"-wal", os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return false, err
	}
	defer closeInto(walDst, &err)

	before, err := readHead(wal, walHeaderSize)
	if err != nil {
		return false, err
	}
	if len(before) == 0 { // emptied or not written yet: the db alone counts
		walDst.Truncate(0) //nolint:errcheck // quick_check decides about the copy
		return syncPassJournal(copyPath, db, src, dst)
	}
	// Order matters: the db first, then its -wal, which only grows with
	// content newer than the db copy.
	if err := copyInto(dst, src, sqlitePendingByte); err != nil {
		return false, err
	}
	afterDBPass()
	if err := copyInto(walDst, wal, -1); err != nil {
		return false, err
	}
	after, err := readHead(wal, walHeaderSize)
	if err != nil {
		return false, err
	}
	// The same -wal that did not start over holds everything a checkpoint
	// wrote to the db meanwhile, so the db may have changed. A -wal that was
	// deleted and created again is another file.
	if !bytes.Equal(before, after) {
		return false, nil
	}
	opened, err := wal.Stat()
	if err != nil {
		return false, err
	}
	now, err := os.Stat(db + "-wal")
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return err == nil && os.SameFile(opened, now), err
}

// syncPassJournal is syncPass for a db without a -wal.
func syncPassJournal(copyPath, db string, src, dst *os.File) (stable bool, err error) {
	before, err := readDBState(src, db)
	if err != nil {
		return false, err
	}
	if err := copyInto(dst, src, sqlitePendingByte); err != nil {
		return false, err
	}
	afterDBPass()
	err = copyDBFile(copyPath+"-journal", db+"-journal", -1)
	if errors.Is(err, fs.ErrNotExist) {
		// Gone since an earlier pass: its copy must not be replayed.
		err = os.Remove(copyPath + "-journal")
		if errors.Is(err, fs.ErrNotExist) {
			err = nil
		}
	}
	if err != nil {
		return false, err
	}
	after, err := readDBState(src, db)
	if err != nil {
		return false, err
	}
	// A -wal that exists now has content the copy lacks.
	if hasWAL(db) {
		return false, nil
	}
	return before.belongsWith(after), nil
}

// closeInto closes f and keeps its error when there is no earlier one.
func closeInto(f *os.File, err *error) {
	if cerr := f.Close(); *err == nil && cerr != nil {
		*err = cerr
	}
}

// walHeaderSize is the -wal header. Its salts change each time the -wal
// starts over (sqlite.org/fileformat.html, 4.1).
const walHeaderSize = 32

// dbState is what tells whether a db without a -wal was changed.
type dbState struct {
	size    int64
	mtime   time.Time
	header  []byte // db bytes 0-99, with the change counter
	journal []byte // -journal header; nil when there is no transaction to roll back
}

// readDBState reads the db before its journal: a transaction that changed the
// header earlier and is still writing then shows its journal.
func readDBState(src *os.File, db string) (dbState, error) {
	var st dbState
	info, err := src.Stat()
	if err != nil {
		return st, err
	}
	st.size, st.mtime = info.Size(), info.ModTime()
	if st.header, err = readHead(src, 100); err != nil {
		return st, err
	}
	j, err := openFile(db + "-journal")
	if errors.Is(err, fs.ErrNotExist) {
		return st, nil
	}
	if err != nil {
		return st, err
	}
	defer j.Close()
	if st.journal, err = readHead(j, 28); err != nil {
		return st, err
	}
	if len(st.journal) == 0 || st.journal[0] == 0 { // finished (journal_mode=TRUNCATE, PERSIST)
		st.journal = nil
	}
	return st, nil
}

// belongsWith reports whether a db copied between states a and b, followed by
// its journal, make one consistent database: the db did not change, and a
// transaction that was writing at the start still has its journal at the end.
func (a dbState) belongsWith(b dbState) bool {
	return a.size == b.size && a.mtime.Equal(b.mtime) && bytes.Equal(a.header, b.header) &&
		(a.journal == nil || bytes.Equal(a.journal, b.journal))
}

// readHead reads up to n bytes from the start of f.
func readHead(f *os.File, n int) ([]byte, error) {
	buf := make([]byte, n)
	m, err := f.ReadAt(buf, 0)
	if err != nil && err != io.EOF {
		return nil, err
	}
	return buf[:m], nil
}

// verifyCopy opens the private copy read-write (so SQLite replays the -wal or
// rolls back a hot -journal), runs PRAGMA quick_check, and converts the copy to
// journal_mode=DELETE so it no longer needs sidecar files.
func verifyCopy(copyPath string) (err error) {
	db, err := sql.Open("sqlite", sqliteURI(copyPath, "mode=rw"))
	if err != nil {
		return err
	}
	defer func() {
		if cerr := db.Close(); err == nil && cerr != nil {
			err = cerr
		}
	}()
	db.SetMaxOpenConns(1)

	rows, err := db.Query("PRAGMA quick_check")
	if err != nil {
		return fmt.Errorf("quick_check: %w", err)
	}
	var results []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			rows.Close()
			return fmt.Errorf("quick_check: %w", err)
		}
		if len(results) < 5 {
			results = append(results, s)
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return fmt.Errorf("quick_check: %w", err)
	}
	rows.Close()
	if len(results) != 1 || results[0] != "ok" {
		return fmt.Errorf("quick_check failed: %s", strings.Join(results, "; "))
	}

	var mode string
	if err := db.QueryRow("PRAGMA journal_mode=DELETE").Scan(&mode); err != nil {
		return fmt.Errorf("fold WAL into the copy: %w", err)
	}
	if !strings.EqualFold(mode, "delete") {
		return fmt.Errorf("fold WAL into the copy: journal_mode is still %q", mode)
	}
	return nil
}

// copyDBFile makes the file dst the same as src (see copyInto), reading src
// through the share-everything Open.
func copyDBFile(dst, src string, lockStart int64) (err error) {
	in, err := openFile(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return err
	}
	defer closeInto(out, &err)
	return copyInto(out, in, lockStart)
}

// copyInto makes out the same as in. An out from an earlier pass is updated in
// place: only the chunks that differ are written. When lockStart >= 0, the
// sqliteLockSize bytes at lockStart are read on their own and zero-filled if
// another handle holds a Windows byte-range lock on them (SQLite's lock bytes
// never hold data).
func copyInto(out, in *os.File, lockStart int64) error {
	info, err := out.Stat()
	if err != nil {
		return err
	}
	oldSize := info.Size()

	lockEnd := lockStart + sqliteLockSize
	inLock := func(off int64) bool { return lockStart >= 0 && off >= lockStart && off < lockEnd }
	buf := make([]byte, copyChunk)
	var old []byte
	if oldSize > 0 {
		old = make([]byte, copyChunk)
	}
	var off int64
	// put writes b at off unless dst already holds it.
	put := func(b []byte) error {
		end := off + int64(len(b))
		if end <= oldSize {
			if _, err := out.ReadAt(old[:len(b)], off); err != nil {
				return err
			}
			if bytes.Equal(old[:len(b)], b) {
				off = end
				return nil
			}
		}
		if _, err := out.WriteAt(b, off); err != nil {
			return err
		}
		off = end
		return nil
	}
	finish := func() error {
		if off < oldSize {
			return out.Truncate(off)
		}
		return nil
	}
	for {
		n := int64(len(buf))
		switch {
		case lockStart >= 0 && off < lockStart && off+n > lockStart:
			n = lockStart - off // stop right before the lock bytes
		case inLock(off):
			n = lockEnd - off // read the lock bytes on their own
		}
		m, rerr := in.ReadAt(buf[:n], off)
		if rerr != nil && rerr != io.EOF && inLock(off) && isLockViolation(rerr) {
			info, serr := in.Stat()
			if serr != nil {
				return serr
			}
			end := min(lockEnd, info.Size())
			if end <= off {
				return finish()
			}
			zero := buf[:end-off]
			clear(zero)
			if werr := put(zero); werr != nil {
				return werr
			}
			continue
		}
		if m > 0 {
			if werr := put(buf[:m]); werr != nil {
				return werr
			}
		}
		if rerr == io.EOF {
			return finish()
		}
		if rerr != nil {
			return rerr
		}
	}
}

// checkTempDir refuses a temp folder inside the database's own folder: making
// the copy must never create anything in an agent's folders.
func checkTempDir(db, tempDir string) error {
	if tempDir == "" {
		tempDir = os.TempDir()
	}
	dbDir, err := filepath.Abs(filepath.Dir(db))
	if err != nil {
		return err
	}
	td, err := filepath.Abs(tempDir)
	if err != nil {
		return err
	}
	if dbDir == filepath.VolumeName(dbDir)+string(filepath.Separator) {
		return nil // a database at a drive root: everything on the drive is "inside"
	}
	rel, err := filepath.Rel(dbDir, td)
	if err != nil {
		return nil // different volumes
	}
	if rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))) {
		return fmt.Errorf("fsread: temp dir %s is inside the database folder %s", tempDir, dbDir)
	}
	return nil
}

// sqliteURI builds a SQLite URI filename (file:///C:/dir/x.db?query) with the
// path percent-escaped, so spaces, '#', '?', '%' and non-ASCII names work.
func sqliteURI(path, query string) string {
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	path = strings.TrimPrefix(path, `\\?\`)
	p := filepath.ToSlash(path)
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	u := url.URL{Scheme: "file", Path: p, RawQuery: query}
	return u.String()
}
