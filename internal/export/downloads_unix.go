//go:build !windows

package export

import (
	"os"
	"path/filepath"
	"strings"
)

// Downloads is the user's download folder: XDG_DOWNLOAD_DIR of
// user-dirs.dirs when it is set (it may have a translated name), else
// ~/Downloads.
func Downloads(home string) string {
	config := os.Getenv("XDG_CONFIG_HOME")
	if !filepath.IsAbs(config) {
		config = filepath.Join(home, ".config")
	}
	data, _ := os.ReadFile(filepath.Join(config, "user-dirs.dirs"))
	for _, l := range strings.Split(string(data), "\n") {
		v, ok := strings.CutPrefix(strings.TrimSpace(l), "XDG_DOWNLOAD_DIR=")
		if !ok {
			continue
		}
		v = strings.Trim(v, `"`)
		if rest, ok := strings.CutPrefix(v, "$HOME"); ok {
			v = home + rest
		}
		if filepath.IsAbs(v) {
			return filepath.Clean(v)
		}
	}
	return filepath.Join(home, "Downloads")
}
