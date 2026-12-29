package tui

import (
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/AbuDergham/Athar/internal/archive"
)

const (
	statsWeeks    = 12
	statsProjects = 15
)

type statsMsg struct {
	stats archive.Stats
	err   error
}

func (u *ui) openStats() tea.Cmd {
	u.screen, u.stats, u.statsErr, u.statsTop = screenStats, nil, nil, 0
	st, now := u.st, u.svc.now()
	return func() tea.Msg {
		s, err := st.Stats(now, statsWeeks)
		return statsMsg{stats: s, err: err}
	}
}

func (u *ui) keyStats(msg tea.KeyPressMsg) {
	switch msg.String() {
	case "esc":
		u.screen = screenSources
	case "f2":
		u.screen = screenMain
	case "up":
		u.statsTop--
	case "down":
		u.statsTop++
	case "pgup":
		u.statsTop -= max(1, u.height-3)
	case "pgdown":
		u.statsTop += max(1, u.height-3)
	}
}

func (u *ui) viewStats() string {
	var body []string
	switch {
	case u.statsErr != nil:
		body = []string{styleErr.Render(" Cannot count the sessions: " + displayText(u.statsErr.Error(), u.mode))}
	case u.stats == nil:
		body = []string{" Loading…"}
	default:
		body = statsLines(*u.stats, u.width, u.mode, u.agentName)
	}
	return u.scrollPage(" Usage", body, &u.statsTop, keyHelp("↑↓", "scroll", "Esc", "back"))
}

// statsLines renders the usage page: totals, weeks, agents and projects, each
// as a list of bars.
func statsLines(s archive.Stats, width int, mode string, agentName func(string) string) []string {
	total := " " + plural(s.Sessions, "session", "sessions") + " · " + plural(s.Messages, "message", "messages")
	if !s.First.IsZero() {
		total += " · since " + s.First.Local().Format("2 Jan 2006")
	}
	out := []string{total}
	nameW := 17 // "26 Oct – 1 Nov"
	for _, a := range s.Agents {
		nameW = max(nameW, cellWidth(agentName(a.Name)))
	}
	projects := s.Projects[:min(len(s.Projects), statsProjects)]
	for _, p := range projects {
		nameW = max(nameW, cellWidth(p.Name))
	}
	nameW = min(nameW, 26, max(1, width/3))
	section := func(title string) { out = append(out, "", styleBold.Render(" "+title)) }
	bar := func(name string, n, most int, note string) {
		room := max(1, min(50, width-nameW-26))
		cells := 0
		if n > 0 && most > 0 {
			cells = max(1, n*room/most)
		}
		out = append(out, fit(fmt.Sprintf(" %s %6d  %s%s", fit(displayLine(name, nameW, mode), nameW), n,
			styleHeader.Render(strings.Repeat("█", cells)), note), width))
	}
	most := func(cs []archive.Count) int {
		if len(cs) == 0 {
			return 0
		}
		return cs[0].Sessions
	}

	section(fmt.Sprintf("Sessions started per week, last %d weeks", len(s.Weeks)))
	top := 0
	for _, w := range s.Weeks {
		top = max(top, w.Sessions)
	}
	for i, w := range s.Weeks {
		name := w.Start.Format("2 Jan") + " – " + w.Start.Add(6*24*time.Hour+12*time.Hour).Format("2 Jan")
		if i == len(s.Weeks)-1 {
			name = "This week"
		}
		bar(name, w.Sessions, top, "")
	}
	section("Sessions per agent")
	for _, a := range s.Agents {
		bar(agentName(a.Name), a.Sessions, most(s.Agents), "")
	}
	title := "Sessions per project"
	if len(s.Projects) > len(projects) {
		title += fmt.Sprintf(", top %d of %d", len(projects), len(s.Projects))
	}
	section(title)
	for _, p := range projects {
		bar(p.Name, p.Sessions, most(projects), "")
	}
	return out
}
