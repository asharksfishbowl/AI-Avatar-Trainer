// Package brain grades learner work, answers questions from course material,
// and plays role-play characters in text/voice practice. It uses Claude when an
// API key is configured and falls back to a deterministic rubric otherwise, so
// the platform works offline and every grade stays explainable.
package brain

import (
	"context"
	"log"

	"github.com/asharksfishbowl/AI-Avatar-Trainer/internal/learning"
)

// LLM is the optional model-backed engine.
type LLM interface {
	Name() string
	Grade(ctx context.Context, course *learning.Course, ch learning.Chapter, answer string, transcript []learning.Turn) (learning.Grade, error)
	Answer(ctx context.Context, course *learning.Course, ch learning.Chapter, history []learning.Turn, question string) (string, error)
	Reply(ctx context.Context, course *learning.Course, ch learning.Chapter, transcript []learning.Turn) (string, error)
}

// Brain routes to the LLM when present and to the rubric engine otherwise
// (or when the LLM call fails).
type Brain struct {
	llm      LLM
	fallback Rubric
}

// New builds a brain; llm may be nil.
func New(llm LLM) *Brain { return &Brain{llm: llm} }

// Name describes the active engine for the UI.
func (b *Brain) Name() string {
	if b.llm != nil {
		return b.llm.Name()
	}
	return b.fallback.Name()
}

// HasLLM reports whether open-ended conversation is model-backed.
func (b *Brain) HasLLM() bool { return b.llm != nil }

// GradeCheckpoint scores a written or dictated answer.
func (b *Brain) GradeCheckpoint(ctx context.Context, course *learning.Course, ch learning.Chapter, answer string) learning.Grade {
	if b.llm != nil {
		g, err := b.llm.Grade(ctx, course, ch, answer, nil)
		if err == nil {
			return g
		}
		log.Printf("brain: llm grade failed, using rubric: %v", err)
	}
	return b.fallback.Grade(course, ch, answer, nil)
}

// GradeRoleplay scores a role-play transcript.
func (b *Brain) GradeRoleplay(ctx context.Context, course *learning.Course, ch learning.Chapter, transcript []learning.Turn) learning.Grade {
	if b.llm != nil {
		g, err := b.llm.Grade(ctx, course, ch, "", transcript)
		if err == nil {
			return g
		}
		log.Printf("brain: llm role-play grade failed, using rubric: %v", err)
	}
	return b.fallback.Grade(course, ch, "", transcript)
}

// Answer responds to a learner question using only course material.
func (b *Brain) Answer(ctx context.Context, course *learning.Course, ch learning.Chapter, history []learning.Turn, question string) (string, string) {
	if b.llm != nil {
		a, err := b.llm.Answer(ctx, course, ch, history, question)
		if err == nil {
			return a, b.llm.Name()
		}
		log.Printf("brain: llm answer failed, using course lookup: %v", err)
	}
	return b.fallback.Answer(course, ch, question), b.fallback.Name()
}

// Reply produces the role-play character's next line. done=true when the
// scripted offline character has reached a resolution.
func (b *Brain) Reply(ctx context.Context, course *learning.Course, ch learning.Chapter, transcript []learning.Turn) (string, bool) {
	if b.llm != nil {
		r, err := b.llm.Reply(ctx, course, ch, transcript)
		if err == nil {
			return r, false
		}
		log.Printf("brain: llm reply failed, using scripted character: %v", err)
	}
	return b.fallback.Reply(ch, transcript)
}
