package agent

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jaltszeimer/plantry/backend/internal/domain"
	"github.com/jaltszeimer/plantry/backend/internal/domain/airun"
	"github.com/jaltszeimer/plantry/backend/internal/domain/availability"
	"github.com/jaltszeimer/plantry/backend/internal/domain/food"
	"github.com/jaltszeimer/plantry/backend/internal/domain/llm"
	"github.com/jaltszeimer/plantry/backend/internal/domain/planning"
	"github.com/jaltszeimer/plantry/backend/internal/domain/planview"
	"github.com/jaltszeimer/plantry/backend/internal/domain/plate"
	"github.com/jaltszeimer/plantry/backend/internal/domain/window"
)

// PlanReader is the read model behind GET /api/plan (planview.Service).
type PlanReader interface {
	Plan(ctx context.Context, start *time.Time, today time.Time) (*planview.Plan, error)
}

// getPlanSchema: from and to (YYYY-MM-DD) narrow the cells, sessions, days
// and issues to a date range of the window.
var getPlanSchema = `{
  "type":"object",
  "properties":{
    "from":{"type":"string","pattern":"^[0-9]{4}-[0-9]{2}-[0-9]{2}$"},
    "to":{"type":"string","pattern":"^[0-9]{4}-[0-9]{2}-[0-9]{2}$"},
    ` + lightSchema + `
  },
  "additionalProperties":false
}`

const getPlanDescription = `Read the plan window (optionally only from..to, both inclusive, inside the window): every cell, the cook sessions, the checker's issues and the evaluation. Returns JSON {window:{start,end,today,shopping_day}, cells:[{date,slot_id,mode,preset_name?,note?,plate:{id,state draft|confirmed,eaters,reason?,kind? (cold_plate: nothing to cook),components:[{id,food_id,name,portions?|amount+unit?,session_id?,position main|side|extra,batch? cook|leftover|frozen (cook: this meal is the batch's cooking meal)}]}|null}], sessions:[{id,food_id,name,cook_date,cook_slot_id,portions,frozen_portions,state,cooked,consumed,frozen_consumed,use_by,links:[{plate_id,component_id,portions,kind}],warnings:[{code,plate_id?}]}], issues:[issue], food_rules?:[string] (the user's own rules; no meal may break one against a food, one that is wanted is met where it can be), check_label?:[{food_id,name,ingredients:[{name,allergens}]}] (each dish once, as in find_foods), verdict?:{state fits|near|off|kept|unjudged (near: only just under; kept: only figures the user chose to keep are off; unjudged: nothing is off but the week was not judged as a whole: under 3 judged days or a planned day not judged, so never say it fits), kcal_days_off?, protein_days_low?, kept?, unjudged_days? (planned days not judged: a meal still empty or a food without nutrition data), breaks? (open breaks of the other hard rules: diet, cooking times, a dish repeated; they are in issues), breaks_kept? (such breaks the user chose to keep), figures?:[{quantity,state low|high,value,target?,low?,high?,unit,under_minimum?,near?,kept?}] (only those not ok), days:[{date,state,figures?}]} (the plan page's verdict of calories and macros, for the week and each judged day: say that these fit or are off only from it; state never counts breaks, the page calls a week with an open break not fitting), draft:{plates,sessions,run_id,notes}|null, evaluation (compact: only the requested range, a field that is 0, false or empty left out; complete and nutrition_complete show only when false):{days:[{date,kcal,target_kcal,band_low,band_high,floor_kcal,room_kcal (kcal left to the band top),light_meals?,protein_g,protein_pct,fat_pct,carbs_pct,meat,meat_foods,cook_occasions,complete?,nutrition_missing?}], plates:[{date,slot_id,plate_id,eaters,kcal,protein_g,intent? (light|hearty),max_kcal?|min_kcal?,components:[{plate_component_id,name,portions?|grams?,kcal,protein_g,nutrition_complete? (only false)}]}] (food, role and session are in the cells), meat_days, meat_days_max, week:{days,avg_kcal,target_kcal,pct,avg_protein_g,target_protein_g?,protein_pct?,carbs_pct,fat_pct,fiber_g? (average per day, DGE target 30 g, display only),meat_g? (per week, extrapolated to 7 days),fish_meals?,legume_meals?,produce_g_per_day? (DGE food groups per eater, display only)} (weekly kcal ledger over the whole window, complete days only; with light requests target_kcal is the target after them and normal_target_kcal the normal one, and a light day shows light (meal|day) and normal_target_kcal), issues:[issue], totals:{violations,warnings,soft}}}. Pass light to evaluate the plan under the user's light requests. kcal and protein are per eater. An issue is {label (the rule in plain words), message (one plain sentence), severity violation|soft, date, slot_id?, plate_id?, session_id?, params, options?:[...], kept? (true, on an issue or a figure: the user chose to keep this deviation. It is not fine: never say it fits, and a figure with under_minimum is still under the day's minimum. Propose no fix for it unless asked and never make it worse)}: violations are hard rules, soft issues ("day energy", "day protein", "weekly protein", "weekly energy", "weekly carbs", "weekly fat": the figure verdict gives as low or high, with its range; "light meal": a light meal over its cap (max_kcal); "hearty meal": a hearty meal under its minimum (min_kcal); "weekly meat" (over 300 g), "weekly fish" and "weekly legumes": a DGE food rule missed; "dish as main too often": a dish as main of too many meals) never block saving. Options (computed, verified, each with a ready apply_changes op; ops when it needs several): "day energy" below band and "day protein" add or raise food (action add|raise); "light meal" and "hearty meal" portions (a smaller or larger portion, three quarters to 1.5), remove (a side, light meal only) or swap (a lighter or heartier main or side); "cooking occasions per day" move_cook (cook the batch on another cell) or swap (a leftover or no-cook food). A light meal or hearty meal option may leave the day under its band (a light or hearty request ranks above the day and week bands) but never under the day energy minimum. evaluation.issues is what the user sees; the top-level issues are the board's.`

