package handlers

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"github.com/jaltszeimer/plantry/backend/internal/domain/planning"
)

// issueAccepter is the subset of planaccept.Service the accept endpoints and
// the check of a hand edit use.
type issueAccepter interface {
	Accept(ctx context.Context, start time.Time, is planning.Issue, today time.Time) error
	Unaccept(ctx context.Context, start time.Time, is planning.Issue) error
	Settle(ctx context.Context, start time.Time, before, after []planning.Issue) (planning.Accepted, error)
	Prune(ctx context.Context, today time.Time) error
}

// PlanAcceptHandler serves the accept and un-accept of a break of a rule.
type PlanAcceptHandler struct {
	svc issueAccepter
	now func() time.Time
}

// NewPlanAcceptHandler creates a PlanAcceptHandler; now is the clock "today"
// comes from when the request names none.
func NewPlanAcceptHandler(svc issueAccepter, now func() time.Time) *PlanAcceptHandler {
	return &PlanAcceptHandler{svc: svc, now: now}
}

// acceptRequest names an issue of the plan window starting on Start, as GET
// /api/plan or a hand edit's `issues` sent it.
type acceptRequest struct {
	Start string         `json:"start"`
	Issue planning.Issue `json:"issue"`
}

type acceptResponse struct {
	Accepted bool `json:"accepted"`
}

func (h *PlanAcceptHandler) decode(w http.ResponseWriter, r *http.Request) (time.Time, planning.Issue, bool) {
	var req acceptRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Issue.Rule == "" || req.Issue.Code == "" {
		writeError(w, http.StatusBadRequest, "error.invalid_body")
		return time.Time{}, planning.Issue{}, false
	}
	start, err := time.Parse(time.DateOnly, req.Start)
	if err != nil {
		writeError(w, http.StatusBadRequest, "error.plan.invalid_start")
		return time.Time{}, planning.Issue{}, false
	}
	return start, req.Issue, true
}

// Accept handles POST /api/plan/issues/accept {start, issue}[?today]: the
// break stays on the plan, marked accepted, until it gets worse or closes.
// The issue names the break; the level accepted is the plan's own.
// 404 when the plan has no such issue open (any more); accepting twice is
// the same as once.
func (h *PlanAcceptHandler) Accept(w http.ResponseWriter, r *http.Request) {
	today, ok := parseToday(w, r.URL.Query().Get("today"), h.now)
	if !ok {
		return
	}
	start, is, ok := h.decode(w, r)
	if !ok {
		return
	}
	if err := h.svc.Accept(r.Context(), start, is, today); err != nil {
		status, key := toHTTPFor(w, err, "issue")
		writeError(w, status, key)
		return
	}
	writeJSON(w, http.StatusOK, acceptResponse{Accepted: true})
}

// AfterWrite drops the acceptances whose break the request just closed
// (planaccept.Service.Prune); the router calls it after every write request
// that succeeded. The response is already sent, so a failure is only logged.
func (h *PlanAcceptHandler) AfterWrite(r *http.Request) {
	n := h.now()
	today := time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, time.UTC)
	if t, err := time.Parse(time.DateOnly, r.URL.Query().Get("today")); err == nil {
		today = t
	}
	ctx := context.WithoutCancel(r.Context())
	if err := h.svc.Prune(ctx, today); err != nil {
		slog.WarnContext(ctx, "plan.accept.prune failed", "error", err)
	}
}

// Unaccept handles POST /api/plan/issues/unaccept {start, issue}: the Undo of
// an accept. An issue that was not accepted answers the same.
func (h *PlanAcceptHandler) Unaccept(w http.ResponseWriter, r *http.Request) {
	start, is, ok := h.decode(w, r)
	if !ok {
		return
	}
	if err := h.svc.Unaccept(r.Context(), start, is); err != nil {
		status, key := toHTTPFor(w, err, "issue")
		writeError(w, status, key)
		return
	}
	writeJSON(w, http.StatusOK, acceptResponse{Accepted: false})
}
