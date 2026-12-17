// Package nuance implements AvatarProvider against Nuance Labs' Nuance Live API.
//
// Docs: https://docs.nuancelabs.ai/
// Flow: server POSTs /session-tokens with nk_… key → returns st_… for the browser
// JS SDK (@nuancelabs/js-sdk). The browser then opens the WebRTC conversation;
// this Go service never sees the media plane.
package nuance

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/asharksfishbowl/AI-Avatar-Trainer/internal/providers"
)

const defaultAPIURL = "https://api.nuancelabs.ai"

// Config holds server-side Nuance credentials.
type Config struct {
	APIURL string
	APIKey string
	// HTTPClient optional; defaults to http.DefaultClient.
	HTTPClient *http.Client
}

// Client mints Nuance Live session tokens.
type Client struct {
	apiURL string
	apiKey string
	http   *http.Client
}

// New constructs a Nuance provider. apiKey must be the nk_… secret.
func New(cfg Config) (*Client, error) {
	key := strings.TrimSpace(cfg.APIKey)
	if key == "" {
		return nil, fmt.Errorf("nuance: NUANCE_API_KEY is required")
	}
	url := strings.TrimRight(strings.TrimSpace(cfg.APIURL), "/")
	if url == "" {
		url = defaultAPIURL
	}
	hc := cfg.HTTPClient
	if hc == nil {
		hc = &http.Client{Timeout: 30 * time.Second}
	}
	return &Client{apiURL: url, apiKey: key, http: hc}, nil
}

func (c *Client) Name() providers.ProviderName { return providers.ProviderNuance }

func (c *Client) Healthy(ctx context.Context) error {
	// Preview API has no public health route; treat configured key presence as OK.
	if c.apiKey == "" {
		return fmt.Errorf("nuance: missing API key")
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
		return nil
	}
}

// sessionTokenRequest mirrors Nuance's POST /session-tokens body.
// See https://docs.nuancelabs.ai/configure
type sessionTokenRequest struct {
	Personality    *personality    `json:"personality,omitempty"`
	EndUserID      string          `json:"end_user_id,omitempty"`
	Interface      string          `json:"interface,omitempty"`
	InterfaceSetup *interfaceSetup `json:"interface_setup,omitempty"`
	Expressiveness *float64        `json:"expressiveness,omitempty"`
}

type personality struct {
	PersonaID    string `json:"persona_id,omitempty"`
	SystemPrompt string `json:"system_prompt,omitempty"`
}

type interfaceSetup struct {
	Delegation   *delegation   `json:"delegation,omitempty"`
	RuntimeTools map[string]bool `json:"runtime_tools,omitempty"`
}

type delegation struct {
	Type      string             `json:"type"`
	Responses *responsesDelegation `json:"responses,omitempty"`
}

type responsesDelegation struct {
	Model        string              `json:"model"`
	Instructions string              `json:"instructions,omitempty"`
	Tools        []map[string]any    `json:"tools,omitempty"`
}

type sessionTokenResponse struct {
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expires_at"`
	Warnings  []string  `json:"warnings"`
}

// MintSession creates a Nuance Live session token for the given persona.
func (c *Client) MintSession(ctx context.Context, req providers.SessionRequest) (*providers.SessionTicket, error) {
	if req.RenderTarget == "metahuman" {
		return nil, fmt.Errorf("nuance: MetaHuman render target is unsupported — Nuance streams its own face video; use provider=native for MetaHuman")
	}

	body := sessionTokenRequest{
		EndUserID:      req.EndUserID,
		Expressiveness: req.Persona.Expressiveness,
		Personality: &personality{
			PersonaID:    firstNonEmpty(req.Persona.NuancePersonaID, "mira"),
			SystemPrompt: req.Persona.SystemPrompt,
		},
	}

	if len(req.Persona.Tools) > 0 {
		tools := make([]map[string]any, 0, len(req.Persona.Tools))
		for _, t := range req.Persona.Tools {
			tools = append(tools, map[string]any{
				"type":        "function",
				"name":        t.Name,
				"description": t.Description,
				"parameters":  t.Parameters,
			})
		}
		body.InterfaceSetup = &interfaceSetup{
			Delegation: &delegation{
				Type: "responses",
				Responses: &responsesDelegation{
					Model:        "default",
					Instructions: "Use the provided tools when they match the user's request, then answer briefly.",
					Tools:        tools,
				},
			},
			RuntimeTools: map[string]bool{"stay_quiet": true},
		}
	}

	raw, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.apiURL+"/session-tokens", bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Authorization", "Bearer "+c.apiKey)
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := c.http.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("nuance: session-tokens: %w", err)
	}
	defer resp.Body.Close()
	payload, _ := io.ReadAll(resp.Body)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("nuance: session-tokens %d: %s", resp.StatusCode, strings.TrimSpace(string(payload)))
	}

	var out sessionTokenResponse
	if err := json.Unmarshal(payload, &out); err != nil {
		return nil, fmt.Errorf("nuance: decode: %w", err)
	}

	return &providers.SessionTicket{
		Provider:  providers.ProviderNuance,
		SessionID: out.Token, // st_… uniquely identifies the mint until conversation starts
		Token:     out.Token,
		ExpiresAt: out.ExpiresAt,
		Warnings:  out.Warnings,
		ClientHints: map[string]string{
			"sdk":          "@nuancelabs/js-sdk",
			"docs":         "https://docs.nuancelabs.ai/quickstart",
			"media_plane":  "nuance_webrtc",
			"custom_face":  "false",
			"own_voice":    "false",
		},
	}, nil
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
