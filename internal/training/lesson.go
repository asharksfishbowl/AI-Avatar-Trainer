package training

import (
	"fmt"
	"strings"
)

// Lesson is a guided training experience the avatar delivers to a trainee
// while still holding a normal conversation.
type Lesson struct {
	ID          string       `json:"id"`
	Title       string       `json:"title"`
	Goal        string       `json:"goal"`
	DurationMin int          `json:"duration_min,omitempty"`
	Steps       []LessonStep `json:"steps"`
}

// LessonStep is one beat of the lesson the avatar should teach/run.
type LessonStep struct {
	ID            string   `json:"id"`
	Title         string   `json:"title"`
	CoachScript   string   `json:"coach_script"`              // what to teach / say
	AskTrainee    string   `json:"ask_trainee,omitempty"`     // question to ask after teaching
	SuccessHints  []string `json:"success_hints,omitempty"`   // soft signals the trainee got it
	AllowChitChat bool     `json:"allow_chit_chat,omitempty"` // answer off-topic briefly, then return
}

// FindLesson returns a lesson by id from a curriculum.
func FindLesson(c Curriculum, lessonID string) (Lesson, bool) {
	for _, l := range c.Lessons {
		if l.ID == lessonID {
			return l, true
		}
	}
	return Lesson{}, false
}

// RenderLessonPrompt appends lesson-delivery instructions for the current step.
func RenderLessonPrompt(base string, lesson Lesson, stepIndex int) string {
	out := strings.TrimSpace(base)
	if lesson.ID == "" || len(lesson.Steps) == 0 {
		return out + "\n"
	}
	if stepIndex < 0 {
		stepIndex = 0
	}
	if stepIndex >= len(lesson.Steps) {
		stepIndex = len(lesson.Steps) - 1
	}
	step := lesson.Steps[stepIndex]

	out += "\n\n## Live training lesson\n"
	out += fmt.Sprintf("You are delivering lesson %q to a trainee.\n", lesson.Title)
	if lesson.Goal != "" {
		out += "Lesson goal: " + lesson.Goal + "\n"
	}
	out += fmt.Sprintf("You are on step %d of %d: %q.\n", stepIndex+1, len(lesson.Steps), step.Title)
	out += "Teach this step conversationally (do not read it like a script dump):\n"
	out += "- " + step.CoachScript + "\n"
	if step.AskTrainee != "" {
		out += "Then ask: " + step.AskTrainee + "\n"
	}
	if len(step.SuccessHints) > 0 {
		out += "When the trainee shows understanding (" + strings.Join(step.SuccessHints, "; ") + "), call the advance_lesson tool.\n"
	} else {
		out += "When the trainee clearly understands this step, call the advance_lesson tool.\n"
	}
	out += "If they go off-topic, answer briefly, then steer back to this step.\n"
	out += "Never skip ahead without advance_lesson. Never invent later steps.\n"
	out += "When the final step is done and advance_lesson reports completed, congratulate them briefly and wrap up.\n"
	return strings.TrimSpace(out) + "\n"
}

// LessonTools are functions the avatar can call while running a trainee lesson.
func LessonTools() []struct {
	Name        string
	Description string
	Parameters  map[string]any
} {
	return []struct {
		Name        string
		Description string
		Parameters  map[string]any
	}{
		{
			Name:        "advance_lesson",
			Description: "Advance the trainee to the next lesson step once they understand the current one. Call only after a clear signal of understanding.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"reason": map[string]any{
						"type":        "string",
						"description": "Short reason the trainee is ready to advance.",
					},
				},
			},
		},
		{
			Name:        "lesson_status",
			Description: "Look up the current lesson title, step index, and remaining steps.",
			Parameters: map[string]any{
				"type":       "object",
				"properties": map[string]any{},
			},
		},
	}
}

// DefaultLessons seeds guided lessons for Coach Mira.
func DefaultLessons() []Lesson {
	return []Lesson{
		{
			ID:          "habit-foundation",
			Title:       "Habit foundation",
			Goal:        "Help the trainee pick one tiny habit and a trigger for the next 3 days.",
			DurationMin: 10,
			Steps: []LessonStep{
				{
					ID:            "warm-up",
					Title:         "Warm-up",
					CoachScript:   "Welcome them. Confirm this is a short coaching lesson, not a medical consult. Ask what area feels most stuck: sleep, steps, or protein.",
					AskTrainee:    "Which of those three do you want to focus on today?",
					SuccessHints:  []string{"names sleep", "names steps", "names protein", "picks a focus"},
					AllowChitChat: true,
				},
				{
					ID:           "tiny-habit",
					Title:        "Define a tiny habit",
					CoachScript:  "Help them shrink the habit to something doable in under 5 minutes. Tie it to a daily trigger they already do.",
					AskTrainee:   "What is the tiny version of the habit, and what daily trigger will cue it?",
					SuccessHints: []string{"names a tiny action", "names a trigger"},
				},
				{
					ID:           "three-day-plan",
					Title:        "Three-day plan",
					CoachScript:  "Turn their tiny habit into a simple 3-day plan. Keep it concrete. Celebrate that small consistency beats intensity.",
					AskTrainee:   "Can you repeat the 3-day plan back in your own words?",
					SuccessHints: []string{"mentions day", "repeats the plan", "confirms next step"},
				},
			},
		},
		{
			ID:          "recovery-reset",
			Title:       "Recovery reset",
			Goal:        "Help a trainee recover after missing workouts without shame spirals.",
			DurationMin: 8,
			Steps: []LessonStep{
				{
					ID:            "normalize",
					Title:         "Normalize the miss",
					CoachScript:   "Acknowledge the miss without judgment. Explain that consistency is about return rate, not perfection.",
					AskTrainee:    "What made the last few days hard?",
					SuccessHints:  []string{"shares a reason", "engages without self-attack"},
					AllowChitChat: true,
				},
				{
					ID:           "restart",
					Title:        "Restart move",
					CoachScript:  "Pick one restart move for today only — a walk, mobility, or a short session. Make it easier than their usual plan.",
					AskTrainee:   "What restart move will you do today?",
					SuccessHints: []string{"names a restart action", "says today"},
				},
			},
		},
	}
}
