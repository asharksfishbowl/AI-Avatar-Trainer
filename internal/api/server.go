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
	Registry *providers.Registry
	Personas *persona.Store
	Mux      *http.ServeMux
}

// New wires routes. registry may expose both nuance and native backends.
func New(registry *providers.Registry, store *persona.Store) *Server {
	s := &Server{Registry: registry, Personas: store, Mux: http.NewServeMux()}
	s.Mux.HandleFunc("GET /healthz", s.handleHealth)
	s.Mux.HandleFunc("GET /v1/provider", s.handleProvider)
	s.Mux.HandleFunc("GET /v1/personas", s.handleListPersonas)
	s.Mux.HandleFunc("POST /v1/personas", s.handleUpsertPersona)
	s.Mux.HandleFunc("POST /v1/sessions", s.handleMintSession)
	s.Mux.Handle("/", http.FileServer(http.Dir("web/static")))
	return s
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	if err := s.Registry.Healthy(r.Context()); err != nil {
		writeErr(w, http.StatusServiceUnavailable, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":       true,
		"provider": s.Registry.Default,
		"available": s.Registry.Names(),
		"time":     time.Now().UTC(),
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
