package handlers

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/jaltszeimer/plantry/backend/internal/adapters/anthropic"
	"github.com/jaltszeimer/plantry/backend/internal/domain/llm"
	"github.com/jaltszeimer/plantry/backend/internal/domain/settings"
)

// aiKeyCheckTimeout bounds the start-up key check.
const aiKeyCheckTimeout = 15 * time.Second

// CheckAIKey checks the configured provider key once, with the free
// models-list call the settings page uses, and logs a warning (which reaches
// the live signal) when the provider rejects it. It never fails or delays
// the caller beyond aiKeyCheckTimeout: run it in the background with a
// context that ends at shutdown. No provider, the fake provider and no key
// are not checked. The key is never logged.
func CheckAIKey(ctx context.Context, svc *settings.Service) {
	cfg, err := svc.EffectiveAI(ctx)
	if err != nil {
		slog.InfoContext(ctx, "ai key check skipped", "error", err)
		return
	}
	c := keyChecker{client: &http.Client{Timeout: aiKeyCheckTimeout}, openaiURL: "https://api.openai.com"}
	c.check(ctx, strings.ToLower(cfg.Provider), cfg.APIKey)
}

type keyChecker struct {
	client       *http.Client
	anthropicURL string // empty: the adapter's default
	openaiURL    string
}

func (c keyChecker) check(ctx context.Context, provider, apiKey string) {
	if apiKey == "" || (provider != "anthropic" && provider != "openai") {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, aiKeyCheckTimeout)
	defer cancel()
	// Logged below: a fixed word, never a value from the settings.
	name := "anthropic"
	var err error
	if provider == "openai" {
		name = "openai"
		_, err = fetchOpenAIModels(ctx, c.client, c.openaiURL, apiKey)
	} else {
		opts := []anthropic.Option{anthropic.WithHTTPClient(c.client)}
		if c.anthropicURL != "" {
			opts = append(opts, anthropic.WithBaseURL(c.anthropicURL))
		}
		_, err = anthropic.New(apiKey, opts...).ListModels(ctx)
	}
	if err == nil {
		return
	}
	kind := llm.FailureKind(err)
	status := 0
	var pe llm.ProviderError
	if errors.As(err, &pe) {
		status = pe.ProviderStatus()
	}
	// Only the provider's own refusal is a finding; a network error or a busy
	// provider says nothing about the key.
	if kind == string(llm.FailureKeyRejected) {
		slog.WarnContext(ctx, "ai key check failed", "kind", kind, "provider", name, "provider_status", status)
		return
	}
	slog.InfoContext(ctx, "ai key check inconclusive", "kind", kind, "provider", name, "provider_status", status)
}
