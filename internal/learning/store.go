package learning

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type table string

const (
	tOrgs        table = "orgs"
	tCourses     table = "courses"
	tEnrollments table = "enrollments"
	tUsers       table = "users"
	tSessions    table = "sessions"
)

var allTables = []table{tOrgs, tCourses, tEnrollments, tUsers, tSessions}

// record is one JSON document plus the fields it is looked up by.
type record struct {
	ID        string          `json:"id"`
	OrgID     string          `json:"org_id,omitempty"`
	CourseID  string          `json:"course_id,omitempty"`
	UserID    string          `json:"user_id,omitempty"`
	Email     string          `json:"email,omitempty"`
	ExpiresAt *time.Time      `json:"expires_at,omitempty"`
	Data      json.RawMessage `json:"data"`
}

// query filters a list; empty fields match everything.
type query struct {
	OrgID, CourseID, UserID, Email string
}

func (q query) match(r record) bool {
	return (q.OrgID == "" || r.OrgID == q.OrgID) &&
		(q.CourseID == "" || r.CourseID == q.CourseID) &&
		(q.UserID == "" || r.UserID == q.UserID) &&
		(q.Email == "" || strings.EqualFold(r.Email, q.Email))
}

// store is the persistence backend: a JSON file (or memory) or Postgres.
type store interface {
	get(t table, id string) (json.RawMessage, error)
	list(t table, q query) ([]json.RawMessage, error)
	put(t table, r record) error
	del(t table, id string) error
	// update reads, transforms and writes one record atomically.
	update(t table, id string, fn func(cur json.RawMessage) (record, error)) error
	purgeExpired(t table, now time.Time) error
	persistent() bool
	kind() string
	close() error
}

// fileStore keeps everything in memory and, when path is set, rewrites a JSON
// file atomically on every change. Good for development and small installs.
type fileStore struct {
	mu   sync.RWMutex
	path string
	data map[table]map[string]record
}

type fileFormat struct {
	Version int                         `json:"version"`
	Tables  map[table]map[string]record `json:"tables"`
}

func openFileStore(dir string) (*fileStore, error) {
	fs := &fileStore{data: map[table]map[string]record{}}
	for _, t := range allTables {
		fs.data[t] = map[string]record{}
	}
	if dir == "" {
		return fs, nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("learning: data dir: %w", err)
	}
	fs.path = filepath.Join(dir, "learning.json")
	raw, err := os.ReadFile(fs.path)
	if errors.Is(err, os.ErrNotExist) {
		return fs, nil
	}
	if err != nil {
		return nil, fmt.Errorf("learning: read %s: %w", fs.path, err)
	}
	var f fileFormat
	if err := json.Unmarshal(raw, &f); err != nil {
		return nil, fmt.Errorf("learning: decode %s: %w", fs.path, err)
	}
	if f.Version < 2 {
		if err := fs.loadLegacy(raw); err != nil {
			return nil, err
		}
		return fs, nil
	}
	for t, rows := range f.Tables {
		if fs.data[t] == nil {
			continue
		}
		for id, r := range rows {
			fs.data[t][id] = r
		}
	}
	return fs, nil
}

// loadLegacy reads the first file format (plain maps of orgs/courses/enrollments).
func (fs *fileStore) loadLegacy(raw []byte) error {
	var old struct {
		Orgs        map[string]*Org        `json:"orgs"`
		Courses     map[string]*Course     `json:"courses"`
		Enrollments map[string]*Enrollment `json:"enrollments"`
	}
	if err := json.Unmarshal(raw, &old); err != nil {
		return fmt.Errorf("learning: decode legacy %s: %w", fs.path, err)
	}
	for _, o := range old.Orgs {
		fs.data[tOrgs][o.ID] = mustRecord(orgRecord(o))
	}
	for _, c := range old.Courses {
		fs.data[tCourses][c.ID] = mustRecord(courseRecord(c))
	}
	for _, e := range old.Enrollments {
		fs.data[tEnrollments][e.ID] = mustRecord(enrollmentRecord(e))
	}
	return nil
}

