package api

import (
	"encoding/json"
	"net/http"
	"sync"
	"time"

	"github.com/asharksfishbowl/AI-Avatar-Trainer/internal/brain"
	"github.com/asharksfishbowl/AI-Avatar-Trainer/internal/learning"
	"github.com/asharksfishbowl/AI-Avatar-Trainer/internal/persona"
	"github.com/asharksfishbowl/AI-Avatar-Trainer/internal/providers"
	"github.com/asharksfishbowl/AI-Avatar-Trainer/internal/training"
)

// Server is the HTTP surface for the avatar trainer control plane.
type Server struct {
	Registry     *providers.Registry
	Personas     *persona.Store
	Curricula    *training.Store
	Trainees     *training.TraineeStore
	Learning     *learning.DB
	Brain        *brain.Brain
	UI           UIConfig
	DemoAccounts bool
	Mux          *http.ServeMux

	setupMu sync.Mutex
	logins  *limiter
}

// Options holds the course platform dependencies.
type Options struct {
	Learning     *learning.DB
	Brain        *brain.Brain
	UI           UIConfig
	DemoAccounts bool
}

// New wires routes. registry may expose both nuance and native backends.
func New(registry *providers.Registry, personas *persona.Store, curricula *training.Store, trainees *training.TraineeStore, opts Options) *Server {
	s := &Server{
		Registry:     registry,
		Personas:     personas,
		Curricula:    curricula,
		Trainees:     trainees,
		Learning:     opts.Learning,
		Brain:        opts.Brain,
		UI:           opts.UI,
		DemoAccounts: opts.DemoAccounts,
		Mux:          http.NewServeMux(),
		logins:       &limiter{failures: map[string][]time.Time{}},
	}
	s.registerAuth()
	s.registerLearning()
	s.Mux.HandleFunc("GET /healthz", s.handleHealth)
	s.Mux.HandleFunc("GET /v1/provider", s.superadminOnly(s.handleProvider))
	s.Mux.HandleFunc("GET /v1/personas", s.superadminOnly(s.handleListPersonas))
	s.Mux.HandleFunc("POST /v1/personas", s.superadminOnly(s.handleUpsertPersona))
	s.Mux.HandleFunc("GET /v1/personas/{id}/curriculum", s.superadminOnly(s.handleGetCurriculum))
	s.Mux.HandleFunc("PUT /v1/personas/{id}/curriculum", s.superadminOnly(s.handlePutCurriculum))
	s.Mux.HandleFunc("GET /v1/personas/{id}/prompt-preview", s.superadminOnly(s.handlePromptPreview))
	s.Mux.HandleFunc("GET /v1/personas/{id}/lessons", s.superadminOnly(s.handleListLessons))
	s.Mux.HandleFunc("POST /v1/evals", s.superadminOnly(s.handleEval))
	s.Mux.HandleFunc("POST /v1/sessions", s.superadminOnly(s.handleMintSession))
	s.Mux.HandleFunc("POST /v1/trainee/sessions", s.superadminOnly(s.handleStartTrainee))
	s.Mux.HandleFunc("GET /v1/trainee/sessions/{id}", s.superadminOnly(s.handleGetTrainee))
	s.Mux.HandleFunc("POST /v1/trainee/sessions/{id}/advance", s.superadminOnly(s.handleAdvanceTrainee))
	s.Mux.HandleFunc("POST /v1/trainee/sessions/{id}/tools", s.superadminOnly(s.handleTraineeTool))
	s.registerStatic("web/static")
	return s
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	if err := s.Registry.Healthy(r.Context()); err != nil {
		writeErr(w, http.StatusServiceUnavailable, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":        true,
		"provider":  s.Registry.Default,
		"available": s.Registry.Names(),
		"time":      time.Now().UTC(),
	})
}

func (s *Server) handleProvider(w http.ResponseWriter, r *http.Request) {
	available := s.Registry.Names()
	hasNuance := false
	hasNative := false
	for _, name := range available {
		if name == providers.ProviderNuance {
			hasNuance = true
		}
		if name == providers.ProviderNative {
			hasNative = true
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"provider":  s.Registry.Default,
		"available": available,
		"capabilities": map[string]any{
			"custom_face":   hasNative,
			"custom_voice":  hasNative,
			"metahuman":     hasNative,
			"nuance_live":   hasNuance,
			"bring_own_llm": true,
			"dual_provider": hasNuance && hasNative,
			"training":      true,
			"trainee":       true,
			"lessons":       true,
		},
		"providers": map[string]any{
			"nuance": map[string]any{
				"available": hasNuance,
				"label":     "Nuance Live",
				"blurb":     "Stock talking face via Nuance Labs (WebRTC video).",
			},
			"native": map[string]any{
				"available": hasNative,
				"label":     "Native / MetaHuman",
				"blurb":     "Own pipeline ticket with ARKit-52 Live Link hints for Unreal.",
			},
		},
	})
}

