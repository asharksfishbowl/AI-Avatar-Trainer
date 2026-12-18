package training

import (
	"strings"
	"testing"
)

func TestRenderLessonPrompt(t *testing.T) {
	lesson := DefaultLessons()[0]
	out := RenderLessonPrompt("You are Coach.", lesson, 0)
	if !strings.Contains(out, lesson.Title) {
		t.Fatalf("missing title: %q", out)
	}
	if !strings.Contains(out, lesson.Steps[0].CoachScript) {
		t.Fatalf("missing coach script: %q", out)
	}
	if !strings.Contains(out, "advance_lesson") {
		t.Fatalf("missing advance tool hint: %q", out)
	}
}

func TestTraineeAdvanceAndComplete(t *testing.T) {
	store := NewTraineeStore()
	lesson := DefaultLessons()[0]
	sess, err := store.Start("coach-mira", lesson.ID, "native", lesson)
	if err != nil {
		t.Fatal(err)
	}
	if sess.StepIndex != 0 || sess.Status != TraineeActive {
		t.Fatalf("start: %+v", sess)
	}
	for i := 0; i < len(lesson.Steps)-1; i++ {
		sess, err = store.Advance(sess.ID, "understood")
		if err != nil {
			t.Fatal(err)
		}
		if sess.StepIndex != i+1 {
			t.Fatalf("step want %d got %d", i+1, sess.StepIndex)
		}
	}
	sess, err = store.Advance(sess.ID, "done")
	if err != nil {
		t.Fatal(err)
	}
	if sess.Status != TraineeCompleted {
		t.Fatalf("expected completed, got %s", sess.Status)
	}
}
