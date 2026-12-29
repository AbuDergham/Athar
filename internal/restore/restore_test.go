package restore

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/AbuDergham/Athar/internal/adapters/claude"
	"github.com/AbuDergham/Athar/internal/model"
)

var t0 = time.Date(2026, 7, 12, 17, 54, 0, 0, time.UTC)

func conv() []model.Message {
	return []model.Message{
		{Role: model.RoleUser, Kind: model.KindText, At: t0, Text: "build a latency probe for CS2 hosts"},
		{Role: model.RoleAssistant, Kind: model.KindText, At: t0.Add(time.Minute), Text: "Sure. I'll write probe.py."},
		{Role: model.RoleAssistant, Kind: model.KindToolCall, At: t0.Add(2 * time.Minute), Text: "Write: C:\\work\\probe.py"},
		{Role: model.RoleTool, Kind: model.KindToolOutput, At: t0.Add(2 * time.Minute), Text: "File created"},
		{Role: model.RoleAssistant, Kind: model.KindText, At: t0.Add(3 * time.Minute), Text: "Done — run it with python probe.py."},
		{Role: model.RoleUser, Kind: model.KindText, At: t0.Add(4 * time.Minute), Text: "أضف تحذير إذا الـ VPN شغال"},
		{Role: model.RoleAssistant, Kind: model.KindText, At: t0.Add(5 * time.Minute), Text: "Added the VPN warning."},
	}
}

func TestTurnsAlternateAndKeepToolsAsText(t *testing.T) {
	ts := turns(conv())
	if len(ts) != 4 {
		t.Fatalf("turns = %d, want 4: %+v", len(ts), ts)
	}
	want := []model.Role{model.RoleUser, model.RoleAssistant, model.RoleUser, model.RoleAssistant}
	for i, r := range want {
		if ts[i].role != r {
			t.Fatalf("turn %d role %s, want %s", i, ts[i].role, r)
		}
	}
	if !strings.Contains(ts[1].text, "[tool] Write: C:\\work\\probe.py") || !strings.Contains(ts[1].text, "[tool output] File created") {
		t.Fatalf("tool call/output missing from the assistant turn: %q", ts[1].text)
	}
	// A conversation that starts with the assistant gets a short user turn first.
	if ts := turns(conv()[1:]); ts[0].role != model.RoleUser {
		t.Fatalf("first turn is %s", ts[0].role)
	}
}

func TestClaudeRebuildsAReadableTranscript(t *testing.T) {
	root := t.TempDir()
	// A real transcript on "this PC" gives the Claude Code version to copy.
	other := filepath.Join(root, "projects", "C--other")
	if err := os.MkdirAll(other, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(other, "11111111-1111-4111-8111-111111111111.jsonl"),
		[]byte(`{"type":"user","version":"9.9.9","userType":"external","message":{"role":"user","content":"x"},"cwd":"C:\\other","sessionId":"11111111-1111-4111-8111-111111111111","timestamp":"2026-11-01T10:00:00.000Z","uuid":"a"}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	cwd := `C:\Users\X\My Project`
	id, path, err := Claude(context.Background(), ClaudeRequest{Root: root, Cwd: cwd, Title: "Latency probe", Messages: conv(), Now: t0.Add(time.Hour)})
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(root, "projects", "C--Users-X-My-Project", id+".jsonl"); path != want {
		t.Fatalf("path %s, want %s", path, want)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"version":"9.9.9"`) || !strings.Contains(string(data), `"customTitle":"↩ Latency probe"`) {
		t.Fatalf("transcript does not copy the version or carry the title:\n%s", data)
	}
	if _, err := os.Stat(path + ".athar-tmp"); err == nil {
		t.Fatal("temporary file left behind")
	}

	res, err := claude.ReadTranscriptFile(context.Background(), path)
	if err != nil || len(res.Sessions) != 1 {
		t.Fatalf("read back: %v %+v", err, res)
	}
	s := res.Sessions[0]
	if s.NativeID != id || s.Cwd != cwd || s.Title != "↩ Latency probe" || len(s.Messages) != 4 {
		t.Fatalf("read back session: id %s cwd %s title %q messages %d", s.NativeID, s.Cwd, s.Title, len(s.Messages))
	}
	if s.Messages[2].Text != "أضف تحذير إذا الـ VPN شغال" {
		t.Fatalf("Arabic text changed: %q", s.Messages[2].Text)
	}
}

func TestClaudeRefusesWithoutFolderOrMessages(t *testing.T) {
	root := t.TempDir()
	if _, _, err := Claude(context.Background(), ClaudeRequest{Root: root, Messages: conv()}); err != ErrNoFolder {
		t.Fatalf("no folder: err %v", err)
	}
	if _, _, err := Claude(context.Background(), ClaudeRequest{Root: root, Cwd: `C:\x`}); err == nil {
		t.Fatal("no messages must fail")
	}
}

func TestClaudeNeverTouchesExistingFiles(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "projects", "C--x")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	keep := filepath.Join(dir, "22222222-2222-4222-8222-222222222222.jsonl")
	if err := os.WriteFile(keep, []byte("original\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Claude(context.Background(), ClaudeRequest{Root: root, Cwd: `C:\x`, Messages: conv()}); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(keep); string(b) != "original\n" {
		t.Fatal("an existing transcript was changed")
	}
}

func TestContextFileAndPrompt(t *testing.T) {
	dir := t.TempDir()
	p, err := Context(dir, "Claude Code", "Latency probe", `C:\work`, t0, conv())
	if err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(p)
	for _, want := range []string{"# Latency probe", "## You", "## Claude Code", "[tool output] File created", "أضف تحذير"} {
		if !strings.Contains(string(b), want) {
			t.Errorf("context file lacks %q", want)
		}
	}
	if pr := Prompt(p); strings.ContainsAny(pr, `"%!^`) {
		t.Fatalf("prompt has cmd-special characters: %q", pr)
	}
}
