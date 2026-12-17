package handlers

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/jaltszeimer/plantry/backend/internal/domain/live"
)

// LiveHandler serves the live signal: problem reports and browser failures
// in, diagnostics out.
type LiveHandler struct {
	svc           *live.Service
	build         Build
	schemaVersion func() (int64, error)
	now           func() time.Time
}

// Build names the running build.
type Build struct {
	Version string `json:"version"`
	Commit  string `json:"commit"`
}

// NewLiveHandler returns a LiveHandler.
func NewLiveHandler(svc *live.Service, build Build, schemaVersion func() (int64, error), now func() time.Time) *LiveHandler {
	return &LiveHandler{svc: svc, build: build, schemaVersion: schemaVersion, now: now}
}

// Report handles POST /api/problem-reports: "Something's wrong".
func (h *LiveHandler) Report(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Category string            `json:"category"`
		Note     string            `json:"note"`
		Path     string            `json:"path"`
		Route    string            `json:"route"`
		Viewport string            `json:"viewport"`
		Bundle   string            `json:"bundle"`
		Errors   []live.FailedCall `json:"errors"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "error.invalid_body")
		return
	}
	id, err := h.svc.Submit(r.Context(), live.Report{
		Category: req.Category, Note: req.Note, Path: req.Path, Route: req.Route,
		Viewport: req.Viewport, Bundle: req.Bundle, Errors: req.Errors,
	})
	if err != nil {
		status, key := toHTTPFor(w, err, "report")
		writeError(w, status, key)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]int64{"id": id})
}

// ClientEvent handles POST /api/client-events: a failure in the browser.
func (h *LiveHandler) ClientEvent(w http.ResponseWriter, r *http.Request) {
	var req live.ClientEvent
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "error.invalid_body")
		return
	}
	if err := h.svc.Client(req); err != nil {
		status, key := toHTTPFor(w, err, "report")
		writeError(w, status, key)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// Limits of one diagnostics read.
const (
	diagnosticsPage     = 500
	diagnosticsStatDays = 14
)

type diagnosticsResponse struct {
	Build
	SchemaVersion int64       `json:"schema_version"`
	Now           time.Time   `json:"now"`
	Recorder      live.Status `json:"recorder"`
	*live.Page
}

// Diagnostics handles GET /api/diagnostics?since=&reports_since=&stats_days=:
// the events and problem reports after the given ids (oldest first, up to 500
// events a read) and the request counts of the last days. It changes nothing.
func (h *LiveHandler) Diagnostics(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	vals := map[string]int64{"since": 0, "reports_since": 0, "stats_days": diagnosticsStatDays}
	for k := range vals {
		s := r.URL.Query().Get(k)
		if s == "" {
			continue
		}
		v, err := strconv.ParseInt(s, 10, 64)
		if err != nil || v < 0 || (k == "stats_days" && v > 90) {
			writeError(w, http.StatusBadRequest, "error.invalid_query")
			return
		}
		vals[k] = v
	}
	now := h.now().UTC()
	page, status, err := h.svc.Read(r.Context(), vals["since"], vals["reports_since"], now.Add(-time.Duration(vals["stats_days"])*24*time.Hour), diagnosticsPage)
	if err != nil {
		writeServerError(w, err)
		return
	}
	schema, err := h.schemaVersion()
	if err != nil {
		writeServerError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, diagnosticsResponse{
		Build: h.build, SchemaVersion: schema, Now: now, Recorder: status, Page: page,
	})
}
