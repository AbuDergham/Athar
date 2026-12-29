package fsread

import (
	"path/filepath"
	"testing"
)

func TestScratchDir(t *testing.T) {
	for _, tc := range []struct{ goos, cache, home, want string }{
		{"windows", "cache", "home", filepath.Join("temp", "athar", "read")},
		{"linux", "cache", "home", filepath.Join("cache", "athar", "read")},
		{"darwin", "cache", "home", filepath.Join("cache", "athar", "read")},
		{"linux", "", "home", filepath.Join("home", ".cache", "athar", "read")},
		{"linux", "", "", filepath.Join("temp", "athar", "read")},
	} {
		if got := scratchDir(tc.goos, "temp", tc.cache, tc.home, "read"); got != tc.want {
			t.Errorf("%s (cache %q, home %q): %s, want %s", tc.goos, tc.cache, tc.home, got, tc.want)
		}
	}
}
