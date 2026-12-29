package update

import (
	"errors"
	"testing"
)

func TestAssetName(t *testing.T) {
	for _, tt := range []struct{ goos, arch, version, want string }{
		{"windows", "amd64", "v1.1.0", "athar_1.1.0_windows_amd64.exe"},
		{"windows", "arm64", "1.2.3", "athar_1.2.3_windows_arm64.exe"},
		{"linux", "amd64", "v1.5.0", "athar_1.5.0_linux_amd64"},
		{"linux", "arm64", "v2.0.0-rc.1", "athar_2.0.0-rc.1_linux_arm64"},
		{"windows", "amd64", "dev", ""},
		{"linux", "amd64", "", ""},
		{"linux", "amd64", "v1.1.0/../../x", ""},
	} {
		got, err := assetNameFor(tt.goos, tt.arch, tt.version)
		if (err != nil) != (tt.want == "") || got != tt.want {
			t.Errorf("%s %s %q: %q, %v; want %q", tt.goos, tt.arch, tt.version, got, err, tt.want)
		}
	}
	if _, err := assetNameFor("darwin", "arm64", "v1.5.0"); !errors.Is(err, ErrUnsupported) {
		t.Errorf("darwin: %v, want ErrUnsupported", err)
	}
}
