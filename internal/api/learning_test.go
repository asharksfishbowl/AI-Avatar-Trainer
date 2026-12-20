package api

import (
	"bytes"
	"encoding/json"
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

func newTestServer(t *testing.T, dir string) *Server {
	t.Helper()
	reg, err := providers.NewRegistry(providers.ProviderNative, native.New(native.Config{}))
	if err != nil {
		t.Fatal(err)
	}
	db, err := learning.Open(dir)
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

func call(t *testing.T, s *Server, method, path string, body any, wantStatus int) map[string]any {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	rec := httptest.NewRecorder()
	s.Mux.ServeHTTP(rec, httptest.NewRequest(method, path, &buf))
	if rec.Code != wantStatus {
		t.Fatalf("%s %s: status %d, want %d: %s", method, path, rec.Code, wantStatus, rec.Body.String())
	}
	out := map[string]any{}
	if strings.HasPrefix(rec.Header().Get("Content-Type"), "application/json") {
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
	}
	return out
}

func TestCorporateLearnerCompletesCourse(t *testing.T) {
	dir := t.TempDir()
	s := newTestServer(t, dir)

	cfg := call(t, s, "GET", "/v1/config", nil, 200)
	if cfg["ui"].(map[string]any)["theme"] != "blue" {
		t.Fatalf("default theme = %v", cfg["ui"])
	}

	courses := call(t, s, "GET", "/v1/orgs/demo/courses", nil, 200)["courses"].([]any)
	if len(courses) != 1 {
		t.Fatalf("want 1 published course, got %d", len(courses))
	}
	courseID := courses[0].(map[string]any)["id"].(string)

	call(t, s, "POST", "/v1/courses/"+courseID+"/enroll", map[string]any{"learner": map[string]any{"name": "Pat"}}, 400)
	enr := call(t, s, "POST", "/v1/courses/"+courseID+"/enroll", map[string]any{
		"learner": map[string]any{"name": "Pat Kim", "email": "pat@example.com"},
		"track":   "corporate",
	}, 201)
	id := enr["id"].(string)
	base := "/v1/enrollments/" + id

	// Chapters unlock in order.
	call(t, s, "POST", base+"/chapters/calm-method/complete", nil, 409)
	call(t, s, "POST", base+"/chapters/why-it-matters/complete", nil, 200)
	call(t, s, "POST", base+"/chapters/calm-method/complete", nil, 200)

	weak := call(t, s, "POST", base+"/chapters/first-thirty-seconds/answer", map[string]any{"answer": "Tell them to calm down or else."}, 200)
	if weak["attempt"].(map[string]any)["passed"] == true {
		t.Fatal("weak answer should not pass")
	}
	if score := weak["attempt"].(map[string]any)["score"].(float64); score > 0 {
		t.Fatalf("telling someone to calm down should earn no credit, got %v", score)
	}
	good := call(t, s, "POST", base+"/chapters/first-thirty-seconds/answer", map[string]any{
		"answer": "I'd take a breath and keep a low voice. I'd say it sounds like you're frustrated nobody listened, then ask them to tell me what happened.",
	}, 200)
	if good["attempt"].(map[string]any)["passed"] != true {
		t.Fatalf("good answer should pass: %v", good["attempt"])
	}

	call(t, s, "POST", base+"/chapters/words-that-work/complete", nil, 200)

	// The law-enforcement role-play is not part of the corporate track.
	call(t, s, "POST", base+"/chapters/roleplay-call-for-service/roleplay/submit", map[string]any{
		"transcript": []map[string]string{{"role": "learner", "text": "hi"}},
	}, 409)

	transcript := []map[string]string{
		{"role": "character", "text": "I'm pretty fed up."},
		{"role": "learner", "text": "I hear you, and it sounds like you're frustrated and stretched thin. Tell me what's been happening with your workload."},
	}
	reply := call(t, s, "POST", base+"/chapters/roleplay-employee/roleplay/reply", map[string]any{"transcript": transcript}, 200)
	if reply["reply"] == "" {
		t.Fatal("expected a character reply")
	}
	transcript = append(transcript,
		map[string]string{"role": "character", "text": reply["reply"].(string)},
		map[string]string{"role": "learner", "text": "Let's look at options this week: we can rebalance two of your projects, and the next step is a growth plan conversation on Friday."},
	)
	rp := call(t, s, "POST", base+"/chapters/roleplay-employee/roleplay/submit", map[string]any{"transcript": transcript}, 200)
	if rp["attempt"].(map[string]any)["passed"] != true {
		t.Fatalf("role-play should pass: %v", rp["attempt"])
	}

	call(t, s, "GET", base+"/certificate", nil, 409)
	done := call(t, s, "POST", base+"/chapters/commitment/answer", map[string]any{
		"answer": "Center myself, acknowledge the emotion, listen with open questions, then move to options. I'll say \"help me understand\".",
	}, 200)
	e := done["enrollment"].(map[string]any)
	if e["status"] != learning.EnrollmentCompleted || e["certificate_id"] == "" {
		t.Fatalf("expected completion with certificate, got %v / %v", e["status"], e["certificate_id"])
	}
	call(t, s, "GET", base+"/certificate", nil, 200)

	ask := call(t, s, "POST", base+"/ask", map[string]any{"question": "What does the M in CALM stand for?"}, 200)
	if !strings.Contains(strings.ToLower(ask["answer"].(string)), "option") {
		t.Fatalf("answer should mention options: %v", ask["answer"])
	}

	report := call(t, s, "GET", "/v1/orgs/demo/report", nil, 200)
	if n := len(report["enrollments"].([]any)); n != 1 {
		t.Fatalf("report rows = %d", n)
	}
	rec := httptest.NewRecorder()
	s.Mux.ServeHTTP(rec, httptest.NewRequest("GET", "/v1/orgs/demo/report.csv", nil))
	if !strings.Contains(rec.Body.String(), "pat@example.com") {
		t.Fatalf("csv missing learner: %s", rec.Body.String())
	}

	// Progress survives a restart.
	s2 := newTestServer(t, dir)
	again := call(t, s2, "GET", base, nil, 200)
	if again["enrollment"].(map[string]any)["status"] != learning.EnrollmentCompleted {
		t.Fatal("enrollment not persisted")
	}
}

func TestOrgCanBuildAndPublishCourse(t *testing.T) {
	s := newTestServer(t, "")
	org := call(t, s, "POST", "/v1/orgs", map[string]any{
		"name": "Riverside Police Department", "industry": "law_enforcement",
		"branding": map[string]any{"theme": "navy"},
	}, 201)
	orgID := org["id"].(string)
	if org["branding"].(map[string]any)["theme"] != "navy" {
		t.Fatalf("branding theme not kept: %v", org["branding"])
	}

	c := call(t, s, "POST", "/v1/orgs/"+orgID+"/courses", map[string]any{"template_id": "blank"}, 201)
	courseID := c["id"].(string)
	if len(call(t, s, "GET", "/v1/orgs/"+orgID+"/courses", nil, 200)["courses"].([]any)) != 0 {
		t.Fatal("draft course should not be listed for learners")
	}
	call(t, s, "POST", "/v1/courses/"+courseID+"/enroll", map[string]any{
		"learner": map[string]any{"name": "A B", "email": "a@b.co"},
	}, 400)

	c["title"] = "Use of Force Reporting"
	c["status"] = learning.StatusPublished
	updated := call(t, s, "PUT", "/v1/courses/"+courseID, c, 200)
	if updated["version"].(float64) < 2 {
		t.Fatalf("version should bump, got %v", updated["version"])
	}
	if len(call(t, s, "GET", "/v1/orgs/"+orgID+"/courses", nil, 200)["courses"].([]any)) != 1 {
		t.Fatal("published course should be listed")
	}
	if len(call(t, s, "GET", "/v1/orgs/demo/courses?all=1", nil, 200)["courses"].([]any)) != 1 {
		t.Fatal("organizations must not see each other's courses")
	}
	call(t, s, "POST", "/v1/enrollments/x/avatar", map[string]any{"mode": "instructor"}, 404)
}
