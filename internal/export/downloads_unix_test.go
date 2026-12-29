//go:build !windows

package export

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDownloadsFollowsUserDirs(t *testing.T) {
	home := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", "")
	if got := Downloads(home); got != filepath.Join(home, "Downloads") {
		t.Errorf("default: %s", got)
	}
	if err := os.MkdirAll(filepath.Join(home, ".config"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".config", "user-dirs.dirs"), []byte("# x\nXDG_DOWNLOAD_DIR=\"$HOME/التنزيلات\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := Downloads(home); got != filepath.Join(home, "التنزيلات") {
		t.Errorf("user-dirs.dirs: %s", got)
	}
}
