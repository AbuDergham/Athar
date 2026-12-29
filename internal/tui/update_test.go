package tui

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/AbuDergham/Athar/internal/update"
)

// F2 must always say where updates stand: a user who sees nothing thinks the
// updater is broken.
func TestUpdateStateIsShown(t *testing.T) {
	var rel *update.Release
	var fail error
	checks := 0
	version, off := "v1.5.0", false
	open := func() *harness {
		h := featureHarness(t, func(a *App, s *services) {
			a.Version, a.NoUpdate = version, off
			s.checkUpdate = func(context.Context, string) (*update.Release, error) { checks++; return rel, fail }
			s.install = func(context.Context, *update.Release) error {
				return errors.New("Athar may not write to its own folder /usr/local/bin; move it to a folder you own, or install the update from the release page by hand")
			}
		})
		h.u.app.Version = version
		h.key("f2")
		return h
	}
	h := open()
	h.has("Updates: v1.5.0 is the newest version (checked just now)", "U check for updates")

	fail = errors.New("no network")
	h.key("u")
	h.has("the check failed: no network")

	rel, fail = &update.Release{Version: "v1.6.0"}, nil // published after today's check
	h.key("ع")
	h.has("Update v1.6.0 available", "U what's new")
	h.key("u")
	h.key("i")
	flat := strings.Join(strings.Fields(h.view()), " ")
	if !strings.Contains(flat, "install the update from the release page by hand") || !strings.Contains(flat, "I try again") {
		t.Errorf("the reason is cut:\n%s", h.view())
	}

	before := checks
	version, rel = "dev", nil
	h = open()
	h.has("built from source, so it cannot update itself")
	h.key("u")
	version, off = "v1.5.0", true
	h = open()
	h.has("does not look for updates")
	h.key("u")
	if checks != before {
		t.Error("contacted GitHub although updates are off")
	}
}
