package archive

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/AbuDergham/Athar/internal/model"
)

// at files a live session in a project folder, last active n hours after t0.
func at(id, cwd string, hours int, text string) model.Session {
	s := live(id, "title "+id, text, "reply")
	s.Cwd, s.StartedAt, s.UpdatedAt = cwd, t0.Add(time.Duration(hours)*time.Hour), t0.Add(time.Duration(hours)*time.Hour)
	return s
}

func want(t *testing.T, what string, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s: got %v, want %v", what, got, want)
	}
}

func TestPinsAndTags(t *testing.T) {
	d := openTemp(t)
	a, b, c := at("a", `C:\w\app`, 1, "deploy one"), at("b", `C:\w\app`, 2, "deploy two"), at("c", `C:\w\app`, 3, "deploy three")
	mustApply(t, d, src("x"), a, b, c)
	if err := d.SetPinned(session(t, d, "a").SessionID, true, t0); err != nil {
		t.Fatal(err)
	}
	if err := d.SetTags(session(t, d, "b").SessionID, []string{"#Work", "مدرسة", "work"}); err != nil {
		t.Fatal(err)
	}
	check := func(when string) {
		t.Helper()
		want(t, when+" timeline", ids(mustSearch(t, d, Filter{})), []string{"a", "c", "b"})
		want(t, when+" search", ids(mustSearch(t, d, Filter{Query: "deploy"})), []string{"a", "c", "b"})
		want(t, when+" tag", ids(mustSearch(t, d, Filter{Tags: []string{"work"}})), []string{"b"})
		want(t, when+" Arabic tag, other spelling", ids(mustSearch(t, d, Filter{Query: "deploy", Tags: []string{"مدرسه"}})), []string{"b"})
		want(t, when+" part of a tag", ids(mustSearch(t, d, Filter{Tags: []string{"wor"}})), []string{})
		want(t, when+" tags", session(t, d, "b").Tags, []string{"work", "مدرسة"})
		want(t, when+" pinned", session(t, d, "a").Pinned, true)
	}
	check("new")

	// A re-read (--rescan) and the agent deleting the sessions keep them.
	rec := src("x")
	rec.Fingerprint, rec.AdapterVersion = "changed", 2
	mustApply(t, d, rec, a, b, c)
	check("re-read")
	if _, err := d.FinishSync("M1", map[string]bool{}, t0); err != nil {
		t.Fatal(err)
	}
	if !session(t, d, "a").Missing {
		t.Fatal("the session is not marked missing")
	}
	check("deleted")

	// A rebuilt session gets them before it is in the archive.
	if err := d.CopyMarks("claude", "b", "b2"); err != nil {
		t.Fatal(err)
	}
	mustApply(t, d, src("y"), at("b2", `C:\w\app`, 4, "again"))
	want(t, "rebuilt", ids(mustSearch(t, d, Filter{Tags: []string{"work"}})), []string{"b2", "b"})

	if err := d.SetPinned(session(t, d, "a").SessionID, false, t0); err != nil {
		t.Fatal(err)
	}
	if err := d.SetTags(session(t, d, "b").SessionID, nil); err != nil {
		t.Fatal(err)
	}
	if session(t, d, "a").Pinned || len(session(t, d, "b").Tags) != 0 {
		t.Error("unpin or untag did nothing")
	}
	if err := d.SetPinned(999, true, t0); err == nil {
		t.Error("pinned a session that does not exist")
	}
}

func TestParseAndSplitTags(t *testing.T) {
	want(t, "parse", ParseTags(" #Work, deploy  work #c++ ، عمل !! "), []string{"work", "deploy", "c", "عمل"})
	if n := len(ParseTags(strings.Repeat("x", 100))[0]); n != maxTagLen {
		t.Errorf("tag length %d", n)
	}
	known := []string{"work", "عمل"}
	for _, c := range []struct {
		in, text string
		tags     []string
	}{
		{"#work deploy", "deploy", []string{"work"}},
		{"deploy #WORK #عمل", "deploy", []string{"work", "عمل"}},
		{"issue #42", "issue #42", nil},
		{"#work #42", "#42", []string{"work"}},
		{`"see #work here"`, `"see #work here"`, nil},
		{"#", "#", nil},
	} {
		text, tags := SplitTags(c.in, known)
		if text != c.text || !reflect.DeepEqual(tags, c.tags) {
			t.Errorf("%q: %q %v, want %q %v", c.in, text, tags, c.text, c.tags)
		}
	}
}

