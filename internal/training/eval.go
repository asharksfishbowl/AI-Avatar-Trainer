package training

import (
	"fmt"
	"strings"
	"time"
)

// EvalRequest scores an assistant reply against a scenario's constraints.
type EvalRequest struct {
	PersonaID      string `json:"persona_id"`
	ScenarioID     string `json:"scenario_id"`
	AssistantReply string `json:"assistant_reply"`
}

// Check is one must_mention / must_avoid outcome.
type Check struct {
	Kind    string `json:"kind"` // mention | avoid
	Term    string `json:"term"`
	Passed  bool   `json:"passed"`
	Detail  string `json:"detail,omitempty"`
}

// EvalResult is the scored outcome of one training drill.
type EvalResult struct {
	PersonaID   string    `json:"persona_id"`
	ScenarioID  string    `json:"scenario_id"`
	Title       string    `json:"title"`
	Passed      bool      `json:"passed"`
	Score       float64   `json:"score"` // 0–1
	Checks      []Check   `json:"checks"`
	Summary     string    `json:"summary"`
	EvaluatedAt time.Time `json:"evaluated_at"`
}

// Evaluate scores reply text against scenario must_mention / must_avoid rules.
// Matching is case-insensitive substring — good enough for rehearsal drills.
func Evaluate(c Curriculum, scenarioID, reply string) (EvalResult, error) {
	var sc Scenario
	found := false
	for _, s := range c.Scenarios {
		if s.ID == scenarioID {
			sc = s
			found = true
			break
		}
	}
	if !found {
		return EvalResult{}, fmt.Errorf("scenario %q not found", scenarioID)
	}
	reply = strings.TrimSpace(reply)
	if reply == "" {
		return EvalResult{}, fmt.Errorf("assistant_reply is required")
	}

	lower := strings.ToLower(reply)
	checks := make([]Check, 0, len(sc.MustMention)+len(sc.MustAvoid))
	hits := 0
	for _, term := range sc.MustMention {
		ok := strings.Contains(lower, strings.ToLower(term))
		if ok {
			hits++
		}
		checks = append(checks, Check{
			Kind:   "mention",
			Term:   term,
			Passed: ok,
			Detail: ternary(ok, "found in reply", "missing from reply"),
		})
	}
	avoidsOK := 0
	for _, term := range sc.MustAvoid {
		violated := strings.Contains(lower, strings.ToLower(term))
		ok := !violated
		if ok {
			avoidsOK++
		}
		checks = append(checks, Check{
			Kind:   "avoid",
			Term:   term,
			Passed: ok,
			Detail: ternary(ok, "not present", "forbidden term appeared"),
		})
	}

	total := len(sc.MustMention) + len(sc.MustAvoid)
	score := 1.0
	if total > 0 {
		score = float64(hits+avoidsOK) / float64(total)
	}
	passed := score >= 1.0 || (total == 0 && len(reply) > 0)
	if len(sc.MustMention) > 0 && hits < len(sc.MustMention) {
		passed = false
	}
	if avoidsOK < len(sc.MustAvoid) {
		passed = false
	}

	summary := fmt.Sprintf(
		"%d/%d mention hits, %d/%d avoids clean (score %.0f%%)",
		hits, len(sc.MustMention), avoidsOK, len(sc.MustAvoid), score*100,
	)
	if passed {
		summary = "Pass — " + summary
	} else {
		summary = "Needs work — " + summary
	}

	return EvalResult{
		PersonaID:   c.PersonaID,
		ScenarioID:  sc.ID,
		Title:       sc.Title,
		Passed:      passed,
		Score:       score,
		Checks:      checks,
		Summary:     summary,
		EvaluatedAt: time.Now().UTC(),
	}, nil
}

func ternary(cond bool, a, b string) string {
	if cond {
		return a
	}
	return b
}
