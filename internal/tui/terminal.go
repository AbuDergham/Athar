package tui

import (
	"bytes"
	"os"
	"strconv"
	"strings"
	"unicode"
)

// Terminals differ in what they do to Arabic. Checked with screenshots
// (2026-12-29: xterm 398, alacritty, urxvt, kitty, xfce4-terminal and
// lxterminal on VTE 0.80, Konsole 25.04, QTerminal 2.1):
//
//   - most draw every cell as given: arabicShaped;
//   - VTE terminals (GNOME, Xfce, …) reorder whole rows, which swaps the two
//     panes, until told that the program orders the text itself (explicitBidi);
//     then arabicShaped is right;
//   - Konsole and QTerminal reorder and join the text between box lines, with
//     no way to turn it off: arabicRaw;
//   - kitty reverses and joins each word but leaves the words in place:
//     arabicWords.
type arabicSetup struct {
	mode         string // arabicShaped, arabicRaw or arabicWords
	explicitBidi bool   // send explicitBidiOn before the first screen
	terminal     string // detected terminal, "" = unknown
	auto         bool   // chosen by Athar, not by athar.toml
}

// ECMA-48 BDSM: explicit (the program orders the text) and implicit mode.
const (
	explicitBidiOn  = "\x1b[8l"
	explicitBidiOff = "\x1b[8h"
)

// terminalPrograms maps process names (cut to 15 bytes by Linux) to terminals.
var terminalPrograms = map[string]string{
	"kitty": "kitty", "konsole": "Konsole", "qterminal": "QTerminal",
	"gnome-terminal-": "VTE", "gnome-terminal": "VTE", "xfce4-terminal": "VTE", "lxterminal": "VTE",
	"mate-terminal": "VTE", "tilix": "VTE", "terminator": "VTE", "ptyxis-agent": "VTE", "kgx": "VTE",
	"xterm": "xterm", "alacritty": "Alacritty", "urxvt": "urxvt", "urxvtd": "urxvt", "foot": "foot", "wezterm-gui": "WezTerm",
}

// arabicFor picks how to show Arabic. configured is [display] arabic ("" =
// automatic) and parents the names of the processes Athar runs under, nearest
// first. They come before the environment, which a terminal started from
// another one inherits.
func arabicFor(configured string, getenv func(string) string, parents []string) arabicSetup {
	s := arabicSetup{mode: configured, auto: configured == ""}
	mux := getenv("TMUX") != "" || getenv("STY") != ""
	for _, p := range parents {
		if t := terminalPrograms[p]; t != "" {
			s.terminal = t
			break
		}
	}
	if s.terminal == "" {
		switch {
		case getenv("KITTY_WINDOW_ID") != "" || getenv("TERM") == "xterm-kitty":
			s.terminal = "kitty"
		case getenv("KONSOLE_VERSION") != "":
			s.terminal = "Konsole"
		case getenv("VTE_VERSION") != "":
			s.terminal = "VTE"
		}
	}
	if s.auto {
		switch s.terminal {
		case "kitty":
			s.mode = arabicWords
		case "Konsole", "QTerminal":
			s.mode = arabicRaw
		case "VTE":
			s.mode = arabicShaped
			if mux { // tmux and screen do not pass explicitBidiOn on
				s.mode = arabicRaw
			}
		default:
			s.mode = defaultArabic
		}
	}
	s.explicitBidi = s.terminal == "VTE" && s.mode == arabicShaped && !mux
	return s
}

// note describes the setup on the Sources & help screen.
func (s arabicSetup) note() string {
	switch {
	case !s.auto:
		return s.mode + ` (from athar.toml; "auto" lets Athar choose)`
	case s.terminal != "":
		return "automatic for " + s.terminal + ` (if it reads wrong, set [display] arabic = "shaped" or "raw" in athar.toml)`
	}
	return "automatic" + ` (if it reads wrong, set [display] arabic = "shaped" or "raw" in athar.toml)`
}

// parentPrograms lists the names of the processes above this one, nearest
// first, from /proc. Systems without it give nothing.
func parentPrograms() []string {
	var out []string
	pid := os.Getppid()
	for i := 0; i < 12 && pid > 1; i++ {
		data, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
		if err != nil {
			break
		}
		name, parent, ok := parseStat(data)
		if !ok {
			break
		}
		out = append(out, name)
		pid = parent
	}
	return out
}

// parseStat reads the name and the parent from a /proc/<pid>/stat line:
// "pid (name) state ppid …", where the name may hold spaces and parentheses.
func parseStat(data []byte) (name string, parent int, ok bool) {
	i, j := bytes.IndexByte(data, '('), bytes.LastIndexByte(data, ')')
	if i < 0 || j < i {
		return "", 0, false
	}
	f := strings.Fields(string(data[j+1:]))
	if len(f) < 2 {
		return "", 0, false
	}
	parent, err := strconv.Atoi(f[1])
	return string(data[i+1 : j]), parent, err == nil
}

// forTerminal turns a line in visual order into what the terminal needs. In
// arabicWords mode each space-separated word is put back in logical order,
// brackets included, because the terminal reverses it again. In a word that
// also has Latin letters or digits only the Arabic parts are.
func forTerminal(visual, mode string) string {
	if mode != arabicWords {
		return visual
	}
	rs := []rune(visual)
	for i := 0; i < len(rs); {
		if rs[i] == ' ' {
			i++
			continue
		}
		j, latin := i, false
		for ; j < len(rs) && rs[j] != ' '; j++ {
			latin = latin || !isRTLRune(rs[j]) && isLetterOrDigit(rs[j])
		}
		if !latin {
			reverseWord(rs[i:j])
		} else {
			for a := i; a < j; {
				b := a
				for b < j && (isRTLRune(rs[b]) || isMark(rs[b])) {
					b++
				}
				reverseWord(rs[a:b])
				a = max(b, a+1)
			}
		}
		i = j
	}
	return string(rs)
}

// reverseWord reverses a word that has Arabic letters, keeping each mark
// after its letter. A word of only punctuation is left alone.
func reverseWord(w []rune) {
	if !hasRTL(string(w)) {
		return
	}
	out := make([]rune, 0, len(w))
	for end := len(w); end > 0; {
		start := end - 1
		for start > 0 && isMark(w[start]) {
			start--
		}
		if end-start == 1 {
			out = append(out, mirror(w[start]))
		} else {
			out = append(out, w[start:end]...)
		}
		end = start
	}
	copy(w, out)
}

func isLetterOrDigit(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }
