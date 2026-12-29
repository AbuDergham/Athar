package archive

import (
	"database/sql"
	"errors"
	"strings"
	"time"
	"unicode"

	"github.com/AbuDergham/Athar/internal/search"
)

// Limits of the user's tags.
const (
	MaxTags   = 10 // per session
	maxTagLen = 30 // characters
)

// ParseTags reads tags typed by the user: words separated by spaces or
// commas, with or without "#". Characters other than letters, digits, "-" and
// "_" are dropped. Tags that search as the same word are kept once.
func ParseTags(text string) []string {
	var out []string
	seen := map[string]bool{}
	for _, w := range strings.FieldsFunc(text, func(r rune) bool { return unicode.IsSpace(r) || r == ',' || r == '،' }) {
		t := cleanTag(w)
		key := search.Normalize(t)
		if key == "" || seen[key] || len(out) == MaxTags {
			continue
		}
		seen[key] = true
		out = append(out, t)
	}
	return out
}

func cleanTag(w string) string {
	var rs []rune
	for _, r := range w {
		if len(rs) < maxTagLen && (unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r) || r == '-' || r == '_') {
			rs = append(rs, unicode.ToLower(r))
		}
	}
	return string(rs)
}

// SplitTags takes the known tags out of a query: "#work deploy" with a tag
// "work" is the text "deploy" and the tag "work". A "#word" that is no tag
// stays text, so searching for "#42" keeps working.
func SplitTags(query string, known []string) (text string, tags []string) {
	if !strings.Contains(query, "#") || len(known) == 0 {
		return query, nil
	}
	byKey := make(map[string]string, len(known))
	for _, t := range known {
		byKey[search.Normalize(t)] = t
	}
	var words []string
	quoted := false
	for _, w := range strings.Fields(query) {
		if name, ok := strings.CutPrefix(w, "#"); ok && !quoted {
			if t, ok := byKey[search.Normalize(name)]; ok {
				tags = append(tags, t)
				continue
			}
		}
		if strings.Count(w, `"`)%2 == 1 {
			quoted = !quoted
		}
		words = append(words, w)
	}
	if len(tags) == 0 {
		return query, nil
	}
	return strings.Join(words, " "), tags
}

// tagIndex is session_marks.norm_tags: " work deploy " (normalized), so one
// tag is found as " work ".
func tagIndex(tags []string) string {
	if len(tags) == 0 {
		return ""
	}
	return " " + search.Normalize(strings.Join(tags, " ")) + " "
}

var errNoSession = errors.New("the session is not in the archive")

// SetPinned pins a session to the top of the list, or unpins it.
func (d *DB) SetPinned(sessionID int64, pinned bool, now time.Time) error {
	at := int64(0)
	if pinned {
		at = now.UnixNano()
	}
	return d.mark(sessionID, `INSERT INTO session_marks(agent, native_id, pinned_at)
		SELECT agent, native_id, ? FROM sessions WHERE id = ?
		ON CONFLICT(agent, native_id) DO UPDATE SET pinned_at = excluded.pinned_at`, at)
}

// SetTags replaces a session's tags.
func (d *DB) SetTags(sessionID int64, tags []string) error {
	tags = ParseTags(strings.Join(tags, " "))
	return d.mark(sessionID, `INSERT INTO session_marks(agent, native_id, tags, norm_tags)
		SELECT agent, native_id, ?, ? FROM sessions WHERE id = ?
		ON CONFLICT(agent, native_id) DO UPDATE SET tags = excluded.tags, norm_tags = excluded.norm_tags`,
		strings.Join(tags, " "), tagIndex(tags))
}

func (d *DB) mark(sessionID int64, q string, args ...any) error {
	return d.inTx(func(tx *sql.Tx) error {
		res, err := tx.Exec(q, append(args, sessionID)...)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err == nil && n == 0 {
			return errNoSession
		}
		return nil
	})
}

// CopyMarks gives session "to" the pin and tags of session "from" of the same
// agent. "to" need not be in the archive yet (a session Athar just rebuilt).
func (d *DB) CopyMarks(agent, from, to string) error {
	return d.inTx(func(tx *sql.Tx) error {
		_, err := tx.Exec(`INSERT INTO session_marks(agent, native_id, pinned_at, tags, norm_tags)
			SELECT agent, ?, pinned_at, tags, norm_tags FROM session_marks WHERE agent = ? AND native_id = ?
			ON CONFLICT(agent, native_id) DO NOTHING`, to, agent, from)
		return err
	})
}

// Tags lists the tags in use, sorted.
func (d *DB) Tags() ([]string, error) {
	var all []string
	err := d.each(`SELECT tags FROM session_marks WHERE tags <> ''`, nil, func(rows *sql.Rows) error {
		var s string
		err := rows.Scan(&s)
		all = append(all, strings.Fields(s)...)
		return err
	})
	if err != nil {
		return nil, err
	}
	return uniqueTags(all), nil
}
