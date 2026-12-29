package schedule

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var job = Job{Exe: `/opt/my "tools"/100%/$x/athar`, Args: []string{"--sync"}}

func fakeSystemd(t *testing.T, fail string) (dir string, calls *[]string) {
	config := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", config)
	old := run
	t.Cleanup(func() { run = old })
	calls = &[]string{}
	enabled := false
	run = func(name string, args ...string) (string, error) {
		c := strings.Join(args[1:], " ")
		*calls = append(*calls, c)
		if fail != "" && strings.HasPrefix(c, fail) {
			return "", errors.New("no")
		}
		switch args[1] {
		case "enable":
			enabled = true
		case "disable":
			enabled = false
		case "is-enabled":
			if enabled {
				return "enabled", nil
			}
			return "disabled", errors.New("disabled")
		}
		return "", nil
	}
	return filepath.Join(config, "systemd", "user"), calls
}

func TestTimer(t *testing.T) {
	dir, _ := fakeSystemd(t, "")
	if s, _, err := Check(job); s != Off || err != nil {
		t.Fatalf("before: %v, %v", s, err)
	}
	if err := Enable(job); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(filepath.Join(dir, "athar-sync.service"))
	if want := `ExecStart="/opt/my \"tools\"/100%%/$$x/athar" "--sync"`; !strings.Contains(string(data), want) {
		t.Errorf("service:\n%s\nwant %s", data, want)
	}
	if s, _, err := Check(job); s != On || err != nil {
		t.Errorf("after Enable: %v, %v", s, err)
	}
	if s, cmd, _ := Check(Job{Exe: "/new/athar", Args: job.Args}); s != Other || !strings.Contains(cmd, "/opt/") {
		t.Errorf("moved: %v %q", s, cmd)
	}
	if err := Disable(); err != nil {
		t.Fatal(err)
	}
	if left, _ := os.ReadDir(dir); len(left) != 0 {
		t.Errorf("files left: %v", left)
	}
}

func TestTimerWithoutSystemd(t *testing.T) {
	for _, fail := range []string{"show-environment", "daemon-reload", "enable"} {
		dir, _ := fakeSystemd(t, fail)
		if err := Enable(job); err == nil {
			t.Errorf("%s failed, Enable did not", fail)
		}
		if left, _ := os.ReadDir(dir); len(left) != 0 {
			t.Errorf("%s: files left: %v", fail, left)
		}
	}
}
