// Package store keeps everything the service holds in a SQLite file, so it
// survives a restart; /reset deletes it. Targets and incidents are also kept in
// memory and written through; check history is only in the database.
package store

import (
	"database/sql"
	"log/slog"
	"slices"
	"sync"
	"time"

	_ "modernc.org/sqlite"

	"atad-project/internal/check"
	"atad-project/internal/monitor"
)

// Times are Unix microseconds: nanoseconds overflow int64 for dates a client
// may ask uptime for (before 1678).
const schema = `
CREATE TABLE IF NOT EXISTS targets (
	id               INTEGER PRIMARY KEY,
	name             TEXT    NOT NULL,
	type             TEXT    NOT NULL,
	address          TEXT    NOT NULL,
	interval_seconds INTEGER NOT NULL,
	timeout_seconds  INTEGER NOT NULL,
	state            TEXT    NOT NULL,
	last_response_ms INTEGER,
	cert_expires_at  INTEGER
);
CREATE TABLE IF NOT EXISTS incidents (
	id          INTEGER PRIMARY KEY,
	target_id   INTEGER NOT NULL,
	target_name TEXT    NOT NULL,
	started_at  INTEGER NOT NULL,
	ended_at    INTEGER,
	observed    TEXT    NOT NULL
);
CREATE TABLE IF NOT EXISTS checks (
	target_id INTEGER NOT NULL,
	at        INTEGER NOT NULL,
	up        INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS checks_by_target_time ON checks (target_id, at);
`

// Store is safe for concurrent use.
type Store struct {
	mu             sync.Mutex
	targets        []monitor.Target // kept in id order, because ids only grow
	nextID         int
	incidents      []monitor.Incident
	nextIncidentID int
	db             *sql.DB
	log            *slog.Logger

	// gen counts resets: ids restart at 1, so a check begun before a reset
	// is told apart by its older gen.
	gen int
}

// Open opens or creates the database at path (":memory:" for tests) and loads
// what an earlier run saved.
func Open(path string, log *slog.Logger) (*Store, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1) // ":memory:" is a separate database per connection
	s := &Store{nextID: 1, nextIncidentID: 1, db: db, log: log}
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, err
	}
	if err := s.load(); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error {
	return s.db.Close()
}

func (s *Store) load() error {
	rows, err := s.db.Query(`SELECT id, name, type, address, interval_seconds, timeout_seconds,
		state, last_response_ms, cert_expires_at FROM targets ORDER BY id`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var t monitor.Target
		var ms, cert sql.NullInt64
		if err := rows.Scan(&t.ID, &t.Name, &t.Type, &t.Address, &t.IntervalSeconds, &t.TimeoutSeconds,
			&t.State, &ms, &cert); err != nil {
			return err
		}
		if ms.Valid {
			t.LastResponseMs = &ms.Int64
		}
		t.CertExpiresAt = fromMicros(cert)
		s.targets = append(s.targets, t)
		s.nextID = t.ID + 1
	}
	if err := rows.Err(); err != nil {
		return err
	}

	rows, err = s.db.Query(`SELECT id, target_id, target_name, started_at, ended_at, observed
		FROM incidents ORDER BY id`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var inc monitor.Incident
		var started int64
		var ended sql.NullInt64
		if err := rows.Scan(&inc.ID, &inc.TargetID, &inc.TargetName, &started, &ended, &inc.Observed); err != nil {
			return err
		}
		inc.StartedAt = time.UnixMicro(started).UTC()
		inc.EndedAt = fromMicros(ended)
		s.incidents = append(s.incidents, inc)
		s.nextIncidentID = inc.ID + 1
	}
	return rows.Err()
}

// exec writes through to the database. A failed write is logged, not returned:
// checks and alerts go on, and only that record is missing after a restart.
func (s *Store) exec(query string, args ...any) {
	if _, err := s.db.Exec(query, args...); err != nil {
		s.log.Error("database write failed", "err", err)
	}
}

func micros(t *time.Time) any {
	if t == nil {
		return nil
	}
	return t.UnixMicro()
}

func fromMicros(n sql.NullInt64) *time.Time {
	if !n.Valid {
		return nil
	}
	t := time.UnixMicro(n.Int64).UTC()
	return &t
}

