package main

import (
	"fmt"
	"log"
	"net/http"
	"os"

	"github.com/asharksfishbowl/AI-Avatar-Trainer/internal/api"
	"github.com/asharksfishbowl/AI-Avatar-Trainer/internal/config"
	"github.com/asharksfishbowl/AI-Avatar-Trainer/internal/persona"
	"github.com/asharksfishbowl/AI-Avatar-Trainer/internal/providers"
	"github.com/asharksfishbowl/AI-Avatar-Trainer/internal/providers/native"
	"github.com/asharksfishbowl/AI-Avatar-Trainer/internal/providers/nuance"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}

	provider, err := buildProvider(cfg)
	if err != nil {
		log.Fatal(err)
	}

	store := persona.NewStore()
	srv := api.New(provider, store)

	log.Printf("AI Avatar Trainer listening on %s (provider=%s)", cfg.HTTPAddr, provider.Name())
	if err := http.ListenAndServe(cfg.HTTPAddr, srv.Mux); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func buildProvider(cfg config.Config) (providers.AvatarProvider, error) {
	switch cfg.Provider {
	case providers.ProviderNuance:
		return nuance.New(nuance.Config{
			APIURL: cfg.NuanceAPIURL,
			APIKey: cfg.NuanceAPIKey,
		})
	case providers.ProviderNative:
		return native.New(native.Config{
			LLMURL:       cfg.NativeLLMURL,
			TTSURL:       cfg.NativeTTSURL,
			STTURL:       cfg.NativeSTTURL,
			LiveLinkHost: cfg.LiveLinkHost,
			LiveLinkPort: cfg.LiveLinkPort,
		}), nil
	default:
		return nil, fmt.Errorf("unknown provider %q", cfg.Provider)
	}
}
