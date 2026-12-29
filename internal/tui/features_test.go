package tui

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/AbuDergham/Athar/internal/adapters"
	"github.com/AbuDergham/Athar/internal/archive"
	"github.com/AbuDergham/Athar/internal/export"
	"github.com/AbuDergham/Athar/internal/launch"
	"github.com/AbuDergham/Athar/internal/model"
	"github.com/AbuDergham/Athar/internal/schedule"
)

func featureHarness(t *testing.T, customize func(*App, *services)) *harness {
	rows, msgs := fixture()
	st := &fakeStore{rows: rows, msgs: msgs, hits: map[int64][]int{}, meta: map[string]string{}}
	h := newHarnessWith(t, st, customize)
	h.st = st
	return h
}

func (h *harness) has(want ...string) {
	h.t.Helper()
	v := h.view()
	for _, w := range want {
		if !strings.Contains(v, w) {
			h.t.Errorf("the screen lacks %q\n%s", w, v)
		}
	}
	for _, l := range strings.Split(h.u.View().Content, "\n") {
		if w := cellWidth(l); w > h.u.width {
			h.t.Errorf("line wider than the terminal (%d): %q", w, l)
		}
	}
}

func TestPinFromMenu(t *testing.T) {
	h := featureHarness(t, nil)
	h.key("down")
	h.key("enter")
	h.key("ح") // P on the Arabic layout
	if !h.st.row(2).Pinned {
		t.Fatal("not pinned")
	}
	h.has("Pinned · 1", "Bot ★", "Pinned to the top", "Today · 1")
	if h.u.rows[0].SessionID != 2 || h.u.selected().SessionID != 2 {
		t.Errorf("first %d, selected %d", h.u.rows[0].SessionID, h.u.selected().SessionID)
	}
	h.key("enter")
	h.has("P  Unpin")
	h.key("p")
	if h.st.row(2).Pinned {
		t.Error("still pinned")
	}
}

func TestTagsFromMenuAndSearch(t *testing.T) {
	h := featureHarness(t, nil)
	h.typeText("#work")
	h.run(h.u.load(false))
	if len(h.u.rows) != 0 {
		t.Fatalf("#work before it is a tag: %d rows", len(h.u.rows))
	}
	h.key("esc")
	h.key("enter")
	h.key("t")
	h.has("Tags:", "Enter saves")
	h.typeText("work p!") // p and ! are text here, not actions
	h.key("enter")
	if got := h.st.row(1).Tags; !slices.Equal(got, []string{"work", "p"}) || h.st.row(1).Pinned || len(h.c.started) != 0 {
		t.Fatalf("tags %v", got)
	}
	h.has("#work #p")
	h.typeText("#work")
	h.run(h.u.load(false))
	if f := h.st.lastFilter(); f.Query != "" || !slices.Equal(f.Tags, []string{"work"}) || len(h.u.rows) != 1 {
		t.Errorf("filter %+v, %d rows", f, len(h.u.rows))
	}
	h.has("Today · 1")
	// The menu's tag line starts with the tags it has; Esc changes nothing.
	h.key("enter")
	h.key("t")
	h.has("Tags: work p")
	h.key("esc")
	if h.u.menu == nil || h.u.menu.edit != nil {
		t.Error("Esc should close only the tag line")
	}
}

func TestTagsShareTheLineWithTheProject(t *testing.T) {
	v := rowView{agentName: "Claude", agentW: 6, now: testNow, mode: arabicShaped}
	r := archive.Row{ProjectName: "shop-api", Pinned: true, Tags: []string{"release", "work"}, UpdatedAt: testNow}
	if l, _ := rowLines(r, v, 60); !strings.Contains(l, "shop-api ★ #release #work") {
		t.Errorf("%q", l)
	}
	r.ProjectName, r.Tags = strings.Repeat("p", 80), []string{strings.Repeat("t", 30), strings.Repeat("u", 30)}
	for w := 1; w < 100; w++ {
		if l, _ := rowLines(r, v, w); cellWidth(l) > w {
			t.Fatalf("width %d: %q", w, l)
		}
	}
}

func TestProjectPicker(t *testing.T) {
	h := featureHarness(t, nil)
	h.key("ctrl+p")
	h.has("Projects", "All projects", "TelegramVideos", `D:\Projects\Scraper`)
	h.typeText("scr")
	h.key("enter")
	if len(h.u.rows) != 1 || h.u.rows[0].SessionID != 3 {
		t.Fatalf("%d rows", len(h.u.rows))
	}
	h.has("[Scraper]")
	h.typeText("nothing")
	h.run(h.u.load(false))
	h.has("No matches")
	h.key("esc")
	h.key("ctrl+p")
	if h.u.picker.sel == 0 {
		t.Error("the picker does not start at the current project")
	}
	h.key("esc") // no change
	if h.u.project.Name != "Scraper" {
		t.Error("Esc changed the project")
	}
	h.key("ctrl+p")
	h.key("up")
	for h.u.picker.sel > 0 {
		h.key("up")
	}
	h.key("enter")
	if len(h.u.rows) != 4 || h.u.project.Path != "" {
		t.Errorf("all projects: %d rows", len(h.u.rows))
	}
}

