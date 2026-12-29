package export

import (
	"path/filepath"

	"golang.org/x/sys/windows"
)

// Downloads is the user's Downloads folder, wherever it was moved to.
func Downloads(home string) string {
	if p, err := windows.KnownFolderPath(windows.FOLDERID_Downloads, 0); err == nil && p != "" {
		return p
	}
	return filepath.Join(home, "Downloads")
}
