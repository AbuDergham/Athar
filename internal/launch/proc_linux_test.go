package launch

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestParseProcStat(t *testing.T) {
	tail := " 1 1 1 0 -1 4194560 1 0 0 0 1 2 0 0 20 0 1 0 7190008 1000 10"
	for in, want := range map[string]uint64{
		"42 (claude) S" + tail:       7190008,
		"42 (a) S 1 (b c)) R" + tail: 7190008,
		"42 (claude) Z" + tail:       0,
		"42 (claude) X" + tail:       0,
		"42 (claude) S 1 1":          0,
		"":                           0,
	} {
		if got, ok := parseProcStat([]byte(in)); got != want && ok || ok != (want != 0) {
			t.Errorf("%q: %d, %v; want %d", in, got, ok, want)
		}
	}
}

// A record is live while its process runs, and not when the pid now belongs
// to another process or the process has exited.
func TestLiveClaudeSessionsLinux(t *testing.T) {
	child := exec.Command("sleep", "60")
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	exited := false
	defer func() {
		if !exited {
			_ = child.Process.Kill()
			_ = child.Wait()
		}
	}()
	pid := child.Process.Pid
	start, ok := processStart(uint32(pid))
	if !ok {
		t.Fatal("the running child has no start time")
	}
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "sessions"), 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(id string, start uint64) {
		body := fmt.Sprintf(`{"pid":%d,"sessionId":%q,"cwd":"/w","startedAt":1790000000000,"procStart":"%d","kind":"interactive","status":"busy"}`, pid, id, start)
		if err := os.WriteFile(filepath.Join(root, "sessions", id+".json"), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("live", start)
	write("reused-pid", start+1)
	got := LiveClaudeSessions([]string{root})
	if len(got) != 1 || got["live"].PID != pid || !got["live"].Interactive || got["live"].StartedAt.UnixMilli() != 1790000000000 {
		t.Errorf("live sessions: %+v", got)
	}
	_ = child.Process.Kill()
	_ = child.Wait()
	exited = true
	if got := LiveClaudeSessions([]string{root}); len(got) != 0 {
		t.Errorf("after exit: %+v", got)
	}
}