// AddTarget stores a validated spec; it returns the target and the generation.
func (s *Store) AddTarget(spec monitor.TargetSpec) (monitor.Target, int) {
	s.mu.Lock()
	defer s.mu.Unlock()

	// Assumed up until N checks in a row say otherwise.
	t := monitor.Target{ID: s.nextID, TargetSpec: spec, State: monitor.StateUp}
	s.nextID++
	s.targets = append(s.targets, t)
	s.exec(`INSERT INTO targets (id, name, type, address, interval_seconds, timeout_seconds, state)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		t.ID, t.Name, t.Type, t.Address, t.IntervalSeconds, t.TimeoutSeconds, t.State)
	return t, s.gen
}

// Generation changes on every reset.
func (s *Store) Generation() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.gen
}

// Targets returns a copy of all targets, ordered by id.
func (s *Store) Targets() []monitor.Target {
	s.mu.Lock()
	defer s.mu.Unlock()

	out := make([]monitor.Target, len(s.targets))
	copy(out, s.targets)
	return out
}

func (s *Store) Target(id int) (monitor.Target, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	for _, t := range s.targets {
		if t.ID == id {
			return t, true
		}
	}
	return monitor.Target{}, false
}

// RecordCheck applies one check made at time at, opening an incident when the
// state turns down and closing it on recovery. ok is false if the target is
// gone or gen is stale. One lock throughout: two checks never interleave.
func (s *Store) RecordCheck(id, gen int, res check.Result, at time.Time) (t monitor.Target, changed, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if gen != s.gen {
		return monitor.Target{}, false, false
	}
	i := slices.IndexFunc(s.targets, func(t monitor.Target) bool { return t.ID == id })
	if i < 0 {
		return monitor.Target{}, false, false
	}
	target := &s.targets[i]
	s.exec(`INSERT INTO checks (target_id, at, up) VALUES (?, ?, ?)`, id, at.UnixMicro(), res.Up)

	changed = target.Observe(res.Up)
	ms := res.ResponseMs
	target.LastResponseMs = &ms
	if res.CertExpiresAt != nil {
		target.CertExpiresAt = res.CertExpiresAt
	}
	s.exec(`UPDATE targets SET state = ?, last_response_ms = ?, cert_expires_at = ? WHERE id = ?`,
		target.State, ms, micros(target.CertExpiresAt), id)

	if changed && target.State == monitor.StateDown {
		inc := monitor.Incident{
			ID:         s.nextIncidentID,
			TargetID:   target.ID,
			TargetName: target.Name,
			StartedAt:  at,
			Observed:   monitor.DownReason(res.Reason),
		}
		s.incidents = append(s.incidents, inc)
		s.nextIncidentID++
		s.exec(`INSERT INTO incidents (id, target_id, target_name, started_at, observed) VALUES (?, ?, ?, ?, ?)`,
			inc.ID, inc.TargetID, inc.TargetName, at.UnixMicro(), inc.Observed)
	}
	if changed && target.State == monitor.StateUp {
		for j := range s.incidents {
			if s.incidents[j].TargetID == id && s.incidents[j].EndedAt == nil {
				end := at
				s.incidents[j].EndedAt = &end
			}
		}
		s.exec(`UPDATE incidents SET ended_at = ? WHERE target_id = ? AND ended_at IS NULL`, at.UnixMicro(), id)
	}
	return *target, changed, true
}

// Incidents returns a copy, newest first, ties by ascending id.
func (s *Store) Incidents() []monitor.Incident {
	s.mu.Lock()
	defer s.mu.Unlock()

	out := slices.Clone(s.incidents)
	if out == nil {
		out = []monitor.Incident{} // so the JSON is [], not null
	}
	slices.SortStableFunc(out, func(a, b monitor.Incident) int {
		if c := b.StartedAt.Compare(a.StartedAt); c != 0 {
			return c
		}
		return a.ID - b.ID
	})
	return out
}

// Uptime counts the checks of a target made in [from, to], and how many were
// up. ok is false if there is no such target.
func (s *Store) Uptime(id int, from, to time.Time) (checks, up int, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if !slices.ContainsFunc(s.targets, func(t monitor.Target) bool { return t.ID == id }) {
		return 0, 0, false
	}
	err := s.db.QueryRow(`SELECT COUNT(*), COALESCE(SUM(up), 0) FROM checks
		WHERE target_id = ? AND at BETWEEN ? AND ?`, id, from.UnixMicro(), to.UnixMicro()).Scan(&checks, &up)
	if err != nil {
		s.log.Error("database read failed", "err", err)
		return 0, 0, true
	}
	return checks, up, true
}

// Reset discards everything and makes the next ids 1 again.
func (s *Store) Reset() {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.targets = nil
	s.nextID = 1
	s.incidents = nil
	s.nextIncidentID = 1
	s.exec(`DELETE FROM targets; DELETE FROM incidents; DELETE FROM checks;`)
	s.gen++
}
