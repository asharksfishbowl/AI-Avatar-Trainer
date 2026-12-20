package main

import (
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"

	"github.com/asharksfishbowl/AI-Avatar-Trainer/internal/api"
	"github.com/asharksfishbowl/AI-Avatar-Trainer/internal/brain"
	"github.com/asharksfishbowl/AI-Avatar-Trainer/internal/config"
	"github.com/asharksfishbowl/AI-Avatar-Trainer/internal/learning"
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
	var db *learning.DB
	if cfg.DatabaseURL != "" {
		db, err = learning.OpenPostgres(cfg.DatabaseURL, cfg.DataDir)
	} else {
		db, err = learning.Open(cfg.DataDir)
	}
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	log.Printf("storage: %s", db.Backend())
	if !db.Persistent() {
		log.Printf("DATA_DIR and DATABASE_URL not set — courses and progress are kept in memory only")
	}
	if db.CountUsers() == 0 {
		if cfg.BootstrapAdminEmail != "" && cfg.BootstrapAdminPassword != "" {
			if _, _, err := db.CreateUser(learning.User{Name: "Platform admin", Email: cfg.BootstrapAdminEmail, Role: learning.RoleSuperadmin}, cfg.BootstrapAdminPassword); err != nil {
				log.Fatalf("bootstrap admin: %v", err)
			}
			log.Printf("created platform admin %s", cfg.BootstrapAdminEmail)
		} else {
			log.Printf("no accounts yet — open the app to create the first administrator")
		}
	}
	ui := learning.NormalizeBranding(learning.Branding{Theme: cfg.UITheme, Mode: cfg.UIMode}, "Training Academy", "blue", "light")
	if cfg.SeedDemo {
		if err := learning.SeedDemo(db, ui.Theme, ui.Mode); err != nil {
			log.Fatal(err)
		}
	}
	if cfg.SeedTestAccounts {
		if err := learning.SeedTestAccounts(db, ui.Theme, ui.Mode); err != nil {
			log.Fatal(err)
		}
		log.Printf("demo test accounts are enabled")
	}
	var llm brain.LLM
	if c := brain.NewClaude(cfg.AnthropicAPIKey, cfg.AnthropicAPIURL, cfg.LLMModel); c != nil {
		llm = c
	} else {
		log.Printf("ANTHROPIC_API_KEY not set — using the offline rubric for grading and practice")
	}
	srv := api.New(registry, store, curricula, trainees, api.Options{
		Learning:     db,
		Brain:        brain.New(llm),
		UI:           api.UIConfig{Theme: ui.Theme, Mode: ui.Mode},
		DemoAccounts: cfg.SeedTestAccounts,
	})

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
	if err := http.ListenAndServe(cfg.HTTPAddr, srv.Handler()); err != nil {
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
