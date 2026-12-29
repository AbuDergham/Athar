package syncer

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/AbuDergham/Athar/internal/adapters"
)

// testClock is a manual clock shared by the Pacer and the fake adapter.
type testClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *testClock) now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.t }
func (c *testClock) add(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

// A source that is slow to read and changes all the time (a bot's transcript)
// is not re-read on every sync: at most about once per paceFactor × its read time.
func TestPacerSpacesOutSlowChangingSources(t *testing.T) {
	h := newHarness(t)
	// Two adapters: their sources are read one after the other, so the shared
	// test clock measures each read on its own.
	f := newFake(t, "fake")
	fs := newFake(t, "fast")
	clock := &testClock{t: time.Date(2026, 11, 7, 10, 0, 0, 0, time.UTC)}
	p := NewPacer()
	p.now = clock.now
	h.opts.Pacer = p

	big := f.write(t, "big", "line 1")
	small := fs.write(t, "small", "line 1")
	f.setHook(func(ctx context.Context, env adapters.Env, src adapters.Source) error {
		clock.add(time.Second) // reading the big source takes 1 s
		return nil
	})

	if rep := h.run(t, f, fs); rep.Read != 2 || rep.Deferred != 0 {
		t.Fatalf("first run: %+v", rep)
	}

	// Both change again a few seconds later: the slow one waits.
	clock.add(5 * time.Second)
	f.write(t, "big", "line 1", "line 2")
	fs.write(t, "small", "line 1", "line 2")
	rep := h.run(t, f, fs)
	if rep.Read != 1 || rep.Deferred != 1 || f.readCount(big) != 1 || fs.readCount(small) != 2 {
		t.Fatalf("second run: %+v (big read %d, small read %d)", rep, f.readCount(big), fs.readCount(small))
	}
	if r := h.rows(t)["big"]; r.Missing {
		t.Fatalf("a deferred source must not be marked missing: %+v", r)
	}

	// Once 50 × 1 s have passed, it is read again and nothing is lost.
	clock.add(paceFactor * time.Second)
	rep = h.run(t, f, fs)
	if rep.Read != 1 || rep.Deferred != 0 || f.readCount(big) != 2 {
		t.Fatalf("third run: %+v (big read %d)", rep, f.readCount(big))
	}
	if got := h.rows(t)["big"].MessageCount; got != 2 {
		t.Fatalf("big has %d messages, want 2", got)
	}
}

// --rescan, and a Run without a Pacer, read every changed source.
func TestPacerIgnoredWithoutPacerOrOnRescan(t *testing.T) {
	h := newHarness(t)
	f := newFake(t, "fake")
	clock := &testClock{t: time.Date(2026, 11, 7, 10, 0, 0, 0, time.UTC)}
	p := NewPacer()
	p.now = clock.now
	big := f.write(t, "big", "a")
	f.setHook(func(ctx context.Context, env adapters.Env, src adapters.Source) error {
		clock.add(time.Second)
		return nil
	})
	h.opts.Pacer = p
	h.run(t, f)

	f.write(t, "big", "a", "b")
	h.opts.Rescan = true
	if rep := h.run(t, f); rep.Deferred != 0 || f.readCount(big) != 2 {
		t.Fatalf("rescan: %+v", rep)
	}
	h.opts.Rescan = false
	h.opts.Pacer = nil
	f.write(t, "big", "a", "b", "c")
	if rep := h.run(t, f); rep.Deferred != 0 || f.readCount(big) != 3 {
		t.Fatalf("no pacer: %+v", rep)
	}
}

func TestPacerFastSourcesAreNeverHeldBack(t *testing.T) {
	p := NewPacer()
	clock := &testClock{t: time.Date(2026, 11, 7, 10, 0, 0, 0, time.UTC)}
	p.now = clock.now
	start := p.start()
	clock.add(paceMinCost - time.Millisecond)
	p.done("x", start)
	if !p.due("x") {
		t.Fatal("a source read in under paceMinCost must always be due")
	}
	var nilPacer *Pacer
	if !nilPacer.due("x") {
		t.Fatal("a nil Pacer never holds a source back")
	}
}
