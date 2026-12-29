//go:build !windows && !linux

package schedule

// Check always reports ErrUnsupported here.
func Check(Job) (State, string, error) { return Off, "", ErrUnsupported }

// Enable always fails here.
func Enable(Job) error { return ErrUnsupported }

// Disable always fails here.
func Disable() error { return ErrUnsupported }