// An archive made by Athar 1.5 or older gets the marks table, and keeps the
// schema version those versions accept: going back to them must work.
func TestOlderArchiveStaysReadableByOlderVersions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "archive.db")
	d, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	mustApply(t, d, src("x"), live("old", "kept", "hello there"))
	if _, err := d.db.Exec(`DROP TABLE session_marks`); err != nil {
		t.Fatal(err)
	}
	d.Close()
	if _, err := OpenReadOnly(path); err == nil || !strings.Contains(err.Error(), "once") {
		t.Errorf("OpenReadOnly without the marks table: %v", err)
	}
	for i := 0; i < 2; i++ {
		d, err = Open(path)
		if err != nil {
			t.Fatal(err)
		}
		if v, _ := d.Meta("schema_version"); v != "1" {
			t.Errorf("schema_version %q: Athar 1.5 would refuse this archive", v)
		}
		r := session(t, d, "old")
		if r.Pinned != (i == 1) {
			t.Errorf("open %d: pinned %v", i, r.Pinned)
		}
		if err := d.SetPinned(r.SessionID, true, t0); err != nil {
			t.Fatal(err)
		}
		d.Close()
	}
}

func TestOpenReadOnly(t *testing.T) {
	path := filepath.Join(t.TempDir(), "archive.db")
	if _, err := OpenReadOnly(path); err == nil {
		t.Error("opened an archive that does not exist")
	}
	if _, err := os.Stat(path); err == nil {
		t.Error("OpenReadOnly created a file")
	}
	w, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	mustApply(t, w, src("x"), live("s", "one", "hello there"))
	r, err := OpenReadOnly(path)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	want(t, "read", len(mustSearch(t, r, Filter{Query: "hello"})), 1)
	if err := r.SetMeta("x", "y"); err == nil {
		t.Error("wrote through a read-only archive")
	}
	mustApply(t, w, src("y"), live("s2", "two", "hello again"))
	r.Refresh()
	want(t, "after another process wrote", len(mustSearch(t, r, Filter{Query: "hello"})), 2)
}

func TestProjectFilter(t *testing.T) {
	d := openTemp(t)
	mustApply(t, d, src("x"),
		at("a", `Q:\w\app`, 1, "deploy"), at("b", `q:\W\App`, 2, "deploy"), at("c", `Q:\w\app-old`, 3, "deploy"),
		at("d", `Q:\w`, 4, "deploy"), at("e", ``, 5, "deploy"))
	for _, q := range []string{"", "deploy"} {
		want(t, "project "+q, ids(mustSearch(t, d, Filter{Query: q, Project: `Q:\w\app`})), []string{"b", "a"})
		want(t, "unknown project "+q, ids(mustSearch(t, d, Filter{Query: q, Project: `Q:\nope`})), []string{})
	}
	ps, err := d.Projects()
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, p := range ps {
		got = append(got, p.Path+strings.Repeat("+", p.Sessions))
	}
	want(t, "projects", got, []string{`Q:\w+`, `Q:\w\app-old+`, `q:\W\App++`})
	for _, c := range []struct {
		a, b string
		same bool
	}{{"/w/app", "/w/app/", true}, {"/w/app", "/w/App", false}, {"/w/app", "/w/app-old", false}, {"", "", false}, {`C:\a`, `c:/A`, true}, {"/", "/", true}} {
		if SameProject(c.a, c.b) != c.same {
			t.Errorf("SameProject(%q, %q) = %v", c.a, c.b, !c.same)
		}
	}
}

func TestStats(t *testing.T) {
	d := openTemp(t)
	now := t0.Add(24 * time.Hour) // t0 is Sunday 2026-09-20
	mustApply(t, d, src("x"), at("a", `Q:\w\app`, 0, "x"), at("b", `q:\w\app`, 12, "x"), at("c", ``, -24*30, "x"))
	st, err := d.Stats(now.UTC(), 2)
	if err != nil {
		t.Fatal(err)
	}
	want(t, "totals", []int{st.Sessions, st.Messages, len(st.Projects), st.Projects[0].Sessions, st.Agents[0].Sessions}, []int{3, 6, 1, 2, 3})
	// Monday 21 September starts the current week: b is in it, a is not.
	want(t, "weeks", []int{st.Weeks[0].Sessions, st.Weeks[1].Sessions}, []int{1, 1})
	want(t, "week start", st.Weeks[1].Start, time.Date(2026, 9, 21, 0, 0, 0, 0, time.UTC))
	want(t, "first", st.First.Equal(t0.Add(-24*30*time.Hour)), true)
}
