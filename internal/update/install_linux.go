package update

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// rename moves files; replaced by tests to inject failures.
var rename = os.Rename

// replaceExe renames the verified download next over exe. Linux allows this
// while exe runs, and there is no moment without an exe. The previous build
// stays as <exe>.old until the next start; where hard links are not possible
// the update goes on without it.
func replaceExe(exe, next string) error {
	old := exe + ".old"
	if err := os.Remove(old); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("update: cannot remove %s: %w", filepath.Base(old), err)
	}
	linked := os.Link(exe, old) == nil
	if err := rename(next, exe); err != nil {
		if linked {
			_ = os.Remove(old)
		}
		return fmt.Errorf("update: cannot install the new %s: %w", filepath.Base(exe), err)
	}
	return nil
}
