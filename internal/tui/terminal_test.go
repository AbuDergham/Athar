package tui

import (
	"testing"

	"github.com/AbuDergham/Athar/internal/archive"
)

func TestArabicFor(t *testing.T) {
	env := func(kv ...string) func(string) string {
		return func(k string) string {
			for i := 0; i+1 < len(kv); i += 2 {
				if kv[i] == k {
					return kv[i+1]
				}
			}
			return ""
		}
	}
	for _, c := range []struct {
		name, configured string
		env              func(string) string
		parents          []string
		mode             string
		explicit         bool
	}{
		{"Windows Terminal", "", env("WT_SESSION", "x"), nil, arabicShaped, false},
		{"xterm", "", env("TERM", "xterm"), []string{"bash", "xterm"}, arabicShaped, false},
		{"kitty", "", env("KITTY_WINDOW_ID", "1"), nil, arabicWords, false},
		{"kitty over ssh", "", env("TERM", "xterm-kitty"), []string{"bash", "sshd"}, arabicWords, false},
		{"GNOME", "", env("VTE_VERSION", "8001"), []string{"zsh", "gnome-terminal-"}, arabicShaped, true},
		{"Konsole", "", env("KONSOLE_VERSION", "250402"), nil, arabicRaw, false},
		{"QTerminal sets no variable", "", env("TERM", "xterm-256color"), []string{"zsh", "qterminal"}, arabicRaw, false},
		{"xterm started from Konsole", "", env("KONSOLE_VERSION", "250402"), []string{"bash", "xterm", "bash", "konsole"}, arabicShaped, false},
		{"tmux in GNOME", "", env("VTE_VERSION", "8001", "TMUX", "x"), []string{"zsh", "tmux: server"}, arabicRaw, false},
		{"athar.toml wins", "raw", env("VTE_VERSION", "8001"), nil, arabicRaw, false},
		{"shaped by hand in GNOME", "shaped", env("VTE_VERSION", "8001"), nil, arabicShaped, true},
	} {
		got := arabicFor(c.configured, c.env, c.parents)
		if got.mode != c.mode || got.explicitBidi != c.explicit {
			t.Errorf("%s: mode %q, explicit %v; want %q, %v", c.name, got.mode, got.explicitBidi, c.mode, c.explicit)
		}
	}
}

// In words mode the words stay where shaped mode puts them, and each reads in
// logical order with its punctuation.
func TestWordsMode(t *testing.T) {
	for in, want := range map[string]string{
		"رتب صفحة":         Shape("صفحة") + " " + Shape("رتب"),
		"المشروع: القائمة": Shape("القائمة") + " " + Shape("المشروع") + ":",
		"نص (على) هنا":     Shape("هنا") + " (" + Shape("على") + ") " + Shape("نص"),
		"no arabic (x)":    "no arabic (x)",
		"نشر v2.4":         "v2.4 " + Shape("نشر"),
		"a - رتب":          "a - " + Shape("رتب"),
	} {
		if got := displayText(in, arabicWords); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
		if got, shaped := cellWidth(displayText(in, arabicWords)), cellWidth(displayText(in, arabicShaped)); got != shaped {
			t.Errorf("%q: %d cells, want %d", in, got, shaped)
		}
	}
}

func TestParseStat(t *testing.T) {
	name, parent, ok := parseStat([]byte("42 (tmux: (x) server) S 7 1 1"))
	if !ok || name != "tmux: (x) server" || parent != 7 {
		t.Errorf("%q, %d, %v", name, parent, ok)
	}
	for _, bad := range []string{"", "42", "42 (x)", "42 (x) S y"} {
		if _, _, ok := parseStat([]byte(bad)); ok {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestSnippetQuotesInWordsMode(t *testing.T) {
	r := archive.Row{Snippet: "رتب صفحة المشروع", Title: "t"}
	_, line := rowLines(r, rowView{agentName: "Claude", agentW: 6, search: true, mode: arabicWords}, 60)
	want := Shape("المشروع") + `" ` + Shape("صفحة") + ` "` + Shape("رتب")
	if line != want {
		t.Errorf("%q, want %q", line, want)
	}
}