// toolGetPlan returns the chat window's plan: the same cells, sessions and
// issues as GET /api/plan for that window, in a compact shape (D10), plus
// the evaluation.
func toolGetPlan(svc Services) Tool {
	return Tool{
		Name:        "get_plan",
		Description: getPlanDescription,
		Schema:      json.RawMessage(getPlanSchema),
		Handler: func(ctx context.Context, input json.RawMessage) (json.RawMessage, ToolEffect, error) {
			var in struct {
				From  string                 `json:"from"`
				To    string                 `json:"to"`
				Light []planning.LightIntent `json:"light"`
			}
			if err := json.Unmarshal(input, &in); err != nil {
				return nil, ToolEffectNone, fmt.Errorf("%w: %v", domain.ErrInvalidInput, err)
			}
			light, err := parseLight(in.Light)
			if err != nil {
				return nil, ToolEffectNone, err
			}
			ctx = withLight(ctx, light)
			w, ok := windowFrom(ctx)
			if !ok {
				return nil, ToolEffectNone, fmt.Errorf("%w: no plan window in this conversation turn", domain.ErrInvalidInput)
			}
			if err := checkLight(ctx, svc, w, light); err != nil {
				return nil, ToolEffectNone, err
			}
			p, err := svc.PlanView.Plan(ctx, &w.Start, todayFrom(ctx))
			if err != nil {
				return nil, ToolEffectNone, err
			}
			out := planOutput(p)
			var state planning.State
			var ev *planning.Evaluation
			if svc.State != nil {
				if st, err := svc.State(ctx, w, todayFrom(ctx)); err == nil {
					out.FoodRules, state = planning.StandingRules(st), st
				}
				if e, err := evalWindow(ctx, svc, w, true, nil); err == nil {
					ev = &e
				} else {
					out.EvaluationError = err.Error()
				}
			}
			if ev != nil {
				kinds := map[int64]string{}
				for _, pe := range ev.Plates {
					if pe.Kind != "" {
						kinds[pe.PlateID] = pe.Kind
					}
				}
				for i := range out.Cells {
					if pl := out.Cells[i].Plate; pl != nil {
						pl.Kind = kinds[pl.ID]
					}
				}
			}
			if in.From != "" || in.To != "" {
				out.narrow(in.From, in.To)
				if ev != nil {
					ev.Days = slices.DeleteFunc(ev.Days, func(d planning.DayEval) bool { return !inRange(d.Date, in.From, in.To) })
					ev.Plates = slices.DeleteFunc(ev.Plates, func(p planning.PlateEval) bool { return !inRange(p.Date, in.From, in.To) })
					ev.Issues = slices.DeleteFunc(ev.Issues, func(is planning.Issue) bool { return is.Date != "" && !inRange(is.Date, in.From, in.To) })
				}
			}
			if out.CheckLabel = planLabels(state, out.foodIDs()); len(out.CheckLabel) > 0 {
				out.CheckLabelNote = labelNote
			}
			if ev != nil {
				ev.Totals = planning.Evaluation{Issues: ev.Issues}.ViewedAs(ev.Issues).Totals
				out.Evaluation = ev.Compact(planning.View{Slim: true})
				markKept(out.Evaluation, ev.Issues, p.Accepted)
			}
			return mustJSON(out), ToolEffectNone, nil
		},
	}
}

// foodIDs are the foods on the cells and of the sessions, in their order.
func (o *planOut) foodIDs() (ids []int64) {
	for _, c := range o.Cells {
		if c.Plate != nil {
			for _, pc := range c.Plate.Components {
				ids = append(ids, pc.FoodID)
			}
		}
	}
	for _, s := range o.Sessions {
		ids = append(ids, s.FoodID) // cooked in the range, maybe eaten outside it
	}
	return ids
}

func inRange(date, from, to string) bool {
	return (from == "" || date >= from) && (to == "" || date <= to)
}

// narrow keeps the cells, sessions and issues that touch from..to.
func (o *planOut) narrow(from, to string) {
	o.Cells = slices.DeleteFunc(o.Cells, func(c planCellOut) bool { return !inRange(c.Date, from, to) })
	inCell := map[int64]bool{}
	for _, c := range o.Cells {
		if c.Plate != nil {
			inCell[c.Plate.ID] = true
		}
	}
	o.Sessions = slices.DeleteFunc(o.Sessions, func(s planSessionOut) bool {
		if inRange(s.CookDate, from, to) {
			return false
		}
		return !slices.ContainsFunc(s.Links, func(l planLinkOut) bool { return inCell[l.PlateID] })
	})
	o.Issues = slices.DeleteFunc(o.Issues, func(is planIssueOut) bool { return is.Date != "" && !inRange(is.Date, from, to) })
	if o.Verdict != nil {
		o.Verdict.Days = slices.DeleteFunc(o.Verdict.Days, func(d dayVerdictOut) bool { return !inRange(d.Date, from, to) })
	}
}

