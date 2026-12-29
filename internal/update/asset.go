package update

import (
	"fmt"
	"runtime"
	"strings"
)

// assetName is the GoReleaser name of this system's program in a release.
func assetName(version string) (string, error) {
	return assetNameFor(runtime.GOOS, runtime.GOARCH, version)
}

// assetNameFor is athar_<version-without-v>_<os>_<arch>, with .exe on Windows
// (.goreleaser.yaml). Systems without release files give ErrUnsupported.
func assetNameFor(goos, goarch, version string) (string, error) {
	ext := ""
	switch goos {
	case "windows":
		ext = ".exe"
	case "linux":
	default:
		return "", ErrUnsupported
	}
	if _, ok := parseVersion(version); !ok || strings.TrimSpace(version) != version {
		return "", fmt.Errorf("update: %q is not a release version", version)
	}
	return "athar_" + strings.TrimPrefix(version, "v") + "_" + goos + "_" + goarch + ext, nil
}
