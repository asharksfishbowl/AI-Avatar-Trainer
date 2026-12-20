package learning

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// ErrNotFound is returned for unknown ids.
var ErrNotFound = errors.New("not found")

// DB is a small JSON-file store. Every mutation rewrites the file atomically.
// It keeps the API honest about persistence until a Postgres store replaces it.
type DB struct {
	mu   sync.RWMutex
	path string
	data snapshot
}

type snapshot struct {
	Orgs        map[string]*Org        `json:"orgs"`
	Courses     map[string]*Course     `json:"courses"`
	Enrollments map[string]*Enrollment `json:"enrollments"`
}

// Open loads (or creates) the database at dir/learning.json. An empty dir keeps
// everything in memory.
func Open(dir string) (*DB, error) {
	db := &DB{data: snapshot{
		Orgs:        map[string]*Org{},
		Courses:     map[string]*Course{},
		Enrollments: map[string]*Enrollment{},
	}}
	if dir == "" {
		return db, nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("learning: data dir: %w", err)
	}
	db.path = filepath.Join(dir, "learning.json")
	raw, err := os.ReadFile(db.path)
	if errors.Is(err, os.ErrNotExist) {
		return db, nil
	}
	if err != nil {
		return nil, fmt.Errorf("learning: read %s: %w", db.path, err)
	}
	if err := json.Unmarshal(raw, &db.data); err != nil {
		return nil, fmt.Errorf("learning: decode %s: %w", db.path, err)
	}
	if db.data.Orgs == nil {
		db.data.Orgs = map[string]*Org{}
	}
	if db.data.Courses == nil {
		db.data.Courses = map[string]*Course{}
	}
	if db.data.Enrollments == nil {
		db.data.Enrollments = map[string]*Enrollment{}
	}
	return db, nil
}

// Persistent reports whether data survives restarts.
func (db *DB) Persistent() bool { return db.path != "" }

// saveLocked writes the snapshot; caller holds db.mu for writing.
func (db *DB) saveLocked() error {
	if db.path == "" {
		return nil
	}
	raw, err := json.MarshalIndent(db.data, "", "  ")
	if err != nil {
		return err
	}
	tmp := db.path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, db.path)
}

func clone[T any](v *T) *T {
	raw, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	var out T
	if err := json.Unmarshal(raw, &out); err != nil {
		panic(err)
	}
	return &out
}

// ---- Orgs ----

func (db *DB) ListOrgs() []*Org {
	db.mu.RLock()
	defer db.mu.RUnlock()
	out := make([]*Org, 0, len(db.data.Orgs))
	for _, o := range db.data.Orgs {
		out = append(out, clone(o))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.Before(out[j].CreatedAt) })
	return out
}

func (db *DB) GetOrg(id string) (*Org, error) {
	db.mu.RLock()
	defer db.mu.RUnlock()
	o, ok := db.data.Orgs[id]
	if !ok {
		return nil, ErrNotFound
	}
	return clone(o), nil
}

// SaveOrg creates or updates an org.
func (db *DB) SaveOrg(o *Org) (*Org, error) {
	o.Name = strings.TrimSpace(o.Name)
	if o.Name == "" {
		return nil, fmt.Errorf("organization name is required")
	}
	db.mu.Lock()
	defer db.mu.Unlock()
	now := time.Now().UTC()
	if o.ID == "" {
		o.ID = Slug(o.Name)
		if o.ID == "" || db.data.Orgs[o.ID] != nil {
			o.ID = NewID("org_")
		}
	}
	if prev, ok := db.data.Orgs[o.ID]; ok {
		o.CreatedAt = prev.CreatedAt
	} else {
		o.CreatedAt = now
	}
	o.UpdatedAt = now
	db.data.Orgs[o.ID] = clone(o)
	return clone(o), db.saveLocked()
}

// ---- Courses ----

