// Package schedule turns the daily background sync on and off: a task of the
// Windows Task Scheduler, or a systemd user timer on Linux.
package schedule

import "errors"

// Job is the command to run every day.
type Job struct {
	Exe  string   // absolute path of athar
	Args []string // --sync, and --data-dir when Athar runs with it
}

// State of the daily sync.
type State int

const (
	Off   State = iota
	On          // runs this Athar
	Other       // is set up, but for another command (Athar was moved or renamed)
)

// At is the local time of the daily sync.
const At = "12:00"

// ErrUnsupported: no daily sync on this system.
var ErrUnsupported = errors.New("the daily sync is not available on this system")