type planOut struct {
	Window   planWindowOut    `json:"window"`
	Cells    []planCellOut    `json:"cells"`
	Sessions []planSessionOut `json:"sessions"`
	Issues   []planIssueOut   `json:"issues"`
	// FoodRules are the household's standing food rules in words.
	FoodRules []string `json:"food_rules,omitempty"`
	// CheckLabel are the plan's dishes with an ingredient only its label
	// can judge for the household's allergens, each once.
	CheckLabel     []dishLabels `json:"check_label,omitempty"`
	CheckLabelNote string       `json:"check_label_note,omitempty"`
	// Verdict is the plan page's verdict of the week and its days (nil
	// without a kcal target).
	Verdict *verdictOut `json:"verdict,omitempty"`
	// Evaluation is the window evaluated as the user sees it (nil when the
	// state could not be read).
	Evaluation map[string]any `json:"evaluation,omitempty"`
	// EvaluationError says why Evaluation is missing (never silently absent).
	EvaluationError string `json:"evaluation_error,omitempty"`
}

type planWindowOut struct {
	Start       string `json:"start"`
	End         string `json:"end"`
	Today       string `json:"today"`
	ShoppingDay int    `json:"shopping_day"`
}

type planCellOut struct {
	Date       string        `json:"date"`
	SlotID     int64         `json:"slot_id"`
	CellMode   string        `json:"mode"`
	PresetName *string       `json:"preset_name,omitempty"`
	Note       *string       `json:"note,omitempty"`
	Plate      *planPlateOut `json:"plate"`
}

type planPlateOut struct {
	ID     int64   `json:"id"`
	State  string  `json:"state"`
	Eaters float64 `json:"eaters"`
	Reason *string `json:"reason,omitempty"`
	// Kind is "cold_plate" for a meal of no-cook foods and no recipe.
	Kind       string             `json:"kind,omitempty"`
	Components []planComponentOut `json:"components"`
}

type planComponentOut struct {
	ID        int64    `json:"id"`
	FoodID    int64    `json:"food_id"`
	Name      string   `json:"name"`
	Portions  *float64 `json:"portions,omitempty"`
	Amount    *float64 `json:"amount,omitempty"`
	Unit      *string  `json:"unit,omitempty"`
	SessionID *int64   `json:"session_id,omitempty"`
	Position  string   `json:"position,omitempty"`
	// Batch is a recipe's role in its batch: cook (this meal is the batch's
	// cooking meal), leftover or frozen.
	Batch string `json:"batch,omitempty"`
}

type planSessionOut struct {
	ID             int64            `json:"id"`
	FoodID         int64            `json:"food_id"`
	Name           string           `json:"name"`
	CookDate       string           `json:"cook_date"`
	CookSlotID     int64            `json:"cook_slot_id"`
	Portions       float64          `json:"portions"`
	FrozenPortions float64          `json:"frozen_portions"`
	State          string           `json:"state"`
	Consumed       float64          `json:"consumed"`
	FrozenConsumed float64          `json:"frozen_consumed"`
	UseBy          string           `json:"use_by"`
	Links          []planLinkOut    `json:"links"`
	Warnings       []planWarningOut `json:"warnings"`
}

type planLinkOut struct {
	PlateID     int64   `json:"plate_id"`
	ComponentID int64   `json:"component_id"`
	Portions    float64 `json:"portions"`
	Kind        string  `json:"kind"`
}

type planWarningOut struct {
	Code    string `json:"code"`
	PlateID *int64 `json:"plate_id,omitempty"`
}

func planOutput(p *planview.Plan) planOut {
	out := planOut{
		Window: planWindowOut{
			Start: p.Window.Start.Format(time.DateOnly), End: p.Window.End.Format(time.DateOnly),
			Today: p.Today.Format(time.DateOnly), ShoppingDay: p.ShoppingDay,
		},
		Cells:    make([]planCellOut, len(p.Cells)),
		Sessions: make([]planSessionOut, len(p.Sessions)),
		Issues:   keptIssues(p.Issues, p.Accepted),
		Verdict:  verdictOf(p),
	}
	batch := map[int64]string{} // component id -> batch role
	for _, v := range p.Sessions {
		for _, l := range v.Links {
			batch[l.ComponentID] = batchRole(l.Kind)
		}
	}
	for i, c := range p.Cells {
		out.Cells[i] = planCellOut{
			Date: c.Date.Format(time.DateOnly), SlotID: c.SlotID, CellMode: string(c.Mode),
			PresetName: linePtr(c.PresetName, food.Data),
			Note:       linePtr(c.Note, func(s string) string { return food.Line(s, availability.MaxNoteLen) }),
		}
		if c.Plate != nil {
			out.Cells[i].Plate = planPlate(c.Plate, batch)
		}
	}
	for i, v := range p.Sessions {
		out.Sessions[i] = planSession(v)
	}
	return out
}

// linePtr is an optional text the household wrote, as a model reads it.
func linePtr(s *string, line func(string) string) *string {
	if s == nil {
		return nil
	}
	out := line(*s)
	return &out
}

// runNotes are a run's notes, one line each, as a model reads them: a line
// about a new dish names it as its web page does.
func runNotes(s string) string {
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = food.Line(l, len(l))
	}
	return strings.Join(lines, "\n")
}

