// Package learning is the on-demand training platform: organizations with
// their own branding, courses built from lesson / checkpoint / role-play
// chapters, and learner enrollments with an auditable completion record.
//
// It is provider-agnostic. Avatars (Nuance Live, native, MetaHuman renders)
// and the grading brain plug in from the API layer.
package learning

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"regexp"
	"strings"
	"time"
)

// Chapter kinds.
const (
	KindLesson     = "lesson"
	KindCheckpoint = "checkpoint"
	KindRoleplay   = "roleplay"
)

// Course statuses.
const (
	StatusDraft     = "draft"
	StatusPublished = "published"
)

// Org is one customer: a police department, a law firm, a company.
type Org struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Industry  string    `json:"industry"` // law_enforcement | legal | corporate | healthcare | other
	Branding  Branding  `json:"branding"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Branding drives the white-label theme of the learner and admin UI.
type Branding struct {
	ProductName         string `json:"product_name"`                    // e.g. "Metro PD Academy"
	LogoURL             string `json:"logo_url,omitempty"`              // shown in the header and on certificates
	Theme               string `json:"theme"`                           // preset: blue | navy | teal | emerald | crimson | violet | amber | slate
	Accent              string `json:"accent,omitempty"`                // optional #rrggbb override of the preset accent
	Background          string `json:"background,omitempty"`            // optional #rrggbb page background
	AvatarBackground    string `json:"avatar_background,omitempty"`     // optional #rrggbb player frame background
	AvatarBackgroundURL string `json:"avatar_background_url,omitempty"` // optional image behind the player frame
	Mode                string `json:"mode"`                            // light | dark
	CertificateSigner   string `json:"certificate_signer"`              // name/title printed on certificates
	SupportEmail        string `json:"support_email,omitempty"`
}

// Course is a self-paced class made of chapters.
type Course struct {
	ID               string     `json:"id"`
	OrgID            string     `json:"org_id"`
	TemplateID       string     `json:"template_id,omitempty"`
	Title            string     `json:"title"`
	Subtitle         string     `json:"subtitle,omitempty"`
	Description      string     `json:"description,omitempty"`
	Category         string     `json:"category,omitempty"`
	EstimatedMinutes int        `json:"estimated_minutes,omitempty"`
	CreditHours      float64    `json:"credit_hours,omitempty"`
	CreditType       string     `json:"credit_type,omitempty"` // POST, CLE, CPE, HR…
	PassingScore     int        `json:"passing_score"`
	Status           string     `json:"status"`
	Instructor       Instructor `json:"instructor"`
	// Knowledge is the only material the AI instructor may answer from.
	Knowledge []string  `json:"knowledge,omitempty"`
	Tracks    []Track   `json:"tracks,omitempty"`
	Chapters  []Chapter `json:"chapters"`
	Version   int       `json:"version"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Instructor is the avatar that teaches the course.
type Instructor struct {
	Name            string `json:"name"`
	Title           string `json:"title,omitempty"`
	Style           string `json:"style,omitempty"` // how it speaks
	NuancePersonaID string `json:"nuance_persona_id,omitempty"`
}

// Track tailors one course to an audience (e.g. police vs law firm vs corporate).
type Track struct {
	ID          string `json:"id"`
	Label       string `json:"label"`
	Description string `json:"description,omitempty"`
}

// Chapter is one beat of the course. Fields used depend on Kind.
type Chapter struct {
	ID     string   `json:"id"`
	Title  string   `json:"title"`
	Kind   string   `json:"kind"`
	Tracks []string `json:"tracks,omitempty"` // empty = every track

	// Lesson: a recorded video (e.g. a MetaHuman render) or narrated slides.
	VideoURL  string   `json:"video_url,omitempty"`
	Narration string   `json:"narration,omitempty"`
	KeyPoints []string `json:"key_points,omitempty"`

	// Checkpoint: one question graded against a rubric.
	Question    string `json:"question,omitempty"`
	IdealAnswer string `json:"ideal_answer,omitempty"`

	// Role-play: the learner practices with an AI character.
	Scenario    string    `json:"scenario,omitempty"`
	LearnerRole string    `json:"learner_role,omitempty"`
	Character   Character `json:"character,omitempty"`
	Objectives  []string  `json:"objectives,omitempty"`

	// Checkpoint + role-play grading.
	Rubric       []Criterion `json:"rubric,omitempty"`
	PassingScore int         `json:"passing_score,omitempty"`
}

