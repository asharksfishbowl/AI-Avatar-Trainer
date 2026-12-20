package brain

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/asharksfishbowl/AI-Avatar-Trainer/internal/learning"
)

func TestClaudeGradeUsesRubricWeights(t *testing.T) {
	var got struct {
		Model    string    `json:"model"`
		Messages []message `json:"messages"`
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-api-key") != "k" || r.Header.Get("anthropic-version") == "" {
			t.Errorf("missing auth headers")
		}
		_ = json.NewDecoder(r.Body).Decode(&got)
		_ = json.NewEncoder(w).Encode(map[string]any{"content": []map[string]string{{
			"type": "text",
			"text": "Here you go:\n{\"criteria\":[{\"id\":\"a\",\"met\":true,\"evidence\":\"named it\"},{\"id\":\"b\",\"met\":false}],\"score\":99,\"feedback\":\"Nice start.\"}",
		}}})
	}))
	defer srv.Close()

	c := NewClaude("k", srv.URL, "")
	ch := learning.Chapter{Kind: learning.KindCheckpoint, Question: "Q?", Rubric: []learning.Criterion{
		{ID: "a", Label: "A", Weight: 3},
		{ID: "b", Label: "B", Weight: 1},
	}}
	g, err := c.Grade(context.Background(), &learning.Course{Title: "T"}, ch, "answer", nil)
	if err != nil {
		t.Fatal(err)
	}
	if g.Score != 75 || g.Feedback != "Nice start." || !g.Criteria[0].Met || g.Criteria[1].Met {
		t.Fatalf("unexpected grade %+v", g)
	}
	if got.Model != "claude-haiku-5-5" || len(got.Messages) != 1 || got.Messages[0].Role != "user" {
		t.Fatalf("unexpected request %+v", got)
	}
}

func TestAlternateStartsWithUserAndMergesTurns(t *testing.T) {
	out := alternate([]message{
		{Role: "assistant", Content: "hi"},
		{Role: "user", Content: "a"},
		{Role: "user", Content: "b"},
	})
	if len(out) != 3 || out[0].Role != "user" || out[2].Content != "a\nb" {
		t.Fatalf("unexpected %+v", out)
	}
}

func TestBrainFallsBackWhenLLMFails(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "overloaded", http.StatusServiceUnavailable)
	}))
	defer srv.Close()
	b := New(NewClaude("k", srv.URL, ""))
	ch := learning.Chapter{Kind: learning.KindCheckpoint, Rubric: []learning.Criterion{{ID: "x", Label: "X", Keywords: []string{"listen"}}}}
	g := b.GradeCheckpoint(context.Background(), &learning.Course{}, ch, "I would listen.")
	if g.Grader != (Rubric{}).Name() || g.Score != 100 {
		t.Fatalf("expected rubric fallback, got %+v", g)
	}
}
