package tui

import (
	"fmt"
	"os"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/AbuDergham/Athar/internal/archive"
	"github.com/AbuDergham/Athar/internal/export"
	"github.com/AbuDergham/Athar/internal/launch"
	"github.com/AbuDergham/Athar/internal/restore"
)

// runPin (P) pins the menu's session to the top of the list, or unpins it.
func (u *ui) runPin() tea.Cmd {
	m := u.menu
	m.busy = "Saving…"
	st, id, pin, now := u.st, m.row.SessionID, !m.row.Pinned, u.svc.now()
	return func() tea.Msg {
		if err := st.SetPinned(id, pin, now); err != nil {
			return actionMsg{err: err}
		}
		if pin {
			return actionMsg{status: "Pinned to the top", reload: true}
		}
		return actionMsg{status: "Unpinned", reload: true}
	}
}

// startTags (T) opens the tag line of the menu.
func (u *ui) startTags() {
	u.menu.edit = &searchBox{}
	if len(u.menu.row.Tags) > 0 {
		u.menu.edit.SetValue(strings.Join(u.menu.row.Tags, " ") + " ")
	}
}

func (u *ui) keyTags(msg tea.KeyPressMsg) tea.Cmd {
	m := u.menu
	switch msg.String() {
	case "esc":
		m.edit = nil
		return nil
	case "enter":
		tags := archive.ParseTags(m.edit.Value())
		m.edit, m.busy = nil, "Saving…"
		st, id := u.st, m.row.SessionID
		return func() tea.Msg {
			if err := st.SetTags(id, tags); err != nil {
				return actionMsg{err: err}
			}
			if len(tags) == 0 {
				return actionMsg{status: "Tags removed", reload: true}
			}
			return actionMsg{status: "Tagged. Type " + hashTags(tags) + " in the search box to find it", reload: true}
		}
	}
	m.edit.key(msg)
	return nil
}

// hashTags is "#work #deploy".
func hashTags(tags []string) string {
	if len(tags) == 0 {
		return ""
	}
	return "#" + strings.Join(tags, " #")
}

// runExport (E) saves the conversation as Markdown in the Downloads folder.
func (u *ui) runExport() tea.Cmd {
	m := u.menu
	m.busy = "Saving the conversation…"
	st, save, row := u.st, u.svc.export, m.row
	c := export.Conversation{AgentName: u.agentName(row.Agent), Title: row.Title, StartedAt: row.StartedAt}
	if row.ProjectPath != "" {
		c.Project = row.ProjectName
	}
	cached := u.freshMessages(row.SessionID)
	return func() tea.Msg {
		c.Messages = cached
		if c.Messages == nil {
			var err error
			if c.Messages, err = st.Messages(row.SessionID); err != nil {
				return actionMsg{err: err}
			}
		}
		r, err := save(c)
		if err != nil {
			return actionMsg{err: fmt.Errorf("could not save the conversation: %w", err)}
		}
		found := "no passwords or keys recognized"
		if r.Hidden > 0 {
			found = plural(r.Hidden, "password or key", "passwords or keys") + " hidden"
		}
		return actionMsg{status: "Saved. Read it before you share it · " + found + " · " + r.Path}
	}
}

// otherAgents lists the installed agents, besides the session's own, that can
// start a session that reads the conversation.
func (u *ui) otherAgents(own string) []string {
	var out []string
	for _, a := range u.app.Adapters {
		id, caps := a.ID(), u.caps[a.ID()]
		if id == own || len(caps.NewSession) == 0 {
			continue
		}
		cmd, err := u.svc.build(launch.Target{Agent: id, Prompt: "hello"}, caps, launch.ActionNew, false, nil)
		if err == nil && u.svc.preflight(cmd) == nil {
			out = append(out, id)
		}
	}
	return out
}

// startOther (A) replaces the menu by the list of other agents.
func (u *ui) startOther() {
	m := u.menu
	m.main, m.mainSel = m.entries, m.sel
	m.entries, m.sel = nil, 0
	for i, id := range m.others {
		m.entries = append(m.entries, menuEntry{itemAgent, itoa(i + 1), "Continue with " + u.agentName(id)})
	}
}

func (u *ui) keyOther(msg tea.KeyPressMsg) (tea.Cmd, bool) {
	m := u.menu
	switch msg.String() {
	case "esc":
		m.entries, m.sel, m.main, m.err = m.main, m.mainSel, nil, ""
		return nil, true
	case "enter":
		return u.runContinue(m.others[m.sel]), true
	}
	for i := range m.others {
		if msg.Text == itoa(i+1) {
			m.sel = i
			return u.runContinue(m.others[i]), true
		}
	}
	return nil, false
}

// runNew (N) continues the conversation in a new session of its own agent.
func (u *ui) runNew() tea.Cmd { return u.runContinue(u.menu.row.Agent) }

// runContinue writes the conversation to a file and starts a new session of
// an agent, in the same folder, that reads it and continues.
func (u *ui) runContinue(agent string) tea.Cmd {
	m := u.menu
	m.err, m.busy = "", "Starting a new session with this conversation…"
	row := m.row
	caps := u.caps[agent]
	if agent == row.Agent {
		caps = m.caps
	}
	st, svc := u.st, u.svc
	from, to := u.agentName(row.Agent), u.agentName(agent)
	cached := u.freshMessages(row.SessionID)
	cwd := row.Cwd
	if fi, err := os.Stat(cwd); cwd != "" && (err != nil || !fi.IsDir()) {
		cwd = "" // the folder is gone: start in the home folder
	}
	root := ""
	if agent == "claude" && row.Agent == "claude" {
		_, root = u.claudeRoot(&row)
	}
	return func() tea.Msg {
		msgs := cached
		if msgs == nil {
			var err error
			if msgs, err = st.Messages(row.SessionID); err != nil {
				return actionMsg{err: err}
			}
		}
		path, err := svc.context(svc.contextDir, from, row.Title, projectFolder(&row), row.StartedAt, msgs)
		if err != nil {
			return actionMsg{err: err}
		}
		prompt := restore.Prompt(path)
		if agent != row.Agent {
			prompt = restore.PromptFrom(path, from)
		}
		t := launch.Target{Agent: agent, Title: row.Title, Cwd: cwd, Prompt: prompt, Root: root}
		cmd, err := svc.build(t, caps, launch.ActionNew, false, nil)
		if err != nil {
			return actionMsg{err: err, offerRead: true}
		}
		if err := svc.preflight(cmd); err != nil {
			return actionMsg{err: err, offerRead: true}
		}
		if err := svc.start(cmd); err != nil {
			return actionMsg{err: err}
		}
		return actionMsg{status: "Opened a new " + to + " session that reads this conversation", synced: true}
	}
}
