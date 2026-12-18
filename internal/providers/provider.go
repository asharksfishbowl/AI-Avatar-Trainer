// Package providers defines the avatar runtime surface shared by Nuance Live
// and the native (own-stack) pipeline. Callers talk to AvatarProvider only;
// concrete backends live under nuance/, native/, and metahuman/.
package providers

import (
	"context"
	"time"
)

// ProviderName selects which runtime backs a session.
type ProviderName string

const (
	ProviderNuance ProviderName = "nuance"
	ProviderNative ProviderName = "native"
)

// PersonaSpec is the trainer's view of who the avatar is.
// Nuance maps this onto personality + interface_setup on session-token mint.
// Native maps it onto prompt / voice / face assets in our own pipeline.
type PersonaSpec struct {
	ID           string            `json:"id"`
	DisplayName  string            `json:"display_name"`
	SystemPrompt string            `json:"system_prompt"`
	// Nuance persona_id (e.g. "mira"). Ignored by native unless bridged.
	NuancePersonaID string `json:"nuance_persona_id,omitempty"`
	// Expressiveness 0–2 for Nuance Live; optional elsewhere.
	Expressiveness *float64 `json:"expressiveness,omitempty"`
	// Tools the persona may call (JSON-schema style, provider-agnostic).
	Tools []ToolDef `json:"tools,omitempty"`
	// Extra provider-specific knobs (kept opaque on purpose).
	Metadata map[string]string `json:"metadata,omitempty"`
}

// ToolDef is a function the avatar may invoke mid-conversation.
type ToolDef struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Parameters  map[string]any `json:"parameters"`
}

// SessionRequest is what the trainer sends when a user starts a call.
type SessionRequest struct {
	EndUserID string      `json:"end_user_id"`
	Persona   PersonaSpec `json:"persona"`
	// Provider selects nuance | native. Empty uses the server default.
	Provider string `json:"provider,omitempty"`
	// Rendering target hint: "web_video" | "metahuman" | "both"
	RenderTarget string `json:"render_target,omitempty"`
	// LessonID optionally runs a guided training lesson during the session.
	LessonID string `json:"lesson_id,omitempty"`
	// TraineeSessionID links an avatar mint to a live trainee lesson run.
	TraineeSessionID string `json:"trainee_session_id,omitempty"`
}

// SessionTicket is handed to the client. For Nuance this is primarily the
// short-lived st_… token; for native it may include LiveKit / Live Link info.
type SessionTicket struct {
	Provider   ProviderName `json:"provider"`
	SessionID  string       `json:"session_id"`
	Token      string       `json:"token,omitempty"`
	ExpiresAt  time.Time    `json:"expires_at,omitempty"`
	ClientHints map[string]string `json:"client_hints,omitempty"`
	Warnings   []string     `json:"warnings,omitempty"`
}

// AvatarProvider is the only interface the HTTP API depends on.
type AvatarProvider interface {
	Name() ProviderName
	// MintSession creates a client-usable ticket. Secrets stay on the server.
	MintSession(ctx context.Context, req SessionRequest) (*SessionTicket, error)
	Healthy(ctx context.Context) error
}

// FaceDriver is an optional sink for ARKit-52 (or similar) frames.
// Nuance Live does not expose this — it streams finished video.
// MetaHuman / Unreal integrations implement FaceDriver on the native path.
type FaceDriver interface {
	// PushFrame delivers one facial animation frame. Weights are named
	// ARKit-52 curves (jawOpen, mouthSmileLeft, …) in [0,1].
	PushFrame(ctx context.Context, t time.Duration, weights map[string]float32) error
	Close() error
}
