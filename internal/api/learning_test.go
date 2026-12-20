package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/asharksfishbowl/AI-Avatar-Trainer/internal/brain"
	"github.com/asharksfishbowl/AI-Avatar-Trainer/internal/learning"
	"github.com/asharksfishbowl/AI-Avatar-Trainer/internal/persona"
	"github.com/asharksfishbowl/AI-Avatar-Trainer/internal/providers"
	"github.com/asharksfishbowl/AI-Avatar-Trainer/internal/providers/native"
	"github.com/asharksfishbowl/AI-Avatar-Trainer/internal/training"
)

func newTestServer(t *testing.T, db *learning.DB) *Server {
	t.Helper()
	reg, err := providers.NewRegistry(providers.ProviderNative, native.New(native.Config{}))
	if err != nil {
		t.Fatal(err)
	}
	if err := learning.SeedDemo(db, "blue", "light"); err != nil {
		t.Fatal(err)
	}
	return New(reg, persona.NewStore(), training.NewStore(), training.NewTraineeStore(), Options{
		Learning: db, Brain: brain.New(nil), UI: UIConfig{Theme: "blue", Mode: "light"},
	})
}

func openDB(t *testing.T, dir string) *learning.DB {
	t.Helper()
	db, err := learning.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	return db
}

// client is one browser: it keeps the session cookie between calls.
type client struct {
	t      *testing.T
	s      *Server
	cookie *http.Cookie
}

func (c *client) do(method, path string, body any, want int) map[string]any {
	c.t.Helper()
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	req := httptest.NewRequest(method, path, &buf)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.cookie != nil {
		req.AddCookie(c.cookie)
	}
	rec := httptest.NewRecorder()
	c.s.Handler().ServeHTTP(rec, req)
	for _, ck := range rec.Result().Cookies() {
		if ck.Name == sessionCookie {
			if ck.MaxAge < 0 {
				c.cookie = nil
			} else {
				c.cookie = ck
			}
		}
	}
	if rec.Code != want {
		c.t.Fatalf("%s %s: status %d, want %d: %s", method, path, rec.Code, want, rec.Body.String())
	}
	out := map[string]any{}
	if strings.HasPrefix(rec.Header().Get("Content-Type"), "application/json") {
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
	}
	return out
}

func (c *client) raw(path string) string {
	req := httptest.NewRequest("GET", path, nil)
	if c.cookie != nil {
		req.AddCookie(c.cookie)
	}
	rec := httptest.NewRecorder()
	c.s.Handler().ServeHTTP(rec, req)
	return rec.Body.String()
}

// setupAdmin runs first-time setup and returns the platform admin's client.
func setupAdmin(t *testing.T, s *Server) *client {
	admin := &client{t: t, s: s}
	me := admin.do("GET", "/v1/auth/me", nil, 401)
	if me["needs_setup"] != true {
		t.Fatal("fresh install should need setup")
	}
	admin.do("POST", "/v1/auth/setup", map[string]any{"name": "Root", "email": "root@example.com", "password": "short"}, 400)
	admin.do("POST", "/v1/auth/setup", map[string]any{"name": "Root", "email": "root@example.com", "password": "correct horse battery"}, 201)
	(&client{t: t, s: s}).do("POST", "/v1/auth/setup", map[string]any{"name": "X", "email": "x@example.com", "password": "another long one"}, 409)
	return admin
}

// invite creates a user in org and has them accept the invite.
func invite(t *testing.T, s *Server, admin *client, org, name, email, role string) *client {
	res := admin.do("POST", "/v1/orgs/"+org+"/users", map[string]any{"name": name, "email": email, "role": role}, 201)
	token := res["invite_token"].(string)
	u := &client{t: t, s: s}
	info := u.do("GET", "/v1/auth/invite/"+token, nil, 200)
	if info["email"] != email {
		t.Fatalf("invite email = %v", info["email"])
	}
	u.do("POST", "/v1/auth/invite/"+token, map[string]any{"password": "learner password 1"}, 200)
	u.do("POST", "/v1/auth/invite/"+token, map[string]any{"password": "learner password 1"}, 404)
	return u
}

