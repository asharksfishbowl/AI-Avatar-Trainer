package brain

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/asharksfishbowl/AI-Avatar-Trainer/internal/learning"
)

// Claude talks to the Anthropic Messages API.
type Claude struct {
	apiKey string
	apiURL string
	model  string
	http   *http.Client
}

// NewClaude returns nil when apiKey is empty.
func NewClaude(apiKey, apiURL, model string) *Claude {
	apiKey = strings.TrimSpace(apiKey)
	if apiKey == "" {
		return nil
	}
	if apiURL == "" {
		apiURL = "https://api.anthropic.com"
	}
	if model == "" {
		model = "claude-haiku-5-5"
	}
	return &Claude{
		apiKey: apiKey,
		apiURL: strings.TrimRight(apiURL, "/"),
		model:  model,
		http:   &http.Client{Timeout: 45 * time.Second},
	}
}

func (c *Claude) Name() string { return c.model }

type message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

func (c *Claude) complete(ctx context.Context, system string, msgs []message, maxTokens int) (string, error) {
	body, err := json.Marshal(map[string]any{
		"model":      c.model,
		"max_tokens": maxTokens,
		"system":     system,
		"messages":   msgs,
	})
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.apiURL+"/v1/messages", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("x-api-key", c.apiKey)
	req.Header.Set("anthropic-version", "2023-06-01")
	req.Header.Set("content-type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return "", fmt.Errorf("claude: %w", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode/100 != 2 {
		return "", fmt.Errorf("claude: %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	var out struct {
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return "", fmt.Errorf("claude: decode: %w", err)
	}
	var sb strings.Builder
	for _, b := range out.Content {
		if b.Type == "text" {
			sb.WriteString(b.Text)
		}
	}
	text := strings.TrimSpace(sb.String())
	if text == "" {
		return "", fmt.Errorf("claude: empty response")
	}
	return text, nil
}

// Grade asks Claude which rubric criteria were met; the score is computed
// from criterion weights so it stays consistent and auditable.
func (c *Claude) Grade(ctx context.Context, course *learning.Course, ch learning.Chapter, answer string, transcript []learning.Turn) (learning.Grade, error) {
	var task strings.Builder
	fmt.Fprintf(&task, "Course: %s\nChapter: %s\n", course.Title, ch.Title)
	if ch.Kind == learning.KindRoleplay {
		fmt.Fprintf(&task, "Role-play scenario: %s\nThe learner played: %s\nThe AI played: %s (%s)\n", ch.Scenario, ch.LearnerRole, ch.Character.Name, ch.Character.Role)
		if len(ch.Objectives) > 0 {
			task.WriteString("Learner objectives:\n- " + strings.Join(ch.Objectives, "\n- ") + "\n")
		}
		task.WriteString("\nTranscript:\n")
		for _, t := range transcript {
			who := ch.Character.Name
			if t.Role == "learner" {
				who = "LEARNER"
			}
			fmt.Fprintf(&task, "%s: %s\n", who, t.Text)
		}
	} else {
		fmt.Fprintf(&task, "Question: %s\n", ch.Question)
		if ch.IdealAnswer != "" {
			fmt.Fprintf(&task, "Model answer (for reference, wording may differ): %s\n", ch.IdealAnswer)
		}
		fmt.Fprintf(&task, "\nLearner answer:\n%s\n", answer)
	}
	task.WriteString("\nRubric criteria (judge only the LEARNER's words):\n")
	for _, cr := range ch.Rubric {
		kind := "must do"
		if cr.Avoid {
			kind = "must NOT do (met=true means the learner avoided it)"
		}
		fmt.Fprintf(&task, "- id=%s [%s] %s. %s\n", cr.ID, kind, cr.Label, cr.Description)
	}
	task.WriteString(`
Reply with JSON only, no prose before or after:
{"criteria":[{"id":"<id>","met":true|false,"evidence":"<short quote or reason>"}],"score":<0-100 overall>,"feedback":"<2-3 sentences of specific, encouraging coaching addressed to the learner as 'you'>"}`)

	system := "You are a fair, specific workplace-training assessor. Grade meaning, not exact wording. Be encouraging but honest. Never invent things the learner did not say."
	text, err := c.complete(ctx, system, []message{{Role: "user", Content: task.String()}}, 900)
	if err != nil {
		return learning.Grade{}, err
	}
	var parsed struct {
		Criteria []struct {
			ID       string `json:"id"`
			Met      bool   `json:"met"`
			Evidence string `json:"evidence"`
		} `json:"criteria"`
		Score    int    `json:"score"`
		Feedback string `json:"feedback"`
	}
	if err := json.Unmarshal([]byte(extractJSON(text)), &parsed); err != nil {
		return learning.Grade{}, fmt.Errorf("claude: grade json: %w", err)
	}
	met := map[string]struct {
		met bool
		ev  string
	}{}
	for _, r := range parsed.Criteria {
		met[r.ID] = struct {
			met bool
			ev  string
		}{r.Met, r.Evidence}
	}
	g := learning.Grade{Grader: c.model, Feedback: strings.TrimSpace(parsed.Feedback), Criteria: []learning.CriterionResult{}}
	total, earned := 0, 0
	for _, cr := range ch.Rubric {
		w := cr.Weight
		if w <= 0 {
			w = 1
		}
		total += w
		r := met[cr.ID]
		if r.met {
			earned += w
		}
		g.Criteria = append(g.Criteria, learning.CriterionResult{ID: cr.ID, Label: cr.Label, Met: r.met, Evidence: r.ev})
	}
	if total > 0 {
		g.Score = earned * 100 / total
	} else {
		g.Score = clamp(parsed.Score, 0, 100)
	}
	if g.Feedback == "" {
		g.Feedback = "Answer graded."
	}
	return g, nil
}

// Answer responds as the instructor, grounded in the course knowledge.
func (c *Claude) Answer(ctx context.Context, course *learning.Course, ch learning.Chapter, history []learning.Turn, question string) (string, error) {
	var sys strings.Builder
	fmt.Fprintf(&sys, "You are %s, %s, teaching the course %q.\n", course.Instructor.Name, course.Instructor.Title, course.Title)
	if course.Instructor.Style != "" {
		sys.WriteString("Style: " + course.Instructor.Style + "\n")
	}
	sys.WriteString("Answer the learner's question using ONLY the course material below. Keep it to 2-4 short sentences. " +
		"If the material does not cover it, say so and suggest they check with their supervisor or their organization's policy. " +
		"Never give legal, medical or tactical advice beyond the material.\n\nCourse material:\n")
	for _, k := range course.Knowledge {
		sys.WriteString("- " + k + "\n")
	}
	fmt.Fprintf(&sys, "\nThe learner is currently on chapter %q.\n", ch.Title)
	if ch.Narration != "" {
		sys.WriteString("Chapter script: " + ch.Narration + "\n")
	}
	for _, p := range ch.KeyPoints {
		sys.WriteString("- " + p + "\n")
	}
	msgs := toMessages(history, "learner")
	msgs = append(msgs, message{Role: "user", Content: question})
	return c.complete(ctx, sys.String(), alternate(msgs), 400)
}

// Reply plays the role-play character in text/voice practice mode.
func (c *Claude) Reply(ctx context.Context, course *learning.Course, ch learning.Chapter, transcript []learning.Turn) (string, error) {
	return c.complete(ctx, RoleplayPrompt(ch), alternate(toMessages(transcript, "learner")), 300)
}

// RoleplayPrompt is the character brief shared by text practice and live avatars.
// It is identical for every learner so avatar providers can cache/review it.
func RoleplayPrompt(ch learning.Chapter) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "You are role-playing %s, %s, in a workplace training exercise.\n", ch.Character.Name, ch.Character.Role)
	if ch.Character.Persona != "" {
		sb.WriteString("Who you are: " + ch.Character.Persona + "\n")
	}
	sb.WriteString("Scenario: " + ch.Scenario + "\n")
	if ch.LearnerRole != "" {
		sb.WriteString("The person talking to you is the trainee, playing: " + ch.LearnerRole + ".\n")
	}
	sb.WriteString(`Rules:
- Stay in character. Speak in 1-3 short, natural sentences, like real speech.
- Start upset. Calm down gradually when the trainee acknowledges your feelings, listens, asks good questions, and offers reasonable choices.
- If the trainee orders you around, threatens, blames, or dismisses you, get a little more frustrated (verbally only).
- Never become violent, never threaten anyone, and never mention weapons.
- Do not coach the trainee or mention that this is training unless they ask to stop.
- When the issue is genuinely resolved, agree to the next step and thank them.`)
	if ch.Character.Opening != "" {
		sb.WriteString("\nYour opening line was: \"" + ch.Character.Opening + "\"")
	}
	return sb.String()
}

func toMessages(turns []learning.Turn, userRole string) []message {
	out := make([]message, 0, len(turns))
	for _, t := range turns {
		text := strings.TrimSpace(t.Text)
		if text == "" {
			continue
		}
		role := "assistant"
		if t.Role == userRole {
			role = "user"
		}
		out = append(out, message{Role: role, Content: text})
	}
	return out
}

// alternate merges consecutive same-role messages and ensures the first is
// from the user, as the Messages API expects.
func alternate(in []message) []message {
	out := []message{}
	for _, m := range in {
		if len(out) == 0 && m.Role == "assistant" {
			out = append(out, message{Role: "user", Content: "(The conversation begins.)"})
		}
		if n := len(out); n > 0 && out[n-1].Role == m.Role {
			out[n-1].Content += "\n" + m.Content
			continue
		}
		out = append(out, m)
	}
	if len(out) == 0 || out[len(out)-1].Role != "user" {
		out = append(out, message{Role: "user", Content: "(continue)"})
	}
	return out
}

func extractJSON(s string) string {
	start := strings.Index(s, "{")
	end := strings.LastIndex(s, "}")
	if start < 0 || end <= start {
		return s
	}
	return s[start : end+1]
}

func clamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
