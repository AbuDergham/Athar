package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/AbuDergham/Athar/internal/archive"
	"github.com/AbuDergham/Athar/internal/model"
)

func TestMCPShowsThisProjectOnly(t *testing.T) {
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	const ask = `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"search_history","arguments":{"query":"deploy"}}}` + "\n"
	data := t.TempDir()

	sys, out := testSystem(t, ask)
	if code := run([]string{"--mcp", "--data-dir", data}, sys); code != 1 || !strings.Contains(out.String(), "open Athar once") {
		t.Fatalf("without an archive: code %d, %s", code, out)
	}
	if _, err := os.Stat(filepath.Join(data, archiveName)); err == nil {
		t.Fatal("--mcp created an archive")
	}

	db, err := archive.Open(filepath.Join(data, archiveName))
	if err != nil {
		t.Fatal(err)
	}
	s := func(id, dir string) model.Session {
		return model.Session{Agent: "claude", NativeID: id, Cwd: dir, Title: "session " + id, UpdatedAt: time.Now(), Coverage: model.CoverageFull,
			Origin: model.OriginLive, Messages: []model.Message{{Role: model.RoleUser, Kind: model.KindText, Text: "deploy it"}}}
	}
	if _, err := db.ApplySource(archive.SourceRecord{Machine: "m", Adapter: "claude", Path: "p", Fingerprint: "1", AdapterVersion: 1},
		[]model.Session{s("here", cwd), s("elsewhere", t.TempDir())}); err != nil {
		t.Fatal(err)
	}
	defer db.Close() // still open, as when the UI runs next to it

	for _, all := range []bool{false, true} {
		sys, out := testSystem(t, ask)
		sys.cleanupOld = func() { t.Error("--mcp cleaned up files") }
		args := []string{"--mcp", "--data-dir", data}
		if all {
			args = append(args, "--all-projects")
		}
		if code := run(args, sys); code != 0 {
			t.Fatalf("code %d: %s", code, out)
		}
		if got := out.String(); !strings.Contains(got, "session here") || strings.Contains(got, "session elsewhere") != all || strings.Count(got, "\n") != 1 {
			t.Errorf("all projects %v: %s", all, got)
		}
	}
}

func TestMCPFlags(t *testing.T) {
	for _, args := range [][]string{{"--all-projects"}, {"--mcp", "--sync"}, {"--mcp", "--rescan"}} {
		sys, _ := testSystem(t, "")
		if code := run(args, sys); code != 2 {
			t.Errorf("%v: code %d, want 2", args, code)
		}
	}
}
