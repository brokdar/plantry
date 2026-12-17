package handlers

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

const testKey = "sk-test-secret-key-1234"

func captureLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelInfo})))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return &buf
}

func TestKeyChecker_WarnsOnlyWhenTheProviderRejectsTheKey(t *testing.T) {
	for name, tc := range map[string]struct {
		provider string
		status   int
		warn     bool
		info     bool
	}{
		"anthropic 401": {"anthropic", http.StatusUnauthorized, true, false},
		"openai 401":    {"openai", http.StatusUnauthorized, true, false},
		"anthropic 403": {"anthropic", http.StatusForbidden, true, false},
		"anthropic 529": {"anthropic", 529, false, true},
		"openai 500":    {"openai", http.StatusInternalServerError, false, true},
		"anthropic ok":  {"anthropic", http.StatusOK, false, false},
		"openai ok":     {"openai", http.StatusOK, false, false},
	} {
		t.Run(name, func(t *testing.T) {
			logs := captureLogs(t)
			calls := 0
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				calls++
				w.WriteHeader(tc.status)
				if tc.status == http.StatusOK {
					_, _ = w.Write([]byte(`{"data":[],"has_more":false}`))
				}
			}))
			defer srv.Close()
			c := keyChecker{client: srv.Client(), anthropicURL: srv.URL, openaiURL: srv.URL}
			c.check(context.Background(), tc.provider, testKey)

			assert.Equal(t, 1, calls)
			out := logs.String()
			assert.Equal(t, tc.warn, strings.Contains(out, "level=WARN msg=\"ai key check failed\""), out)
			assert.Equal(t, tc.info, strings.Contains(out, "level=INFO msg=\"ai key check inconclusive\""), out)
			assert.NotContains(t, out, testKey[:8], "the key is never logged")
			if tc.warn {
				assert.Contains(t, out, "provider="+tc.provider)
				assert.Contains(t, out, "provider_status=")
				assert.Contains(t, out, "kind=key_rejected")
			}
		})
	}
}

func TestKeyChecker_NetworkErrorIsInfo(t *testing.T) {
	logs := captureLogs(t)
	srv := httptest.NewServer(http.NotFoundHandler())
	url := srv.URL
	srv.Close() // nothing listens any more
	keyChecker{client: http.DefaultClient, anthropicURL: url, openaiURL: url}.check(context.Background(), "anthropic", testKey)
	out := logs.String()
	assert.NotContains(t, out, "level=WARN")
	assert.Contains(t, out, "level=INFO msg=\"ai key check inconclusive\"")
	assert.NotContains(t, out, testKey[:8])
}

func TestKeyChecker_SkipsWhatItCannotCheck(t *testing.T) {
	logs := captureLogs(t)
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { calls++ }))
	defer srv.Close()
	c := keyChecker{client: srv.Client(), anthropicURL: srv.URL, openaiURL: srv.URL}
	c.check(context.Background(), "fake", testKey)
	c.check(context.Background(), "", testKey)
	c.check(context.Background(), "anthropic", "")
	assert.Zero(t, calls)
	assert.Empty(t, logs.String())
}