func TestCorporateLearnerCompletesCourse(t *testing.T) {
	dir := t.TempDir()
	s := newTestServer(t, openDB(t, dir))
	admin := setupAdmin(t, s)
	pat := invite(t, s, admin, "demo", "Pat Kim", "pat@example.com", "learner")

	anon := &client{t: t, s: s}
	anon.do("GET", "/v1/orgs/demo/courses", nil, 401)

	cfg := pat.do("GET", "/v1/config", nil, 200)
	if cfg["ui"].(map[string]any)["theme"] != "blue" {
		t.Fatalf("default theme = %v", cfg["ui"])
	}

	courses := pat.do("GET", "/v1/orgs/demo/courses", nil, 200)["courses"].([]any)
	if len(courses) != 1 {
		t.Fatalf("want 1 published course, got %d", len(courses))
	}
	courseID := courses[0].(map[string]any)["id"].(string)

	pat.do("POST", "/v1/courses/"+courseID+"/enroll", map[string]any{"track": "corporate", "preview": true}, 403)
	enr := pat.do("POST", "/v1/courses/"+courseID+"/enroll", map[string]any{"track": "corporate"}, 201)
	if enr["learner"].(map[string]any)["email"] != "pat@example.com" {
		t.Fatalf("learner identity should come from the account: %v", enr["learner"])
	}
	id := enr["id"].(string)
	base := "/v1/enrollments/" + id

	// Another learner can't see or act on Pat's enrollment.
	sam := invite(t, s, admin, "demo", "Sam Ray", "sam@example.com", "learner")
	sam.do("GET", base, nil, 404)
	sam.do("POST", base+"/chapters/why-it-matters/complete", nil, 404)

	// Chapters unlock in order.
	pat.do("POST", base+"/chapters/calm-method/complete", nil, 409)
	pat.do("POST", base+"/chapters/why-it-matters/complete", nil, 200)
	pat.do("POST", base+"/chapters/calm-method/complete", nil, 200)

	weak := pat.do("POST", base+"/chapters/first-thirty-seconds/answer", map[string]any{"answer": "Tell them to calm down or else."}, 200)
	if weak["attempt"].(map[string]any)["passed"] == true {
		t.Fatal("weak answer should not pass")
	}
	if score := weak["attempt"].(map[string]any)["score"].(float64); score > 0 {
		t.Fatalf("telling someone to calm down should earn no credit, got %v", score)
	}
	good := pat.do("POST", base+"/chapters/first-thirty-seconds/answer", map[string]any{
		"answer": "I'd take a breath and keep a low voice. I'd say it sounds like you're frustrated nobody listened, then ask them to tell me what happened.",
	}, 200)
	if good["attempt"].(map[string]any)["passed"] != true {
		t.Fatalf("good answer should pass: %v", good["attempt"])
	}

	pat.do("POST", base+"/chapters/words-that-work/complete", nil, 200)

	// The law-enforcement role-play is not part of the corporate track.
	pat.do("POST", base+"/chapters/roleplay-call-for-service/roleplay/submit", map[string]any{
		"transcript": []map[string]string{{"role": "learner", "text": "hi"}},
	}, 409)

	transcript := []map[string]string{
		{"role": "character", "text": "I'm pretty fed up."},
		{"role": "learner", "text": "I hear you, and it sounds like you're frustrated and stretched thin. Tell me what's been happening with your workload."},
	}
	reply := pat.do("POST", base+"/chapters/roleplay-employee/roleplay/reply", map[string]any{"transcript": transcript}, 200)
	if reply["reply"] == "" {
		t.Fatal("expected a character reply")
	}
	transcript = append(transcript,
		map[string]string{"role": "character", "text": reply["reply"].(string)},
		map[string]string{"role": "learner", "text": "Let's look at options this week: we can rebalance two of your projects, and the next step is a growth plan conversation on Friday."},
	)
	rp := pat.do("POST", base+"/chapters/roleplay-employee/roleplay/submit", map[string]any{"transcript": transcript}, 200)
	if rp["attempt"].(map[string]any)["passed"] != true {
		t.Fatalf("role-play should pass: %v", rp["attempt"])
	}

	pat.do("GET", base+"/certificate", nil, 409)
	done := pat.do("POST", base+"/chapters/commitment/answer", map[string]any{
		"answer": "Center myself, acknowledge the emotion, listen with open questions, then move to options. I'll say \"help me understand\".",
	}, 200)
	e := done["enrollment"].(map[string]any)
	if e["status"] != learning.EnrollmentCompleted || e["certificate_id"] == "" {
		t.Fatalf("expected completion with certificate, got %v / %v", e["status"], e["certificate_id"])
	}
	pat.do("GET", base+"/certificate", nil, 200)

	ask := pat.do("POST", base+"/ask", map[string]any{"question": "What does the M in CALM stand for?"}, 200)
	if !strings.Contains(strings.ToLower(ask["answer"].(string)), "option") {
		t.Fatalf("answer should mention options: %v", ask["answer"])
	}

	mine := pat.do("GET", "/v1/me/enrollments", nil, 200)["enrollments"].([]any)
	if len(mine) != 1 {
		t.Fatalf("my enrollments = %d", len(mine))
	}

	// Reports: learners are blocked; managers can read but not edit.
	pat.do("GET", "/v1/orgs/demo/report", nil, 403)
	mgr := invite(t, s, admin, "demo", "Morgan Lee", "morgan@example.com", "manager")
	report := mgr.do("GET", "/v1/orgs/demo/report", nil, 200)
	if n := len(report["enrollments"].([]any)); n != 1 {
		t.Fatalf("report rows = %d", n)
	}
	if !strings.Contains(mgr.raw("/v1/orgs/demo/report.csv"), "pat@example.com") {
		t.Fatal("csv missing learner")
	}
	mgr.do("GET", base+"/certificate", nil, 200)
	mgr.do("POST", base+"/ask", map[string]any{"question": "hi"}, 404)
	mgr.do("PUT", "/v1/orgs/demo", map[string]any{"name": "Hacked"}, 403)
	mgr.do("GET", "/v1/orgs/demo/users", nil, 403)

	// Progress and accounts survive a restart; sessions too.
	s2 := newTestServer(t, openDB(t, dir))
	pat2 := &client{t: t, s: s2, cookie: pat.cookie}
	again := pat2.do("GET", base, nil, 200)
	if again["enrollment"].(map[string]any)["status"] != learning.EnrollmentCompleted {
		t.Fatal("enrollment not persisted")
	}

	pat.do("POST", "/v1/auth/logout", nil, 204)
	pat.do("GET", "/v1/me/enrollments", nil, 401)
	pat.do("POST", "/v1/auth/login", map[string]any{"email": "pat@example.com", "password": "wrong password!"}, 401)
	pat.do("POST", "/v1/auth/login", map[string]any{"email": "PAT@example.com", "password": "learner password 1"}, 200)
}

