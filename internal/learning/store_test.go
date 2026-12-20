package learning

import (
	"errors"
	"os"
	"testing"
)

// exercise runs the same workflow against any backend.
func exercise(t *testing.T, db *DB) {
	t.Helper()
	if err := SeedDemo(db, "blue", "light"); err != nil {
		t.Fatal(err)
	}
	courses := db.ListCourses("demo", true)
	if len(courses) != 1 {
		t.Fatalf("courses = %d", len(courses))
	}
	c := courses[0]

	u, invite, err := db.CreateUser(User{OrgID: "demo", Name: "Ana", Email: "Ana@Example.com", Role: RoleLearner}, "")
	if err != nil || invite == "" {
		t.Fatalf("create user: %v", err)
	}
	if _, _, err := db.CreateUser(User{OrgID: "demo", Name: "Dup", Email: "ana@example.com", Role: RoleLearner}, ""); !errors.Is(err, ErrEmailTaken) {
		t.Fatalf("duplicate email err = %v", err)
	}
	if _, err := db.Authenticate("ana@example.com", "anything at all"); err == nil {
		t.Fatal("invited user without a password must not sign in")
	}
	if _, err := db.AcceptInvite(invite, "a strong password"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.AcceptInvite(invite, "a strong password"); !errors.Is(err, ErrInvalidLink) {
		t.Fatal("invite links are single-use")
	}
	if _, err := db.Authenticate("ANA@example.com", "a strong password"); err != nil {
		t.Fatal(err)
	}
	tok, err := db.CreateSession(u.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := db.SessionUser(tok); err != nil || got.ID != u.ID {
		t.Fatalf("session lookup: %v", err)
	}

	e, err := db.Enroll(c, u, "legal", false)
	if err != nil {
		t.Fatal(err)
	}
	again, _ := db.Enroll(c, u, "legal", false)
	if again.ID != e.ID {
		t.Fatal("enrolling twice should resume")
	}
	if _, err := db.CompleteLesson(c, e.ID, "why-it-matters"); err != nil {
		t.Fatal(err)
	}
	if got := db.UserEnrollments(u.ID); len(got) != 1 || got[0].Progress["why-it-matters"].Status != ProgressCompleted {
		t.Fatalf("user enrollments = %+v", got)
	}
	if got := db.ListEnrollments("demo", c.ID, "ANA@example.com"); len(got) != 1 {
		t.Fatalf("by email = %d", len(got))
	}

	c.Title = "Renamed"
	saved, err := db.SaveCourse(c)
	if err != nil || saved.Version != c.Version {
		t.Fatalf("save course: %v", err)
	}
	if got, _ := db.GetCourse(c.ID); got.Title != "Renamed" || got.Version < 2 {
		t.Fatalf("course not updated: %+v", got)
	}

	db.EndSession(tok)
	if _, err := db.SessionUser(tok); err == nil {
		t.Fatal("ended session still valid")
	}
	if err := db.DeleteCourse(c.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.GetCourse(c.ID); !errors.Is(err, ErrNotFound) {
		t.Fatal("course not deleted")
	}
}

func TestFileStore(t *testing.T) {
	dir := t.TempDir()
	db, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	exercise(t, db)
	reopened, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if reopened.CountUsers() != 1 || len(reopened.ListOrgs()) != 1 {
		t.Fatal("file store did not persist")
	}
}

func TestLegacyFileFormat(t *testing.T) {
	dir := t.TempDir()
	legacy := `{"orgs":{"demo":{"id":"demo","name":"Demo"}},"courses":{"crs_1":{"id":"crs_1","org_id":"demo","title":"T","chapters":[]}},"enrollments":{}}`
	if err := os.WriteFile(dir+"/learning.json", []byte(legacy), 0o600); err != nil {
		t.Fatal(err)
	}
	db, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(db.ListCourses("demo", false)) != 1 {
		t.Fatal("legacy courses not loaded")
	}
}

// TestPostgres runs against a real database when TEST_DATABASE_URL is set,
// e.g. via `make test-postgres`.
func TestPostgres(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	pg, err := openPostgres(url)
	if err != nil {
		t.Fatal(err)
	}
	for _, tbl := range allTables {
		if _, err := pg.db.Exec(`TRUNCATE ` + string(tbl)); err != nil {
			t.Fatal(err)
		}
	}
	pg.close()

	// Data in a file store is imported once into an empty database.
	dir := t.TempDir()
	src, _ := Open(dir)
	if err := SeedDemo(src, "teal", "light"); err != nil {
		t.Fatal(err)
	}
	db, err := OpenPostgres(url, dir)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if orgs := db.ListOrgs(); len(orgs) != 1 || orgs[0].Branding.Theme != "teal" {
		t.Fatalf("import failed: %+v", orgs)
	}
	for _, tbl := range allTables {
		if _, err := db.s.(*pgStore).db.Exec(`TRUNCATE ` + string(tbl)); err != nil {
			t.Fatal(err)
		}
	}
	exercise(t, db)
}
