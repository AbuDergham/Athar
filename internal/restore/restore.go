// Package restore brings an archived conversation back to life:
//
//   - Context writes the conversation to a plain text file, so any agent can
//     start a new session that reads it and continues ("Continue in a new
//     session").
//   - Claude rebuilds a Claude Code transcript from the archive and files it
//     under a NEW session id, so `claude --resume <id>` opens the old
//     conversation as if it had never been deleted.
//
// Claude is the one place where Athar writes into an agent's folder, and only
// when the user asks for it: it never touches an existing file, writes to a
// temporary name and renames, and reads the result back with the same reader
// sync uses before handing it over; a transcript that does not read back
// exactly is removed.
package restore

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/AbuDergham/Athar/internal/adapters/claude"
	"github.com/AbuDergham/Athar/internal/fsread"
	"github.com/AbuDergham/Athar/internal/model"
)

// turn is one user or assistant message of the rebuilt conversation.
type turn struct {
	role model.Role // RoleUser or RoleAssistant
	text string
	at   time.Time
}

// turns folds the archived messages into alternating user / assistant turns.
// Tool calls and their (truncated) outputs become readable text inside the
// assistant's turn: Claude refuses tool blocks it cannot match, and plain text
// keeps everything the archive has.
func turns(msgs []model.Message) []turn {
	var out []turn
	for _, m := range msgs {
		text := strings.TrimSpace(m.Text)
		if text == "" {
			continue
		}
		role := model.RoleAssistant
		switch {
		case m.Role == model.RoleUser && m.Kind == model.KindText:
			role = model.RoleUser
		case m.Kind == model.KindToolCall:
			text = "[tool] " + text
		case m.Kind == model.KindToolOutput:
			text = "[tool output] " + text
		case m.Role == model.RoleSystem:
			text = "[note] " + text
		}
		if n := len(out); n > 0 && out[n-1].role == role {
			out[n-1].text += "\n\n" + text
			continue
		}
		out = append(out, turn{role: role, text: text, at: m.At})
	}
	if len(out) > 0 && out[0].role != model.RoleUser {
		out = append([]turn{{role: model.RoleUser, text: "(Conversation restored by Athar from its archive.)", at: out[0].at}}, out...)
	}
	return out
}

// ---- Continue in a new session ----

// Context writes the conversation as text to dir and returns the file path.
func Context(dir, agentName, title, project string, started time.Time, msgs []model.Message) (string, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n", strings.TrimSpace(title))
	fmt.Fprintf(&b, "Earlier conversation with %s", agentName)
	if project != "" {
		fmt.Fprintf(&b, " in %s", project)
	}
	if !started.IsZero() {
		fmt.Fprintf(&b, ", started %s", started.Local().Format("2006-01-02 15:04"))
	}
	b.WriteString(". Restored by Athar from its archive; long tool outputs are cut to their first 2 KB.\n")
	for _, t := range turns(msgs) {
		who := "You"
		if t.role == model.RoleAssistant {
			who = agentName
		}
		fmt.Fprintf(&b, "\n## %s\n\n%s\n", who, t.text)
	}
	f, err := os.CreateTemp(dir, "conversation-*.md")
	if err != nil {
		return "", err
	}
	if _, err := f.WriteString(b.String()); err != nil {
		f.Close()
		os.Remove(f.Name())
		return "", err
	}
	if err := f.Close(); err != nil {
		os.Remove(f.Name())
		return "", err
	}
	return f.Name(), nil
}

// Prompt is the first message of a session that continues from a Context file.
// It holds no characters cmd.exe treats specially except in the path, which the
// launcher validates.
func Prompt(path string) string {
	return "Read the file " + path + " . It is an earlier conversation of ours that was deleted. " +
		"Continue from where it ended: first tell me in two lines where we stopped, then wait for me."
}

// PromptFrom is Prompt for a session of another agent than the one the
// conversation was held with.
func PromptFrom(path, agentName string) string {
	name := strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == ' ' || r == '-' || r == '.' {
			return r
		}
		return -1
	}, agentName)
	return "Read the file " + path + " . It is my earlier conversation with " + name + ", another AI agent. " +
		"Continue from where it ended: first tell me in two lines where we stopped, then wait for me."
}

// ---- Bring a Claude Code session back ----

// ErrNoFolder is returned when the session has no project folder: Claude files
// transcripts by folder, so it could not find the rebuilt one.
var ErrNoFolder = errors.New("restore: the session has no project folder")

// ClaudeRequest describes the conversation to rebuild.
type ClaudeRequest struct {
	Root     string // Claude data root, e.g. %USERPROFILE%\.claude
	Cwd      string // project folder (required)
	Title    string // shown in Claude's /resume list as "↩ <title>"
	Messages []model.Message
	Now      time.Time // zero = time.Now()
}

