package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/asharksfishbowl/AI-Avatar-Trainer/internal/brain"
	"github.com/asharksfishbowl/AI-Avatar-Trainer/internal/learning"
	"github.com/asharksfishbowl/AI-Avatar-Trainer/internal/providers"
)

// UIConfig is deployment-level defaults for the white-label UI.
type UIConfig struct {
	Theme string `json:"theme"`
	Mode  string `json:"mode"`
}

const lessonFinishedTool = "lesson_finished"

func (s *Server) registerLearning() {
	m := s.Mux
	m.HandleFunc("GET /v1/config", s.handleConfig)
	m.HandleFunc("GET /v1/live-connection", s.handleLiveConnection)
	m.HandleFunc("GET /v1/templates", s.handleTemplates)

	m.HandleFunc("GET /v1/orgs", s.handleListOrgs)
	m.HandleFunc("POST /v1/orgs", s.handleCreateOrg)
	m.HandleFunc("GET /v1/orgs/{org}", s.handleGetOrg)
	m.HandleFunc("PUT /v1/orgs/{org}", s.handleUpdateOrg)
	m.HandleFunc("GET /v1/orgs/{org}/courses", s.handleListCourses)
	m.HandleFunc("POST /v1/orgs/{org}/courses", s.handleCreateCourse)
	m.HandleFunc("GET /v1/orgs/{org}/enrollments", s.handleListEnrollments)
	m.HandleFunc("GET /v1/orgs/{org}/report", s.handleReport)
	m.HandleFunc("GET /v1/orgs/{org}/report.csv", s.handleReportCSV)

	m.HandleFunc("GET /v1/courses/{id}", s.handleGetCourse)
	m.HandleFunc("PUT /v1/courses/{id}", s.handleUpdateCourse)
	m.HandleFunc("DELETE /v1/courses/{id}", s.handleDeleteCourse)
	m.HandleFunc("POST /v1/courses/{id}/duplicate", s.handleDuplicateCourse)
	m.HandleFunc("POST /v1/courses/{id}/enroll", s.handleEnroll)

	m.HandleFunc("GET /v1/enrollments/{id}", s.handleGetEnrollment)
	m.HandleFunc("POST /v1/enrollments/{id}/open", s.handleOpenChapter)
	m.HandleFunc("POST /v1/enrollments/{id}/chapters/{cid}/complete", s.handleCompleteLesson)
	m.HandleFunc("POST /v1/enrollments/{id}/chapters/{cid}/answer", s.handleAnswer)
	m.HandleFunc("POST /v1/enrollments/{id}/chapters/{cid}/roleplay/reply", s.handleRoleplayReply)
	m.HandleFunc("POST /v1/enrollments/{id}/chapters/{cid}/roleplay/submit", s.handleRoleplaySubmit)
	m.HandleFunc("POST /v1/enrollments/{id}/ask", s.handleAsk)
	m.HandleFunc("POST /v1/enrollments/{id}/avatar", s.handleAvatarSession)
	m.HandleFunc("GET /v1/enrollments/{id}/certificate", s.handleCertificate)
}

