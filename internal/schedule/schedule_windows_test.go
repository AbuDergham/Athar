package schedule

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

var job = Job{Exe: `D:\Tools & more\أثر\athar.exe`, Args: []string{"--sync", "--data-dir", `E:\my data`}}

func TestTaskXMLRoundTrip(t *testing.T) {
	x := taskXML(job, "S-1-5-21-1")
	got, err := parseTask(strings.ReplaceAll(x, "أثر", "???")) // as printed in a Western code page
	if err != nil {
		t.Fatal(err)
	}
	if !sameText(got.Command, job.Exe) || got.Arguments != `--sync --data-dir "E:\my data"` || got.Enabled != "true" {
		t.Errorf("%+v", got)
	}
	if b := utf16File("a\n"); string(b) != "\xff\xfea\x00\r\x00\n\x00" {
		t.Errorf("UTF-16: %q", b)
	}
}

func TestCheck(t *testing.T) {
	defer func(f func(string, ...string) (string, error)) { run = f }(run)
	out := taskXML(job, "S-1-5-21-1")
	run = func(string, ...string) (string, error) { return out, nil }
	if s, _, err := Check(job); s != On || err != nil {
		t.Errorf("own task: %v, %v", s, err)
	}
	moved := job
	moved.Exe = `D:\New\athar.exe`
	if s, cmd, _ := Check(moved); s != Other || !strings.Contains(cmd, "athar.exe --sync") {
		t.Errorf("moved: %v %q", s, cmd)
	}
	out = strings.Replace(out, "<Enabled>true", "<Enabled>false", 1)
	if s, _, _ := Check(job); s != Off {
		t.Errorf("disabled task: %v", s)
	}
	run = func(string, ...string) (string, error) { return "", fmt.Errorf("no such task") }
	if s, _, err := Check(job); s != Off || err != nil {
		t.Errorf("no task: %v, %v", s, err)
	}
}

// TestRealTaskScheduler makes and removes a real task under its own name. It
// runs only when asked to: ATHAR_SCHEDULE_TEST=1.
func TestRealTaskScheduler(t *testing.T) {
	if os.Getenv("ATHAR_SCHEDULE_TEST") == "" {
		t.Skip("set ATHAR_SCHEDULE_TEST=1 to use the real Task Scheduler")
	}
	defer func(n string) { taskName = n }(taskName)
	taskName = fmt.Sprintf("Athar test %d", os.Getpid())
	if s, _, err := Check(job); s != Off || err != nil {
		t.Fatalf("before: %v, %v", s, err)
	}
	if err := Enable(job); err != nil {
		t.Fatal(err)
	}
	defer Disable()
	if s, cmd, err := Check(job); s != On || err != nil {
		t.Errorf("after Enable: %v %q, %v", s, cmd, err)
	}
	if err := Disable(); err != nil {
		t.Fatal(err)
	}
	if s, _, _ := Check(job); s != Off {
		t.Errorf("after Disable: %v", s)
	}
}