func TestExportFromMenu(t *testing.T) {
	var got export.Conversation
	hidden, fail := 2, error(nil)
	h := featureHarness(t, func(_ *App, s *services) {
		s.export = func(c export.Conversation) (export.Result, error) {
			got = c
			return export.Result{Path: `C:\Downloads\x.md`, Hidden: hidden}, fail
		}
	})
	h.key("enter")
	h.key("e")
	if got.Title != "Download telegram videos" || len(got.Messages) != 3 || got.AgentName != "Claude Code" || got.Project != "TelegramVideos" {
		t.Errorf("exported %+v", got)
	}
	h.has("Saved. Read it before you share it · 2 passwords or keys hidden", `C:\Downloads\x.md`)
	fail = errors.New("disk full")
	h.key("enter")
	h.key("e")
	h.has("disk full")
}

func TestContinueWithAnotherAgent(t *testing.T) {
	installed := true
	h := featureHarness(t, func(a *App, s *services) {
		a.Adapters[1] = fakeAdapter{"codex", "Codex", adapters.Caps{Resume: []string{"codex"}, NewSession: []string{"codex", "{prompt}"}}}
		s.context = func(dir, agent, title, project string, _ time.Time, msgs []model.Message) (string, error) {
			if agent != "Claude Code" || len(msgs) != 3 {
				t.Errorf("context of %s with %d messages", agent, len(msgs))
			}
			return `C:\ctx\c.md`, nil
		}
		pre := s.preflight
		s.preflight = func(c launch.Command) error {
			if !installed {
				return errors.New("not installed")
			}
			return pre(c)
		}
	})
	h.key("enter")
	if k := menuKeys(h.u.menu.entries); k != "R!AOCDPT" {
		t.Fatalf("menu keys %q", k)
	}
	h.key("a")
	h.has("1  Continue with Codex", "Esc goes back")
	h.key("r") // the menu's own keys do nothing here
	h.key("esc")
	if len(h.c.started) != 0 || menuKeys(h.u.menu.entries) != "R!AOCDPT" {
		t.Fatal("Esc should go back to the menu")
	}
	h.key("a")
	h.key("1")
	last := h.c.built[len(h.c.built)-1]
	if last.Agent != "codex" || h.c.actions[len(h.c.actions)-1] != launch.ActionNew || len(h.c.started) != 1 ||
		!strings.Contains(last.Prompt, `C:\ctx\c.md`) || !strings.Contains(last.Prompt, "Claude Code") {
		t.Errorf("started %+v", last)
	}
	h.has("Opened a new Codex session")
	installed = false
	h.key("enter")
	if k := menuKeys(h.u.menu.entries); strings.Contains(k, "A") {
		t.Errorf("offers an agent that is not installed: %q", k)
	}
}

func TestBringBackKeepsPinAndTags(t *testing.T) {
	h, _ := restoreHarness(t)
	h.key("enter")
	h.key("b")
	if h.st.meta["marks:claude:new-1"] != "old-1" {
		t.Error("the rebuilt session did not get the pin and tags")
	}
}

func TestDailySync(t *testing.T) {
	state, command, fail := schedule.Off, "", error(nil)
	h := featureHarness(t, func(_ *App, s *services) {
		s.scheduleState = func() (schedule.State, string, error) { return state, command, nil }
		s.scheduleSet = func(on bool) error {
			if fail != nil {
				return fail
			}
			state = schedule.Off
			if on {
				state = schedule.On
			}
			return nil
		}
	})
	h.key("f2")
	h.has("Daily sync: off")
	h.key("s")
	h.has("Daily sync: on, every day at 12:00", "Athar will sync every day")
	h.key("س")
	h.has("Daily sync: off", "The daily sync is off")
	state, command = schedule.Other, `D:\old\athar.exe --sync`
	h.key("esc")
	h.key("f2")
	h.has(`runs another command: D:\old\athar.exe`)
	h.key("s")
	if state != schedule.On {
		t.Error("S should make it run this Athar")
	}
	fail = errors.New("access denied")
	h.key("s")
	h.has("was not changed: access denied", "Daily sync: on")
}

func TestUsagePage(t *testing.T) {
	h := featureHarness(t, nil)
	h.key("f2")
	h.has("T usage")
	if strings.Contains(h.view(), "Daily sync") {
		t.Error("the daily sync is shown where it is not available")
	}
	h.key("t")
	h.has("4 sessions", "This week", "Claude Code", "Bot", "█")
	weeks := statsLines(archive.Stats{Weeks: []archive.Week{{Start: time.Date(2026, 10, 26, 0, 0, 0, 0, time.Local)}, {Start: testNow}}}, 80, arabicShaped, nil)
	if !strings.Contains(strings.Join(weeks, "\n"), "26 Oct – 1 Nov") {
		t.Errorf("week label cut: %q", weeks)
	}
	h.key("esc")
	if h.u.screen != screenSources {
		t.Error("Esc should go back to F2")
	}
	for _, width := range []int{20, 40, 200} {
		s := archive.Stats{Agents: []archive.Count{{Name: strings.Repeat("م", 50), Sessions: 99999}}, Weeks: []archive.Week{{Start: testNow}}}
		for _, l := range statsLines(s, width, arabicShaped, func(s string) string { return s }) {
			if strings.Contains(l, "99999") && cellWidth(l) > width {
				t.Errorf("width %d: %d cells", width, cellWidth(l))
			}
		}
	}
}