func planSession(v plate.SessionView) planSessionOut {
	s := planSessionOut{
		ID: v.ID, FoodID: v.FoodID, Name: food.Data(v.FoodName),
		CookDate: v.CookDate.Format(time.DateOnly), CookSlotID: v.CookSlotID,
		Portions: v.Portions, FrozenPortions: v.FrozenPortions, State: string(v.State),
		Consumed: v.Consumed, FrozenConsumed: v.FrozenConsumed,
		UseBy: v.UseBy.Format(time.DateOnly),
		Links: make([]planLinkOut, len(v.Links)), Warnings: make([]planWarningOut, len(v.Warnings)),
	}
	for j, l := range v.Links {
		s.Links[j] = planLinkOut{PlateID: l.PlateID, ComponentID: l.ComponentID, Portions: l.Portions, Kind: string(l.Kind)}
	}
	for j, w := range v.Warnings {
		s.Warnings[j] = planWarningOut{Code: w.Code, PlateID: w.PlateID}
	}
	return s
}

// batchRole names a link kind for the model: the fresh link is the batch's
// cooking meal.
func batchRole(k plate.LinkKind) string {
	if k == plate.KindFresh {
		return "cook"
	}
	return string(k)
}

func planPlate(p *plate.Plate, batch map[int64]string) *planPlateOut {
	out := &planPlateOut{
		ID: p.ID, State: string(p.State), Eaters: p.Eaters, Reason: p.Reason,
		Components: make([]planComponentOut, len(p.Components)),
	}
	for i, c := range p.Components {
		out.Components[i] = planComponentOut{
			ID: c.ID, FoodID: c.FoodID, Name: food.Data(c.FoodName),
			Portions: c.Portions, Amount: c.Amount, Unit: c.Unit, SessionID: c.CookSessionID,
			Position: string(c.Position), Batch: batch[c.ID],
		}
	}
	return out
}

// Planner starts generation runs and waits for them (planning.Service).
type Planner interface {
	Generate(ctx context.Context, req planning.Request) (int64, error)
	Regenerate(ctx context.Context, req planning.Request) (int64, error)
	Await(ctx context.Context, id int64) (*planning.RunView, error)
}

// CellWriter writes the availability overrides of cells
// (availability.Service).
type CellWriter interface {
	SetOverrideMeals(ctx context.Context, in availability.OverrideInput) (availability.Cell, *plate.MealResult, error)
	// SetAway marks cells "none" and removes their plates (the away op).
	SetAway(ctx context.Context, in availability.AwayInput) (availability.AwayResult, error)
	ClearOverride(ctx context.Context, date time.Time, slotID int64) error
	// Override returns the cell's stored override, nil when none.
	Override(ctx context.Context, date time.Time, slotID int64) (*availability.Override, error)
}

// rowSeedSchema is the plate_id / session_id pair of confirm and unlock;
// exactly one is required, which the handler checks (no schema combinators).
const rowSeedSchema = `
        "plate_id":{"type":"integer","minimum":1,"description":"A plate of the batch closure."},
        "session_id":{"type":"integer","minimum":1,"description":"A cook session of the batch closure."}`

type rowSeed struct {
	PlateID   int64 `json:"plate_id"`
	SessionID int64 `json:"session_id"`
}

func (r rowSeed) rows() (plate.RowSet, error) {
	switch {
	case (r.PlateID == 0) == (r.SessionID == 0):
		return plate.RowSet{}, fmt.Errorf("%w: exactly one of plate_id or session_id is required", domain.ErrInvalidInput)
	case r.PlateID != 0:
		return plate.RowSet{PlateIDs: []int64{r.PlateID}}, nil
	default:
		return plate.RowSet{SessionIDs: []int64{r.SessionID}}, nil
	}
}

// guardClosure is guardDate on every row of a closure that is in state from,
// the rows a confirm or unlock changes.
func guardClosure(ctx context.Context, plates []plate.Plate, sessions []plate.CookSession, from plate.State) error {
	for _, p := range plates {
		if p.State == from {
			if err := guardDate(ctx, p.Date); err != nil {
				return err
			}
		}
	}
	for _, s := range sessions {
		if s.State == from {
			if err := guardDate(ctx, s.CookDate); err != nil {
				return err
			}
		}
	}
	return nil
}

type rowsOut struct {
	PlateIDs   []int64 `json:"plate_ids"`
	SessionIDs []int64 `json:"session_ids"`
}

func rowsOutput(r plate.RowSet) rowsOut {
	out := rowsOut{PlateIDs: r.PlateIDs, SessionIDs: r.SessionIDs}
	if out.PlateIDs == nil {
		out.PlateIDs = []int64{}
	}
	if out.SessionIDs == nil {
		out.SessionIDs = []int64{}
	}
	return out
}

// availabilityDefault is set_availability's mode that clears the cell's
// override, so the weekday default applies again.
const availabilityDefault = "default"

// regenerateDetachedWait bounds the wait for a run whose caller went away:
// the generator's own run timeout (3 minutes) plus its save budget.
const regenerateDetachedWait = 4 * time.Minute

