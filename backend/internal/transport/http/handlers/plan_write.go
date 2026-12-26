package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/jaltszeimer/plantry/backend/internal/domain"
	"github.com/jaltszeimer/plantry/backend/internal/domain/plate"
)

// planWriteService is the subset of plate.Service the plan-wide write
// endpoints use.
type planWriteService interface {
	ClearRange(ctx context.Context, from, to time.Time, slotID int64) (plate.PlanSnapshot, error)
	Apply(ctx context.Context, snap plate.PlanSnapshot, opts plate.ApplyOptions) (*plate.ApplyResult, error)
}

// PlanWriteHandler exposes the plan-wide writes: clear a range and restore a
// snapshot.
type PlanWriteHandler struct {
	svc   planWriteService
	check *EditCheck
}

// WithEditCheck makes a clear report the rules it broke.
func (h *PlanWriteHandler) WithEditCheck(c *EditCheck) *PlanWriteHandler {
	h.check = c
	return h
}

// NewPlanWriteHandler creates a PlanWriteHandler.
func NewPlanWriteHandler(svc planWriteService) *PlanWriteHandler {
	return &PlanWriteHandler{svc: svc}
}

// maxClearWindows bounds the plan windows the check of one clear reads; a
// longer range is checked on its first weeks and its last.
const maxClearWindows = 6

// Clear handles DELETE /api/plan?from&to[&slot_id] and returns what restores it.
func (h *PlanWriteHandler) Clear(w http.ResponseWriter, r *http.Request) {
	from, err := time.Parse(time.DateOnly, r.URL.Query().Get("from"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "error.invalid_query")
		return
	}
	to, err := time.Parse(time.DateOnly, r.URL.Query().Get("to"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "error.invalid_query")
		return
	}
	var slotID int64
	if v := r.URL.Query().Get("slot_id"); v != "" {
		if slotID, err = strconv.ParseInt(v, 10, 64); err != nil || slotID <= 0 {
			writeError(w, http.StatusBadRequest, "error.invalid_query")
			return
		}
	}
	// One date per week of the range names every plan window it touches.
	dates := []time.Time{to}
	for d := from; d.Before(to) && len(dates) < maxClearWindows; d = d.AddDate(0, 0, 7) {
		dates = append(dates, d)
	}
	var snap plate.PlanSnapshot
	issues, err := h.check.run(r, nil, dates, func(ctx context.Context) (err error) {
		snap, err = h.svc.ClearRange(ctx, from, to, slotID)
		return err
	})
	if err != nil {
		writePlateError(w, err)
		return
	}
	writeEdited(w, http.StatusOK, removedResponse{Removed: snap}, issues)
}

// Restore handles POST /api/plan/restore with a PlanSnapshot. It writes all
// of it or nothing: an occupied cell is 409 error.plan.cell_occupied.
func (h *PlanWriteHandler) Restore(w http.ResponseWriter, r *http.Request) {
	var snap plate.PlanSnapshot
	if err := json.NewDecoder(r.Body).Decode(&snap); err != nil {
		writeError(w, http.StatusBadRequest, "error.invalid_body")
		return
	}
	res, err := h.svc.Apply(r.Context(), snap, plate.ApplyOptions{OnConflict: plate.ConflictFail, Restore: true})
	if errors.Is(err, domain.ErrCellOccupied) {
		writeError(w, http.StatusConflict, "error.plan.cell_occupied")
		return
	}
	if err != nil {
		writePlateError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"plate_ids": res.PlateIDs})
}
