package learning

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	_ "github.com/jackc/pgx/v5/stdlib" // registers the "pgx" database/sql driver
)

// pgStore keeps each entity as a JSONB document in its own table, with the
// lookup fields as indexed columns.
type pgStore struct {
	db *sql.DB
}

const pgSchema = `
CREATE TABLE IF NOT EXISTS orgs (
	id text PRIMARY KEY,
	data jsonb NOT NULL,
	updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS courses (
	id text PRIMARY KEY,
	org_id text NOT NULL,
	data jsonb NOT NULL,
	updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS courses_org ON courses (org_id);
CREATE TABLE IF NOT EXISTS enrollments (
	id text PRIMARY KEY,
	org_id text NOT NULL,
	course_id text NOT NULL,
	user_id text NOT NULL DEFAULT '',
	email text NOT NULL DEFAULT '',
	data jsonb NOT NULL,
	updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS enrollments_org ON enrollments (org_id, course_id);
CREATE INDEX IF NOT EXISTS enrollments_user ON enrollments (user_id);
CREATE INDEX IF NOT EXISTS enrollments_email ON enrollments (org_id, email);
CREATE TABLE IF NOT EXISTS users (
	id text PRIMARY KEY,
	org_id text NOT NULL DEFAULT '',
	email text NOT NULL,
	data jsonb NOT NULL,
	updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX IF NOT EXISTS users_email ON users (lower(email));
CREATE INDEX IF NOT EXISTS users_org ON users (org_id);
CREATE TABLE IF NOT EXISTS sessions (
	id text PRIMARY KEY,
	user_id text NOT NULL,
	expires_at timestamptz NOT NULL,
	data jsonb NOT NULL
);
CREATE INDEX IF NOT EXISTS sessions_user ON sessions (user_id);
CREATE INDEX IF NOT EXISTS sessions_expiry ON sessions (expires_at);
`

// columns each table stores besides id and data.
var pgColumns = map[table][]string{
	tOrgs:        {},
	tCourses:     {"org_id"},
	tEnrollments: {"org_id", "course_id", "user_id", "email"},
	tUsers:       {"org_id", "email"},
	tSessions:    {"user_id", "expires_at"},
}

func openPostgres(url string) (*pgStore, error) {
	db, err := sql.Open("pgx", url)
	if err != nil {
		return nil, fmt.Errorf("learning: postgres: %w", err)
	}
	db.SetMaxOpenConns(10)
	db.SetConnMaxIdleTime(5 * time.Minute)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	var pingErr error
	for {
		if pingErr = db.PingContext(ctx); pingErr == nil {
			break
		}
		select {
		case <-ctx.Done():
			db.Close()
			return nil, fmt.Errorf("learning: postgres not reachable: %w", pingErr)
		case <-time.After(time.Second):
		}
	}
	if _, err := db.ExecContext(ctx, pgSchema); err != nil {
		db.Close()
		return nil, fmt.Errorf("learning: postgres schema: %w", err)
	}
	return &pgStore{db: db}, nil
}

func (p *pgStore) persistent() bool { return true }
func (p *pgStore) kind() string     { return "postgres" }
func (p *pgStore) close() error     { return p.db.Close() }

func opCtx() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), 10*time.Second)
}

func (p *pgStore) get(t table, id string) (json.RawMessage, error) {
	c, cancel := opCtx()
	defer cancel()
	var raw []byte
	err := p.db.QueryRowContext(c, `SELECT data FROM `+string(t)+` WHERE id = $1`, id).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return raw, err
}

func (p *pgStore) list(t table, q query) ([]json.RawMessage, error) {
	c, cancel := opCtx()
	defer cancel()
	cols := pgColumns[t]
	has := func(col string) bool {
		for _, x := range cols {
			if x == col {
				return true
			}
		}
		return false
	}
	where := []string{}
	args := []any{}
	add := func(col, val string) {
		if val == "" || !has(col) {
			return
		}
		args = append(args, val)
		if col == "email" {
			where = append(where, fmt.Sprintf("lower(email) = lower($%d)", len(args)))
		} else {
			where = append(where, fmt.Sprintf("%s = $%d", col, len(args)))
		}
	}
	add("org_id", q.OrgID)
	add("course_id", q.CourseID)
	add("user_id", q.UserID)
	add("email", q.Email)
	sqlText := `SELECT data FROM ` + string(t)
	if len(where) > 0 {
		sqlText += " WHERE " + strings.Join(where, " AND ")
	}
	rows, err := p.db.QueryContext(c, sqlText, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []json.RawMessage{}
	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&raw); err != nil {
			return nil, err
		}
		out = append(out, raw)
	}
	return out, rows.Err()
}

type execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

func (p *pgStore) write(c context.Context, x execer, t table, r record) error {
	cols := append([]string{"id"}, pgColumns[t]...)
	cols = append(cols, "data")
	args := []any{r.ID}
	for _, col := range pgColumns[t] {
		switch col {
		case "org_id":
			args = append(args, r.OrgID)
		case "course_id":
			args = append(args, r.CourseID)
		case "user_id":
			args = append(args, r.UserID)
		case "email":
			args = append(args, r.Email)
		case "expires_at":
			if r.ExpiresAt == nil {
				return fmt.Errorf("learning: %s record %s needs expires_at", t, r.ID)
			}
			args = append(args, *r.ExpiresAt)
		}
	}
	args = append(args, []byte(r.Data))
	ph := make([]string, len(cols))
	set := []string{}
	for i, col := range cols {
		ph[i] = fmt.Sprintf("$%d", i+1)
		if col != "id" {
			set = append(set, col+" = EXCLUDED."+col)
		}
	}
	if t != tSessions {
		set = append(set, "updated_at = now()")
	}
	stmt := fmt.Sprintf(`INSERT INTO %s (%s) VALUES (%s) ON CONFLICT (id) DO UPDATE SET %s`,
		t, strings.Join(cols, ", "), strings.Join(ph, ", "), strings.Join(set, ", "))
	_, err := x.ExecContext(c, stmt, args...)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" && t == tUsers {
		return ErrEmailTaken
	}
	return err
}

func (p *pgStore) put(t table, r record) error {
	c, cancel := opCtx()
	defer cancel()
	return p.write(c, p.db, t, r)
}

func (p *pgStore) del(t table, id string) error {
	c, cancel := opCtx()
	defer cancel()
	res, err := p.db.ExecContext(c, `DELETE FROM `+string(t)+` WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (p *pgStore) update(t table, id string, fn func(cur json.RawMessage) (record, error)) error {
	c, cancel := opCtx()
	defer cancel()
	tx, err := p.db.BeginTx(c, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck
	var raw []byte
	err = tx.QueryRowContext(c, `SELECT data FROM `+string(t)+` WHERE id = $1 FOR UPDATE`, id).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	next, err := fn(raw)
	if err != nil {
		return err
	}
	if err := p.write(c, tx, t, next); err != nil {
		return err
	}
	return tx.Commit()
}

func (p *pgStore) purgeExpired(t table, now time.Time) error {
	if t != tSessions {
		return nil
	}
	c, cancel := opCtx()
	defer cancel()
	_, err := p.db.ExecContext(c, `DELETE FROM sessions WHERE expires_at < $1`, now)
	return err
}

// isEmpty reports whether the database has no organizations or users yet.
func (p *pgStore) isEmpty() (bool, error) {
	c, cancel := opCtx()
	defer cancel()
	var n int
	err := p.db.QueryRowContext(c, `SELECT (SELECT count(*) FROM orgs) + (SELECT count(*) FROM users)`).Scan(&n)
	return n == 0, err
}

// importFrom copies every record from src (e.g. the old JSON file) in one transaction.
func (p *pgStore) importFrom(src *fileStore) (int, error) {
	c, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	tx, err := p.db.BeginTx(c, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback() //nolint:errcheck
	n := 0
	src.mu.RLock()
	defer src.mu.RUnlock()
	for _, t := range allTables {
		for _, r := range src.data[t] {
			if t == tSessions && (r.ExpiresAt == nil || r.ExpiresAt.Before(time.Now())) {
				continue
			}
			if err := p.write(c, tx, t, r); err != nil {
				return 0, fmt.Errorf("import %s/%s: %w", t, r.ID, err)
			}
			n++
		}
	}
	return n, tx.Commit()
}
