package update

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The new program can be run, and a folder Athar may not write to (such as
// /usr/local/bin) is refused with the reason.
func TestInstallLinuxModeAndPermission(t *testing.T) {
	f := newInstallFixture(t)
	if err := Install(context.Background(), f.release); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(f.exe); err != nil || fi.Mode().Perm()&0o100 == 0 {
		t.Errorf("the new program is not executable: %v %v", fi.Mode(), err)
	}

	if os.Geteuid() == 0 {
		t.Skip("root may write anywhere")
	}
	f = newInstallFixture(t)
	dir := filepath.Dir(f.exe)
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
	err := Install(context.Background(), f.release)
	if err == nil || !strings.Contains(err.Error(), "may not write to its own folder "+dir) {
		t.Errorf("read-only folder: %v", err)
	}
	f.assertUntouched(t)
}