func toolConfirm(svc Services) Tool {
	schema := json.RawMessage(`{
      "type":"object",
      "properties":{` + rowSeedSchema + `
      },
      "additionalProperties":false
    }`)
	return Tool{
		Name:        "confirm",
		Description: "Confirm a draft plate or cook session together with its batch closure (every plate and batch linked to it). Give exactly one of plate_id or session_id. Only when the user asks for it. Returns JSON {plate_ids:[int], session_ids:[int]} (every row confirmed) plus the `after` block of apply_changes without days (plates, sessions, issues {new, resolved, total_open}).",
		Schema:      schema,
		Handler: func(ctx context.Context, input json.RawMessage) (json.RawMessage, ToolEffect, error) {
			var in rowSeed
			if err := json.Unmarshal(input, &in); err != nil {
				return nil, ToolEffectNone, fmt.Errorf("%w: %v", domain.ErrInvalidInput, err)
			}
			seed, err := in.rows()
			if err != nil {
				return nil, ToolEffectNone, err
			}
			_, plates, sessions, err := svc.Plates.BatchClosure(ctx, seed)
			if err != nil {
				return nil, ToolEffectNone, err
			}
			if err := guardClosure(ctx, plates, sessions, plate.StateDraft); err != nil {
				return nil, ToolEffectNone, err
			}
			rows, err := svc.Plates.Confirm(ctx, seed)
			if err != nil {
				return nil, ToolEffectNone, err
			}
			noteChange(ctx, "confirm", map[string]any{"count": len(rows.PlateIDs)})
			return withEffect(ctx, svc, rowsOutput(rows), affected{Plates: rows.PlateIDs, Sessions: rows.SessionIDs}), ToolEffectNone, nil
		},
	}
}

// unlockPreview is unlock's result without user_confirmed: the rows the
// user is asked about, in the llm.UnlockRequestPayload shape the loop
// streams.
type unlockPreview struct {
	Status string          `json:"status"`
	Rows   []llm.UnlockRow `json:"rows"`
	rowsOut
}

func toolUnlock(svc Services) Tool {
	schema := json.RawMessage(`{
      "type":"object",
      "properties":{` + rowSeedSchema + `,
        "user_confirmed":{"type":"boolean","description":"true only after the user said yes to this unlock in a message after your preview."}
      },
      "additionalProperties":false
    }`)
	return Tool{
		Name: "unlock",
		Description: "Return a confirmed plate or cook session, with its batch closure, to draft so you can change it. Two steps: first call without user_confirmed; it changes nothing, " +
			"shows the user the rows on an unlock card. Only after the user's yes in a later message call it again with user_confirmed: true. Give exactly one of plate_id or session_id. First call returns JSON {status:\"needs_user_confirmation\", rows:[{date, slot_id, names:[string]}], plate_ids, session_ids}; the confirmed call returns {plate_ids, session_ids} plus the `after` block (plates, sessions, issues).",
		Schema: schema,
		Handler: func(ctx context.Context, input json.RawMessage) (json.RawMessage, ToolEffect, error) {
			var in struct {
				rowSeed
				UserConfirmed bool `json:"user_confirmed"`
			}
			if err := json.Unmarshal(input, &in); err != nil {
				return nil, ToolEffectNone, fmt.Errorf("%w: %v", domain.ErrInvalidInput, err)
			}
			seed, err := in.rows()
			if err != nil {
				return nil, ToolEffectNone, err
			}
			turn, ok := turnFrom(ctx)
			if !ok {
				return nil, ToolEffectNone, fmt.Errorf("%w: no conversation", domain.ErrAIUnlockNeedsUser)
			}
			closure, plates, sessions, err := svc.Plates.BatchClosure(ctx, seed)
			if err != nil {
				return nil, ToolEffectNone, err
			}
			if err := guardClosure(ctx, plates, sessions, plate.StateConfirmed); err != nil {
				return nil, ToolEffectNone, err
			}
			if !in.UserConfirmed {
				turn.unlocks.issue(turn, closure)
				return mustJSON(unlockPreview{
					Status: "needs_user_confirmation", Rows: unlockRows(plates), rowsOut: rowsOutput(closure),
				}), ToolEffectUnlockRequest, nil
			}
			if !turn.unlocks.confirmed(turn, closure) {
				return nil, ToolEffectNone, fmt.Errorf("%w: preview the unlock and wait for the user's yes", domain.ErrAIUnlockNeedsUser)
			}
			rows, err := svc.Plates.Unlock(ctx, seed)
			if err != nil {
				return nil, ToolEffectNone, err
			}
			turn.unlocks.drop(turn, closure)
			noteChange(ctx, "unlock", map[string]any{"count": len(rows.PlateIDs)})
			return withEffect(ctx, svc, rowsOutput(rows), affected{Plates: rows.PlateIDs, Sessions: rows.SessionIDs}), ToolEffectNone, nil
		},
	}
}

// unlockRows lists the closure's plates in cell order with their food names.
func unlockRows(plates []plate.Plate) []llm.UnlockRow {
	sorted := slices.Clone(plates)
	slices.SortFunc(sorted, func(a, b plate.Plate) int {
		if c := a.Date.Compare(b.Date); c != 0 {
			return c
		}
		return cmp.Compare(a.SlotID, b.SlotID)
	})
	rows := make([]llm.UnlockRow, len(sorted))
	for i, p := range sorted {
		names := make([]string, len(p.Components))
		for j, c := range p.Components {
			names[j] = food.Data(c.FoodName)
		}
		rows[i] = llm.UnlockRow{Date: p.DateString(), SlotID: p.SlotID, Names: names}
	}
	return rows
}