// Character is who the AI plays in a role-play.
type Character struct {
	Name            string `json:"name,omitempty"`
	Role            string `json:"role,omitempty"`
	Persona         string `json:"persona,omitempty"` // personality, mood, what they want
	Opening         string `json:"opening,omitempty"` // first line
	NuancePersonaID string `json:"nuance_persona_id,omitempty"`
	// Lines script the offline practice mode when no LLM is configured,
	// from most upset to calmer.
	Lines []string `json:"lines,omitempty"`
}

// Criterion is one thing a good answer or role-play must do.
type Criterion struct {
	ID          string   `json:"id"`
	Label       string   `json:"label"`
	Description string   `json:"description,omitempty"`
	Keywords    []string `json:"keywords,omitempty"` // offline grader signals
	Avoid       bool     `json:"avoid,omitempty"`    // true = must NOT do this
	Weight      int      `json:"weight,omitempty"`
}

// Learner identifies the person taking a course.
type Learner struct {
	Name       string `json:"name"`
	Email      string `json:"email"`
	EmployeeID string `json:"employee_id,omitempty"` // badge / bar / employee number
}

// Enrollment is one learner's run through one course version.
type Enrollment struct {
	ID            string                      `json:"id"`
	OrgID         string                      `json:"org_id"`
	CourseID      string                      `json:"course_id"`
	CourseTitle   string                      `json:"course_title"`
	CourseVersion int                         `json:"course_version"`
	UserID        string                      `json:"user_id,omitempty"`
	Learner       Learner                     `json:"learner"`
	Preview       bool                        `json:"preview,omitempty"` // admin test run; excluded from reports
	Track         string                      `json:"track,omitempty"`
	Status        string                      `json:"status"` // in_progress | completed
	Current       string                      `json:"current_chapter_id"`
	Progress      map[string]*ChapterProgress `json:"progress"`
	Score         int                         `json:"score"`
	CertificateID string                      `json:"certificate_id,omitempty"`
	StartedAt     time.Time                   `json:"started_at"`
	UpdatedAt     time.Time                   `json:"updated_at"`
	CompletedAt   *time.Time                  `json:"completed_at,omitempty"`
	Events        []Event                     `json:"events"`
}

// ChapterProgress tracks one chapter inside an enrollment.
type ChapterProgress struct {
	Status      string     `json:"status"` // not_started | in_progress | completed | passed | needs_retry
	BestScore   int        `json:"best_score"`
	Attempts    []Attempt  `json:"attempts,omitempty"`
	CompletedAt *time.Time `json:"completed_at,omitempty"`
}

// Attempt is a graded checkpoint answer or role-play.
type Attempt struct {
	At         time.Time         `json:"at"`
	Answer     string            `json:"answer,omitempty"`
	Transcript []Turn            `json:"transcript,omitempty"`
	Mode       string            `json:"mode,omitempty"` // text | voice | live_avatar
	Score      int               `json:"score"`
	Passed     bool              `json:"passed"`
	Feedback   string            `json:"feedback"`
	Criteria   []CriterionResult `json:"criteria,omitempty"`
	Grader     string            `json:"grader"`
}

// Turn is one line in a role-play or Q&A transcript.
type Turn struct {
	Role string `json:"role"` // learner | character | instructor
	Text string `json:"text"`
}

// CriterionResult is the grade for one rubric item.
type CriterionResult struct {
	ID       string `json:"id"`
	Label    string `json:"label"`
	Met      bool   `json:"met"`
	Evidence string `json:"evidence,omitempty"`
}

