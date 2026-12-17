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
	Provider providers.ProviderName

	NuanceAPIURL string
	NuanceAPIKey string

	NativeLLMURL string
	NativeTTSURL string
	NativeSTTURL string

	LiveLinkHost string
	LiveLinkPort int
}

// Load reads configuration from environment variables.
func Load() (Config, error) {
	cfg := Config{
		HTTPAddr:     getenv("HTTP_ADDR", ":8080"),
		Provider:     providers.ProviderName(strings.ToLower(getenv("AVATAR_PROVIDER", "nuance"))),
		NuanceAPIURL: getenv("NUANCE_API_URL", "https://api.nuancelabs.ai"),
		NuanceAPIKey: os.Getenv("NUANCE_API_KEY"),
		NativeLLMURL: os.Getenv("NATIVE_LLM_URL"),
		NativeTTSURL: os.Getenv("NATIVE_TTS_URL"),
		NativeSTTURL: os.Getenv("NATIVE_STT_URL"),
		LiveLinkHost: getenv("METAHUMAN_LIVELINK_HOST", "127.0.0.1"),
		LiveLinkPort: getenvInt("METAHUMAN_LIVELINK_PORT", 11111),
	}
	switch cfg.Provider {
	case providers.ProviderNuance, providers.ProviderNative:
	default:
		return Config{}, fmt.Errorf("config: unknown AVATAR_PROVIDER %q (use nuance|native)", cfg.Provider)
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