func toolRegenerate(svc Services) Tool {
	schema := json.RawMessage(`{
      "type":"object",
      "required":["kind"],
      "properties":{
        "kind":{"type":"string","enum":["window","day","plate","side","empty_cells"],"description":"window: the whole window; day: one day (date); plate: one plate (plate_id); side: one side dish (component_id); empty_cells: fill the open cells."},
        "date":{"type":"string","pattern":"^[0-9]{4}-[0-9]{2}-[0-9]{2}$","description":"Required for kind day."},
        "plate_id":{"type":"integer","minimum":1,"description":"Required for kind plate."},
        "component_id":{"type":"integer","minimum":1,"description":"The side's plate component; required for kind side."},
        "instruction":{"type":"string","maxLength":500,"description":"The user's wish, e.g. 'dinner 30 min max' (enforced)."},
        ` + lightSchema + `
      },
      "additionalProperties":false
    }`)
	return Tool{
		Name: "regenerate",
		Description: "Let the planner choose again for part of the plan and wait for it, only when the user asks to plan a whole day or week again (for one dish or side use find_alternatives). Pinned (confirmed) rows are kept. " +
			"Returns JSON {saved? (a finished run: the plan is saved, no confirmation needed), run_id, status (ok|partial|error|...), error_key?, counts:{plates, sessions, cook_days, kept_confirmed}, issues:[issue], notes?, changed:[{date, slot_id, plate}], week?:{meat_g:{before, after, limit}, same_dish_twice:[string]}} (week: the meat of the whole window per person against its weekly limit, before and after the run, and the repeated dishes or dish families the week now holds) where plate has the shape of a get_plan cell plate.",
		Schema: schema,
		Handler: func(ctx context.Context, input json.RawMessage) (json.RawMessage, ToolEffect, error) {
			var in struct {
				Kind        string                 `json:"kind"`
				Date        string                 `json:"date"`
				PlateID     int64                  `json:"plate_id"`
				ComponentID int64                  `json:"component_id"`
				Instruction string                 `json:"instruction"`
				Light       []planning.LightIntent `json:"light"`
			}
			if err := json.Unmarshal(input, &in); err != nil {
				return nil, ToolEffectNone, fmt.Errorf("%w: %v", domain.ErrInvalidInput, err)
			}
			light, err := parseLight(in.Light)
			if err != nil {
				return nil, ToolEffectNone, err
			}
			w, ok := windowFrom(ctx)
			if !ok {
				return nil, ToolEffectNone, fmt.Errorf("%w: no plan window in this conversation turn", domain.ErrInvalidInput)
			}
			if err := checkLight(ctx, svc, w, light); err != nil {
				return nil, ToolEffectNone, err
			}
			sc, err := regenerateScope(ctx, svc, planning.ScopeKind(in.Kind), in.Date, in.PlateID, in.ComponentID)
			if err != nil {
				return nil, ToolEffectNone, err
			}
			params, before, err := regenerateParams(ctx, svc, sc)
			if err != nil {
				return nil, ToolEffectNone, err
			}
			weekBefore := weekOf(ctx, svc, w)
			stBefore, haveBefore := windowState(ctx, svc, w)
			req := planning.Request{Start: w.Start, Today: todayFrom(ctx), Scope: sc, Instruction: in.Instruction, Light: light}
			var id int64
			if sc.Kind == planning.ScopeWindow {
				id, err = svc.Planner.Generate(ctx, req)
			} else {
				id, err = svc.Planner.Regenerate(ctx, req)
			}
			if err != nil {
				return nil, ToolEffectNone, err
			}
			noteRun(ctx, id)
			v, err := svc.Planner.Await(ctx, id)
			if err != nil {
				if ctx.Err() != nil {
					// The caller is gone but the run goes on and rewrites the
					// plan. Note the change and wait for the run on a ctx that
					// outlives the caller, so Execute records it (undoable) once
					// the run finished. A failed or unknown run changed nothing.
					noteChange(ctx, "regenerate_"+string(sc.Kind), params)
					wctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), regenerateDetachedWait)
					defer cancel()
					if _, werr := svc.Planner.Await(wctx, id); werr != nil {
						slog.ErrorContext(ctx, "ai.change.regenerate wait failed", "run_id", id, "error", werr)
					}
				}
				return nil, ToolEffectNone, err
			}
			out := regenerateOut{
				RunID: id, Status: string(v.Status), ErrorKey: v.ErrorKey, Notes: runNotes(v.Notes), Issues: v.Issues,
				Counts:  regenerateCounts{Plates: v.Counts.Plates, Sessions: v.Counts.Sessions, CookDays: v.Counts.CookDays, KeptConfirmed: v.Counts.KeptConfirmed},
				Changed: []changedPlateOut{},
			}
			if v.Status != airun.StatusOK && v.Status != airun.StatusPartial {
				return mustJSON(out), ToolEffectNone, nil
			}
			if out.Changed, err = changedPlates(ctx, svc, w.Start, w.End, id); err != nil {
				// The run already rewrote the plan: it is still a change.
				noteChange(ctx, "regenerate_"+string(sc.Kind), params)
				return nil, ToolEffectNone, err
			}
			out.Week = weekEffect(weekBefore, weekOf(ctx, svc, w))
			if stAfter, ok := windowState(ctx, svc, w); ok {
				scoped := map[string]bool{}
				var foods []int64
				for _, c := range out.Changed {
					scoped[c.Date] = true
					if c.Plate != nil {
						for _, pc := range c.Plate.Components {
							foods = append(foods, pc.FoodID)
						}
					}
				}
				if haveBefore {
					out.OtherDays = otherCookingDays(stBefore, stAfter, scoped)
				}
				if out.CheckLabel = planLabels(stAfter, foods); len(out.CheckLabel) > 0 {
					out.CheckLabelNote = labelNote
				}
			}
			out.Saved = regenerateSaved
			if v.Status == airun.StatusPartial {
				out.Saved = regenerateSavedPartial(len(out.Changed))
			}
			params["count"] = len(out.Changed)
			if sc.Kind == planning.ScopeSide {
				if name, ok := newSideName(before, out.Changed); ok {
					params["name"] = name
				}
			}
			noteChange(ctx, "regenerate_"+string(sc.Kind), params)
			return mustJSON(out), ToolEffectNone, nil
		},
	}
}

