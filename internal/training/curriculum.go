// Package training models avatar "training" as curated persona data —
// prompts, facts, tool policies, and evaluation scenarios — not weight
// fine-tuning of Nuance's Nuplex model (which you cannot retrain yourself).
//
// For the native path, the same curriculum can later drive LoRA / preference
// data collection. Keep the schema provider-agnostic so one trainer UI feeds
// both Nuance Live prompts and your own LLM system messages.
package training

import "time"

// Curriculum is versioned coaching material attached to a persona.
type Curriculum struct {
	PersonaID   string    `json:"persona_id"`
	Version     int       `json:"version"`
	Facts       []string  `json:"facts"`
	StyleRules  []string  `json:"style_rules"`
	Scenarios   []Scenario `json:"scenarios"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// Scenario is a scripted eval / practice conversation.
type Scenario struct {
	ID          string   `json:"id"`
	Title       string   `json:"title"`
	UserLines   []string `json:"user_lines"`
	MustMention []string `json:"must_mention,omitempty"`
	MustAvoid   []string `json:"must_avoid,omitempty"`
}

// RenderSystemPrompt folds curriculum into a single system prompt string
// suitable for Nuance personality.system_prompt or a native LLM.
func RenderSystemPrompt(base string, c Curriculum) string {
	out := base
	if len(c.Facts) > 0 {
		out += "\n\nKnown facts:\n"
		for _, f := range c.Facts {
			out += "- " + f + "\n"
		}
	}
	if len(c.StyleRules) > 0 {
		out += "\nStyle rules:\n"
		for _, r := range c.StyleRules {
			out += "- " + r + "\n"
		}
	}
	return out
}