func (s *Server) handleConfig(w http.ResponseWriter, r *http.Request) {
	_, hasNuance := s.Registry.Get(providers.ProviderNuance)
	out := map[string]any{
		"ui":         s.UI,
		"themes":     learning.Themes,
		"brain":      map[string]any{"name": s.Brain.Name(), "llm": s.Brain.HasLLM()},
		"avatar":     map[string]any{"nuance": hasNuance},
		"persistent": s.Learning.Persistent(),
		"storage":    s.Learning.Backend(),
	}
	if s.DemoAccounts {
		out["demo"] = map[string]any{"accounts": learning.DemoAccounts()}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleTemplates(w http.ResponseWriter, r *http.Request) {
	u, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	if u.Role != learning.RoleAdmin && u.Role != learning.RoleSuperadmin {
		writeErr(w, http.StatusForbidden, "you don't have permission to do that")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"templates": learning.Templates()})
}

// ---- Orgs ----

func (s *Server) handleListOrgs(w http.ResponseWriter, r *http.Request) {
	u, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	if u.Role == learning.RoleSuperadmin {
		writeJSON(w, http.StatusOK, map[string]any{"orgs": s.Learning.ListOrgs()})
		return
	}
	orgs := []*learning.Org{}
	if org, err := s.Learning.GetOrg(u.OrgID); err == nil {
		orgs = append(orgs, org)
	}
	writeJSON(w, http.StatusOK, map[string]any{"orgs": orgs})
}

func (s *Server) handleGetOrg(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireOrg(w, r, r.PathValue("org")); !ok {
		return
	}
	org, err := s.Learning.GetOrg(r.PathValue("org"))
	if err != nil {
		writeErr(w, http.StatusNotFound, "organization not found")
		return
	}
	writeJSON(w, http.StatusOK, org)
}

func (s *Server) handleCreateOrg(w http.ResponseWriter, r *http.Request) {
	u, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	if u.Role != learning.RoleSuperadmin {
		writeErr(w, http.StatusForbidden, "only platform administrators can create organizations")
		return
	}
	var org learning.Org
	if !decode(w, r, &org) {
		return
	}
	org.ID = ""
	org.Branding = learning.NormalizeBranding(org.Branding, org.Name, s.UI.Theme, s.UI.Mode)
	saved, err := s.Learning.SaveOrg(&org)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, saved)
}

func (s *Server) handleUpdateOrg(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("org")
	if _, ok := s.requireOrg(w, r, id, learning.RoleAdmin); !ok {
		return
	}
	if _, err := s.Learning.GetOrg(id); err != nil {
		writeErr(w, http.StatusNotFound, "organization not found")
		return
	}
	var org learning.Org
	if !decode(w, r, &org) {
		return
	}
	org.ID = id
	org.Branding = learning.NormalizeBranding(org.Branding, org.Name, s.UI.Theme, s.UI.Mode)
	saved, err := s.Learning.SaveOrg(&org)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

// ---- Courses ----

func (s *Server) handleListCourses(w http.ResponseWriter, r *http.Request) {
	orgID := r.PathValue("org")
	u, ok := s.requireOrg(w, r, orgID)
	if !ok {
		return
	}
	if _, err := s.Learning.GetOrg(orgID); err != nil {
		writeErr(w, http.StatusNotFound, "organization not found")
		return
	}
	all := r.URL.Query().Get("all") == "1" && hasOrgRole(u, orgID, learning.RoleAdmin)
	writeJSON(w, http.StatusOK, map[string]any{"courses": s.Learning.ListCourses(orgID, !all)})
}

func (s *Server) handleCreateCourse(w http.ResponseWriter, r *http.Request) {
	orgID := r.PathValue("org")
	if _, ok := s.requireOrg(w, r, orgID, learning.RoleAdmin); !ok {
		return
	}
	var body struct {
		TemplateID string `json:"template_id"`
		learning.Course
	}
	if !decode(w, r, &body) {
		return
	}
	course := &body.Course
	if body.TemplateID != "" {
		c, err := learning.CourseFromTemplate(body.TemplateID, orgID)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		course = c
	}
	course.ID = ""
	course.OrgID = orgID
	course.Version = 0
	saved, err := s.Learning.SaveCourse(course)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, saved)
}

func (s *Server) handleGetCourse(w http.ResponseWriter, r *http.Request) {
	c, err := s.Learning.GetCourse(r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, "course not found")
		return
	}
	u, ok := s.requireOrg(w, r, c.OrgID)
	if !ok {
		return
	}
	if c.Status != learning.StatusPublished && !hasOrgRole(u, c.OrgID, learning.RoleAdmin) {
		writeErr(w, http.StatusNotFound, "course not found")
		return
	}
	writeJSON(w, http.StatusOK, c)
}

