package learning

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"sort"
	"strings"
	"time"
)

// ErrNotFound is returned for unknown ids.
var ErrNotFound = errors.New("not found")

// DB is the platform's data access layer over a pluggable store.
type DB struct {
	s store
}

// Open uses a JSON file at dir/learning.json; an empty dir keeps data in memory.
func Open(dir string) (*DB, error) {
	fs, err := openFileStore(dir)
	if err != nil {
		return nil, err
	}
	return &DB{s: fs}, nil
}

// OpenPostgres connects to Postgres and creates the schema. When the database
// is empty and importDir holds a learning.json from the file store, that data
// is imported once so upgrading keeps every course and learner record.
func OpenPostgres(url, importDir string) (*DB, error) {
	pg, err := openPostgres(url)
	if err != nil {
		return nil, err
	}
	if importDir != "" {
		empty, err := pg.isEmpty()
		if err != nil {
			pg.close()
			return nil, err
		}
		if empty {
			fs, err := openFileStore(importDir)
			if err != nil {
				pg.close()
				return nil, err
			}
			n, err := pg.importFrom(fs)
			if err != nil {
				pg.close()
				return nil, err
			}
			if n > 0 {
				log.Printf("learning: imported %d records from %s into Postgres", n, fs.path)
			}
		}
	}
	return &DB{s: pg}, nil
}

// Persistent reports whether data survives restarts.
func (db *DB) Persistent() bool { return db.s.persistent() }

// Backend names the storage in use: memory, file or postgres.
func (db *DB) Backend() string { return db.s.kind() }

func (db *DB) Close() error { return db.s.close() }

// ---- Orgs ----

func (db *DB) ListOrgs() []*Org {
	rows, err := db.s.list(tOrgs, query{})
	if err != nil {
		log.Printf("learning: list orgs: %v", err)
		return []*Org{}
	}
	out := decodeAll[Org](rows)
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.Before(out[j].CreatedAt) })
	return out
}

func (db *DB) GetOrg(id string) (*Org, error) {
	raw, err := db.s.get(tOrgs, id)
	if err != nil {
		return nil, err
	}
	return decodeAs[Org](raw)
}

// SaveOrg creates or updates an org.
func (db *DB) SaveOrg(o *Org) (*Org, error) {
	o.Name = strings.TrimSpace(o.Name)
	if o.Name == "" {
		return nil, fmt.Errorf("organization name is required")
	}
	now := time.Now().UTC()
	if o.ID == "" {
		o.ID = Slug(o.Name)
		if _, err := db.GetOrg(o.ID); o.ID == "" || err == nil {
			o.ID = NewID("org_")
		}
	}
	if prev, err := db.GetOrg(o.ID); err == nil {
		o.CreatedAt = prev.CreatedAt
	} else {
		o.CreatedAt = now
	}
	o.UpdatedAt = now
	r, err := orgRecord(o)
	if err != nil {
		return nil, err
	}
	if err := db.s.put(tOrgs, r); err != nil {
		return nil, err
	}
	return o, nil
}

// ---- Courses ----

// ListCourses returns an org's courses; publishedOnly hides drafts.
func (db *DB) ListCourses(orgID string, publishedOnly bool) []*Course {
	rows, err := db.s.list(tCourses, query{OrgID: orgID})
	if err != nil {
		log.Printf("learning: list courses: %v", err)
		return []*Course{}
	}
	out := []*Course{}
	for _, c := range decodeAll[Course](rows) {
		if publishedOnly && c.Status != StatusPublished {
			continue
		}
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.Before(out[j].CreatedAt) })
	return out
}

func (db *DB) GetCourse(id string) (*Course, error) {
	raw, err := db.s.get(tCourses, id)
	if err != nil {
		return nil, err
	}
	return decodeAs[Course](raw)
}

// SaveCourse validates and stores a course, bumping its version on update.
func (db *DB) SaveCourse(c *Course) (*Course, error) {
	if c.OrgID == "" {
		return nil, fmt.Errorf("org_id is required")
	}
	if err := c.Normalize(); err != nil {
		return nil, err
	}
	if _, err := db.GetOrg(c.OrgID); err != nil {
		return nil, fmt.Errorf("organization %q not found", c.OrgID)
	}
	now := time.Now().UTC()
	if c.ID == "" {
		c.ID = NewID("crs_")
	}
	if prev, err := db.GetCourse(c.ID); err == nil {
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
	r, err := courseRecord(c)
	if err != nil {
		return nil, err
	}
	if err := db.s.put(tCourses, r); err != nil {
		return nil, err
	}
	return c, nil
}

func (db *DB) DeleteCourse(id string) error {
	return db.s.del(tCourses, id)
}

// ---- Enrollments ----

func (db *DB) GetEnrollment(id string) (*Enrollment, error) {
	raw, err := db.s.get(tEnrollments, id)
	if err != nil {
		return nil, err
	}
	return decodeAs[Enrollment](raw)
}

// ListEnrollments filters by org and, optionally, course and learner email.
func (db *DB) ListEnrollments(orgID, courseID, email string) []*Enrollment {
	return db.listEnrollments(query{OrgID: orgID, CourseID: courseID, Email: strings.ToLower(strings.TrimSpace(email))})
}

// UserEnrollments lists one learner's enrollments across courses.
func (db *DB) UserEnrollments(userID string) []*Enrollment {
	if userID == "" {
		return []*Enrollment{}
	}
	return db.listEnrollments(query{UserID: userID})
}

func (db *DB) listEnrollments(q query) []*Enrollment {
	rows, err := db.s.list(tEnrollments, q)
	if err != nil {
		log.Printf("learning: list enrollments: %v", err)
		return []*Enrollment{}
	}
	out := decodeAll[Enrollment](rows)
	sort.Slice(out, func(i, j int) bool { return out[i].UpdatedAt.After(out[j].UpdatedAt) })
	return out
}

// UpdateEnrollment applies fn atomically and persists the result.
func (db *DB) UpdateEnrollment(id string, fn func(e *Enrollment) error) (*Enrollment, error) {
	var out *Enrollment
	err := db.s.update(tEnrollments, id, func(cur json.RawMessage) (record, error) {
		e, err := decodeAs[Enrollment](cur)
		if err != nil {
			return record{}, err
		}
		if err := fn(e); err != nil {
			return record{}, err
		}
		e.UpdatedAt = time.Now().UTC()
		out = e
		return enrollmentRecord(e)
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (db *DB) insertEnrollment(e *Enrollment) (*Enrollment, error) {
	r, err := enrollmentRecord(e)
	if err != nil {
		return nil, err
	}
	if err := db.s.put(tEnrollments, r); err != nil {
		return nil, err
	}
	return e, nil
}
