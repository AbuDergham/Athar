package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/AbuDergham/Athar/internal/archive"
	"github.com/AbuDergham/Athar/internal/search"
)

// projectPicker is the list Ctrl+P opens: type to narrow it, Enter filters
// the sessions by the chosen project.
type projectPicker struct {
	all    []archive.Project
	shown  []archive.Project // the first entry, "" = all projects, is not in it
	box    searchBox
	sel    int // 0 = all projects, i = shown[i-1]
	top    int
	loaded bool
	err    error
}

type projectsMsg struct {
	all []archive.Project
	err error
}

func (u *ui) openProjects() tea.Cmd {
	u.screen, u.picker = screenProjects, projectPicker{}
	st := u.st
	return func() tea.Msg {
		all, err := st.Projects()
		return projectsMsg{all: all, err: err}
	}
}

func (u *ui) onProjects(m projectsMsg) {
	p := &u.picker
	p.all, p.err, p.loaded = m.all, m.err, true
	p.narrow()
	for i, x := range p.shown { // start at the current choice
		if archive.SameProject(x.Path, u.project.Path) {
			p.sel = i + 1
		}
	}
}

// narrow keeps the projects whose name or folder holds every typed word.
func (p *projectPicker) narrow() {
	words := strings.Fields(search.Normalize(p.box.Value()))
	p.shown = nil
	for _, x := range p.all {
		text := search.Normalize(x.Name + " " + x.Path)
		ok := true
		for _, w := range words {
			ok = ok && strings.Contains(text, w)
		}
		if ok {
			p.shown = append(p.shown, x)
		}
	}
	p.sel = 0
	if len(words) > 0 && len(p.shown) > 0 {
		p.sel = 1
	}
}

func (u *ui) keyProjects(msg tea.KeyPressMsg) tea.Cmd {
	p := &u.picker
	page := max(1, u.height-6)
	switch msg.String() {
	case "esc", "ctrl+p":
		u.screen = screenMain
		return nil
	case "enter":
		if !p.loaded {
			return nil
		}
		u.project = archive.Project{}
		if p.sel > 0 {
			u.project = p.shown[p.sel-1]
		}
		u.screen = screenMain
		return u.load(false)
	case "up":
		p.sel--
	case "down":
		p.sel++
	case "pgup":
		p.sel -= page
	case "pgdown":
		p.sel += page
	default:
		before := p.box.Value()
		if p.box.key(msg) && p.box.Value() != before {
			p.narrow()
		}
	}
	p.sel = min(max(p.sel, 0), len(p.shown))
	return nil
}

func (u *ui) viewProjects() string {
	p := &u.picker
	body := []string{" Find: " + p.box.view(max(1, u.width-9), u.mode, "type a project name"), ""}
	first := len(body)
	switch {
	case p.err != nil:
		body = append(body, styleErr.Render(" Cannot read the projects: "+displayText(p.err.Error(), u.mode)))
	case !p.loaded:
		body = append(body, " Loading…")
	default:
		nameW := 12
		for _, x := range p.shown {
			nameW = max(nameW, cellWidth(x.Name))
		}
		nameW = min(nameW, 28)
		line := func(i int, s string) {
			if i == p.sel {
				body = append(body, styleSelected.Render(fit(" > "+s, u.width)))
			} else {
				body = append(body, fit("   "+s, u.width))
			}
		}
		line(0, "All projects")
		for i, x := range p.shown {
			line(i+1, fmt.Sprintf("%s  %5d %-8s  %-10s  %s", fit(displayLine(x.Name, nameW, u.mode), nameW), x.Sessions,
				pick(x.Sessions, "session", "sessions"), agoShort(u, x), displayLine(shortPath(x.Path, u.app.Env.Home), max(1, u.width-nameW-36), u.mode)))
		}
	}
	// keep the selected line on screen
	h := max(1, u.height-3)
	at := first + p.sel
	if p.sel == 0 {
		p.top = 0
	} else if at < p.top {
		p.top = at
	} else if at >= p.top+h {
		p.top = at - h + 1
	}
	return u.scrollPage(" Projects", body, &p.top, keyHelp("↑↓", "choose", "Enter", "show its sessions", "Esc", "back"))
}

func agoShort(u *ui, x archive.Project) string { return relAge(u.svc.now(), x.LastUsed) }

// projectChip is the name of the filtered project, for the search line.
func (u *ui) projectChip() string {
	if u.project.Path == "" {
		return ""
	}
	return displayText(ansi.Truncate(cleanLine(u.project.Name), 18, "…"), u.mode)
}
