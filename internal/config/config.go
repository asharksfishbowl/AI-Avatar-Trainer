package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/asharksfishbowl/AI-Avatar-Trainer/internal/providers"
)

// Config is process configuration loaded from the environment.
type Config struct {
	HTTPAddr string
	// DefaultProvider is used when a session omits provider.
	DefaultProvider providers.ProviderName
	// PreferBoth registers native always and nuance when a key is present.
	PreferBoth bool

	NuanceAPIURL string
	NuanceAPIKey string

	NativeLLMURL string
	NativeTTSURL string
	NativeSTTURL string

	LiveLinkHost string
	LiveLinkPort int

	// DataDir holds learning.json; empty keeps data in memory only.
	DataDir string
	// DatabaseURL selects Postgres; data in DataDir is imported once when it is empty.
	DatabaseURL string
	// SeedDemo creates the demo organization and course on first start.
	SeedDemo bool
	// SeedTestAccounts creates one public demo login per role.
	SeedTestAccounts bool
	// Bootstrap admin, created only when there are no accounts yet.
	BootstrapAdminEmail    string
	BootstrapAdminPassword string

	AnthropicAPIKey string
	AnthropicAPIURL string
	LLMModel        string

	UITheme string
	UIMode  string
}

// Load reads configuration from environment variables.
//
// AVATAR_PROVIDER:
//   - nuance — default mint path Nuance (requires NUANCE_API_KEY); native still registered
//   - native — default mint path native; Nuance registered if key present
//   - both   — register every available backend; default Nuance if keyed else native
func Load() (Config, error) {
	raw := strings.ToLower(getenv("AVATAR_PROVIDER", "both"))
	cfg := Config{
		HTTPAddr:     getenv("HTTP_ADDR", ":8080"),
		NuanceAPIURL: getenv("NUANCE_API_URL", "https://api.nuancelabs.ai"),
		NuanceAPIKey: strings.TrimSpace(os.Getenv("NUANCE_API_KEY")),
		NativeLLMURL: os.Getenv("NATIVE_LLM_URL"),
		NativeTTSURL: os.Getenv("NATIVE_TTS_URL"),
		NativeSTTURL: os.Getenv("NATIVE_STT_URL"),
		LiveLinkHost: getenv("METAHUMAN_LIVELINK_HOST", "127.0.0.1"),
		LiveLinkPort: getenvInt("METAHUMAN_LIVELINK_PORT", 11111),
		PreferBoth:   true,

		DataDir:                os.Getenv("DATA_DIR"),
		DatabaseURL:            strings.TrimSpace(os.Getenv("DATABASE_URL")),
		SeedDemo:               getenv("SEED_DEMO", "true") != "false",
		SeedTestAccounts:       getenv("SEED_TEST_ACCOUNTS", "false") == "true",
		BootstrapAdminEmail:    strings.TrimSpace(os.Getenv("BOOTSTRAP_ADMIN_EMAIL")),
		BootstrapAdminPassword: os.Getenv("BOOTSTRAP_ADMIN_PASSWORD"),
		AnthropicAPIKey:        strings.TrimSpace(os.Getenv("ANTHROPIC_API_KEY")),
		AnthropicAPIURL:        getenv("ANTHROPIC_API_URL", "https://api.anthropic.com"),
		LLMModel:               getenv("LLM_MODEL", "claude-haiku-5-5"),
		UITheme:                strings.ToLower(getenv("UI_THEME", "blue")),
		UIMode:                 strings.ToLower(getenv("UI_MODE", "light")),
	}

	switch raw {
	case "nuance":
		cfg.DefaultProvider = providers.ProviderNuance
	case "native":
		cfg.DefaultProvider = providers.ProviderNative
	case "both", "":
		cfg.PreferBoth = true
		if cfg.NuanceAPIKey != "" {
			cfg.DefaultProvider = providers.ProviderNuance
		} else {
			cfg.DefaultProvider = providers.ProviderNative
		}
	default:
		return Config{}, fmt.Errorf("config: unknown AVATAR_PROVIDER %q (use nuance|native|both)", raw)
	}

	if cfg.DefaultProvider == providers.ProviderNuance && cfg.NuanceAPIKey == "" && raw == "nuance" {
		return Config{}, fmt.Errorf("config: AVATAR_PROVIDER=nuance requires NUANCE_API_KEY (or use both/native)")
	}
	return cfg, nil
}

func getenv(k, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		return v
	}
	return fallback
}

func getenvInt(k string, fallback int) int {
	v := strings.TrimSpace(os.Getenv(k))
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return fallback
	}
	return n
}
