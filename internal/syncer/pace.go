package syncer

import (
	"sync"
	"time"
)

// A source that is slow to read and changes all the time (a bot's transcript
// that grows for weeks, a database an editor rewrites every few seconds)
// would otherwise be re-read in full on every background sync, keeping the
// disk busy non-stop. The Pacer spaces such re-reads out so that reading one
// source takes at most about 1/paceFactor of the time: a source that took
// 40 s to read is read again after 40 s × paceFactor ≈ 33 min at the earliest.
// Sources that read in under paceMinCost are never held back.
const (
	paceFactor  = 50
	paceMinCost = 250 * time.Millisecond
)

// Pacer remembers how long each source took to read. Keep one for the life of
// the process and pass it to every Run (Options.Pacer); nil means no pacing
// (a one-off sync reads everything that changed). Safe for concurrent use.
type Pacer struct {
	mu   sync.Mutex
	last map[string]paceEntry // by source path
	now  func() time.Time     // replaced by tests
}

type paceEntry struct {
	at   time.Time     // when the last read started
	took time.Duration // how long reading and saving it took
}

// NewPacer returns an empty Pacer.
func NewPacer() *Pacer {
	return &Pacer{last: map[string]paceEntry{}, now: time.Now}
}

// due reports whether a changed source may be read now.
func (p *Pacer) due(path string) bool {
	if p == nil {
		return true
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	e, ok := p.last[path]
	if !ok || e.took < paceMinCost {
		return true
	}
	return !p.now().Before(e.at.Add(e.took * paceFactor))
}

// start returns the time a read begins, for done.
func (p *Pacer) start() time.Time {
	if p == nil {
		return time.Time{}
	}
	return p.now()
}

// done records that reading path, begun at start, has finished.
func (p *Pacer) done(path string, start time.Time) {
	if p == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.last[path] = paceEntry{at: start, took: p.now().Sub(start)}
}
