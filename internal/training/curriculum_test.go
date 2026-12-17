package training

import (
	"strings"
	"testing"
)

func TestRenderSystemPrompt(t *testing.T) {
	out := RenderSystemPrompt("You are Coach.", Curriculum{
		Facts:      []string{"Sessions are 20 minutes"},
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
}
