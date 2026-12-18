package training

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"sync"
	"time"
)

// TraineeSessionStatus is the lifecycle of a live lesson with a trainee.
type TraineeSessionStatus string

const (
	TraineeActive    TraineeSessionStatus = "active"
	TraineeCompleted TraineeSessionStatus = "completed"
)

// TraineeSession is a live lesson run: trainee ↔ avatar, with step progress.
type TraineeSession struct {
	ID           string               `json:"id"`
	PersonaID    string               `json:"persona_id"`
	LessonID     string               `json:"lesson_id"`
	LessonTitle  string               `json:"lesson_title"`
	Provider     string               `json:"provider"`
	Status       TraineeSessionStatus `json:"status"`
	StepIndex    int                  `json:"step_index"`
	StepCount    int                  `json:"step_count"`
	CurrentStep  *LessonStep          `json:"current_step,omitempty"`
	Lesson       Lesson               `json:"lesson"`
	AvatarTicket any                  `json:"avatar_ticket,omitempty"`
	CreatedAt    time.Time            `json:"created_at"`
	UpdatedAt    time.Time            `json:"updated_at"`
	Events       []TraineeEvent       `json:"events,omitempty"`
}

// TraineeEvent records advances and notes during a lesson.
type TraineeEvent struct {
	At      time.Time `json:"at"`
	Type    string    `json:"type"` // started | advanced | completed | note
	StepID  string    `json:"step_id,omitempty"`
	Message string    `json:"message,omitempty"`
}

// TraineeStore keeps in-memory trainee sessions.
type TraineeStore struct {
	mu   sync.RWMutex
	byID map[string]*TraineeSession
}

// NewTraineeStore creates an empty trainee session store.
func NewTraineeStore() *TraineeStore {
	return &TraineeStore{byID: map[string]*TraineeSession{}}
}

// Start begins a lesson for a trainee.
func (s *TraineeStore) Start(personaID, lessonID, provider string, lesson Lesson) (*TraineeSession, error) {
	if personaID == "" || lessonID == "" {
		return nil, fmt.Errorf("persona_id and lesson_id are required")
	}
	if len(lesson.Steps) == 0 {
		return nil, fmt.Errorf("lesson has no steps")
	}
	id, err := randomID("trn_")
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	step := lesson.Steps[0]
	sess := &TraineeSession{
		ID:          id,
		PersonaID:   personaID,
		LessonID:    lesson.ID,
		LessonTitle: lesson.Title,
		Provider:    provider,
		Status:      TraineeActive,
		StepIndex:   0,
		StepCount:   len(lesson.Steps),
		CurrentStep: &step,
		Lesson:      lesson,
		CreatedAt:   now,
		UpdatedAt:   now,
		Events: []TraineeEvent{{
			At:      now,
			Type:    "started",
			StepID:  step.ID,
			Message: "Lesson started",
		}},
	}
	s.mu.Lock()
	s.byID[id] = sess
	s.mu.Unlock()
	return cloneSession(sess), nil
}

func (s *TraineeStore) Get(id string) (*TraineeSession, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	sess, ok := s.byID[id]
	if !ok {
		return nil, false
	}
	return cloneSession(sess), true
}

// Advance moves to the next step or completes the lesson.
func (s *TraineeStore) Advance(id, reason string) (*TraineeSession, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sess, ok := s.byID[id]
	if !ok {
		return nil, fmt.Errorf("trainee session not found")
	}
	if sess.Status != TraineeActive {
		return cloneSession(sess), nil
	}
	now := time.Now().UTC()
	if sess.StepIndex >= len(sess.Lesson.Steps)-1 {
		sess.Status = TraineeCompleted
		sess.UpdatedAt = now
		sess.Events = append(sess.Events, TraineeEvent{
			At:      now,
			Type:    "completed",
			StepID:  sess.Lesson.Steps[sess.StepIndex].ID,
			Message: reasonOr(reason, "Lesson completed"),
		})
		return cloneSession(sess), nil
	}
	sess.StepIndex++
	step := sess.Lesson.Steps[sess.StepIndex]
	sess.CurrentStep = &step
	sess.UpdatedAt = now
	sess.Events = append(sess.Events, TraineeEvent{
		At:      now,
		Type:    "advanced",
		StepID:  step.ID,
		Message: reasonOr(reason, "Advanced to "+step.Title),
	})
	return cloneSession(sess), nil
}

// AttachTicket stores the avatar provider ticket on the trainee session.
func (s *TraineeStore) AttachTicket(id string, ticket any) (*TraineeSession, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sess, ok := s.byID[id]
	if !ok {
		return nil, fmt.Errorf("trainee session not found")
	}
	sess.AvatarTicket = ticket
	sess.UpdatedAt = time.Now().UTC()
	return cloneSession(sess), nil
}

func cloneSession(s *TraineeSession) *TraineeSession {
	cp := *s
	if s.CurrentStep != nil {
		step := *s.CurrentStep
		cp.CurrentStep = &step
	}
	if s.Events != nil {
		cp.Events = append([]TraineeEvent(nil), s.Events...)
	}
	cp.Lesson.Steps = append([]LessonStep(nil), s.Lesson.Steps...)
	return &cp
}

func reasonOr(reason, fallback string) string {
	if reason == "" {
		return fallback
	}
	return reason
}

func randomID(prefix string) (string, error) {
	var b [12]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return prefix + hex.EncodeToString(b[:]), nil
}