// Event is an audit-trail entry on an enrollment.
type Event struct {
	At        time.Time `json:"at"`
	Type      string    `json:"type"`
	ChapterID string    `json:"chapter_id,omitempty"`
	Detail    string    `json:"detail,omitempty"`
}

// VisibleChapters returns the chapters a learner on track sees, in order.
func (c *Course) VisibleChapters(track string) []Chapter {
	out := make([]Chapter, 0, len(c.Chapters))
	for _, ch := range c.Chapters {
		if len(ch.Tracks) == 0 || track == "" || contains(ch.Tracks, track) {
			out = append(out, ch)
		}
	}
	return out
}

// Chapter finds a chapter by id.
func (c *Course) Chapter(id string) (Chapter, bool) {
	for _, ch := range c.Chapters {
		if ch.ID == id {
			return ch, true
		}
	}
	return Chapter{}, false
}

// HasTrack reports whether the course defines track id.
func (c *Course) HasTrack(id string) bool {
	for _, t := range c.Tracks {
		if t.ID == id {
			return true
		}
	}
	return false
}

// Graded reports whether the chapter produces a score.
func (ch Chapter) Graded() bool {
	return ch.Kind == KindCheckpoint || ch.Kind == KindRoleplay
}

// PassMark is the chapter's passing score, falling back to the course's.
func (ch Chapter) PassMark(course *Course) int {
	if ch.PassingScore > 0 {
		return ch.PassingScore
	}
	if course != nil && course.PassingScore > 0 {
		return course.PassingScore
	}
	return 70
}

var slugRe = regexp.MustCompile(`[^a-z0-9]+`)

// Slug makes a readable id fragment.
func Slug(s string) string {
	s = slugRe.ReplaceAllString(strings.ToLower(strings.TrimSpace(s)), "-")
	s = strings.Trim(s, "-")
	if len(s) > 40 {
		s = strings.Trim(s[:40], "-")
	}
	return s
}

// NewID returns prefix + random hex.
func NewID(prefix string) string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	return prefix + hex.EncodeToString(b[:])
}

