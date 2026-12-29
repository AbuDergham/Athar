//go:build unix && !linux

package launch

// processStart is not implemented on macOS yet (plan phase 3: Claude's
// procStart format there is unknown): no session is ever reported live.
func processStart(pid uint32) (uint64, bool) { return 0, false }
