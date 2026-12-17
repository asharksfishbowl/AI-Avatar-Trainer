package persona

import (
	"fmt"
	"sync"

	"github.com/asharksfishbowl/AI-Avatar-Trainer/internal/providers"
)

// Store is an in-memory persona registry for the trainer UI / API.
// Swap for Postgres or similar when persistence matters.
type Store struct {
	mu   sync.RWMutex
	byID map[string]providers.PersonaSpec
}

// NewStore returns an empty store with a starter demo persona.
func NewStore() *Store {
	s := &Store{byID: map[string]providers.PersonaSpec{}}
	_, _ = s.Upsert(providers.PersonaSpec{
		ID:              "coach-mira",
		DisplayName:     "Coach Mira",
		SystemPrompt:    "You are Coach Mira, a concise fitness and habits coach. Be warm, direct, and keep answers short. You are an AI.",
		NuancePersonaID: "mira",
	})
	return s
}

func (s *Store) List() []providers.PersonaSpec {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]providers.PersonaSpec, 0, len(s.byID))
	for _, p := range s.byID {
		out = append(out, p)
	}
	return out
}

func (s *Store) Get(id string) (providers.PersonaSpec, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	p, ok := s.byID[id]
	return p, ok
}

func (s *Store) Upsert(p providers.PersonaSpec) (providers.PersonaSpec, error) {
	if p.ID == "" {
		return providers.PersonaSpec{}, fmt.Errorf("persona id is required")
	}
	if p.SystemPrompt == "" {
		return providers.PersonaSpec{}, fmt.Errorf("system_prompt is required")
	}
	if p.DisplayName == "" {
		p.DisplayName = p.ID
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.byID[p.ID] = p
	return p, nil
}
