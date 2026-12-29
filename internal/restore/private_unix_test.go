//go:build unix

package restore

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/AbuDergham/Athar/internal/model"
)

// Conversations are private: other users of the machine cannot read them.
func TestRestoredFilesArePrivate(t *testing.T) {
	base := t.TempDir()
	msgs := []model.Message{{Role: model.RoleUser, Kind: model.KindText, Text: "hello", At: time.Unix(1790000000, 0)}}
	_, transcript, err := Claude(context.Background(), ClaudeRequest{Root: filepath.Join(base, ".claude"), Cwd: "/home/u/my project", Messages: msgs})
	if err != nil {
		t.Fatal(err)
	}
	if got := filepath.Base(filepath.Dir(transcript)); got != "-home-u-my-project" {
		t.Errorf("project folder %q", got)
	}
	text, err := Context(filepath.Join(base, "context"), "Claude Code", "t", "/home/u", time.Time{}, msgs)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{transcript, filepath.Dir(transcript), text, filepath.Dir(text)} {
		fi, err := os.Stat(p)
		if err != nil {
			t.Fatal(err)
		}
		if fi.Mode().Perm()&0o077 != 0 {
			t.Errorf("%s has mode %v, readable by others", p, fi.Mode().Perm())
		}
	}
}
