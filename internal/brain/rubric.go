package brain

import (
	"fmt"
	"sort"
	"strings"
	"unicode"

	"github.com/asharksfishbowl/AI-Avatar-Trainer/internal/learning"
)

// Rubric is the offline engine: keyword rubric grading, course-material
// lookup for questions, and scripted role-play characters.
type Rubric struct{}

func (Rubric) Name() string { return "offline rubric" }

// Grade checks each criterion's keywords against the learner's words only.
func (Rubric) Grade(course *learning.Course, ch learning.Chapter, answer string, transcript []learning.Turn) learning.Grade {
	text := strings.ToLower(answer)
	learnerTurns := 0
	if transcript != nil {
		var parts []string
		for _, t := range transcript {
			if t.Role == "learner" {
				parts = append(parts, t.Text)
				learnerTurns++
			}
		}
		text = strings.ToLower(strings.Join(parts, "\n"))
	}
	text = normalizeQuotes(text)

	g := learning.Grade{Grader: "offline rubric", Criteria: []learning.CriterionResult{}}
	if strings.TrimSpace(text) == "" {
		g.Feedback = "No answer was recorded. Try again and respond in your own words."
		for _, cr := range ch.Rubric {
			g.Criteria = append(g.Criteria, learning.CriterionResult{ID: cr.ID, Label: cr.Label, Met: false})
		}
		return g
	}
	if len(ch.Rubric) == 0 {
		g.Score = 100
		g.Feedback = "Answer recorded."
		return g
	}

	total, earned := 0, 0
	var missed, strong []string
	for _, cr := range ch.Rubric {
		w := cr.Weight
		if w <= 0 {
			w = 1
		}
		total += w
		hit := ""
		for _, kw := range cr.Keywords {
			k := normalizeQuotes(strings.ToLower(kw))
			if k != "" && strings.Contains(text, k) {
				hit = kw
				break
			}
		}
		met := hit != ""
		evidence := ""
		if cr.Avoid {
			met = hit == ""
			if hit != "" {
				evidence = fmt.Sprintf("Used %q", hit)
			}
		} else if hit != "" {
			evidence = fmt.Sprintf("Mentioned %q", hit)
		}
		if met {
			earned += w
			if !cr.Avoid {
				strong = append(strong, cr.Label)
			}
		} else {
			missed = append(missed, missedHint(cr))
		}
		g.Criteria = append(g.Criteria, learning.CriterionResult{ID: cr.ID, Label: cr.Label, Met: met, Evidence: evidence})
	}
	g.Score = earned * 100 / total
	if transcript != nil && learnerTurns < 2 && g.Score > 50 {
		g.Score = 50
		missed = append(missed, "Stay in the conversation longer: aim for at least three exchanges before wrapping up.")
	}

	var fb strings.Builder
	if len(strong) > 0 {
		fb.WriteString("Strong: " + strings.Join(strong, "; ") + ". ")
	}
	if len(missed) > 0 {
		fb.WriteString("To improve: " + strings.Join(missed, " "))
	} else {
		fb.WriteString("You covered every point in the rubric.")
	}
	g.Feedback = strings.TrimSpace(fb.String())
	return g
}

func missedHint(cr learning.Criterion) string {
	if cr.Avoid {
		return fmt.Sprintf("%s.", cr.Label)
	}
	if cr.Description != "" {
		return fmt.Sprintf("%s — %s", cr.Label, cr.Description)
	}
	return cr.Label + "."
}

