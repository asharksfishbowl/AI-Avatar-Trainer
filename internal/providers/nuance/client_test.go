package nuance

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/asharksfishbowl/AI-Avatar-Trainer/internal/providers"
)

func TestMintSessionRejectsMetaHuman(t *testing.T) {
	c, err := New(Config{APIKey: "nk_test"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.MintSession(context.Background(), providers.SessionRequest{
		RenderTarget: "metahuman",
		Persona:      providers.PersonaSpec{SystemPrompt: "hi"},
	})
	if err == nil {
		t.Fatal("expected metahuman rejection")
	}
}

func TestMintSessionPostsToken(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/session-tokens" {
			t.Fatalf("path %s", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer nk_test" {
			t.Fatalf("auth %q", got)
		}
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body["end_user_id"] != "u1" {
			t.Fatalf("body %#v", body)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"token":"st_abc","expires_at":"2030-01-01T00:00:00Z","warnings":[]}`))
	}))
	defer srv.Close()

	c, err := New(Config{APIURL: srv.URL, APIKey: "nk_test", HTTPClient: srv.Client()})
	if err != nil {
		t.Fatal(err)
	}
	ticket, err := c.MintSession(context.Background(), providers.SessionRequest{
		EndUserID: "u1",
		Persona: providers.PersonaSpec{
			SystemPrompt:    "You are helpful.",
			NuancePersonaID: "mira",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if ticket.Token != "st_abc" {
		t.Fatalf("token %#v", ticket)
	}
	if ticket.Provider != providers.ProviderNuance {
		t.Fatalf("provider %s", ticket.Provider)
	}
}
