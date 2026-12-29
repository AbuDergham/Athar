package mcp

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/AbuDergham/Athar/internal/archive"
	"github.com/AbuDergham/Athar/internal/model"
)

func testDB(t *testing.T) *archive.DB {
	t.Helper()
	db, err := archive.Open(filepath.Join(t.TempDir(), "archive.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	t0 := time.Date(2026, 9, 20, 12, 0, 0, 0, time.UTC)
	s := func(id, cwd string, texts ...string) model.Session {
		x := model.Session{Agent: "claude", NativeID: id, Cwd: cwd, Title: "title " + id, TitleSource: model.TitleAgent,
			StartedAt: t0, UpdatedAt: t0, Coverage: model.CoverageFull, Origin: model.OriginLive}
		for i, text := range texts {
			x.Messages = append(x.Messages, model.Message{Role: []model.Role{model.RoleUser, model.RoleAssistant}[i%2], Kind: model.KindText, Text: text})
		}
		return x
	}
	big := strings.Repeat("نص ", 6000)
	_, err = db.ApplySource(archive.SourceRecord{Machine: "M", Adapter: "claude", Path: "x", Fingerprint: "1", AdapterVersion: 1}, []model.Session{
		s("mine", "/w/app", "deploy the app, password: Hunter2xyz", "deployed"),
		s("other", "/w/app-old", "deploy the old app", "deployed"),
		s("none", "", "deploy nothing", "ok"),
		s("long", "/w/app", big, big, big, big+big+big),
	})
	if err != nil {
		t.Fatal(err)
	}
	return db
}

func server(db *archive.DB, all bool) *Server {
	return &Server{DB: db, Version: "v1", Project: db.ProjectOf("/w/app"), AllProjects: all, AgentName: func(string) string { return "Claude Code" }}
}

// talk sends lines and returns the answers.
func talk(t *testing.T, s *Server, lines ...string) []map[string]any {
	t.Helper()
	var out strings.Builder
	if err := s.Serve(strings.NewReader(strings.Join(lines, "\n")+"\n"), &out); err != nil {
		t.Fatal(err)
	}
	var got []map[string]any
	for _, l := range strings.Split(strings.TrimSpace(out.String()), "\n") {
		var m map[string]any
		if err := json.Unmarshal([]byte(l), &m); err != nil {
			t.Fatalf("answer %q: %v", l, err)
		}
		got = append(got, m)
	}
	return got
}

func call(t *testing.T, s *Server, tool, args string) (string, bool) {
	t.Helper()
	m := talk(t, s, fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":%q,"arguments":%s}}`, tool, args))[0]
	r := m["result"].(map[string]any)
	return r["content"].([]any)[0].(map[string]any)["text"].(string), r["isError"].(bool)
}

func idOf(t *testing.T, db *archive.DB, native string) int64 {
	t.Helper()
	rows, _ := db.Search(archive.Filter{}, 100, 0)
	for _, r := range rows {
		if r.NativeID == native {
			return r.SessionID
		}
	}
	t.Fatalf("no session %s", native)
	return 0
}

func TestProtocol(t *testing.T) {
	got := talk(t, server(testDB(t), false),
		`{"jsonrpc":"2.0","id":"a","method":"initialize","params":{"protocolVersion":"2025-06-18"}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"initialize","params":{"protocolVersion":"1999-01-01"}}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":4,"method":"resources/list"}`,
		`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"rm"}}`,
		`not json`, `[]`, ``,
		`{"jsonrpc":"2.0","id":6,"method":"ping"}`)
	if len(got) != 8 {
		t.Fatalf("%d answers: %v", len(got), got)
	}
	result := func(i int) map[string]any { return got[i]["result"].(map[string]any) }
	code := func(i int) float64 { return got[i]["error"].(map[string]any)["code"].(float64) }
	if got[0]["id"] != "a" || result(0)["protocolVersion"] != "2025-06-18" || result(1)["protocolVersion"] != versions[0] {
		t.Errorf("initialize: %v %v", got[0], got[1])
	}
	for _, x := range result(2)["tools"].([]any) {
		if x.(map[string]any)["annotations"].(map[string]any)["readOnlyHint"] != true {
			t.Errorf("tool %v is not marked read-only", x)
		}
	}
	for i, want := range map[int]float64{3: -32601, 4: -32602, 5: -32700, 6: -32600} {
		if code(i) != want {
			t.Errorf("answer %d: %v, want code %v", i, got[i], want)
		}
	}
}

func TestOnlyThisProject(t *testing.T) {
	db := testDB(t)
	mine, other, none := idOf(t, db, "mine"), idOf(t, db, "other"), idOf(t, db, "none")
	s := server(db, false)
	for _, q := range []string{`{"query":"deploy"}`, `{}`} {
		text, isErr := call(t, s, "search_history", q)
		if isErr || !strings.Contains(text, "title mine") || strings.Contains(text, "title other") || strings.Contains(text, "title none") {
			t.Errorf("search %s: %s", q, text)
		}
	}
	for _, id := range []int64{other, none, 9999} {
		text, isErr := call(t, s, "read_session", fmt.Sprintf(`{"id":%d}`, id))
		if !isErr || strings.Contains(text, "deploy") {
			t.Errorf("read %d: %s", id, text)
		}
	}
	if text, isErr := call(t, s, "read_session", fmt.Sprintf(`{"id":%d}`, mine)); isErr || !strings.Contains(text, "deploy the app") || strings.Contains(text, "Hunter2xyz") {
		t.Errorf("read: %s", text)
	}
	if text, _ := call(t, server(db, true), "search_history", `{"query":"deploy"}`); !strings.Contains(text, "title other") || !strings.Contains(text, "app-old") {
		t.Errorf("--all-projects: %s", text)
	}
	s.Project = ""
	if err := s.Serve(strings.NewReader(""), &strings.Builder{}); err == nil {
		t.Error("served without a project folder")
	}
}

func TestLongSessionInParts(t *testing.T) {
	db := testDB(t)
	id := idOf(t, db, "long")
	from, parts := 0, 0
	for {
		text, isErr := call(t, server(db, false), "read_session", fmt.Sprintf(`{"id":%d,"from":%d}`, id, from))
		if isErr || len(text) > pageChars+1000 {
			t.Fatalf("part from %d: %d bytes, error %v", from, len(text), isErr)
		}
		parts++
		_, rest, more := strings.Cut(text, "[continue with from: ")
		if !more {
			if !strings.Contains(text, "[3] assistant") || !strings.Contains(text, "left out") {
				t.Error("the last part lacks the last message")
			}
			break
		}
		next := 0
		fmt.Sscanf(rest, "%d", &next)
		if next <= from {
			t.Fatalf("no progress from %d to %d", from, next)
		}
		from = next
	}
	if parts < 2 {
		t.Errorf("%d parts", parts)
	}
}
