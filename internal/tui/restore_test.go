package tui

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/AbuDergham/Athar/internal/adapters"
	"github.com/AbuDergham/Athar/internal/archive"
	"github.com/AbuDergham/Athar/internal/launch"
	"github.com/AbuDergham/Athar/internal/model"
	"github.com/AbuDergham/Athar/internal/restore"
)

// deletedClaude is a Claude session whose transcript Claude Code deleted, on this PC.
func deletedClaude() ([]archive.Row, map[int64][]model.Message) {
	rows := []archive.Row{{SessionID: 7, Agent: "claude", NativeID: "old-1", Title: "Latency probe",
		ProjectName: "work", ProjectPath: `C:\work`, Cwd: `C:\work`, Machine: "M1", Missing: true,
		Coverage: model.CoverageFull, StartedAt: testNow.Add(-90 * 24 * time.Hour), UpdatedAt: testNow.Add(-90 * 24 * time.Hour), MessageCount: 2}}
	msgs := map[int64][]model.Message{7: {
		{Role: model.RoleUser, Kind: model.KindText, Text: "build a probe"},
		{Role: model.RoleAssistant, Kind: model.KindText, Text: "done"},
	}}
	return rows, msgs
}

type restoreCalls struct {
	restored []restore.ClaudeRequest
	contexts []string
}

func restoreHarness(t *testing.T) (*harness, *restoreCalls) {
	rows, msgs := deletedClaude()
	st := &fakeStore{rows: rows, msgs: msgs, hits: map[int64][]int{}, meta: map[string]string{}}
	rc := &restoreCalls{}
	h := newHarnessWith(t, st, func(app *App, svc *services) {
		app.Adapters[0] = fakeAdapter{"claude", "Claude Code", adapters.Caps{
			Resume: []string{"claude", "--resume", "{id}"}, NewSession: []string{"claude", "{prompt}"}, RootEnv: "CLAUDE_CONFIG_DIR"}}
		svc.restore = func(ctx context.Context, req restore.ClaudeRequest) (string, string, error) {
			rc.restored = append(rc.restored, req)
			p := filepath.Join(t.TempDir(), "new-1.jsonl")
			if err := os.WriteFile(p, []byte("{}\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			return "new-1", p, nil
		}
		svc.context = func(dir, agent, title, project string, started time.Time, msgs []model.Message) (string, error) {
			rc.contexts = append(rc.contexts, title)
			return `C:\Temp\athar\context\conversation-1.md`, nil
		}
		svc.contextDir = `C:\Temp\athar\context`
	})
	h.st = st
	return h, rc
}

func TestDeletedClaudeSessionOffersBringBackAndNew(t *testing.T) {
	h, _ := restoreHarness(t)
	h.key("enter")
	if got := menuKeys(h.u.menu.entries); got != "BNOC" && got != "BNO" {
		t.Fatalf("menu keys = %q, want B and N before O", got)
	}
}

func TestBringBackRebuildsAndResumesTheNewSession(t *testing.T) {
	h, rc := restoreHarness(t)
	h.key("enter")
	h.key("b")
	if len(rc.restored) != 1 || rc.restored[0].Cwd != `C:\work` || len(rc.restored[0].Messages) != 2 {
		t.Fatalf("restore calls %+v", rc.restored)
	}
	last := h.c.built[len(h.c.built)-1]
	if last.NativeID != "new-1" || h.c.actions[len(h.c.actions)-1] != launch.ActionResume || len(h.c.started) != 1 {
		t.Fatalf("built %+v actions %v started %d", last, h.c.actions, len(h.c.started))
	}
	if v := h.st.meta[metaRestored+"old-1"]; !strings.HasPrefix(v, "new-1|") {
		t.Fatalf("mapping not saved: %q", v)
	}
	// Second time: the same restored session is opened, no new copy.
	h.key("enter")
	h.key("b")
	if len(rc.restored) != 1 {
		t.Fatalf("restored twice: %d", len(rc.restored))
	}
	if last := h.c.built[len(h.c.built)-1]; last.NativeID != "new-1" {
		t.Fatalf("second B opened %q", last.NativeID)
	}
}

func TestContinueInNewSessionPassesThePrompt(t *testing.T) {
	h, rc := restoreHarness(t)
	h.key("enter")
	h.key("n")
	if len(rc.contexts) != 1 {
		t.Fatalf("context calls %v", rc.contexts)
	}
	last := h.c.built[len(h.c.built)-1]
	if h.c.actions[len(h.c.actions)-1] != launch.ActionNew || !strings.Contains(last.Prompt, `conversation-1.md`) {
		t.Fatalf("built %+v action %v", last, h.c.actions)
	}
}

func TestLiveSessionDoesNotOfferBringBack(t *testing.T) {
	rows, msgs := fixture() // session 1 is a live Claude session
	h := newHarness(t, rows, msgs)
	h.key("enter")
	if k := menuKeys(h.u.menu.entries); strings.ContainsAny(k, "BN") {
		t.Fatalf("live session menu = %q", k)
	}
}