func (s *Server) handleListPersonas(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"personas": s.Personas.List()})
}

func (s *Server) handleUpsertPersona(w http.ResponseWriter, r *http.Request) {
	var spec providers.PersonaSpec
	if err := json.NewDecoder(r.Body).Decode(&spec); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	saved, err := s.Personas.Upsert(spec)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	s.Curricula.SeedIfMissing(saved.ID)
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleGetCurriculum(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if _, ok := s.Personas.Get(id); !ok {
		writeErr(w, http.StatusNotFound, "persona not found")
		return
	}
	writeJSON(w, http.StatusOK, s.Curricula.SeedIfMissing(id))
}

func (s *Server) handlePutCurriculum(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if _, ok := s.Personas.Get(id); !ok {
		writeErr(w, http.StatusNotFound, "persona not found")
		return
	}
	var body training.Curriculum
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	body.PersonaID = id
	saved, err := s.Curricula.Upsert(body)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handlePromptPreview(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	p, ok := s.Personas.Get(id)
	if !ok {
		writeErr(w, http.StatusNotFound, "persona not found")
		return
	}
	c := s.Curricula.SeedIfMissing(id)
	rendered := training.RenderSystemPrompt(p.SystemPrompt, c)
	writeJSON(w, http.StatusOK, map[string]any{
		"persona_id":         id,
		"base_prompt":        p.SystemPrompt,
		"curriculum":         c,
		"rendered_prompt":    rendered,
		"curriculum_version": c.Version,
	})
}

func (s *Server) handleEval(w http.ResponseWriter, r *http.Request) {
	var req training.EvalRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	if req.PersonaID == "" || req.ScenarioID == "" {
		writeErr(w, http.StatusBadRequest, "persona_id and scenario_id are required")
		return
	}
	if _, ok := s.Personas.Get(req.PersonaID); !ok {
		writeErr(w, http.StatusNotFound, "persona not found")
		return
	}
	c := s.Curricula.SeedIfMissing(req.PersonaID)
	result, err := training.Evaluate(c, req.ScenarioID, req.AssistantReply)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	status := http.StatusOK
	if !result.Passed {
		status = http.StatusOK // still 200; Passed flag carries the outcome
	}
	writeJSON(w, status, result)
}

func (s *Server) handleMintSession(w http.ResponseWriter, r *http.Request) {
	var req providers.SessionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	if req.Persona.ID != "" {
		if stored, ok := s.Personas.Get(req.Persona.ID); ok {
			if req.Persona.SystemPrompt == "" {
				req.Persona = stored
			} else {
				// Keep client edits but fill identity fields from store when blank.
				if req.Persona.DisplayName == "" {
					req.Persona.DisplayName = stored.DisplayName
				}
				if req.Persona.NuancePersonaID == "" {
					req.Persona.NuancePersonaID = stored.NuancePersonaID
				}
			}
		}
	}
	// Fold training curriculum (+ optional lesson) into the live system prompt.
	if req.Persona.ID != "" {
		c := s.Curricula.SeedIfMissing(req.Persona.ID)
		req.Persona.SystemPrompt = training.RenderSystemPrompt(req.Persona.SystemPrompt, c)
		if req.LessonID != "" {
			if lesson, ok := training.FindLesson(c, req.LessonID); ok {
				stepIdx := 0
				if req.TraineeSessionID != "" {
					if ts, ok := s.Trainees.Get(req.TraineeSessionID); ok {
						stepIdx = ts.StepIndex
					}
				}
				req.Persona.SystemPrompt = training.RenderLessonPrompt(req.Persona.SystemPrompt, lesson, stepIdx)
				if len(req.Persona.Tools) == 0 {
					for _, t := range training.LessonTools() {
						req.Persona.Tools = append(req.Persona.Tools, providers.ToolDef{
							Name:        t.Name,
							Description: t.Description,
							Parameters:  t.Parameters,
						})
					}
				}
			}
		}
	}
	if req.Provider == "" {
		req.Provider = string(s.Registry.Default)
	}
	if req.RenderTarget == "" {
		if req.Provider == string(providers.ProviderNative) {
			req.RenderTarget = "metahuman"
		} else {
			req.RenderTarget = "web_video"
		}
	}
	ticket, err := s.Registry.MintSession(r.Context(), req)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, ticket)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
