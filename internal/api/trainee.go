package api

import (
	"encoding/json"
	"net/http"

	"github.com/asharksfishbowl/AI-Avatar-Trainer/internal/providers"
	"github.com/asharksfishbowl/AI-Avatar-Trainer/internal/training"
)

type startTraineeRequest struct {
	PersonaID    string `json:"persona_id"`
	LessonID     string `json:"lesson_id"`
	Provider     string `json:"provider,omitempty"`
	EndUserID    string `json:"end_user_id,omitempty"`
	RenderTarget string `json:"render_target,omitempty"`
}

type advanceTraineeRequest struct {
	Reason string `json:"reason,omitempty"`
}

type toolCallRequest struct {
	Name      string         `json:"name"`
	Arguments map[string]any `json:"arguments,omitempty"`
}

func (s *Server) handleListLessons(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if _, ok := s.Personas.Get(id); !ok {
		writeErr(w, http.StatusNotFound, "persona not found")
		return
	}
	c := s.Curricula.SeedIfMissing(id)
	writeJSON(w, http.StatusOK, map[string]any{"persona_id": id, "lessons": c.Lessons})
}

func (s *Server) handleStartTrainee(w http.ResponseWriter, r *http.Request) {
	var req startTraineeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	persona, ok := s.Personas.Get(req.PersonaID)
	if !ok {
		writeErr(w, http.StatusNotFound, "persona not found")
		return
	}
	c := s.Curricula.SeedIfMissing(req.PersonaID)
	lesson, ok := training.FindLesson(c, req.LessonID)
	if !ok {
		writeErr(w, http.StatusNotFound, "lesson not found")
		return
	}
	provider := req.Provider
	if provider == "" {
		provider = string(s.Registry.Default)
	}
	sess, err := s.Trainees.Start(req.PersonaID, req.LessonID, provider, lesson)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}

	endUser := req.EndUserID
	if endUser == "" {
		endUser = "trainee-" + sess.ID
	}
	renderTarget := req.RenderTarget
	if renderTarget == "" {
		if provider == string(providers.ProviderNative) {
			renderTarget = "metahuman"
		} else {
			renderTarget = "web_video"
		}
	}

	prompt := training.RenderSystemPrompt(persona.SystemPrompt, c)
	prompt = training.RenderLessonPrompt(prompt, lesson, sess.StepIndex)

	tools := make([]providers.ToolDef, 0, 2)
	for _, t := range training.LessonTools() {
		tools = append(tools, providers.ToolDef{
			Name:        t.Name,
			Description: t.Description,
			Parameters:  t.Parameters,
		})
	}
	persona.SystemPrompt = prompt
	persona.Tools = tools

	ticket, err := s.Registry.MintSession(r.Context(), providers.SessionRequest{
		EndUserID:        endUser,
		Persona:          persona,
		Provider:         provider,
		RenderTarget:     renderTarget,
		LessonID:         lesson.ID,
		TraineeSessionID: sess.ID,
	})
	if err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	sess, err = s.Trainees.AttachTicket(sess.ID, ticket)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, sess)
}

func (s *Server) handleGetTrainee(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	sess, ok := s.Trainees.Get(id)
	if !ok {
		writeErr(w, http.StatusNotFound, "trainee session not found")
		return
	}
	writeJSON(w, http.StatusOK, sess)
}

func (s *Server) handleAdvanceTrainee(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req advanceTraineeRequest
	_ = json.NewDecoder(r.Body).Decode(&req)
	sess, err := s.Trainees.Advance(id, req.Reason)
	if err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, sess)
}

// handleTraineeTool is what the Nuance/native client calls when the avatar
// invokes advance_lesson or lesson_status mid-conversation.
func (s *Server) handleTraineeTool(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	sess, ok := s.Trainees.Get(id)
	if !ok {
		writeErr(w, http.StatusNotFound, "trainee session not found")
		return
	}
	var req toolCallRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	switch req.Name {
	case "lesson_status":
		writeJSON(w, http.StatusOK, map[string]any{
			"result": map[string]any{
				"lesson_id":    sess.LessonID,
				"lesson_title": sess.LessonTitle,
				"status":       sess.Status,
				"step_index":   sess.StepIndex,
				"step_count":   sess.StepCount,
				"current_step": sess.CurrentStep,
			},
		})
	case "advance_lesson":
		reason, _ := req.Arguments["reason"].(string)
		updated, err := s.Trainees.Advance(id, reason)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		result := map[string]any{
			"status":     updated.Status,
			"step_index": updated.StepIndex,
			"step_count": updated.StepCount,
		}
		if updated.Status == training.TraineeCompleted {
			result["message"] = "Lesson complete. Congratulate the trainee briefly and wrap up."
		} else if updated.CurrentStep != nil {
			result["message"] = "Advanced. Now teach step: " + updated.CurrentStep.Title
			result["current_step"] = updated.CurrentStep
			result["coach_script"] = updated.CurrentStep.CoachScript
			result["ask_trainee"] = updated.CurrentStep.AskTrainee
		}
		writeJSON(w, http.StatusOK, map[string]any{"result": result, "session": updated})
	default:
		writeErr(w, http.StatusBadRequest, "unknown tool "+req.Name)
	}
}
