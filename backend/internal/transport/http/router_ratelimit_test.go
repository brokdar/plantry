package http_test

import (
	"io"
	"log/slog"
	nethttp "net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	transport "github.com/jaltszeimer/plantry/backend/internal/transport/http"
	"github.com/jaltszeimer/plantry/backend/internal/transport/http/handlers"
	plantrymw "github.com/jaltszeimer/plantry/backend/internal/transport/http/middleware"
)

// A client-supplied X-Forwarded-For must not give a caller a fresh rate-limit
// bucket: the limiter keys on the connection's peer address.
func TestRouter_AIRateLimitIgnoresForwardedFor(t *testing.T) {
	h := transport.NewRouter(slog.New(slog.NewJSONHandler(io.Discard, nil)), nil, transport.Handlers{
		AI:            handlers.NewAIHandler(nil, nil, nil),
		AIRateLimiter: plantrymw.NewRateLimiter(1),
	})
	chat := func(xff string) int {
		req := httptest.NewRequest(nethttp.MethodPost, "/api/ai/chat", strings.NewReader(`{}`))
		req.Host = "plantry.lan:8080"
		req.RemoteAddr = "192.168.1.10:5555"
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Forwarded-For", xff)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}
	assert.NotEqual(t, nethttp.StatusTooManyRequests, chat("203.0.113.1"))
	assert.Equal(t, nethttp.StatusTooManyRequests, chat("203.0.113.2"))
}
