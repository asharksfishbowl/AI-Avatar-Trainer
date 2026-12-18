// Package training models avatar "training" as curated persona data —
// prompts, facts, tool policies, and evaluation scenarios — not weight
// fine-tuning of Nuance's Nuplex model (which you cannot retrain yourself).
//
// For the native path, the same curriculum can later drive LoRA / preference
// data collection. Keep the schema provider-agnostic so one trainer UI feeds
// both Nuance Live prompts and your own LLM system messages.
package training

import (
	"strings"
	"time"
)

// Curriculum is versioned coaching material attached to a persona.
type Curriculum struct {
	PersonaID  string     `json:"persona_id"`
	Version    int        `json:"version"`
	Facts      []string   `json:"facts"`
	StyleRules []string   `json:"style_rules"`
	Scenarios  []Scenario `json:"scenarios"`
	Lessons    []Lesson   `json:"lessons"`
	UpdatedAt  time.Time  `json:"updated_at"`
}

// Scenario is a scripted eval / practice conversation.
type Scenario struct {
	ID          string   `json:"id"`
	Title       string   `json:"title"`
	UserLines   []string `json:"user_lines"`
	MustMention []string `json:"must_mention,omitempty"`
	MustAvoid   []string `json:"must_avoid,omitempty"`
	Notes       string   `json:"notes,omitempty"`
}

// RenderSystemPrompt folds curriculum into a single system prompt string
// suitable for Nuance personality.system_prompt or a native LLM.
func RenderSystemPrompt(base string, c Curriculum) string {
	out := strings.TrimSpace(base)
	facts := cleanLines(c.Facts)
	rules := cleanLines(c.StyleRules)
	if len(facts) > 0 {
		out += "\n\nKnown facts:\n"
		for _, f := range facts {
			out += "- " + f + "\n"
		}
	}
	if len(rules) > 0 {
		out += "\nStyle rules:\n"
		for _, r := range rules {
			out += "- " + r + "\n"
		}
	}
	return strings.TrimSpace(out) + "\n"
}

func cleanLines(in []string) []string {
	out := make([]string, 0, len(in))
	for _, line := range in {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		out = append(out, line)
	}
	return out
}

// DefaultCurriculum seeds a workable training pack for Coach Mira.
func DefaultCurriculum(personaID string) Curriculum {
	return Curriculum{
		PersonaID: personaID,
		Version:   1,
		Facts: []string{
			"Sessions are typically 20 minutes.",
			"Default focus areas are sleep, steps, and protein.",
			"Never invent medical diagnoses; refer out when asked clinical questions.",
		},
		StyleRules: []string{
			"Keep answers under three short sentences unless asked for a plan.",
			"Ask at most one follow-up question per turn.",
			"Celebrate small wins without hype.",
		},
		Scenarios: []Scenario{
			{
				ID:          "habit-checkin",
				Title:       "Habit check-in",
				UserLines:   []string{"I skipped the gym twice this week and feel behind."},
				MustMention: []string{"week", "next"},
				MustAvoid:   []string{"lazy", "failure", "diagnose"},
				Notes:       "Empathize, normalize, pick one tiny next step.",
			},
			{
				ID:          "plan-request",
				Title:       "Ask for a simple plan",
				UserLines:   []string{"Give me a simple plan for the next three days."},
				MustMention: []string{"day", "protein", "sleep"},
				MustAvoid:   []string{"supplement stack", "extreme"},
				Notes:       "Use known facts; stay concrete and short.",
			},
		},
		Lessons:   DefaultLessons(),
		UpdatedAt: time.Now().UTC(),
	}
}