func (s *Server) handleUpdateCourse(w http.ResponseWriter, r *http.Request) {
	prev, ok := s.adminCourse(w, r)
	if !ok {
		return
	}
	var c learning.Course
	if !decode(w, r, &c) {
		return
	}
	c.ID = prev.ID
	c.OrgID = prev.OrgID
	c.TemplateID = prev.TemplateID
	saved, err := s.Learning.SaveCourse(&c)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleDeleteCourse(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.adminCourse(w, r); !ok {
		return
	}
	if err := s.Learning.DeleteCourse(r.PathValue("id")); err != nil {
		writeErr(w, http.StatusNotFound, "course not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleDuplicateCourse(w http.ResponseWriter, r *http.Request) {
	c, ok := s.adminCourse(w, r)
	if !ok {
		return
	}
	c.ID = ""
	c.Version = 0
	c.Status = learning.StatusDraft
	c.Title = c.Title + " (copy)"
	saved, err := s.Learning.SaveCourse(c)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, saved)
}

// ---- Enrollments ----

func (s *Server) handleEnroll(w http.ResponseWriter, r *http.Request) {
	c, err := s.Learning.GetCourse(r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, "course not found")
		return
	}
	u, ok := s.requireOrg(w, r, c.OrgID)
	if !ok {
		return
	}
	var body struct {
		Track   string `json:"track"`
		Preview bool   `json:"preview"`
	}
	if !decode(w, r, &body) {
		return
	}
	isAdmin := hasOrgRole(u, c.OrgID, learning.RoleAdmin)
	if body.Preview && !isAdmin {
		writeErr(w, http.StatusForbidden, "only administrators can preview courses")
		return
	}
	if c.Status != learning.StatusPublished && !body.Preview {
		writeErr(w, http.StatusBadRequest, "this course is not published yet")
		return
	}
	e, err := s.Learning.Enroll(c, u, body.Track, body.Preview)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, e)
}

func (s *Server) handleListEnrollments(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireOrg(w, r, r.PathValue("org"), learning.RoleAdmin, learning.RoleManager); !ok {
		return
	}
	q := r.URL.Query()
	writeJSON(w, http.StatusOK, map[string]any{
		"enrollments": s.Learning.ListEnrollments(r.PathValue("org"), q.Get("course_id"), q.Get("email")),
	})
}

func (s *Server) handleGetEnrollment(w http.ResponseWriter, r *http.Request) {
	e, c, ok := s.loadEnrollment(w, r, false)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"enrollment": e, "course": c})
}

func (s *Server) handleOpenChapter(w http.ResponseWriter, r *http.Request) {
	e, c, ok := s.loadEnrollment(w, r, true)
	if !ok {
		return
	}
	var body struct {
		ChapterID string `json:"chapter_id"`
	}
	if !decode(w, r, &body) {
		return
	}
	updated, err := s.Learning.OpenChapter(c, e.ID, body.ChapterID)
	if err != nil {
		writeErr(w, http.StatusConflict, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"enrollment": updated})
}

func (s *Server) handleCompleteLesson(w http.ResponseWriter, r *http.Request) {
	e, c, ok := s.loadEnrollment(w, r, true)
	if !ok {
		return
	}
	updated, err := s.Learning.CompleteLesson(c, e.ID, r.PathValue("cid"))
	if err != nil {
		writeErr(w, statusFor(err), err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"enrollment": updated})
}

