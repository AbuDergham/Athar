package syncer

import (
	"runtime"

	"golang.org/x/sys/windows"
)

// Thread background mode: very low disk and CPU priority for the calling
// thread, so a sync never slows other programs' use of the disk.
const (
	threadModeBackgroundBegin = 0x00010000
	threadModeBackgroundEnd   = 0x00020000
)

var procSetThreadPriority = windows.NewLazySystemDLL("kernel32.dll").NewProc("SetThreadPriority")

// lowPriority pins the goroutine to its OS thread and puts that thread in
// background mode until the returned func is called (which restores the
// thread before releasing it, so no other goroutine inherits the mode).
func lowPriority() (restore func()) {
	runtime.LockOSThread()
	h := windows.CurrentThread()
	if ok, _, _ := procSetThreadPriority.Call(uintptr(h), threadModeBackgroundBegin); ok == 0 {
		runtime.UnlockOSThread()
		return func() {}
	}
	return func() {
		procSetThreadPriority.Call(uintptr(h), threadModeBackgroundEnd)
		runtime.UnlockOSThread()
	}
}
