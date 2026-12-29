// Package export writes a conversation as a Markdown file for the user to
// keep or share. Values that look like passwords and keys are hidden.
package export

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"github.com/AbuDergham/Athar/internal/model"
	"github.com/AbuDergham/Athar/internal/redact"
)

// Conversation is what to export.
type Conversation struct {
	AgentName string
	Title     string
	Project   string // name only: the full path holds the user's account name
	StartedAt time.Time
	Messages  []model.Message
}

// Result says what was written.
type Result struct {
	Path   string
	Hidden int // values replaced by redact.Mark
}

// Markdown renders the conversation and counts the hidden values.
func Markdown(c Conversation) (string, int) {
	hidden := 0
	clean := func(s string) string {
		out, n := redact.Text(s)
		hidden += n
		return out
	}
	title := strings.Join(strings.Fields(clean(c.Title)), " ")
	if title == "" {
		title = "Conversation"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n", title)
	info := []string{c.AgentName}
	if c.Project != "" {
		info = append(info, clean(c.Project))
	}
	if !c.StartedAt.IsZero() {
		info = append(info, c.StartedAt.Local().Format("2006-01-02 15:04"))
	}
	b.WriteString(strings.Join(info, " · ") + "\n")
	last := ""
	for _, m := range c.Messages {
		text := strings.TrimSpace(strings.ReplaceAll(clean(m.Text), "\r\n", "\n"))
		if text == "" {
			continue
		}
		tool := m.Kind == model.KindToolCall || m.Kind == model.KindToolOutput || m.Role == model.RoleTool
		who := c.AgentName
		switch {
		case m.Role == model.RoleUser && !tool:
			who = "You"
		case m.Role == model.RoleSystem:
			who = "Note"
		}
		if who != last {
			fmt.Fprintf(&b, "\n## %s\n", who)
			last = who
		}
		switch {
		case m.Kind == model.KindToolCall:
			b.WriteString("\n**Tool:**\n\n" + fenced(text))
		case tool:
			b.WriteString("\n**Output:**\n\n" + fenced(text))
		default:
			b.WriteString("\n" + text + "\n")
		}
	}
	return b.String(), hidden
}

// fenced puts text in a code block whose fence is longer than any in it.
func fenced(text string) string {
	fence := "```"
	for strings.Contains(text, fence) {
		fence += "`"
	}
	return fence + "\n" + text + "\n" + fence + "\n"
}

// Write saves the conversation as <title>.md in dir. An existing file is
// never replaced: the name gets " (2)", " (3)"…
func Write(dir string, c Conversation) (Result, error) {
	text, hidden := Markdown(c)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return Result{}, err
	}
	title, _ := redact.Text(c.Title)
	base := FileName(title)
	for n := 1; n < 1000; n++ {
		name := base
		if n > 1 {
			name = fmt.Sprintf("%s (%d)", base, n)
		}
		path := filepath.Join(dir, name+".md")
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return Result{}, err
		}
		_, err = f.WriteString(text)
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			os.Remove(path)
			return Result{}, err
		}
		return Result{Path: path, Hidden: hidden}, nil
	}
	return Result{}, fmt.Errorf("%s has too many files named %s", dir, base)
}

// FileName turns a title into a file name every system accepts, without
// an extension.
func FileName(title string) string {
	var rs []rune
	for _, r := range strings.Join(strings.Fields(title), " ") {
		switch {
		case strings.ContainsRune(`<>:"/\|?*`, r):
			r = '-'
		case !unicode.IsPrint(r): // control and invisible direction characters
			continue
		}
		rs = append(rs, r)
	}
	if len(rs) > 60 {
		rs = rs[:60]
	}
	name := strings.Trim(string(rs), " .-")
	stem, _, _ := strings.Cut(strings.ToUpper(name), ".")
	switch strings.TrimSpace(stem) {
	case "":
		return "conversation"
	case "CON", "PRN", "AUX", "NUL", "CONIN$", "CONOUT$",
		"COM1", "COM2", "COM3", "COM4", "COM5", "COM6", "COM7", "COM8", "COM9",
		"LPT1", "LPT2", "LPT3", "LPT4", "LPT5", "LPT6", "LPT7", "LPT8", "LPT9":
		return "conversation " + name
	}
	return name
}