// Answer returns the course sentences that best match the question.
func (Rubric) Answer(course *learning.Course, ch learning.Chapter, question string) string {
	qWords := keywords(question)
	if len(qWords) == 0 {
		return "Could you rephrase that? Ask me about anything covered in this course."
	}
	var sources []string
	sources = append(sources, course.Knowledge...)
	sources = append(sources, ch.KeyPoints...)
	for _, c := range course.Chapters {
		sources = append(sources, splitSentences(c.Narration)...)
	}
	type scored struct {
		text  string
		score int
	}
	var ranked []scored
	seen := map[string]bool{}
	for _, s := range sources {
		s = strings.TrimSpace(s)
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		sw := keywords(s)
		n := 0
		for w := range qWords {
			if sw[w] {
				n++
			}
		}
		if n > 0 {
			ranked = append(ranked, scored{s, n})
		}
	}
	if len(ranked) == 0 {
		return "That isn't covered in this course. Please check with your supervisor or your organization's policy for that one."
	}
	sort.SliceStable(ranked, func(i, j int) bool { return ranked[i].score > ranked[j].score })
	out := ranked[0].text
	if len(ranked) > 1 && ranked[1].score == ranked[0].score {
		out += " " + ranked[1].text
	}
	return out
}

// Reply walks the character's scripted lines: each turn where the learner
// uses a good technique (and nothing on the avoid list) calms them one step.
func (Rubric) Reply(ch learning.Chapter, transcript []learning.Turn) (string, bool) {
	lines := ch.Character.Lines
	if len(lines) == 0 {
		return "I hear you. Go on.", false
	}
	progress := 0
	var last string
	for _, t := range transcript {
		if t.Role != "learner" {
			continue
		}
		last = t.Text
		if usesAvoided(ch, t.Text) {
			if progress > 0 {
				progress--
			}
			continue
		}
		if usesTechnique(ch, t.Text) {
			progress++
		}
	}
	if last != "" && usesAvoided(ch, last) {
		return "See, that's exactly the problem. Nobody actually listens to me.", false
	}
	if last != "" && !usesTechnique(ch, last) {
		return "I'm still waiting for someone to actually hear me out.", false
	}
	idx := progress
	if idx >= len(lines) {
		idx = len(lines) - 1
	}
	return lines[idx], idx == len(lines)-1
}

func usesTechnique(ch learning.Chapter, text string) bool {
	t := normalizeQuotes(strings.ToLower(text))
	for _, cr := range ch.Rubric {
		if cr.Avoid {
			continue
		}
		for _, kw := range cr.Keywords {
			if strings.Contains(t, normalizeQuotes(strings.ToLower(kw))) {
				return true
			}
		}
	}
	return strings.Contains(t, "?")
}

func usesAvoided(ch learning.Chapter, text string) bool {
	t := normalizeQuotes(strings.ToLower(text))
	for _, cr := range ch.Rubric {
		if !cr.Avoid {
			continue
		}
		for _, kw := range cr.Keywords {
			if strings.Contains(t, normalizeQuotes(strings.ToLower(kw))) {
				return true
			}
		}
	}
	return false
}

var stopwords = map[string]bool{
	"the": true, "a": true, "an": true, "and": true, "or": true, "to": true, "of": true, "in": true, "is": true,
	"it": true, "i": true, "you": true, "what": true, "how": true, "do": true, "does": true, "can": true, "for": true,
	"on": true, "with": true, "be": true, "are": true, "my": true, "me": true, "that": true, "this": true, "if": true,
	"should": true, "when": true, "why": true, "about": true, "your": true, "we": true, "they": true, "say": true,
}

func keywords(s string) map[string]bool {
	out := map[string]bool{}
	for _, w := range strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		if len(w) < 3 || stopwords[w] {
			continue
		}
		out[strings.TrimSuffix(w, "s")] = true
	}
	return out
}

func splitSentences(s string) []string {
	var out []string
	start := 0
	for i, r := range s {
		if r == '.' || r == '?' || r == '!' {
			if seg := strings.TrimSpace(s[start : i+1]); len(seg) > 20 {
				out = append(out, seg)
			}
			start = i + 1
		}
	}
	return out
}

func normalizeQuotes(s string) string {
	return strings.NewReplacer("’", "'", "‘", "'", "”", "\"", "“", "\"").Replace(s)
}