func TestOrgIsolationAndAdminWork(t *testing.T) {
	s := newTestServer(t, openDB(t, ""))
	root := setupAdmin(t, s)
	org := root.do("POST", "/v1/orgs", map[string]any{
		"name": "Riverside Police Department", "industry": "law_enforcement",
		"branding": map[string]any{"theme": "navy"},
	}, 201)
	orgID := org["id"].(string)
	if org["branding"].(map[string]any)["theme"] != "navy" {
		t.Fatalf("branding theme not kept: %v", org["branding"])
	}

	chief := invite(t, s, root, orgID, "Chief Ada", "ada@riverside.gov", "admin")
	chief.do("POST", "/v1/orgs", map[string]any{"name": "Another"}, 403)
	if orgs := chief.do("GET", "/v1/orgs", nil, 200)["orgs"].([]any); len(orgs) != 1 {
		t.Fatalf("org admins should only see their org, got %d", len(orgs))
	}
	chief.do("GET", "/v1/orgs/demo", nil, 404)
	chief.do("GET", "/v1/orgs/demo/courses", nil, 404)
	chief.do("POST", "/v1/orgs/demo/users", map[string]any{"name": "Spy", "email": "spy@x.com"}, 404)

	c := chief.do("POST", "/v1/orgs/"+orgID+"/courses", map[string]any{"template_id": "blank"}, 201)
	courseID := c["id"].(string)

	officer := invite(t, s, chief, orgID, "Officer Bo", "bo@riverside.gov", "learner")
	if len(officer.do("GET", "/v1/orgs/"+orgID+"/courses", nil, 200)["courses"].([]any)) != 0 {
		t.Fatal("draft course should not be listed for learners")
	}
	officer.do("GET", "/v1/courses/"+courseID, nil, 404)
	officer.do("PUT", "/v1/courses/"+courseID, c, 403)
	officer.do("POST", "/v1/courses/"+courseID+"/enroll", map[string]any{}, 400)

	// Preview runs are allowed for admins and kept out of reports.
	chief.do("POST", "/v1/courses/"+courseID+"/enroll", map[string]any{"preview": true}, 201)

	c["title"] = "Use of Force Reporting"
	c["status"] = learning.StatusPublished
	updated := chief.do("PUT", "/v1/courses/"+courseID, c, 200)
	if updated["version"].(float64) < 2 {
		t.Fatalf("version should bump, got %v", updated["version"])
	}
	if len(officer.do("GET", "/v1/orgs/"+orgID+"/courses", nil, 200)["courses"].([]any)) != 1 {
		t.Fatal("published course should be listed")
	}
	if rows := chief.do("GET", "/v1/orgs/"+orgID+"/report", nil, 200)["enrollments"].([]any); len(rows) != 0 {
		t.Fatalf("preview runs must not appear in reports, got %d", len(rows))
	}

	// Disabling an account signs it out.
	users := chief.do("GET", "/v1/orgs/"+orgID+"/users", nil, 200)["users"].([]any)
	var boID string
	for _, u := range users {
		if u.(map[string]any)["email"] == "bo@riverside.gov" {
			boID = u.(map[string]any)["id"].(string)
		}
	}
	chief.do("PUT", "/v1/users/"+boID, map[string]any{"disabled": true}, 200)
	officer.do("GET", "/v1/me/enrollments", nil, 401)
	officer.do("POST", "/v1/auth/login", map[string]any{"email": "bo@riverside.gov", "password": "learner password 1"}, 401)

	// Legacy avatar routes mint paid sessions, so they need a platform admin.
	chief.do("POST", "/v1/sessions", map[string]any{"provider": "native"}, 403)
	root.do("GET", "/v1/personas", nil, 200)
}

func TestCrossSiteWritesAreBlocked(t *testing.T) {
	s := newTestServer(t, openDB(t, ""))
	req := httptest.NewRequest("POST", "/v1/auth/login", strings.NewReader(`{}`))
	req.Host = "trainer.example.com"
	req.Header.Set("Origin", "https://evil.example.net")
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	if rec.Code != 403 {
		t.Fatalf("cross-origin POST status %d", rec.Code)
	}
	req = httptest.NewRequest("POST", "/v1/auth/login", strings.NewReader(`email=a`))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec = httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	if rec.Code != 415 {
		t.Fatalf("form POST status %d", rec.Code)
	}
}

func TestLoginRateLimit(t *testing.T) {
	s := newTestServer(t, openDB(t, ""))
	setupAdmin(t, s)
	c := &client{t: t, s: s}
	for i := 0; i < loginMaxFails; i++ {
		c.do("POST", "/v1/auth/login", map[string]any{"email": "root@example.com", "password": "nope nope nope"}, 401)
	}
	c.do("POST", "/v1/auth/login", map[string]any{"email": "root@example.com", "password": "correct horse battery"}, 429)
}
