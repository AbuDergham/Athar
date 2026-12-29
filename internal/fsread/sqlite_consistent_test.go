package fsread

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A checkpoint and a restart of the -wal between copying the db and copying
// the -wal: the rows moved into the db meanwhile must not be missing.
func TestCopySQLiteWALStartsOverDuringCopy(t *testing.T) {
	src, db := fixtureDB(t, "wal", 100)
	insert := func() {
		if _, err := db.Exec("INSERT INTO msgs(body) VALUES (?)", strings.Repeat("y", 3000)); err != nil {
			t.Fatal(err)
		}
	}
	passes := 0
	afterDBPass = func() {
		if passes++; passes > 2 {
			return // two restarts, then quiet
		}
		for i := 0; i < 50; i++ {
			insert()
		}
		if _, err := db.Exec("PRAGMA wal_checkpoint(RESTART)"); err != nil {
			t.Fatal(err)
		}
		insert() // starts the -wal over
	}
	t.Cleanup(func() { afterDBPass = func() {} })

	dir, copyPath, stable, err := copyAndVerify(src, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	if !stable || passes != 3 {
		t.Errorf("stable = %v after %d passes, want true after 3", stable, passes)
	}
	if got := countRows(t, copyPath); got != 202 {
		t.Errorf("the copy has %d rows, want 202", got)
	}
}

func TestBelongsWith(t *testing.T) {
	st := func(mtime int64, header, journal string) dbState {
		s := dbState{size: 4096, mtime: time.Unix(mtime, 0), header: []byte(header)}
		if journal != "" {
			s.journal = []byte(journal)
		}
		return s
	}
	for _, c := range []struct {
		name string
		a, b dbState
		want bool
	}{
		{"nothing changed", st(1, "h", ""), st(1, "h", ""), true},
		{"db changed", st(1, "h", ""), st(2, "h", ""), false},
		{"commit with an old mtime", st(1, "h", ""), st(1, "i", ""), false},
		{"transaction started", st(1, "h", ""), st(1, "h", "j"), true},
		{"transaction still open", st(1, "h", "j"), st(1, "h", "j"), true},
		{"transaction ended", st(1, "h", "j"), st(1, "h", ""), false},
		{"another transaction", st(1, "h", "j"), st(1, "h", "k"), false},
	} {
		if got := c.a.belongsWith(c.b); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

// copyDBFile updates an earlier copy: changed, longer and shorter sources.
func TestCopyDBFileUpdates(t *testing.T) {
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "src"), filepath.Join(dir, "dst")
	big := bytes.Repeat([]byte("0123456789abcdef"), (2*copyChunk+4096)/16)
	changed := bytes.Clone(big)
	changed[copyChunk+7] = 'X'
	for i, data := range [][]byte{big, changed, append(bytes.Clone(changed), "more"...), changed[:copyChunk+100], {}, []byte("x")} {
		if err := os.WriteFile(src, data, 0o600); err != nil {
			t.Fatal(err)
		}
		for _, lock := range []int64{-1, copyChunk + 512} {
			if err := copyDBFile(dst, src, lock); err != nil {
				t.Fatal(err)
			}
			if got, _ := os.ReadFile(dst); !bytes.Equal(got, data) {
				t.Errorf("step %d, lock %d: the copy differs (%d bytes, want %d)", i, lock, len(got), len(data))
			}
		}
	}
}
