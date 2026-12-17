package http

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/jaltszeimer/plantry/backend/internal/domain/live"
	"github.com/jaltszeimer/plantry/backend/internal/transport/http/handlers"
)

// A request slower than this is an event of class "slow".
const (
	slowAfter    = 2 * time.Second
	slowExternal = 45 * time.Second // the route waits for a model or another site
)

// externalRoutes call a model, a recipe site or a nutrition source while
// the request waits.
var externalRoutes = []string{
	"/api/ai/chat", "/api/import/", "/api/foods/lookup", "/api/foods/resolve", "/api/foods/{id}/refetch",
	"/api/foods/{id}/sync-portions", "/api/foods/{id}/ask", "/api/foods/{id}/edit", "/api/foods/{id}/fix-nutrition",
	"/api/help", "/api/image/fetch-url", "/api/plan/alternatives", "/api/settings/ai/models", "/api/taste/propose",
}

// quietRoutes are polled by machines and would drown the counts.
var quietRoutes = map[string]bool{"/api/health": true, "/api/diagnostics": true, "/api/client-events": true}

// collectorAgent is scripts/live-signal.py.
const collectorAgent = "plantry-live-signal"

// observedWriter lets a handler tell the middleware why its request failed.
type observedWriter struct {
	middleware.WrapResponseWriter
	outcome handlers.Outcome
}

// Outcome is what the handler noted.
func (w *observedWriter) Outcome() *handlers.Outcome { return &w.outcome }

// Flush keeps streaming replies working behind the embedded interface.
func (w *observedWriter) Flush() {
	_ = http.NewResponseController(w.WrapResponseWriter).Flush()
}

// observe records a served request: always in the counts, and as an event
// when it failed or was slow.
func observe(rec *live.Recorder, r *http.Request, w *observedWriter, d time.Duration) {
	if rec == nil {
		return
	}
	route := chi.RouteContext(r.Context()).RoutePattern()
	status := w.Status()
	if status == 0 {
		status = http.StatusOK
	}
	api := strings.HasPrefix(route, "/api")
	// Neither polled routes nor the app's own files are traffic worth a rate.
	failed := status >= http.StatusBadRequest || w.outcome.Panicked
	if !failed && (quietRoutes[route] || !api) {
		return
	}
	// The collector's reads are not the household's traffic, its failures are
	// still failures.
	if r.UserAgent() != collectorAgent {
		rec.CountRequest(r.Method, route, status, d)
	}

	e := live.Event{
		Source: live.SourceHTTP, Step: r.Method + " " + route, RequestID: middleware.GetReqID(r.Context()),
		Status: status, DurationMS: d.Milliseconds(), Frame: w.outcome.Frame, Attrs: map[string]any{},
	}
	if w.outcome.Frame != "" {
		e.Attrs["frame"] = w.outcome.Frame
	}
	if !failed {
		limit := slowAfter
		for _, p := range externalRoutes {
			if strings.HasPrefix(route, p) {
				limit = slowExternal
			}
		}
		if d > limit {
			e.Level, e.Class = live.LevelWarn, "slow"
			rec.Record(e)
		}
		return
	}
	cause := w.outcome.Cause
	if cause != nil {
		e.Detail = cause.Error()
	}
	e.Class = w.outcome.MessageKey
	switch {
	case errors.Is(cause, context.Canceled) && r.Context().Err() != nil:
		e.Level, e.Class = live.LevelInfo, "client_gone"
	case status >= http.StatusInternalServerError || w.outcome.Panicked: // a panic may come after a 200 was sent
		e.Level = live.LevelError
		if cause != nil && (e.Class == "" || e.Class == "error.server") {
			e.Class = live.Template(e.Detail)
		}
	case strings.HasPrefix(route, "/api/import") || strings.HasPrefix(route, "/api/foods/lookup"):
		e.Level = live.LevelWarn
	default:
		// A refusal the user was told about. Its text may name what they
		// typed, and the key says enough.
		e.Level, e.Detail = live.LevelInfo, ""
	}
	if e.Class == "" {
		e.Class = fmt.Sprintf("status %d", status)
	}
	rec.Record(e)
}