// regenerateParams are a regenerate change's display params before the run:
// the day, or the plate's or side's food names with their date (a side also
// its slot), and the plate as it was (side only) so the new side can be told
// from the old one.
func regenerateParams(ctx context.Context, svc Services, sc planning.Scope) (map[string]any, *plate.Plate, error) {
	switch sc.Kind {
	case planning.ScopeDay:
		return map[string]any{"date": sc.Date.Format(time.DateOnly)}, nil, nil
	case planning.ScopePlate:
		p, err := svc.Plates.Get(ctx, sc.PlateID)
		if err != nil {
			return nil, nil, err
		}
		return map[string]any{"name": plateNames(p), "date": p.DateString()}, nil, nil
	case planning.ScopeSide:
		p, pc, err := componentOnPlate(ctx, svc, sc.ComponentID)
		if err != nil {
			return nil, nil, err
		}
		slotKey, err := slotName(ctx, svc, p.SlotID)
		if err != nil {
			return nil, nil, err
		}
		return map[string]any{"name": food.Data(pc.FoodName), "date": p.DateString(), "slot": slotKey}, p, nil
	default:
		return map[string]any{}, nil, nil
	}
}

// newSideName is the name of the food the regenerated plate now has that the
// plate before the run did not (a side swap keeps the plate, D6).
func newSideName(before *plate.Plate, changed []changedPlateOut) (string, bool) {
	if before == nil {
		return "", false
	}
	had := map[int64]bool{}
	for _, c := range before.Components {
		had[c.FoodID] = true
	}
	for _, ch := range changed {
		if ch.Plate == nil || ch.Plate.ID != before.ID {
			continue
		}
		for _, c := range ch.Plate.Components {
			if !had[c.FoodID] {
				return food.Data(c.Name), true
			}
		}
	}
	return "", false
}

// regenerateScope checks the id kind needs (D8) and the past-date guard on
// its target.
func regenerateScope(ctx context.Context, svc Services, kind planning.ScopeKind, date string, plateID, componentID int64) (planning.Scope, error) {
	sc := planning.Scope{Kind: kind}
	switch kind {
	case planning.ScopeDay:
		if date == "" {
			return sc, fmt.Errorf("%w: date is required for kind day", domain.ErrInvalidInput)
		}
		d, err := time.Parse(time.DateOnly, date)
		if err != nil {
			return sc, fmt.Errorf("%w: date: %v", domain.ErrInvalidInput, err)
		}
		sc.Date = d
		return sc, guardDate(ctx, d)
	case planning.ScopePlate:
		if plateID == 0 {
			return sc, fmt.Errorf("%w: plate_id is required for kind plate", domain.ErrInvalidInput)
		}
		sc.PlateID = plateID
		return sc, guardPlateDate(ctx, svc, plateID)
	case planning.ScopeSide:
		if componentID == 0 {
			return sc, fmt.Errorf("%w: component_id is required for kind side", domain.ErrInvalidInput)
		}
		sc.ComponentID = componentID
		return sc, guardComponentDate(ctx, svc, componentID)
	case planning.ScopeWindow, planning.ScopeEmptyCells:
		return sc, nil
	default:
		return sc, fmt.Errorf("%w: kind %q", domain.ErrInvalidScope, kind)
	}
}

type regenerateOut struct {
	// Saved says in one sentence that a finished run's plan is in the week
	// now, and the user can undo it: saved, not "not saved" (V77 S-C).
	Saved    string            `json:"saved,omitempty"`
	RunID    int64             `json:"run_id"`
	Status   string            `json:"status"`
	ErrorKey string            `json:"error_key,omitempty"`
	Counts   regenerateCounts  `json:"counts"`
	Issues   []planning.Issue  `json:"issues"`
	Notes    string            `json:"notes,omitempty"`
	Changed  []changedPlateOut `json:"changed"`
	Week     *weekOut          `json:"week,omitempty"`
	// OtherDays says, per day outside the plates the run wrote, how its cooking
	// changed (a batch now for fewer or more meals, moved or gone).
	OtherDays []string `json:"other_days,omitempty"`
	// CheckLabel are the dishes on the changed plates as in planOut.
	CheckLabel     []dishLabels `json:"check_label,omitempty"`
	CheckLabelNote string       `json:"check_label_note,omitempty"`
}

// regenerateSaved is the saved sentence of a finished regenerate run: the new
// plates are in the week and stand, nothing waits for an accept (plan
// redesign D1). Never "drafts", a word the reply may not use (RP3; V81 L3,
// tune-v2c planner-09: "saved as drafts" dropped).
const regenerateSaved = "Saved: the new plan is in the week now (the user can undo it)."

