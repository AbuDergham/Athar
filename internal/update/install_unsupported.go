//go:build !windows && !linux

package update

// replaceExe is not used here: assetName refuses these systems first.
func replaceExe(exe, next string) error { return ErrUnsupported }
