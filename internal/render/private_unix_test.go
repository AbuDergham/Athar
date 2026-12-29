//go:build unix

package render

import (
	"os"
	"path/filepath"
	"testing"
)

// Reading pages hold conversations: other users cannot read them.
func TestPageIsPrivate(t *testing.T) {
	path, err := Write(Page{}, filepath.Join(t.TempDir(), "read"))
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{path, filepath.Dir(path)} {
		fi, err := os.Stat(p)
		if err != nil {
			t.Fatal(err)
		}
		if fi.Mode().Perm()&0o077 != 0 {
			t.Errorf("%s has mode %v, readable by others", p, fi.Mode().Perm())
		}
	}
}