func (fs *fileStore) persistent() bool { return fs.path != "" }
func (fs *fileStore) close() error     { return nil }
func (fs *fileStore) kind() string {
	if fs.path == "" {
		return "memory"
	}
	return "file"
}

func (fs *fileStore) saveLocked() error {
	if fs.path == "" {
		return nil
	}
	raw, err := json.Marshal(fileFormat{Version: 2, Tables: fs.data})
	if err != nil {
		return err
	}
	tmp := fs.path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, fs.path)
}

func (fs *fileStore) get(t table, id string) (json.RawMessage, error) {
	fs.mu.RLock()
	defer fs.mu.RUnlock()
	r, ok := fs.data[t][id]
	if !ok {
		return nil, ErrNotFound
	}
	return r.Data, nil
}

func (fs *fileStore) list(t table, q query) ([]json.RawMessage, error) {
	fs.mu.RLock()
	defer fs.mu.RUnlock()
	out := []json.RawMessage{}
	for _, r := range fs.data[t] {
		if q.match(r) {
			out = append(out, r.Data)
		}
	}
	return out, nil
}

func (fs *fileStore) put(t table, r record) error {
	fs.mu.Lock()
	defer fs.mu.Unlock()
	if t == tUsers && r.Email != "" {
		for id, other := range fs.data[t] {
			if id != r.ID && strings.EqualFold(other.Email, r.Email) {
				return ErrEmailTaken
			}
		}
	}
	fs.data[t][r.ID] = r
	return fs.saveLocked()
}

func (fs *fileStore) del(t table, id string) error {
	fs.mu.Lock()
	defer fs.mu.Unlock()
	if _, ok := fs.data[t][id]; !ok {
		return ErrNotFound
	}
	delete(fs.data[t], id)
	return fs.saveLocked()
}

func (fs *fileStore) update(t table, id string, fn func(cur json.RawMessage) (record, error)) error {
	fs.mu.Lock()
	defer fs.mu.Unlock()
	cur, ok := fs.data[t][id]
	if !ok {
		return ErrNotFound
	}
	next, err := fn(cur.Data)
	if err != nil {
		return err
	}
	fs.data[t][id] = next
	return fs.saveLocked()
}

func (fs *fileStore) purgeExpired(t table, now time.Time) error {
	fs.mu.Lock()
	defer fs.mu.Unlock()
	changed := false
	for id, r := range fs.data[t] {
		if r.ExpiresAt != nil && r.ExpiresAt.Before(now) {
			delete(fs.data[t], id)
			changed = true
		}
	}
	if !changed {
		return nil
	}
	return fs.saveLocked()
}

// ---- record builders ----

func mustRecord(r record, err error) record {
	if err != nil {
		panic(err)
	}
	return r
}

func encode(v any) (json.RawMessage, error) {
	raw, err := json.Marshal(v)
	return raw, err
}

func orgRecord(o *Org) (record, error) {
	raw, err := encode(o)
	return record{ID: o.ID, Data: raw}, err
}

func courseRecord(c *Course) (record, error) {
	raw, err := encode(c)
	return record{ID: c.ID, OrgID: c.OrgID, Data: raw}, err
}

func enrollmentRecord(e *Enrollment) (record, error) {
	raw, err := encode(e)
	return record{ID: e.ID, OrgID: e.OrgID, CourseID: e.CourseID, UserID: e.UserID, Email: strings.ToLower(e.Learner.Email), Data: raw}, err
}

func userRecord(u *User) (record, error) {
	raw, err := encode(u)
	return record{ID: u.ID, OrgID: u.OrgID, Email: strings.ToLower(u.Email), Data: raw}, err
}

func sessionRecord(s *Session) (record, error) {
	raw, err := encode(s)
	exp := s.ExpiresAt
	return record{ID: s.ID, UserID: s.UserID, ExpiresAt: &exp, Data: raw}, err
}

func decodeAs[T any](raw json.RawMessage) (*T, error) {
	var v T
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil, err
	}
	return &v, nil
}

func decodeAll[T any](rows []json.RawMessage) []*T {
	out := make([]*T, 0, len(rows))
	for _, raw := range rows {
		if v, err := decodeAs[T](raw); err == nil {
			out = append(out, v)
		}
	}
	return out
}
