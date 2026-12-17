package native

import (
	"context"
	"testing"

	"github.com/asharksfishbowl/AI-Avatar-Trainer/internal/providers"
)

func TestMintSessionMetaHumanHints(t *testing.T) {
	p := New(Config{LiveLinkHost: "10.0.0.2", LiveLinkPort: 22222})
	ticket, err := p.MintSession(context.Background(), providers.SessionRequest{
		EndUserID:    "dev",
		RenderTarget: "metahuman",
		Persona: providers.PersonaSpec{
			ID:           "coach",
			SystemPrompt: "You are a coach.",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if ticket.ClientHints["blendshape_set"] != "arkit52" {
		t.Fatalf("expected arkit52, got %#v", ticket.ClientHints)
	}
	if ticket.ClientHints["livelink_host"] != "10.0.0.2" {
		t.Fatalf("host: %#v", ticket.ClientHints)
	}
	if ticket.ClientHints["livelink_port"] != "22222" {
		t.Fatalf("port: %#v", ticket.ClientHints)
	}
}

func TestMintSessionRequiresPrompt(t *testing.T) {
	p := New(Config{})
	_, err := p.MintSession(context.Background(), providers.SessionRequest{})
	if err == nil {
		t.Fatal("expected error for empty prompt")
	}
}