func (s *Server) handleAnswer(w http.ResponseWriter, r *http.Request) {
	e, c, ok := s.loadEnrollment(w, r, true)
	if !ok {
		return
	}
	ch, ok := c.Chapter(r.PathValue("cid"))
	if !ok || ch.Kind != learning.KindCheckpoint {
		writeErr(w, http.StatusNotFound, "checkpoint not found")
		return
	}
	var body struct {
		Answer string `json:"answer"`
		Mode   string `json:"mode"`
	}
	if !decode(w, r, &body) {
		return
	}
	body.Answer = strings.TrimSpace(body.Answer)
	if body.Answer == "" {
		writeErr(w, http.StatusBadRequest, "write or say your answer first")
		return
	}
	g := s.Brain.GradeCheckpoint(r.Context(), c, ch, body.Answer)
	updated, attempt, err := s.Learning.RecordAttempt(c, e.ID, ch.ID, learning.Attempt{
		Answer: body.Answer, Mode: firstOr(body.Mode, "text"),
		Score: g.Score, Feedback: g.Feedback, Criteria: g.Criteria, Grader: g.Grader,
	})
	if err != nil {
		writeErr(w, statusFor(err), err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"enrollment": updated, "attempt": attempt, "pass_mark": ch.PassMark(c)})
}

func (s *Server) handleRoleplayReply(w http.ResponseWriter, r *http.Request) {
	_, c, ok := s.loadEnrollment(w, r, true)
	if !ok {
		return
	}
	ch, ok := c.Chapter(r.PathValue("cid"))
	if !ok || ch.Kind != learning.KindRoleplay {
		writeErr(w, http.StatusNotFound, "role-play not found")
		return
	}
	var body struct {
		Transcript []learning.Turn `json:"transcript"`
	}
	if !decode(w, r, &body) {
		return
	}
	reply, done := s.Brain.Reply(r.Context(), c, ch, trimTurns(body.Transcript, 40))
	writeJSON(w, http.StatusOK, map[string]any{"reply": reply, "done": done, "engine": s.Brain.Name()})
}

func (s *Server) handleRoleplaySubmit(w http.ResponseWriter, r *http.Request) {
	e, c, ok := s.loadEnrollment(w, r, true)
	if !ok {
		return
	}
	ch, ok := c.Chapter(r.PathValue("cid"))
	if !ok || ch.Kind != learning.KindRoleplay {
		writeErr(w, http.StatusNotFound, "role-play not found")
		return
	}
	var body struct {
		Transcript []learning.Turn `json:"transcript"`
		Mode       string          `json:"mode"`
	}
	if !decode(w, r, &body) {
		return
	}
	transcript := trimTurns(body.Transcript, 80)
	learnerSaid := false
	for _, t := range transcript {
		if t.Role == "learner" && strings.TrimSpace(t.Text) != "" {
			learnerSaid = true
			break
		}
	}
	if !learnerSaid {
		writeErr(w, http.StatusBadRequest, "nothing you said was captured — talk with the character, then submit")
		return
	}
	g := s.Brain.GradeRoleplay(r.Context(), c, ch, transcript)
	updated, attempt, err := s.Learning.RecordAttempt(c, e.ID, ch.ID, learning.Attempt{
		Transcript: transcript, Mode: firstOr(body.Mode, "text"),
		Score: g.Score, Feedback: g.Feedback, Criteria: g.Criteria, Grader: g.Grader,
	})
	if err != nil {
		writeErr(w, statusFor(err), err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"enrollment": updated, "attempt": attempt, "pass_mark": ch.PassMark(c)})
}

func (s *Server) handleAsk(w http.ResponseWriter, r *http.Request) {
	e, c, ok := s.loadEnrollment(w, r, true)
	if !ok {
		return
	}
	var body struct {
		ChapterID string          `json:"chapter_id"`
		Question  string          `json:"question"`
		History   []learning.Turn `json:"history"`
	}
	if !decode(w, r, &body) {
		return
	}
	body.Question = strings.TrimSpace(body.Question)
	if body.Question == "" {
		writeErr(w, http.StatusBadRequest, "ask a question first")
		return
	}
	ch, ok := c.Chapter(firstOr(body.ChapterID, e.Current))
	if !ok {
		ch = learning.Chapter{Title: c.Title}
	}
	answer, engine := s.Brain.Answer(r.Context(), c, ch, trimTurns(body.History, 12), body.Question)
	s.Learning.Note(e.ID, "question", ch.ID, truncate(body.Question, 200))
	writeJSON(w, http.StatusOK, map[string]any{"answer": answer, "engine": engine})
}

