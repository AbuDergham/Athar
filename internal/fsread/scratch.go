package fsread

import (
	"os"
	"path/filepath"
	"runtime"
)

// ScratchDir is the folder for Athar's own disposable files of one kind
// ("copy", "read", "context"). On Windows it is %TEMP%\athar\<name>, which is
// per user. On Linux and macOS it is in the user's cache folder: /tmp is
// shared, so another user could create /tmp/athar first and then read or
// replace conversations in it.
func ScratchDir(name string) string {
	cache, _ := os.UserCacheDir()
	home, _ := os.UserHomeDir()
	return scratchDir(runtime.GOOS, os.TempDir(), cache, home, name)
}

// scratchDir is ScratchDir for any system. cache is "" when unknown.
func scratchDir(goos, temp, cache, home, name string) string {
	base := temp
	if goos != "windows" {
		switch {
		case cache != "":
			base = cache
		case home != "":
			base = filepath.Join(home, ".cache")
		}
	}
	return filepath.Join(base, "athar", name)
}
