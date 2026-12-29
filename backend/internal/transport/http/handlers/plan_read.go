package handlers

import (
	"context"
	"net/http"
	"time"

	"github.com/jaltszeimer/plantry/backend/internal/domain/planning"
	"github.com/jaltszeimer/plantry/backend/internal/domain/planview"
	"github.com/jaltszeimer/plantry/backend/internal/domain/plate"
)

// planReader is the subset of planview.Service GET /api/plan uses.
type planReader interface {
	Plan(ctx context.Context, start *time.Time, today time.Time) (*planview.Plan, error)
}

// PlanReadHandler serves GET /api/plan.
type PlanReadHandler struct {
	svc planReader
	now func() time.Time
}

// NewPlanReadHandler creates a PlanReadHandler.
func NewPlanReadHandler(svc planReader) *PlanReadHandler {
	return &PlanReadHandler{svc: svc, now: time.Now}
}

type planWindowResponse struct {
	Start       string `json:"start"`
	End         string `json:"end"`
	Today       string `json:"today"`
	IsCurrent   bool   `json:"is_current"`
	PrevStart   string `json:"prev_start"`
	NextStart   string `json:"next_start"`
	ShoppingDay int    `json:"shopping_day"`
}

type planSlotResponse struct {
	ID        int64  `json:"id"`
	NameKey   string `json:"name_key"`
	Icon      string `json:"icon"`
	SortOrder int    `json:"sort_order"`
	Kind      string `json:"kind"`
}

type planCellResponse struct {
	Date       string         `json:"date"`
	SlotID     int64          `json:"slot_id"`
	Mode       string         `json:"mode"`
	Source     string         `json:"source"`
	PresetID   *int64         `json:"preset_id"`
	PresetName *string        `json:"preset_name"`
	Note       *string        `json:"note"`
	Plate      *plateResponse `json:"plate"`
	// Macros are the plate's per eater; null without a plate.
	Macros *dayMacrosResponse `json:"macros"`
}

type dayMacrosResponse struct {
	Kcal    float64 `json:"kcal"`
	Protein float64 `json:"protein"`
	Fat     float64 `json:"fat"`
	Carbs   float64 `json:"carbs"`
}

type planDayResponse struct {
	Date     string            `json:"date"`
	Macros   dayMacrosResponse `json:"macros"`
	Complete bool              `json:"complete"`
	Missing  []string          `json:"missing"`
	// TargetKcal is the day's target after a light request (null without a
	// kcal target); Light is day or meal, LightSlot the lunch or dinner of a
	// light meal.
	TargetKcal *float64 `json:"target_kcal"`
	Light      string   `json:"light,omitempty"`
	LightSlot  string   `json:"light_slot,omitempty"`
	// LightLevel is "hearty" for a hearty day or meal, omitted for light.
	LightLevel string `json:"light_level,omitempty"`
	// Verdict is whether the day fits its targets (planning.Verdicts); null
	// for a day the checker does not judge.
	Verdict *planning.Verdict `json:"verdict"`
}

type planTargetsResponse struct {
	Kcal     float64 `json:"kcal"`
	ProteinG float64 `json:"protein_g"`
	FatG     float64 `json:"fat_g"`
	CarbsG   float64 `json:"carbs_g"`
}

type planStatsResponse struct {
	Plates   int `json:"plates"`
	CookDays int `json:"cook_days"`
	Warnings int `json:"warnings"`
}

type planResponse struct {
	Window   planWindowResponse   `json:"window"`
	Slots    []planSlotResponse   `json:"slots"`
	Cells    []planCellResponse   `json:"cells"`
	Sessions []sessionResponse    `json:"sessions"`
	Days     []planDayResponse    `json:"days"`
	Targets  *planTargetsResponse `json:"targets"`
	Stats    planStatsResponse    `json:"stats"`
	Issues   []boardIssue         `json:"issues"`
	// Soft are the soft hints (S2 to S7), kept apart from the hard issues.
	Soft []boardIssue `json:"soft"`
	// Week is the weekly nutrition ledger, null without a kcal target or
	// under 3 complete days.
	Week *planning.WeekEval `json:"week"`
	// Verdict is whether the week fits the targets, from the same issues as
	// Issues and Soft; null without a kcal target.
	Verdict *planning.WeekVerdict `json:"verdict"`
	// PlannerNote is what the planner noted when it planned the week, null
	// without a run that still has meals on it.
	PlannerNote  *plannerNoteResponse `json:"planner_note"`
	RunningRunID *int64               `json:"running_run_id"`
}

type plannerNoteResponse struct {
	RunID     int64     `json:"run_id"`
	PlannedAt time.Time `json:"planned_at"`
	// WishLines is how many of the lines, the first ones, are about the wish.
	WishLines int      `json:"wish_lines"`
	Lines     []string `json:"lines"`
}

// boardIssue is an issue of the board with its accepted mark: true while the
// user accepted this break and it did not get worse (planning.Accepted). An
// accepted issue stays visible and needs no attention.
type boardIssue struct {
	planning.Issue
	Accepted bool `json:"accepted"`
}