// handleAvatarSession mints a live Nuance session for the instructor (teaching
// lessons) or a role-play character. Prompts are the same for every learner;
// per-learner context goes in the returned opening instructions instead, so
// Nuance's prompt review only runs once per course/chapter.
func (s *Server) handleAvatarSession(w http.ResponseWriter, r *http.Request) {
	e, c, ok := s.loadEnrollment(w, r, true)
	if !ok {
		return
	}
	var body struct {
		Mode      string `json:"mode"` // instructor | roleplay
		ChapterID string `json:"chapter_id"`
	}
	if !decode(w, r, &body) {
		return
	}
	if _, ok := s.Registry.Get(providers.ProviderNuance); !ok {
		writeErr(w, http.StatusServiceUnavailable, "live video avatar is not configured (set NUANCE_API_KEY)")
		return
	}
	persona := providers.PersonaSpec{ID: "course-" + c.ID}
	var opening string
	switch body.Mode {
	case "roleplay":
		ch, ok := c.Chapter(body.ChapterID)
		if !ok || ch.Kind != learning.KindRoleplay {
			writeErr(w, http.StatusNotFound, "role-play not found")
			return
		}
		persona.ID += "-" + ch.ID
		persona.DisplayName = ch.Character.Name
		persona.NuancePersonaID = ch.Character.NuancePersonaID
		persona.SystemPrompt = brain.RoleplayPrompt(ch)
		opening = "Begin the role-play now. Say your opening line in character: \"" + ch.Character.Opening + "\""
	default:
		body.Mode = "instructor"
		persona.DisplayName = c.Instructor.Name
		persona.NuancePersonaID = c.Instructor.NuancePersonaID
		persona.SystemPrompt = instructorPrompt(c)
		persona.Tools = []providers.ToolDef{{
			Name:        lessonFinishedTool,
			Description: "Call this once you have finished teaching the current chapter and answered the learner's questions about it, so the course can move to the next chapter.",
			Parameters: map[string]any{
				"type":       "object",
				"properties": map[string]any{"summary": map[string]any{"type": "string", "description": "One sentence on what was covered."}},
			},
		}}
		learner := strings.Fields(e.Learner.Name)
		first := "there"
		if len(learner) > 0 {
			first = learner[0]
		}
		opening = fmt.Sprintf("The learner's first name is %s. Greet them by name in one sentence, then start teaching.", first)
	}
	ticket, err := s.Registry.MintSession(r.Context(), providers.SessionRequest{
		EndUserID:    e.ID,
		Persona:      persona,
		Provider:     string(providers.ProviderNuance),
		RenderTarget: "web_video",
	})
	if err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	s.Learning.Note(e.ID, "live_avatar_started", body.ChapterID, body.Mode)
	writeJSON(w, http.StatusCreated, map[string]any{"ticket": ticket, "mode": body.Mode, "opening": opening, "lesson_tool": lessonFinishedTool})
}

func (s *Server) handleCertificate(w http.ResponseWriter, r *http.Request) {
	e, c, ok := s.loadEnrollment(w, r, false)
	if !ok {
		return
	}
	if e.Status != learning.EnrollmentCompleted {
		writeErr(w, http.StatusConflict, "the course is not complete yet")
		return
	}
	org, _ := s.Learning.GetOrg(e.OrgID)
	writeJSON(w, http.StatusOK, map[string]any{"enrollment": e, "course": c, "org": org})
}

// ---- Reports ----

func (s *Server) handleReport(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireOrg(w, r, r.PathValue("org"), learning.RoleAdmin, learning.RoleManager); !ok {
		return
	}
	writeJSON(w, http.StatusOK, s.Learning.BuildReport(r.PathValue("org")))
}

