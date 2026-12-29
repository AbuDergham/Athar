package archive

import (
	"database/sql"
	"sort"
	"strings"
	"time"

	"github.com/AbuDergham/Athar/internal/search"
)

func uniqueTags(all []string) []string {
	sort.Strings(all)
	seen := map[string]bool{}
	var out []string
	for _, t := range all {
		if k := search.Normalize(t); !seen[k] {
			seen[k] = true
			out = append(out, t)
		}
	}
	return out
}

// projectKey is what two spellings of one project folder have in common:
// Windows paths ignore letter case and the kind of slash. "" = no project.
func projectKey(p string) string {
	if len(p) >= 2 && p[1] == ':' || strings.HasPrefix(p, `\\`) {
		return strings.ToLower(strings.TrimRight(strings.ReplaceAll(p, "/", `\`), `\`))
	}
	if t := strings.TrimRight(p, "/"); t != "" {
		return t
	}
	return p
}

// SameProject reports whether two project folders are the same. A session
// without a project is never in the same project as another.
func SameProject(a, b string) bool { return a != "" && projectKey(a) == projectKey(b) }

// ProjectOf returns the project folder of a working folder, as sessions
// started there are filed (the git root above it, else the folder itself).
func (d *DB) ProjectOf(cwd string) string {
	path, _ := d.proj.of(cwd, d.home)
	return path
}

// Project is one project folder with sessions.
type Project struct {
	Path     string
	Name     string
	Sessions int
	LastUsed time.Time
}

// Projects lists the projects, last used first.
func (d *DB) Projects() ([]Project, error) {
	byKey := map[string]*Project{}
	var order []*Project
	err := d.each(`SELECT project_path, project_name, count(*), max(updated_at) FROM sessions
		WHERE project_path <> '' GROUP BY project_path ORDER BY max(updated_at) DESC, project_path`, nil,
		func(rows *sql.Rows) error {
			var p Project
			var last int64
			if err := rows.Scan(&p.Path, &p.Name, &p.Sessions, &last); err != nil {
				return err
			}
			p.LastUsed = fromNanos(last)
			if have := byKey[projectKey(p.Path)]; have != nil {
				have.Sessions += p.Sessions
				return nil
			}
			byKey[projectKey(p.Path)] = &p
			order = append(order, &p)
			return nil
		})
	out := make([]Project, len(order))
	for i, p := range order {
		out[i] = *p
	}
	return out, err
}

// projectPaths lists the stored spellings of a project folder.
func (d *DB) projectPaths(project string) ([]string, error) {
	metas, err := d.sessionMetas()
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var out []string
	for _, m := range metas {
		if !seen[m.project] && SameProject(m.project, project) {
			seen[m.project] = true
			out = append(out, m.project)
		}
	}
	return out, nil
}

// Session returns one session; ok is false when there is none with this id.
func (d *DB) Session(id int64) (r Row, ok bool, err error) {
	err = d.each(`SELECT `+sessionCols+` FROM `+sessionFrom+` WHERE s.id = ?`, []any{id}, func(rows *sql.Rows) error {
		var err error
		r, err = scanRow(rows)
		ok = err == nil
		return err
	})
	return r, ok, err
}

// Refresh forgets cached results, so the next search sees what another Athar
// process wrote.
func (d *DB) Refresh() { d.invalidate() }

// Count is one line of the usage statistics.
type Count struct {
	Name     string // agent id, or project name
	Path     string // project folder
	Sessions int
	Messages int
}

// Week counts the sessions started in the week that begins at Start.
type Week struct {
	Start    time.Time // local Monday, 00:00
	Sessions int
}

// Stats is the usage overview of the whole archive.
type Stats struct {
	Sessions, Messages int
	First              time.Time // start of the oldest session, zero when unknown
	Agents             []Count   // most sessions first
	Projects           []Count   // most sessions first; without a project left out
	Weeks              []Week    // oldest first, the last one is the current week
}

// weekStart is the Monday 00:00 of t's week in t's location.
func weekStart(t time.Time) time.Time {
	y, m, day := t.Date()
	return time.Date(y, m, day-(int(t.Weekday())+6)%7, 0, 0, 0, 0, t.Location())
}

// Stats counts sessions per agent, per project and per week for the last n
// weeks. Weeks follow now's time zone.
func (d *DB) Stats(now time.Time, weeks int) (Stats, error) {
	var st Stats
	first := weekStart(now).AddDate(0, 0, -7*(weeks-1))
	index := map[time.Time]int{}
	for i := 0; i < weeks; i++ {
		w := weekStart(first.AddDate(0, 0, 7*i))
		index[w] = i
		st.Weeks = append(st.Weeks, Week{Start: w})
	}
	agents, projects := map[string]*Count{}, map[string]*Count{}
	add := func(m map[string]*Count, key, name, path string, messages int) {
		c := m[key]
		if c == nil {
			c = &Count{Name: name, Path: path}
			m[key] = c
		}
		c.Sessions++
		c.Messages += messages
	}
	err := d.each(`SELECT agent, project_path, project_name, started_at, updated_at, message_count FROM sessions`, nil,
		func(rows *sql.Rows) error {
			var agent, path, name string
			var started, updated int64
			var messages int
			if err := rows.Scan(&agent, &path, &name, &started, &updated, &messages); err != nil {
				return err
			}
			st.Sessions++
			st.Messages += messages
			add(agents, agent, agent, "", messages)
			if path != "" {
				add(projects, projectKey(path), name, path, messages)
			}
			if started == 0 {
				started = updated
			}
			if t := fromNanos(started); !t.IsZero() {
				if st.First.IsZero() || t.Before(st.First) {
					st.First = t
				}
				if i, ok := index[weekStart(t.In(now.Location()))]; ok {
					st.Weeks[i].Sessions++
				}
			}
			return nil
		})
	st.Agents, st.Projects = ranked(agents), ranked(projects)
	return st, err
}

func ranked(m map[string]*Count) []Count {
	out := make([]Count, 0, len(m))
	for _, c := range m {
		out = append(out, *c)
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Sessions != b.Sessions {
			return a.Sessions > b.Sessions
		}
		if a.Name != b.Name {
			return a.Name < b.Name
		}
		return a.Path < b.Path
	})
	return out
}
