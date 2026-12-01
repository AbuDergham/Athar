package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/AbuDergham/Athar/internal/archive"
	"github.com/AbuDergham/Athar/internal/launch"
	"github.com/AbuDergham/Athar/internal/restore"
)

// metaRestored + "<native id>" remembers the session a deleted Claude session
// was brought back as ("<new id>|<transcript path>"), so B a second time opens
// that session instead of making another copy.
const metaRestored = "restored:claude:"

// claudeRoot is where a restored Claude session is filed: the session's own
// data root when this PC's Claude adapter knows it, else the default
// %USERPROFILE%\.claude. The second result is the Root for launch ("" =
// default root, so CLAUDE_CONFIG_DIR is cleared).
func (u *ui) claudeRoot(r *archive.Row) (dir, launchRoot string) {
	if r.Root != "" && u.knownRoot(r) {
		return r.Root, r.Root
	}
	return filepath.Join(u.app.Env.Home, ".claude"), ""
}

// runRestore (B) rebuilds a deleted Claude session from the archive under a
// new session id and resumes it in a new tab.
func (u *ui) runRestore() tea.Cmd {
	m := u.menu
	m.busy = "Bringing the session back…"
	row := m.row
	caps := m.caps
	st, svc := u.st, u.svc
	dir, root := u.claudeRoot(&row)
	cached := u.freshMessages(row.SessionID)
	return func() tea.Msg {
		newID := ""
		if v, _ := st.Meta(metaRestored + row.NativeID); v != "" {
			if id, path, ok := strings.Cut(v, "|"); ok {
				if _, err := os.Stat(path); err == nil {
					newID = id // already brought back: open that session again
				}
			}
		}
		if newID == "" {
			msgs := cached
			if msgs == nil {
				var err error
				if msgs, err = st.Messages(row.SessionID); err != nil {
					return actionMsg{err: err, offerRead: true}
				}
			}
			id, path, err := svc.restore(u.ctx, restore.ClaudeRequest{
				Root: dir, Cwd: row.Cwd, Title: row.Title, Messages: msgs, Now: svc.now(),
			})
			if err != nil {
				return actionMsg{err: fmt.Errorf("could not bring the session back: %w", err), offerRead: true}
			}
			_ = st.SetMeta(metaRestored+row.NativeID, id+"|"+path)
			newID = id
		}
		t := launch.Target{Agent: "claude", NativeID: newID, Title: "↩ " + row.Title, Cwd: row.Cwd, Root: root}
		cmd, err := svc.build(t, caps, launch.ActionResume, false, nil)
		if err != nil {
			return actionMsg{err: err, offerRead: true}
		}
		if err := svc.preflight(cmd); err != nil {
			return actionMsg{err: err, offerRead: true}
		}
		if err := svc.start(cmd); err != nil {
			return actionMsg{err: err}
		}
		return actionMsg{status: "Brought the session back and opened it in a new tab", synced: true}
	}
}

// runNew (N) writes the conversation to a file and starts a new session of
// the same agent, in the same folder, that reads it and continues.
func (u *ui) runNew() tea.Cmd {
	m := u.menu
	m.busy = "Starting a new session with this conversation…"
	row, caps := m.row, m.caps
	st, svc := u.st, u.svc
	name := u.agentName(row.Agent)
	cached := u.freshMessages(row.SessionID)
	cwd := row.Cwd
	if fi, err := os.Stat(cwd); cwd != "" && (err != nil || !fi.IsDir()) {
		cwd = "" // the folder is gone: start in the home folder
	}
	return func() tea.Msg {
		msgs := cached
		if msgs == nil {
			var err error
			if msgs, err = st.Messages(row.SessionID); err != nil {
				return actionMsg{err: err}
			}
		}
		path, err := svc.context(svc.contextDir, name, row.Title, projectFolder(&row), row.StartedAt, msgs)
		if err != nil {
			return actionMsg{err: err}
		}
		t := launch.Target{Agent: row.Agent, Title: row.Title, Cwd: cwd, Prompt: restore.Prompt(path)}
		if row.Agent == "claude" {
			_, t.Root = u.claudeRoot(&row)
		}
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
		return actionMsg{status: "Opened a new " + name + " session that reads this conversation", synced: true}
	}
}