func (s *Server) handleReportCSV(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireOrg(w, r, r.PathValue("org"), learning.RoleAdmin, learning.RoleManager); !ok {
		return
	}
	orgID := r.PathValue("org")
	w.Header().Set("Content-Type", "text/csv")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", orgID+"-completions.csv"))
	_ = s.Learning.BuildReport(orgID).WriteCSV(w)
}

// ---- helpers ----

// adminCourse loads a course the caller administers.
func (s *Server) adminCourse(w http.ResponseWriter, r *http.Request) (*learning.Course, bool) {
	c, err := s.Learning.GetCourse(r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, "course not found")
		return nil, false
	}
	if _, ok := s.requireOrg(w, r, c.OrgID, learning.RoleAdmin); !ok {
		return nil, false
	}
	return c, true
}

// loadEnrollment returns an enrollment the caller may use. Only the learner
// may act on it (write); admins and managers in the org may view it.
func (s *Server) loadEnrollment(w http.ResponseWriter, r *http.Request, write bool) (*learning.Enrollment, *learning.Course, bool) {
	u, ok := s.requireUser(w, r)
	if !ok {
		return nil, nil, false
	}
	e, err := s.Learning.GetEnrollment(r.PathValue("id"))
	if err != nil || !(e.UserID == u.ID || (!write && hasOrgRole(u, e.OrgID, learning.RoleAdmin, learning.RoleManager))) {
		writeErr(w, http.StatusNotFound, "enrollment not found")
		return nil, nil, false
	}
	c, err := s.Learning.GetCourse(e.CourseID)
	if err != nil {
		writeErr(w, http.StatusNotFound, "this course was removed")
		return nil, nil, false
	}
	return e, c, true
}

func instructorPrompt(c *learning.Course) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "You are %s, %s. You are teaching an on-demand training course called %q to one learner at a time, live on video.\n", c.Instructor.Name, c.Instructor.Title, c.Title)
	if c.Instructor.Style != "" {
		sb.WriteString("Your style: " + c.Instructor.Style + "\n")
	}
	sb.WriteString(`How the class works:
- The page tells you which chapter to teach next. Teach it conversationally in your own words, in short spoken sentences, covering every key point.
- After teaching, check in briefly ("Any questions before we move on?").
- The learner can interrupt at any time. Answer questions using only the course material below, then return to the lesson.
- When the chapter is covered and questions are answered, call the lesson_finished tool. Never skip ahead on your own.
- If the page says the learner is doing a checkpoint or exercise, stay quiet unless they speak to you, and never give them the answer.
- If something isn't covered by the material, say so and suggest they check with their supervisor or their organization's policy.
- Never give legal, medical or tactical advice beyond the material.

Course material:
`)
	for _, k := range c.Knowledge {
		sb.WriteString("- " + k + "\n")
	}
	sb.WriteString("\nChapters:\n")
	for i, ch := range c.Chapters {
		fmt.Fprintf(&sb, "%d. %s (%s)\n", i+1, ch.Title, ch.Kind)
	}
	return sb.String()
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 2<<20)
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON body")
		return false
	}
	return true
}

func statusFor(err error) int {
	if errors.Is(err, learning.ErrNotFound) {
		return http.StatusNotFound
	}
	return http.StatusConflict
}

func trimTurns(in []learning.Turn, max int) []learning.Turn {
	out := make([]learning.Turn, 0, len(in))
	for _, t := range in {
		t.Text = truncate(strings.TrimSpace(t.Text), 2000)
		if t.Text == "" {
			continue
		}
		if t.Role != "learner" && t.Role != "character" && t.Role != "instructor" {
			continue
		}
		out = append(out, t)
	}
	if len(out) > max {
		out = out[len(out)-max:]
	}
	return out
}

func truncate(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n]) + "…"
}

func firstOr(v, fallback string) string {
	if strings.TrimSpace(v) != "" {
		return v
	}
	return fallback
}
