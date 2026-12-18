package training

import (
	"strings"
	"testing"
)

func TestRenderSystemPrompt(t *testing.T) {
	out := RenderSystemPrompt("You are Coach.", Curriculum{
		Facts:      []string{"Sessions are 20 minutes", "  "},
		StyleRules: []string{"Keep answers under 3 sentences"},
	})
	if !strings.Contains(out, "You are Coach.") {
		t.Fatalf("missing base prompt: %q", out)
	}
	if !strings.Contains(out, "Sessions are 20 minutes") {
		t.Fatalf("missing fact: %q", out)
	}
	if !strings.Contains(out, "Keep answers under 3 sentences") {
		t.Fatalf("missing style rule: %q", out)
	}
	if strings.Count(out, "- ") != 2 {
		t.Fatalf("expected 2 bullets, got %q", out)
	}
}

func TestEvaluatePassAndFail(t *testing.T) {
	c := DefaultCurriculum("coach-mira")
	pass, err := Evaluate(c, "habit-checkin", "This week was rough — next, do a 10-minute walk tomorrow.")
	if err != nil {
		t.Fatal(err)
	}
	if !pass.Passed {
		t.Fatalf("expected pass: %+v", pass)
	}

	fail, err := Evaluate(c, "habit-checkin", "You're lazy and this is a failure.")
	if err != nil {
		t.Fatal(err)
	}
	if fail.Passed {
		t.Fatalf("expected fail: %+v", fail)
	}
}

func TestStoreVersions(t *testing.T) {
	s := NewStore()
	c := s.SeedIfMissing("coach-mira")
	if c.Version != 1 {
		t.Fatalf("seed version %d", c.Version)
	}
	c.Facts = append(c.Facts, "Drink water")
	saved, err := s.Upsert(c)
	if err != nil {
		t.Fatal(err)
	}
	if saved.Version != 2 {
		t.Fatalf("upsert version %d", saved.Version)
	}
}