func boardIssues(issues []planning.Issue, acc planning.Accepted) []boardIssue {
	out := make([]boardIssue, len(issues))
	for i, is := range issues {
		out[i] = boardIssue{Issue: is, Accepted: acc.Covers(is)}
	}
	return out
}

// Get handles GET /api/plan?start&today. Without start it opens the anchored
// window; today defaults to the server's local date (D25).
func (h *PlanReadHandler) Get(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	today, ok := parseToday(w, q.Get("today"), h.now)
	if !ok {
		return
	}
	var start *time.Time
	if s := q.Get("start"); s != "" {
		d, err := time.Parse(time.DateOnly, s)
		if err != nil {
			writeError(w, http.StatusBadRequest, "error.plan.invalid_start")
			return
		}
		start = &d
	}
	p, err := h.svc.Plan(r.Context(), start, today)
	if err != nil {
		writePlateError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toPlanResponse(p))
}

func toPlanResponse(p *planview.Plan) planResponse {
	resp := planResponse{
		Window: planWindowResponse{
			Start: dateString(p.Window.Start), End: dateString(p.Window.End), Today: dateString(p.Today),
			IsCurrent: p.IsCurrent, PrevStart: dateString(p.Window.Prev()), NextStart: dateString(p.Window.Next()),
			ShoppingDay: p.ShoppingDay,
		},
		Slots:        make([]planSlotResponse, len(p.Slots)),
		Cells:        make([]planCellResponse, len(p.Cells)),
		Sessions:     make([]sessionResponse, len(p.Sessions)),
		Days:         make([]planDayResponse, len(p.Days)),
		Stats:        planStatsResponse{Plates: p.Stats.Plates, CookDays: p.Stats.CookDays, Warnings: p.Stats.Warnings},
		Issues:       boardIssues(p.Issues, p.Accepted),
		Soft:         boardIssues(p.Soft, p.Accepted),
		Week:         p.Week,
		Verdict:      p.Verdict,
		RunningRunID: p.RunningRunID,
	}
	for i, s := range p.Slots {
		resp.Slots[i] = planSlotResponse{ID: s.ID, NameKey: s.NameKey, Icon: s.Icon, SortOrder: s.SortOrder, Kind: string(s.Kind)}
	}
	for i, c := range p.Cells {
		resp.Cells[i] = planCellResponse{
			Date: dateString(c.Date), SlotID: c.SlotID, Mode: string(c.Mode), Source: string(c.Source),
			PresetID: c.PresetID, PresetName: c.PresetName, Note: c.Note, Plate: optionalPlate(c.Plate),
		}
		if c.Plate != nil {
			resp.Cells[i].Macros = &dayMacrosResponse{Kcal: c.Macros.Kcal, Protein: c.Macros.Protein, Fat: c.Macros.Fat, Carbs: c.Macros.Carbs}
		}
	}
	for i := range p.Sessions {
		resp.Sessions[i] = toSessionResponse(&p.Sessions[i])
		resp.Sessions[i].PrepAhead = p.PrepAhead[p.Sessions[i].ID]
	}
	for i, d := range p.Days {
		resp.Days[i] = planDayResponse{
			Date:     dateString(d.Date),
			Macros:   dayMacrosResponse{Kcal: d.Macros.Kcal, Protein: d.Macros.Protein, Fat: d.Macros.Fat, Carbs: d.Macros.Carbs},
			Complete: d.Complete, Missing: d.Missing,
			TargetKcal: d.TargetKcal, Light: d.Light, LightSlot: d.LightSlot, LightLevel: d.LightLevel,
			Verdict: d.Verdict,
		}
	}
	if n := p.Note; n != nil {
		resp.PlannerNote = &plannerNoteResponse{RunID: n.RunID, PlannedAt: n.PlannedAt, WishLines: n.WishLines, Lines: n.Lines}
	}
	if t := p.Targets; t != nil {
		resp.Targets = &planTargetsResponse{Kcal: t.Kcal, ProteinG: t.ProteinG, FatG: t.FatG, CarbsG: t.CarbsG}
	}
	return resp
}

func optionalPlate(p *plate.Plate) *plateResponse {
	if p == nil {
		return nil
	}
	resp := toPlateResponse(p)
	return &resp
}

// parseToday parses the optional today parameter (D25); empty means the
// server's local date.
func parseToday(w http.ResponseWriter, s string, now func() time.Time) (time.Time, bool) {
	if s == "" {
		n := now()
		return time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, time.UTC), true
	}
	d, err := time.Parse(time.DateOnly, s)
	if err != nil {
		writeError(w, http.StatusBadRequest, "error.invalid_body")
		return time.Time{}, false
	}
	return d, true
}

func dateString(t time.Time) string { return t.Format(time.DateOnly) }

// WithClock makes "today" read the given clock (the dev clock).
func (h *PlanReadHandler) WithClock(now func() time.Time) *PlanReadHandler { h.now = now; return h }
