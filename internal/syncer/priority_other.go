//go:build !windows

package syncer

// lowPriority is a no-op outside Windows for now.
func lowPriority() (restore func()) { return func() {} }