// regenerateSavedPartial is the sentence of a partial run: what was saved, and
// that the rest was not made (the notes and issues say what).
func regenerateSavedPartial(plates int) string {
	return fmt.Sprintf("Saved: part of the new plan, %d plate(s), is in the week now (the user can undo it); the rest was not planned, see notes and issues.", plates)
}

// weekOut is what the run did to the week: the window's meat per person
// against its limit, and the repeats the plan holds (E019).
type weekOut struct {
	MeatG    meatOut  `json:"meat_g"`
	MeatNote string   `json:"meat_note,omitempty"`
	Repeats  []string `json:"same_dish_twice"`
}

// meatMainG is about the meat in one meat dish per person, for the meat note.
const meatMainG = 100

type meatOut struct {
	Before float64 `json:"before"`
	After  float64 `json:"after"`
	Limit  float64 `json:"limit"`
}

// weekOf reads the window's week effects; nil when the state cannot be read.
func weekOf(ctx context.Context, svc Services, w window.Window) *planning.WeekEffect {
	if svc.State == nil {
		return nil
	}
	st, err := svc.State(ctx, w, todayFrom(ctx))
	if err != nil {
		return nil
	}
	e := planning.WeekEffectOf(st)
	return &e
}

func weekEffect(before, after *planning.WeekEffect) *weekOut {
	if before == nil || after == nil {
		return nil
	}
	r := math.Round
	out := &weekOut{MeatG: meatOut{Before: r(before.MeatG), After: r(after.MeatG), Limit: r(after.LimitG)}, Repeats: after.Repeats}
	// A fact for the reply: why the new meals may hold no meat dish.
	if after.LimitG > 0 && after.LimitG-after.MeatG < meatMainG {
		out.MeatNote = fmt.Sprintf("The week now holds %.0f g of meat per person against a limit of %.0f g: %.0f g is left, less than one meat dish.", r(after.MeatG), r(after.LimitG), r(max(after.LimitG-after.MeatG, 0)))
	}
	if out.Repeats == nil {
		out.Repeats = []string{}
	}
	return out
}

type regenerateCounts struct {
	Plates        int `json:"plates"`
	Sessions      int `json:"sessions"`
	CookDays      int `json:"cook_days"`
	KeptConfirmed int `json:"kept_confirmed"`
}

type changedPlateOut struct {
	Date   string        `json:"date"`
	SlotID int64         `json:"slot_id"`
	Plate  *planPlateOut `json:"plate"`
}

// changedPlates lists the plates of [from, to] that run wrote, or that eat
// from a session it wrote (a side swap keeps the plate, D6).
func changedPlates(ctx context.Context, svc Services, from, to time.Time, runID int64) ([]changedPlateOut, error) {
	plates, err := svc.Plates.Range(ctx, from, to)
	if err != nil {
		return nil, err
	}
	var ids []int64
	for _, p := range plates {
		for _, c := range p.Components {
			if c.CookSessionID != nil {
				ids = append(ids, *c.CookSessionID)
			}
		}
	}
	sessions, err := svc.Plates.CookSessions(ctx, ids)
	if err != nil {
		return nil, err
	}
	byRun := map[int64]bool{}
	for _, s := range sessions {
		if s.AIRunID != nil && *s.AIRunID == runID {
			byRun[s.ID] = true
		}
	}
	out := []changedPlateOut{}
	for i := range plates {
		p := &plates[i]
		changed := p.AIRunID != nil && *p.AIRunID == runID
		for _, c := range p.Components {
			changed = changed || (c.CookSessionID != nil && byRun[*c.CookSessionID])
		}
		if changed {
			out = append(out, changedPlateOut{Date: p.DateString(), SlotID: p.SlotID, Plate: planPlate(p, nil)})
		}
	}
	return out, nil
}

// fnum formats a portion count for an error message.
func fnum(v float64) string { return strconv.FormatFloat(v, 'g', -1, 64) }

// windowState reads the planning state of the window; false when it cannot be read.
func windowState(ctx context.Context, svc Services, w window.Window) (planning.State, bool) {
	if svc.State == nil {
		return planning.State{}, false
	}
	st, err := svc.State(ctx, w, todayFrom(ctx))
	return st, err == nil
}

// otherCookingDays lists the days outside scoped (ISO dates of the plates the
// run wrote) whose cooking differs before and after: "Wed 25 Nov: the Tofu
// stir-fry (for Fri 27 Nov lunch) was cooked for 2 meals, now for 1".
func otherCookingDays(before, after planning.State, scoped map[string]bool) []string {
	bc, ac := cookingByDay(before), cookingByDay(after)
	days := map[string]bool{}
	for d := range bc {
		days[d] = true
	}
	for d := range ac {
		days[d] = true
	}
	keys := make([]string, 0, len(days))
	for d := range days {
		if !scoped[d] {
			keys = append(keys, d)
		}
	}
	slices.Sort(keys)
	var out []string
	for _, d := range keys {
		if sameCooking(bc[d], ac[d]) {
			continue
		}
		out = append(out, fmt.Sprintf("%s cooking: was %s, now %s.", dayLabelStr(d), cookingWords(bc[d]), cookingWords(ac[d])))
	}
	return out
}

func cookingWords(ds []reportDish) string {
	if len(ds) == 0 {
		return "nothing"
	}
	parts := make([]string, len(ds))
	for i, d := range ds {
		parts[i] = fmt.Sprintf("%s at %s for %s", d.Dish, d.At, strings.Join(d.Eaten, ", "))
	}
	return strings.Join(parts, "; ")
}
