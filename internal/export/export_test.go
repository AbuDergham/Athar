package export

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/AbuDergham/Athar/internal/model"
)

func sample() Conversation {
	return Conversation{AgentName: "Claude Code", Title: "Deploy: the app?", Project: "app", StartedAt: time.Date(2026, 12, 1, 9, 0, 0, 0, time.Local),
		Messages: []model.Message{
			{Role: model.RoleUser, Kind: model.KindText, Text: "deploy it, password: Hunter2xyz"},
			{Role: model.RoleAssistant, Kind: model.KindToolCall, Text: "Bash: cat .env"},
			{Role: model.RoleTool, Kind: model.KindToolOutput, Text: "```\nDB_PASSWORD=Hunter2xyz\n```"},
			{Role: model.RoleAssistant, Kind: model.KindText, Text: "تم النشر"},
		}}
}

func TestMarkdown(t *testing.T) {
	got, hidden := Markdown(sample())
	want := "# Deploy: the app?\n\nClaude Code · app · 2026-12-01 09:00\n\n## You\n\ndeploy it, password: [hidden]\n\n## Claude Code\n\n" +
		"**Tool:**\n\n```\nBash: cat .env\n```\n\n**Output:**\n\n````\n```\nDB_PASSWORD=[hidden]\n```\n````\n\nتم النشر\n"
	if got != want || hidden != 2 {
		t.Errorf("%d hidden\n%s\nwant\n%s", hidden, got, want)
	}
}

func TestWriteNeverReplacesAFile(t *testing.T) {
	dir := t.TempDir()
	first := filepath.Join(dir, "Deploy- the app.md")
	if err := os.WriteFile(first, []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Deploy- the app (2).md", "Deploy- the app (3).md"} {
		r, err := Write(dir, sample())
		if err != nil || filepath.Base(r.Path) != name || r.Hidden != 2 {
			t.Fatalf("%+v, %v; want %s", r, err, name)
		}
	}
	if b, _ := os.ReadFile(first); string(b) != "mine" {
		t.Error("an existing file was replaced")
	}
}

func TestFileName(t *testing.T) {
	for in, want := range map[string]string{
		"": "conversation", "...": "conversation", "CON": "conversation CON", "nul.txt": "conversation nul.txt",
		"../../etc/passwd": "etc-passwd", `a\b:c`: "a-b-c", "رتب الصفحة": "رتب الصفحة", "a\nb\u202ec": "a bc",
		strings.Repeat("م", 100): strings.Repeat("م", 60),
	} {
		if got := FileName(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}