// Normalize trims fields, fills ids/defaults, and validates a course.
func (c *Course) Normalize() error {
	c.Title = strings.TrimSpace(c.Title)
	if c.Title == "" {
		return fmt.Errorf("course title is required")
	}
	if c.Status != StatusPublished {
		c.Status = StatusDraft
	}
	if c.PassingScore <= 0 || c.PassingScore > 100 {
		c.PassingScore = 70
	}
	if strings.TrimSpace(c.Instructor.Name) == "" {
		c.Instructor.Name = "Your instructor"
	}
	if c.Instructor.NuancePersonaID == "" {
		c.Instructor.NuancePersonaID = "mira"
	}
	c.Knowledge = cleanLines(c.Knowledge)
	seenTrack := map[string]bool{}
	tracks := c.Tracks[:0]
	for _, t := range c.Tracks {
		t.Label = strings.TrimSpace(t.Label)
		if t.ID == "" {
			t.ID = Slug(t.Label)
		}
		if t.ID == "" || seenTrack[t.ID] {
			continue
		}
		seenTrack[t.ID] = true
		tracks = append(tracks, t)
	}
	c.Tracks = tracks

	seen := map[string]bool{}
	for i := range c.Chapters {
		ch := &c.Chapters[i]
		ch.Title = strings.TrimSpace(ch.Title)
		if ch.Title == "" {
			return fmt.Errorf("chapter %d needs a title", i+1)
		}
		switch ch.Kind {
		case KindLesson, KindCheckpoint, KindRoleplay:
		default:
			return fmt.Errorf("chapter %q: kind must be lesson, checkpoint or roleplay", ch.Title)
		}
		if ch.ID == "" {
			ch.ID = Slug(ch.Title)
		}
		if ch.ID == "" || seen[ch.ID] {
			ch.ID = fmt.Sprintf("%s-%d", firstNonEmpty(ch.ID, "chapter"), i+1)
		}
		seen[ch.ID] = true
		ch.KeyPoints = cleanLines(ch.KeyPoints)
		ch.Objectives = cleanLines(ch.Objectives)
		ch.Character.Lines = cleanLines(ch.Character.Lines)
		valid := ch.Tracks[:0]
		for _, t := range ch.Tracks {
			if seenTrack[t] {
				valid = append(valid, t)
			}
		}
		ch.Tracks = valid
		// Drafts may be saved half-written; content is enforced on publish.
		publishing := c.Status == StatusPublished
		switch ch.Kind {
		case KindLesson:
			if publishing && strings.TrimSpace(ch.Narration) == "" && strings.TrimSpace(ch.VideoURL) == "" {
				return fmt.Errorf("lesson %q needs narration or a video URL before publishing", ch.Title)
			}
		case KindCheckpoint:
			if publishing && strings.TrimSpace(ch.Question) == "" {
				return fmt.Errorf("checkpoint %q needs a question before publishing", ch.Title)
			}
		case KindRoleplay:
			if publishing && strings.TrimSpace(ch.Scenario) == "" {
				return fmt.Errorf("role-play %q needs a scenario before publishing", ch.Title)
			}
			if strings.TrimSpace(ch.Character.Name) == "" {
				ch.Character.Name = "Role-play partner"
			}
			if ch.Character.NuancePersonaID == "" {
				ch.Character.NuancePersonaID = "mira"
			}
		}
		if publishing && ch.Graded() && len(ch.Rubric) == 0 {
			return fmt.Errorf("%q needs at least one scoring criterion before publishing", ch.Title)
		}
		seenCrit := map[string]bool{}
		for j := range ch.Rubric {
			cr := &ch.Rubric[j]
			cr.Label = strings.TrimSpace(cr.Label)
			if cr.ID == "" {
				cr.ID = Slug(cr.Label)
			}
			if cr.ID == "" || seenCrit[cr.ID] {
				cr.ID = fmt.Sprintf("%s-%d", firstNonEmpty(cr.ID, "c"), j+1)
			}
			seenCrit[cr.ID] = true
			if cr.Weight <= 0 {
				cr.Weight = 1
			}
			cr.Keywords = cleanLines(cr.Keywords)
		}
	}
	return nil
}

// NormalizeBranding fills theme defaults.
func NormalizeBranding(b Branding, fallbackName, defaultTheme, defaultMode string) Branding {
	if strings.TrimSpace(b.ProductName) == "" {
		b.ProductName = fallbackName
	}
	if !validTheme(b.Theme) {
		b.Theme = defaultTheme
		if !validTheme(b.Theme) {
			b.Theme = "blue"
		}
	}
	if b.Mode != "light" && b.Mode != "dark" {
		b.Mode = defaultMode
		if b.Mode != "light" && b.Mode != "dark" {
			b.Mode = "light"
		}
	}
	if b.Accent != "" && !hexColorRe.MatchString(b.Accent) {
		b.Accent = ""
	}
	if b.Background != "" && !hexColorRe.MatchString(b.Background) {
		b.Background = ""
	}
	if b.AvatarBackground != "" && !hexColorRe.MatchString(b.AvatarBackground) {
		b.AvatarBackground = ""
	}
	b.AvatarBackgroundURL = safeHTTPURL(b.AvatarBackgroundURL)
	return b
}

func safeHTTPURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if !(strings.HasPrefix(raw, "https://") || strings.HasPrefix(raw, "http://")) {
		return ""
	}
	if strings.ContainsAny(raw, " \t\r\n\"'\\()") {
		return ""
	}
	return raw
}

var hexColorRe = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// Themes are the built-in presets the UI knows how to render.
var Themes = []string{"blue", "navy", "teal", "emerald", "crimson", "violet", "amber", "slate"}

func validTheme(t string) bool { return contains(Themes, t) }

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func cleanLines(in []string) []string {
	out := make([]string, 0, len(in))
	for _, s := range in {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
