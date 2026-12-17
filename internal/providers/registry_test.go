package providers_test

import (
	"context"
	"testing"

	"github.com/asharksfishbowl/AI-Avatar-Trainer/internal/providers"
	"github.com/asharksfishbowl/AI-Avatar-Trainer/internal/providers/native"
)

func TestRegistryRoutesByProvider(t *testing.T) {
	nativeProvider := native.New(native.Config{})
	reg, err := providers.NewRegistry(providers.ProviderNative, nativeProvider)
	if err != nil {
		t.Fatal(err)
	}
	ticket, err := reg.MintSession(context.Background(), providers.SessionRequest{
		Provider:     "native",
		RenderTarget: "metahuman",
		Persona:      providers.PersonaSpec{SystemPrompt: "hi"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if ticket.Provider != providers.ProviderNative {
		t.Fatalf("got %s", ticket.Provider)
	}
}

func TestRegistryRejectsUnknown(t *testing.T) {
	reg, err := providers.NewRegistry(providers.ProviderNative, native.New(native.Config{}))
	if err != nil {
		t.Fatal(err)
	}
	_, err = reg.MintSession(context.Background(), providers.SessionRequest{
		Provider: "nuance",
		Persona:  providers.PersonaSpec{SystemPrompt: "hi"},
	})
	if err == nil {
		t.Fatal("expected unknown provider error")
	}
}
