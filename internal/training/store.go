package training

import (
	"fmt"
	"sync"
	"time"
)

// Store holds curricula keyed by persona id.
type Store struct {
	mu   sync.RWMutex
	byID map[string]Curriculum
}

// NewStore creates an empty curriculum store.
func NewStore() *Store {
	return &Store{byID: map[string]Curriculum{}}
}

// SeedIfMissing installs a default curriculum when none exists.
// Existing curricula without lessons get the default lesson pack backfilled.
func (s *Store) SeedIfMissing(personaID string) Curriculum {
	s.mu.Lock()
	defer s.mu.Unlock()
	if c, ok := s.byID[personaID]; ok {
		if len(c.Lessons) == 0 {
			c.Lessons = DefaultLessons()
			s.byID[personaID] = c
		}
		return c
	}
	c := DefaultCurriculum(personaID)
	s.byID[personaID] = c
	return c
}

func (s *Store) Get(personaID string) (Curriculum, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	c, ok := s.byID[personaID]
	return c, ok
}

func (s *Store) Upsert(c Curriculum) (Curriculum, error) {
	if c.PersonaID == "" {
		return Curriculum{}, fmt.Errorf("persona_id is required")
	}
	c.Facts = cleanLines(c.Facts)
	c.StyleRules = cleanLines(c.StyleRules)
	for i := range c.Scenarios {
		if c.Scenarios[i].ID == "" {
			return Curriculum{}, fmt.Errorf("scenario[%d] id is required", i)
		}
		if c.Scenarios[i].Title == "" {
			c.Scenarios[i].Title = c.Scenarios[i].ID
		}
		c.Scenarios[i].UserLines = cleanLines(c.Scenarios[i].UserLines)
		c.Scenarios[i].MustMention = cleanLines(c.Scenarios[i].MustMention)
		c.Scenarios[i].MustAvoid = cleanLines(c.Scenarios[i].MustAvoid)
	}
	for i := range c.Lessons {
		if c.Lessons[i].ID == "" {
			return Curriculum{}, fmt.Errorf("lesson[%d] id is required", i)
		}
		if c.Lessons[i].Title == "" {
			c.Lessons[i].Title = c.Lessons[i].ID
		}
		if len(c.Lessons[i].Steps) == 0 {
			return Curriculum{}, fmt.Errorf("lesson %q needs at least one step", c.Lessons[i].ID)
		}
		for j := range c.Lessons[i].Steps {
			st := &c.Lessons[i].Steps[j]
			if st.ID == "" {
				return Curriculum{}, fmt.Errorf("lesson %q step[%d] id is required", c.Lessons[i].ID, j)
			}
			if st.Title == "" {
				st.Title = st.ID
			}
			if st.CoachScript == "" {
				return Curriculum{}, fmt.Errorf("lesson %q step %q needs coach_script", c.Lessons[i].ID, st.ID)
			}
			st.SuccessHints = cleanLines(st.SuccessHints)
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	prev, ok := s.byID[c.PersonaID]
	if ok {
		c.Version = prev.Version + 1
	} else if c.Version == 0 {
		c.Version = 1
	}
	c.UpdatedAt = time.Now().UTC()
	s.byID[c.PersonaID] = c
	return c, nil
}