// ListCourses returns an org's courses; publishedOnly hides drafts.
func (db *DB) ListCourses(orgID string, publishedOnly bool) []*Course {
	db.mu.RLock()
	defer db.mu.RUnlock()
	out := []*Course{}
	for _, c := range db.data.Courses {
		if c.OrgID != orgID {
			continue
		}
		if publishedOnly && c.Status != StatusPublished {
			continue
		}
		out = append(out, clone(c))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.Before(out[j].CreatedAt) })
	return out
}

func (db *DB) GetCourse(id string) (*Course, error) {
	db.mu.RLock()
	defer db.mu.RUnlock()
	c, ok := db.data.Courses[id]
	if !ok {
		return nil, ErrNotFound
	}
	return clone(c), nil
}

// SaveCourse validates and stores a course, bumping its version on update.
func (db *DB) SaveCourse(c *Course) (*Course, error) {
	if c.OrgID == "" {
		return nil, fmt.Errorf("org_id is required")
	}
	if err := c.Normalize(); err != nil {
		return nil, err
	}
	db.mu.Lock()
	defer db.mu.Unlock()
	if _, ok := db.data.Orgs[c.OrgID]; !ok {
		return nil, fmt.Errorf("organization %q not found", c.OrgID)
	}
	now := time.Now().UTC()
	if c.ID == "" {
		c.ID = NewID("crs_")
	}
	if prev, ok := db.data.Courses[c.ID]; ok {
		if prev.OrgID != c.OrgID {
			return nil, fmt.Errorf("course belongs to another organization")
		}
		c.CreatedAt = prev.CreatedAt
		c.Version = prev.Version + 1
	} else {
		c.CreatedAt = now
		if c.Version == 0 {
			c.Version = 1
		}
	}
	c.UpdatedAt = now
	db.data.Courses[c.ID] = clone(c)
	return clone(c), db.saveLocked()
}

func (db *DB) DeleteCourse(id string) error {
	db.mu.Lock()
	defer db.mu.Unlock()
	if _, ok := db.data.Courses[id]; !ok {
		return ErrNotFound
	}
	delete(db.data.Courses, id)
	return db.saveLocked()
}

// ---- Enrollments ----

func (db *DB) GetEnrollment(id string) (*Enrollment, error) {
	db.mu.RLock()
	defer db.mu.RUnlock()
	e, ok := db.data.Enrollments[id]
	if !ok {
		return nil, ErrNotFound
	}
	return clone(e), nil
}

// ListEnrollments filters by org and, optionally, course and learner email.
func (db *DB) ListEnrollments(orgID, courseID, email string) []*Enrollment {
	db.mu.RLock()
	defer db.mu.RUnlock()
	email = strings.ToLower(strings.TrimSpace(email))
	out := []*Enrollment{}
	for _, e := range db.data.Enrollments {
		if e.OrgID != orgID {
			continue
		}
		if courseID != "" && e.CourseID != courseID {
			continue
		}
		if email != "" && strings.ToLower(e.Learner.Email) != email {
			continue
		}
		out = append(out, clone(e))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].UpdatedAt.After(out[j].UpdatedAt) })
	return out
}

// UpdateEnrollment applies fn under the write lock and persists the result.
func (db *DB) UpdateEnrollment(id string, fn func(e *Enrollment) error) (*Enrollment, error) {
	db.mu.Lock()
	defer db.mu.Unlock()
	cur, ok := db.data.Enrollments[id]
	if !ok {
		return nil, ErrNotFound
	}
	work := clone(cur)
	if err := fn(work); err != nil {
		return nil, err
	}
	work.UpdatedAt = time.Now().UTC()
	db.data.Enrollments[id] = work
	return clone(work), db.saveLocked()
}

func (db *DB) insertEnrollment(e *Enrollment) (*Enrollment, error) {
	db.mu.Lock()
	defer db.mu.Unlock()
	db.data.Enrollments[e.ID] = clone(e)
	return clone(e), db.saveLocked()
}
