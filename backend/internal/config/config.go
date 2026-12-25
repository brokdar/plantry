package config

import (
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/jaltszeimer/plantry/backend/internal/devclock"
)

type Config struct {
	Port              int
	DBPath            string
	LogLevel          slog.Level
	ImagePath         string
	FDCAPIKey         string
	AIProvider        string // "openai" | "anthropic" | "fake" | ""
	AIModel           string
	AIAPIKey          string
	AIRateLimitPerMin int
	AIFakeScript      string
	DevMode           bool      // exposes dev-only debug endpoints; PLANTRY_DEV_MODE
	SecretKey         string    // PLANTRY_SECRET_KEY: optional; falls back to <data>/secret.key (see EnsureSecretKey)
	OFFDisabled       bool      // PLANTRY_OFF_DISABLED: skip Open Food Facts lookups (hermetic e2e)
	DevClock          time.Time // PLANTRY_DEV_CLOCK: simulated start time; zero is the real clock; needs DevMode
	PhotoSearchURL    string    // PLANTRY_PHOTO_SEARCH_URL: address of a SearXNG server; empty leaves the photo search off
	TrustedOrigins    []string  // PLANTRY_TRUSTED_ORIGINS: comma-separated scheme://host[:port] allowed to make browser writes behind a proxy
}

func Load() (Config, error) {
	cfg := Config{
		Port:              8080,
		DBPath:            "/data/plantry.db",
		LogLevel:          slog.LevelInfo,
		ImagePath:         "/data/images",
		AIRateLimitPerMin: 10,
	}

	if v := os.Getenv("PLANTRY_PORT"); v != "" {
		p, err := strconv.Atoi(v)
		if err != nil || p < 1 || p > 65535 {
			return Config{}, fmt.Errorf("PLANTRY_PORT invalid: %q", v)
		}
		cfg.Port = p
	}

	if v := os.Getenv("PLANTRY_DB_PATH"); v != "" {
		cfg.DBPath = v
	}

	if v := os.Getenv("PLANTRY_LOG_LEVEL"); v != "" {
		switch strings.ToLower(v) {
		case "debug":
			cfg.LogLevel = slog.LevelDebug
		case "info":
			cfg.LogLevel = slog.LevelInfo
		case "warn", "warning":
			cfg.LogLevel = slog.LevelWarn
		case "error":
			cfg.LogLevel = slog.LevelError
		default:
			return Config{}, fmt.Errorf("PLANTRY_LOG_LEVEL invalid: %q", v)
		}
	}

	if v := os.Getenv("PLANTRY_IMAGE_PATH"); v != "" {
		cfg.ImagePath = v
	}

	if v := os.Getenv("PLANTRY_FDC_API_KEY"); v != "" {
		cfg.FDCAPIKey = v
	}

	if v := os.Getenv("PLANTRY_AI_PROVIDER"); v != "" {
		switch strings.ToLower(v) {
		case "openai", "anthropic", "fake":
			cfg.AIProvider = strings.ToLower(v)
		default:
			return Config{}, fmt.Errorf("PLANTRY_AI_PROVIDER invalid: %q (want openai|anthropic|fake)", v)
		}
	}
	if v := os.Getenv("PLANTRY_AI_MODEL"); v != "" {
		cfg.AIModel = v
	}
	if v := os.Getenv("PLANTRY_AI_API_KEY"); v != "" {
		cfg.AIAPIKey = v
	}
	if v := os.Getenv("PLANTRY_AI_RATE_LIMIT_PER_MIN"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			return Config{}, fmt.Errorf("PLANTRY_AI_RATE_LIMIT_PER_MIN invalid: %q", v)
		}
		cfg.AIRateLimitPerMin = n
	}
	if v := os.Getenv("PLANTRY_AI_FAKE_SCRIPT"); v != "" {
		cfg.AIFakeScript = v
	}

	if v := os.Getenv("PLANTRY_SECRET_KEY"); v != "" {
		cfg.SecretKey = v
	}

	if v := os.Getenv("PLANTRY_DEV_MODE"); v != "" {
		switch strings.ToLower(v) {
		case "1", "true", "yes", "on":
			cfg.DevMode = true
		case "0", "false", "no", "off":
			cfg.DevMode = false
		default:
			return Config{}, fmt.Errorf("PLANTRY_DEV_MODE invalid: %q", v)
		}
	}

	if v := os.Getenv("PLANTRY_OFF_DISABLED"); v != "" {
		switch strings.ToLower(v) {
		case "1", "true", "yes", "on":
			cfg.OFFDisabled = true
		case "0", "false", "no", "off":
			cfg.OFFDisabled = false
		default:
			return Config{}, fmt.Errorf("PLANTRY_OFF_DISABLED invalid: %q", v)
		}
	}

	if v := os.Getenv("PLANTRY_PHOTO_SEARCH_URL"); v != "" {
		u, err := url.Parse(v)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return Config{}, fmt.Errorf("PLANTRY_PHOTO_SEARCH_URL invalid: %q", v)
		}
		cfg.PhotoSearchURL = v
	}

	if v := os.Getenv("PLANTRY_DEV_CLOCK"); v != "" {
		if !cfg.DevMode {
			return Config{}, fmt.Errorf("PLANTRY_DEV_CLOCK needs PLANTRY_DEV_MODE=1")
		}
		t, err := devclock.Parse(v)
		if err != nil {
			return Config{}, fmt.Errorf("PLANTRY_DEV_CLOCK invalid: %w", err)
		}
		cfg.DevClock = t
	}

	if v := os.Getenv("PLANTRY_TRUSTED_ORIGINS"); v != "" {
		check := http.NewCrossOriginProtection()
		for _, o := range strings.Split(v, ",") {
			o = strings.TrimSpace(o)
			if o == "" {
				continue
			}
			if err := check.AddTrustedOrigin(o); err != nil {
				return Config{}, fmt.Errorf("PLANTRY_TRUSTED_ORIGINS invalid: %q: %w", o, err)
			}
			cfg.TrustedOrigins = append(cfg.TrustedOrigins, o)
		}
	}

	// Validate AI config: if a provider is set, model must also be set. API
	// key is required for openai/anthropic; fake reads its script instead.
	if cfg.AIProvider != "" {
		if cfg.AIModel == "" {
			return Config{}, fmt.Errorf("PLANTRY_AI_MODEL required when PLANTRY_AI_PROVIDER is set")
		}
		if cfg.AIProvider == "openai" || cfg.AIProvider == "anthropic" {
			if cfg.AIAPIKey == "" {
				return Config{}, fmt.Errorf("PLANTRY_AI_API_KEY required for %q provider", cfg.AIProvider)
			}
		}
		if cfg.AIProvider == "fake" && cfg.AIFakeScript == "" {
			return Config{}, fmt.Errorf("PLANTRY_AI_FAKE_SCRIPT required for fake provider")
		}
	}

	return cfg, nil
}
