package schedule

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const unit = "athar-sync"

// unitDir is where the user's own systemd units live.
func unitDir() (string, error) {
	if x := os.Getenv("XDG_CONFIG_HOME"); filepath.IsAbs(x) {
		return filepath.Join(x, "systemd", "user"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", "systemd", "user"), nil
}

// Check reports whether the daily sync is on; for Other, command is what the
// timer runs instead.
func Check(j Job) (state State, command string, err error) {
	dir, err := unitDir()
	if err != nil {
		return Off, "", err
	}
	data, err := os.ReadFile(filepath.Join(dir, unit+".service"))
	if errors.Is(err, os.ErrNotExist) {
		return Off, "", nil
	}
	if err != nil {
		return Off, "", err
	}
	if out, _ := run("systemctl", "--user", "is-enabled", unit+".timer"); out != "enabled" {
		return Off, "", nil
	}
	for _, l := range strings.Split(string(data), "\n") {
		if v, ok := strings.CutPrefix(l, "ExecStart="); ok {
			command = v
		}
	}
	if command == execStart(j) {
		return On, "", nil
	}
	return Other, command, nil
}

// Enable writes the service and its timer and starts the timer.
func Enable(j Job) error {
	if _, err := run("systemctl", "--user", "show-environment"); err != nil {
		return fmt.Errorf("the daily sync needs systemd for your user, which did not answer (%w). "+
			"With cron, add this line instead: 0 12 * * * %s", err, shellLine(j))
	}
	dir, err := unitDir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for name, text := range map[string]string{unit + ".service": service(j), unit + ".timer": timer} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			removeUnits(dir)
			return err
		}
	}
	if _, err := run("systemctl", "--user", "daemon-reload"); err == nil {
		_, err = run("systemctl", "--user", "enable", "--now", unit+".timer")
		if err == nil {
			return nil
		}
		removeUnits(dir)
		_, _ = run("systemctl", "--user", "daemon-reload")
		return err
	} else {
		removeUnits(dir)
		return err
	}
}

// Disable stops the timer and removes both files.
func Disable() error {
	dir, err := unitDir()
	if err != nil {
		return err
	}
	if _, err := run("systemctl", "--user", "disable", "--now", unit+".timer"); err != nil {
		return err
	}
	if err := removeUnits(dir); err != nil {
		return err
	}
	_, err = run("systemctl", "--user", "daemon-reload")
	return err
}

func removeUnits(dir string) error {
	var first error
	for _, ext := range []string{".timer", ".service"} {
		if err := os.Remove(filepath.Join(dir, unit+ext)); err != nil && !errors.Is(err, os.ErrNotExist) && first == nil {
			first = err
		}
	}
	return first
}

func service(j Job) string {
	return "[Unit]\nDescription=Keep Athar's archive of your AI agent conversations up to date\n\n" +
		"[Service]\nType=oneshot\nNice=10\nExecStart=" + execStart(j) + "\n"
}

// timer runs a missed sync as soon as the computer is on again.
const timer = "[Unit]\nDescription=Athar's daily sync\n\n" +
	"[Timer]\nOnCalendar=*-*-* " + At + ":00\nPersistent=true\n\n[Install]\nWantedBy=timers.target\n"

// execStart quotes the command for systemd, which expands % and $ and reads
// backslash escapes also inside quotes.
func execStart(j Job) string {
	q := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "%", "%%", "$", "$$", "\n", `\n`)
	parts := []string{`"` + q.Replace(j.Exe) + `"`}
	for _, a := range j.Args {
		parts = append(parts, `"`+q.Replace(a)+`"`)
	}
	return strings.Join(parts, " ")
}

func shellLine(j Job) string {
	parts := []string{}
	for _, a := range append([]string{j.Exe}, j.Args...) {
		parts = append(parts, "'"+strings.ReplaceAll(a, "'", `'\''`)+"'")
	}
	return strings.Join(parts, " ")
}