// Claude writes the rebuilt transcript under Root\projects\<folder>\<new id>.jsonl
// and returns the new session id and the file path.
func Claude(ctx context.Context, req ClaudeRequest) (id, path string, err error) {
	if strings.TrimSpace(req.Cwd) == "" {
		return "", "", ErrNoFolder
	}
	ts := turns(req.Messages)
	if len(ts) == 0 {
		return "", "", errors.New("restore: the archive holds no messages for this session")
	}
	now := req.Now
	if now.IsZero() {
		now = time.Now()
	}
	tpl := template(req.Root)
	id = uuid4()
	dir := filepath.Join(req.Root, "projects", projectDir(req.Cwd))
	path = filepath.Join(dir, id+".jsonl")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", "", err
	}
	if _, err := os.Lstat(path); !errors.Is(err, fs.ErrNotExist) {
		return "", "", fmt.Errorf("restore: %s already exists", path)
	}

	data, err := encode(id, req.Cwd, req.Title, tpl, ts, now)
	if err != nil {
		return "", "", err
	}
	tmp := path + ".athar-tmp"
	if err := writeSynced(tmp, data); err != nil {
		os.Remove(tmp)
		return "", "", err
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return "", "", err
	}
	if err := verify(ctx, path, ts); err != nil {
		os.Remove(path)
		return "", "", err
	}
	return id, path, nil
}

// tplFields are copied from the newest real transcript on this PC, so the
// rebuilt one looks like what the installed Claude Code writes today.
type tplFields struct {
	Version  string
	UserType string
}

func template(root string) tplFields {
	out := tplFields{UserType: "external"}
	files, _ := filepath.Glob(filepath.Join(root, "projects", "*", "*.jsonl"))
	sort.Slice(files, func(i, j int) bool {
		a, _ := os.Stat(files[i])
		b, _ := os.Stat(files[j])
		return a != nil && b != nil && a.ModTime().After(b.ModTime())
	})
	stop := errors.New("found")
	for _, f := range files {
		err := fsread.Lines(f, func(line []byte) error {
			var r struct {
				Type, Version, UserType string
			}
			if json.Unmarshal(line, &r) == nil && r.Type == "user" && r.Version != "" {
				out.Version = r.Version
				if r.UserType != "" {
					out.UserType = r.UserType
				}
				return stop
			}
			return nil
		})
		if errors.Is(err, stop) {
			return out
		}
	}
	return out
}

func encode(id, cwd, title string, tpl tplFields, ts []turn, now time.Time) ([]byte, error) {
	var b strings.Builder
	parent := ""
	last := time.Time{}
	for i, t := range ts {
		at := t.at
		if at.IsZero() || !at.After(last) {
			if last.IsZero() {
				last = now.Add(-time.Duration(len(ts)) * time.Second)
			}
			at = last.Add(time.Second)
		}
		last = at
		u := uuid4()
		rec := map[string]any{
			"isSidechain": false,
			"userType":    tpl.UserType,
			"cwd":         cwd,
			"sessionId":   id,
			"version":     tpl.Version,
			"gitBranch":   "",
			"entrypoint":  "cli",
			"uuid":        u,
			"timestamp":   at.UTC().Format("2006-01-02T15:04:05.000Z"),
		}
		if parent == "" {
			rec["parentUuid"] = nil
		} else {
			rec["parentUuid"] = parent
		}
		if t.role == model.RoleUser {
			rec["type"] = "user"
			rec["message"] = map[string]any{"role": "user", "content": t.text}
		} else {
			rec["type"] = "assistant"
			rec["message"] = map[string]any{
				"id": fmt.Sprintf("msg_athar_%d", i), "type": "message", "role": "assistant",
				"model": "<synthetic>", "content": []map[string]any{{"type": "text", "text": t.text}},
				"stop_reason": "end_turn", "stop_sequence": nil,
				"usage": map[string]int{"input_tokens": 0, "output_tokens": 0},
			}
		}
		line, err := json.Marshal(rec)
		if err != nil {
			return nil, err
		}
		b.Write(line)
		b.WriteByte('\n')
		parent = u
	}
	if title = strings.TrimSpace(title); title != "" {
		line, _ := json.Marshal(map[string]any{"type": "custom-title", "customTitle": "↩ " + title, "sessionId": id})
		b.Write(line)
		b.WriteByte('\n')
	}
	return []byte(b.String()), nil
}

// verify reads the transcript back with the sync reader and checks that every
// turn came back unchanged.
func verify(ctx context.Context, path string, ts []turn) error {
	res, err := claude.ReadTranscriptFile(ctx, path)
	if err != nil {
		return fmt.Errorf("restore: reading the rebuilt transcript: %w", err)
	}
	if len(res.Sessions) != 1 {
		return errors.New("restore: the rebuilt transcript does not read back as one session")
	}
	got := res.Sessions[0].Messages
	if len(got) != len(ts) {
		return fmt.Errorf("restore: the rebuilt transcript reads back %d messages, want %d", len(got), len(ts))
	}
	for i, m := range got {
		if m.Role != ts[i].role || strings.TrimSpace(m.Text) != ts[i].text {
			return fmt.Errorf("restore: message %d does not read back unchanged", i+1)
		}
	}
	return nil
}

// projectDir is Claude Code's folder name for a project: every character
// that is not an ASCII letter or digit becomes '-'.
func projectDir(cwd string) string {
	b := []byte(cwd)
	out := make([]byte, 0, len(b))
	for _, r := range cwd {
		if r < 128 && (r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9') {
			out = append(out, byte(r))
		} else {
			out = append(out, '-')
		}
	}
	return string(out)
}

func writeSynced(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func uuid4() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}
