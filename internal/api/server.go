package api

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/asharksfishbowl/AI-Avatar-Trainer/internal/persona"
	"github.com/asharksfishbowl/AI-Avatar-Trainer/internal/providers"
)

// Server is the HTTP surface for the avatar trainer control plane.
type Server struct {
	Provider providers.AvatarProvider
	Personas *persona.Store
	Mux      *http.ServeMux
}

// New wires routes.
func New(p providers.AvatarProvider, store *persona.Store) *Server {
	s := &Server{Provider: p, Personas: store, Mux: http.NewServeMux()}
	s.Mux.HandleFunc("GET /healthz", s.handleHealth)
	s.Mux.HandleFunc("GET /v1/provider", s.handleProvider)
	s.Mux.HandleFunc("GET /v1/personas", s.handleListPersonas)
	s.Mux.HandleFunc("POST /v1/personas", s.handleUpsertPersona)
	s.Mux.HandleFunc("POST /v1/sessions", s.handleMintSession)
	s.Mux.Handle("/", http.FileServer(http.Dir("web/static")))
	return s
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	if err := s.Provider.Healthy(r.Context()); err != nil {
		writeErr(w, http.StatusServiceUnavailable, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":       true,
		"provider": s.Provider.Name(),
		"time":     time.Now().UTC(),
	})
}

func (s *Server) handleProvider(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"provider": s.Provider.Name(),
		"capabilities": map[string]any{
			"custom_face":   s.Provider.Name() == providers.ProviderNative,
			"custom_voice":  s.Provider.Name() == providers.ProviderNative,
			"metahuman":     s.Provider.Name() == providers.ProviderNative,
			"nuance_live":   s.Provider.Name() == providers.ProviderNuance,
			"bring_own_llm": true, // Nuance: as a tool; Native: as the cognition core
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
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleMintSession(w http.ResponseWriter, r *http.Request) {
	var req providers.SessionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	if req.Persona.ID != "" && req.Persona.SystemPrompt == "" {
		if stored, ok := s.Personas.Get(req.Persona.ID); ok {
			req.Persona = stored
		}
	}
	ticket, err := s.Provider.MintSession(r.Context(), req)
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
