package schedule

import (
	"encoding/binary"
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"os/user"
	"path/filepath"
	"strings"
	"syscall"
	"unicode/utf16"
)

// taskName is also the name the README used for a task made by hand.
var taskName = "Athar sync"

func schtasks() string {
	root := os.Getenv("SystemRoot")
	if root == "" {
		root = `C:\Windows`
	}
	return filepath.Join(root, "System32", "schtasks.exe")
}

// Check reports whether the daily sync is on; for Other, command is what the
// task runs instead.
func Check(j Job) (state State, command string, err error) {
	out, err := run(schtasks(), "/Query", "/TN", taskName, "/XML")
	if err != nil {
		return Off, "", nil // no such task (the message is in the user's language)
	}
	t, err := parseTask(out)
	if err != nil {
		return Off, "", fmt.Errorf("cannot read the task %q: %w", taskName, err)
	}
	if strings.EqualFold(strings.TrimSpace(t.Enabled), "false") {
		return Off, "", nil
	}
	if sameText(t.Command, j.Exe) && sameText(t.Arguments, arguments(j)) {
		return On, "", nil
	}
	return Other, strings.TrimSpace(t.Command + " " + t.Arguments), nil
}

// Enable creates the daily task, or replaces it.
func Enable(j Job) error {
	u, err := user.Current()
	if err != nil {
		return err
	}
	f, err := os.CreateTemp("", "athar-task-*.xml")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(utf16File(taskXML(j, u.Uid)))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	_, err = run(schtasks(), "/Create", "/TN", taskName, "/XML", f.Name(), "/F")
	return err
}

// Disable removes the daily task.
func Disable() error {
	_, err := run(schtasks(), "/Delete", "/TN", taskName, "/F")
	return err
}

func arguments(j Job) string {
	args := make([]string, len(j.Args))
	for i, a := range j.Args {
		args[i] = syscall.EscapeArg(a)
	}
	return strings.Join(args, " ")
}

// taskXML describes the task. Against the defaults of schtasks it also runs
// on battery, and as soon as possible when the PC was off at the set time.
func taskXML(j Job, sid string) string {
	esc := func(s string) string {
		var b strings.Builder
		_ = xml.EscapeText(&b, []byte(s))
		return b.String()
	}
	return `<?xml version="1.0" encoding="UTF-16"?>
<Task version="1.2" xmlns="http://schemas.microsoft.com/windows/2004/02/mit/task">
  <RegistrationInfo><Description>Keeps Athar's archive of your AI agent conversations up to date.</Description></RegistrationInfo>
  <Triggers><CalendarTrigger>
    <StartBoundary>2026-01-01T` + At + `:00</StartBoundary>
    <ScheduleByDay><DaysInterval>1</DaysInterval></ScheduleByDay>
  </CalendarTrigger></Triggers>
  <Principals><Principal id="Author">
    <UserId>` + esc(sid) + `</UserId><LogonType>InteractiveToken</LogonType><RunLevel>LeastPrivilege</RunLevel>
  </Principal></Principals>
  <Settings>
    <MultipleInstancesPolicy>IgnoreNew</MultipleInstancesPolicy>
    <DisallowStartIfOnBatteries>false</DisallowStartIfOnBatteries>
    <StopIfGoingOnBatteries>false</StopIfGoingOnBatteries>
    <StartWhenAvailable>true</StartWhenAvailable>
    <ExecutionTimeLimit>PT1H</ExecutionTimeLimit>
    <Priority>8</Priority>
    <Enabled>true</Enabled>
  </Settings>
  <Actions Context="Author"><Exec>
    <Command>` + esc(j.Exe) + `</Command>
    <Arguments>` + esc(arguments(j)) + `</Arguments>
  </Exec></Actions>
</Task>
`
}

type task struct {
	Enabled   string `xml:"Settings>Enabled"`
	Command   string `xml:"Actions>Exec>Command"`
	Arguments string `xml:"Actions>Exec>Arguments"`
}

func parseTask(out string) (task, error) {
	var t task
	d := xml.NewDecoder(strings.NewReader(out))
	// It says UTF-16, but schtasks prints it in the console's code page.
	d.CharsetReader = func(_ string, r io.Reader) (io.Reader, error) { return r, nil }
	err := d.Decode(&t)
	t.Command = strings.Trim(strings.TrimSpace(t.Command), `"`)
	t.Arguments = strings.TrimSpace(t.Arguments)
	return t, err
}

// sameText compares what schtasks printed with the real text. Letters outside
// ASCII do not survive the console's code page, so only the rest counts.
func sameText(printed, real string) bool {
	ascii := func(s string) string {
		return strings.Map(func(r rune) rune {
			if r > 126 || r == '?' {
				return -1
			}
			return r
		}, s)
	}
	return strings.EqualFold(ascii(printed), ascii(real))
}

func utf16File(s string) []byte {
	b := []byte{0xFF, 0xFE}
	for _, u := range utf16.Encode([]rune(strings.ReplaceAll(s, "\n", "\r\n"))) {
		b = binary.LittleEndian.AppendUint16(b, u)
	}
	return b
}
