package main

import (
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"

	"github.com/asharksfishbowl/AI-Avatar-Trainer/internal/api"
	"github.com/asharksfishbowl/AI-Avatar-Trainer/internal/config"
	"github.com/asharksfishbowl/AI-Avatar-Trainer/internal/persona"
	"github.com/asharksfishbowl/AI-Avatar-Trainer/internal/providers"
	"github.com/asharksfishbowl/AI-Avatar-Trainer/internal/providers/native"
	"github.com/asharksfishbowl/AI-Avatar-Trainer/internal/providers/nuance"
	"github.com/asharksfishbowl/AI-Avatar-Trainer/internal/training"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}

	registry, err := buildRegistry(cfg)
	if err != nil {
		log.Fatal(err)
	}

	store := persona.NewStore()
	curricula := training.NewStore()
	trainees := training.NewTraineeStore()
	for _, p := range store.List() {
		curricula.SeedIfMissing(p.ID)
	}
	srv := api.New(registry, store, curricula, trainees)

	names := make([]string, 0, len(registry.Names()))
	for _, n := range registry.Names() {
		names = append(names, string(n))
	}
	log.Printf(
		"AI Avatar Trainer listening on %s (default=%s available=%s)",
		cfg.HTTPAddr,
		registry.Default,
		strings.Join(names, ","),
	)
	if err := http.ListenAndServe(cfg.HTTPAddr, srv.Mux); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func buildRegistry(cfg config.Config) (*providers.Registry, error) {
	nativeProvider := native.New(native.Config{
		LLMURL:       cfg.NativeLLMURL,
		TTSURL:       cfg.NativeTTSURL,
		STTURL:       cfg.NativeSTTURL,
		LiveLinkHost: cfg.LiveLinkHost,
		LiveLinkPort: cfg.LiveLinkPort,
	})

	list := []providers.AvatarProvider{nativeProvider}
	if cfg.NuanceAPIKey != "" {
		nuanceProvider, err := nuance.New(nuance.Config{
			APIURL: cfg.NuanceAPIURL,
			APIKey: cfg.NuanceAPIKey,
		})
		if err != nil {
			return nil, err
		}
		list = append(list, nuanceProvider)
	} else if cfg.DefaultProvider == providers.ProviderNuance {
		return nil, fmt.Errorf("nuance default selected but NUANCE_API_KEY is empty")
	} else {
		log.Printf("NUANCE_API_KEY not set — Nuance Live disabled; native/MetaHuman still available")
	}

	defaultName := cfg.DefaultProvider
	if _, found := indexByName(list, defaultName); !found {
		defaultName = providers.ProviderNative
	}
	return providers.NewRegistry(defaultName, list...)
}

func indexByName(list []providers.AvatarProvider, name providers.ProviderName) (providers.AvatarProvider, bool) {
	for _, p := range list {
		if p.Name() == name {
			return p, true
		}
	}
	return nil, false
}
