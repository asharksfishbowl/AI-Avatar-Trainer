// Package native is the own-stack avatar pipeline.
//
// Unlike Nuance Live (one full-duplex audiovisual model), the native path is a
// composed pipeline you control:
//
//	mic/cam → STT (+ optional vision) → LLM → TTS → lip-sync / ARKit-52 → sink
//
// Sinks include a browser WebRTC video worker OR an Unreal MetaHuman via
// Live Link (see internal/providers/metahuman). This package currently mints
// local session tickets and documents the seams; wire real STT/LLM/TTS next.
package native

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"time"

	"github.com/asharksfishbowl/AI-Avatar-Trainer/internal/providers"
)

// Config for the native pipeline. Empty URLs mean "not wired yet".
type Config struct {
	LLMURL string
	TTSURL string
	STTURL string
	// Optional Live Link endpoint for MetaHuman.
	LiveLinkHost string
	LiveLinkPort int
}

// Pipeline implements providers.AvatarProvider for the own stack.
type Pipeline struct {
	cfg Config
}

// New returns a native provider. Missing upstream URLs are allowed so the
// trainer can run in dry-run / architecture mode.
func New(cfg Config) *Pipeline {
	return &Pipeline{cfg: cfg}
}

func (p *Pipeline) Name() providers.ProviderName { return providers.ProviderNative }

func (p *Pipeline) Healthy(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
		return nil
	}
}

// MintSession issues a local ticket. Real media negotiation (LiveKit room,
// Unreal pixel streaming, etc.) plugs in here later.
func (p *Pipeline) MintSession(ctx context.Context, req providers.SessionRequest) (*providers.SessionTicket, error) {
	_ = ctx
	if req.Persona.SystemPrompt == "" {
		return nil, fmt.Errorf("native: persona.system_prompt is required")
	}
	id, err := randomID()
	if err != nil {
		return nil, err
	}

	hints := map[string]string{
		"pipeline":      "stt_llm_tts_arkit",
		"render_target": first(req.RenderTarget, "web_video"),
		"llm_wired":     boolStr(p.cfg.LLMURL != ""),
		"tts_wired":     boolStr(p.cfg.TTSURL != ""),
		"stt_wired":     boolStr(p.cfg.STTURL != ""),
	}
	if req.RenderTarget == "metahuman" || req.RenderTarget == "both" {
		hints["livelink_host"] = first(p.cfg.LiveLinkHost, "127.0.0.1")
		hints["livelink_port"] = fmt.Sprintf("%d", portOr(p.cfg.LiveLinkPort, 11111))
		hints["blendshape_set"] = "arkit52"
		hints["ue_note"] = "Wire Face_AnimBP Live Link Pose Subject Name to session_id"
	}

	return &providers.SessionTicket{
		Provider:    providers.ProviderNative,
		SessionID:   id,
		Token:       id,
		ExpiresAt:   time.Now().UTC().Add(15 * time.Minute),
		ClientHints: hints,
		Warnings: []string{
			"native pipeline is scaffolded: connect STT/LLM/TTS and a FaceDriver before production use",
		},
	}, nil
}

func randomID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return "nat_" + hex.EncodeToString(b[:]), nil
}

func first(v, fallback string) string {
	if v != "" {
		return v
	}
	return fallback
}

func boolStr(v bool) string {
	if v {
		return "true"
	}
	return "false"
}

func portOr(v, fallback int) int {
	if v == 0 {
		return fallback
	}
	return v
}
