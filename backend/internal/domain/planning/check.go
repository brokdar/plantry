package planning

import (
	"cmp"
	"maps"
	"math"
	"slices"
	"sync/atomic"
	"time"

	"github.com/jaltszeimer/plantry/backend/internal/domain/availability"
	"github.com/jaltszeimer/plantry/backend/internal/domain/diet"
	"github.com/jaltszeimer/plantry/backend/internal/domain/food"
	"github.com/jaltszeimer/plantry/backend/internal/domain/plate"
	"github.com/jaltszeimer/plantry/backend/internal/domain/profile"
)

// Severity tells whether an issue breaks a hard rule or only warns.
type Severity string

const (
	SeverityViolation Severity = "violation"
	SeverityWarning   Severity = "warning"
	// SeveritySoft marks the soft rules S2/S3 (Evaluate): reported
	// everywhere, they never block saving and are never repaired by the
	// checker.
	SeveritySoft Severity = "soft"
)

// Issue codes (D22). H3/H4 reuse the session warning codes of plate.
const (
	CodeMissingPlate         = "missing_plate"
	CodeExtraPlate           = "extra_plate"
	CodePlateInNoneCell      = "plate_in_none_cell"
	CodeCookInNoneCell       = "cook_in_none_cell"
	CodeTooManyCookOccasions = "too_many_cook_occasions"
	CodeDietIncompatible     = "diet_incompatible"
	// CodeAllergen: a food holds an allergen the restriction chips list
	// (H5; params food_id, name, allergen, ingredient, restriction).
	CodeAllergen = "allergen"
	// CodeNeverFood: a food is or holds a never item (H5; params food_id,
	// name, never).
	CodeNeverFood = "never_food"
	// CodeFoodRule: a meal eats a food a standing food rule never wants there
	// (H5; params food_id, name, food_rule, food_rule_de).
	CodeFoodRule = "food_rule"
	// CodeNoCookingDay: a meal cooks on a day the household does not cook on
	// (H2, Profile.CookDays).
	CodeNoCookingDay = "no_cooking_day"
	// CodeTooManyCookDays: a meal cooks on a day beyond the week's cooking
	// days (H2, plan.max_cook_days_per_week; params food_id, days, limit).
	CodeTooManyCookDays = "too_many_cook_days"
	// CodeNoBatchMeal: a meal the household lets no batch feed (State.NoBatch)
	// eats a lunch or dinner dish from a batch, or is a breakfast or snack with
	// such a dish (params food_id and, there, context "light": its own text).
	CodeNoBatchMeal           = "no_batch_meal"
	CodeMeatDaysExceeded      = "meat_days_exceeded"
	CodeDietUnknown           = "diet_unknown"
	CodeConfirmedInTarget     = "confirmed_in_target"
	CodeSessionOutsideTarget  = "session_outside_target"
	CodeUnknownFood           = "unknown_food"
	CodeUnknownSession        = "unknown_session"
	CodeNotComposed           = "not_composed"
	CodeSessionFoodMismatch   = "session_food_mismatch"
	CodeDuplicateSessionKey   = "duplicate_session_key"
	CodeInvalidPortions       = "invalid_portions"
	CodePortionsOverCap       = "portions_over_cap"
	CodePlateWithoutComponent = "plate_without_components"
	CodePlateOutsideTarget    = "plate_outside_target"
	CodePlateOnConfirmedCell  = "plate_on_confirmed_cell"
	CodeVarietyRepeat         = "variety_repeat"
	CodeVarietyRelaxed        = "variety_relaxed"
	CodeVarietyRepeatWeek     = "variety_repeat_week"
	// CodeTrialRepeat: a recipe on trial is cooked a second time in the window
	// (NEW-1), whatever the variety weeks or the role.
	CodeTrialRepeat = "trial_repeat"
	// CodeVarietyRepeatNamed: a dish the user named repeats inside the variety
	// window; applied with this warning (SF3).
	CodeVarietyRepeatNamed = "variety_repeat_named"
	CodeKcalBelowFloor     = "kcal_below_floor"
	// Soft rules (Evaluate).
	CodeKcalBelowBand     = "kcal_below_band"
	CodeKcalAboveBand     = "kcal_above_band"
	CodeProteinLow        = "protein_below_target"
	CodeWeekKcalBelowBand = "week_kcal_below_band"
	CodeWeekKcalAboveBand = "week_kcal_above_band"
	CodeWeekProteinLow    = "week_protein_below_target"
	CodeWeekCarbsRange    = "week_carbs_out_of_range"
	CodeWeekFatRange      = "week_fat_out_of_range"
	CodeMealNotLight      = "meal_not_light"
	CodeMealNotHearty     = "meal_not_hearty"
	CodeDishRepeats       = "dish_repeats_exceeded"
	// CodeDishDayRepeats: a meal holds a dish that is on more meals of its day
	// than the user's limit (S12, soft, no options; daydish.go).
	CodeDishDayRepeats = "dish_repeats_in_day"
	// CodeMealOutsideSlotBand: a lunch or dinner holds less or more of the day's
	// energy than its slot band (S10, soft, no options).
	CodeMealOutsideSlotBand = "meal_outside_slot_band"
	CodeAddOnExcess         = "add_on_excess"
	CodeWeekMeatAboveDGE    = "week_meat_above_dge"
	CodeWeekFishBelowDGE    = "week_fish_below_dge"
	CodeWeekFishAboveDGE    = "week_fish_above_dge"
	CodeWeekLegumesBelow    = "week_legumes_below_dge"
	// CodeKitchenMinutes: a day cooks longer than its kitchen minutes, as the
	// kitchen counts them (S11, soft, no options; kitchenminutes.go).
	CodeKitchenMinutes = "kitchen_minutes_exceeded"
	// CodeFoodRuleUnmet: a standing food rule asks for a food no planned meal has
	// (S13, soft, no options; params food_rule, food_rule_de).
	CodeFoodRuleUnmet = "food_rule_unmet"
)

// MaxDishPortions is the most portions of a cooked dish one eater gets on a
// generated plate. The way to more energy is a side or an add-on; guests
// raise the eaters, not the portions per eater. Chat edits are not bound by it.
const MaxDishPortions = 1.5

// Issue is one finding of the checker (D22). Plates and sessions of a
// proposal have no id yet: their issues carry the cell, and a proposed
// session's key is in Params["session_key"].
type Issue struct {
	Rule      string         `json:"rule"`
	Code      string         `json:"code"`
	Severity  Severity       `json:"severity"`
	Date      string         `json:"date,omitempty"`
	SlotID    *int64         `json:"slot_id,omitempty"`
	PlateID   *int64         `json:"plate_id,omitempty"`
	SessionID *int64         `json:"session_id,omitempty"`
	Params    map[string]any `json:"params"`
	// Options are the ways to close a soft rule's gap, computed by
	// Evaluate (S2/S3 only).
	Options []Option `json:"options,omitempty"`
	// NoFixFound is set on an H2 cook issue that has no verified option, with
	// NoFixReason: the model must not guess a fix.
	NoFixFound  bool   `json:"no_fix_found,omitempty"`
	NoFixReason string `json:"no_fix_reason,omitempty"`
}

// Check applies the hard rules H1–H9 (spec §6.4, D21) to the target of s and
// returns the issues in rule order. Pass the state after Merge to check a
// proposal, or the persisted state to check a window as it is.
func Check(s State, t Target) []Issue { return check(newIndex(s, t)) }

// checks counts the runs of check, the unit of a planner pass's cost: the
// tests of a pass's bound read it (the week fit's maxFitTrials).
var checks atomic.Int64

// check is Check over an index already built (Evaluate shares its own, so the
// per-day accounts are computed once).
func check(x *index) []Issue {
	checks.Add(1)
	out := []Issue{}
	out = append(out, x.h1()...)
	out = append(out, x.h2()...)
	out = append(out, x.h3h4()...)
	out = append(out, x.h5()...)
	out = append(out, x.h6()...)
	out = append(out, x.h7()...)
	out = append(out, x.h8()...)
	out = append(out, x.trialOnce()...)
	out = append(out, x.h9()...)
	return out
}

// BoardIssues checks the window of s as persisted with Check over all its
// cells and keeps the rules the board shows (D21): H1, H2, H5 and H8. H3/H4
// already appear as session warnings; H6/H7 cannot occur in persisted data.
// H9 shows only from today on, and as a warning on days without a draft
// plate. An empty plan cell (missing_plate) needs attention only while the
// window is a draft, and only from today on: a hand-planned or accepted window may
// leave cells empty, and past cells are history.
func BoardIssues(s State) []Issue {
	return FilterBoardIssues(s, Check(s, WindowTarget(s)))
}

// FilterBoardIssues keeps the issues BoardIssues shows of issues, the Check
// result of s over WindowTarget(s) (Evaluate's Issues start with it).
func FilterBoardIssues(s State, issues []Issue) []Issue {
	drafts := false
	draftDays := map[string]bool{}
	for _, p := range s.Plates {
		drafts = drafts || !p.Confirmed
		if !p.Confirmed {
			draftDays[p.Date.Format(time.DateOnly)] = true
		}
	}
	for _, ss := range s.Sessions {
		drafts = drafts || !ss.Confirmed
	}
	today := s.Today.Format(time.DateOnly)
	out := []Issue{}
	for _, is := range issues {
		switch is.Rule {
		case "H1":
			if is.Code == CodeMissingPlate && (!drafts || is.Date < today) {
				continue
			}
		case "H9":
			// Past days are history; a day without a draft plate cannot be
			// changed by the planner, so it is a warning at most.
			if is.Date < today {
				continue
			}
			if !draftDays[is.Date] {
				is.Severity = SeverityWarning
			}
			is.Options = nil
		case "H2", "H5", "H8":
		default:
			continue
		}
		out = append(out, is)
	}
	return out
}

// BoardSoftIssues keeps the soft issues the board shows as hints of issues,
// Evaluate's Issues over WindowTarget(s): S2 to S9 and S11 to S13, a dated one only from
// today on (past days are history), without their options (the board does
// not offer them). They never block saving.
func BoardSoftIssues(s State, issues []Issue) []Issue {
	today := s.Today.Format(time.DateOnly)
	out := []Issue{}
	for _, is := range issues {
		if is.Severity != SeveritySoft || (is.Date != "" && is.Date < today) {
			continue
		}
		switch is.Rule {
		case "S2", "S3", "S4", "S5", "S6", "S6b", "S7", "S8", "S9", "S11", "S12", "S13":
			is.Options = nil
			out = append(out, is)
		}
	}
	return out
}

// OpenDayIssues are the board's hints for the days S2 does not judge because
// a planned meal is still empty: a day that holds a plate, with nutrition data
// and a kcal target, whose meals hold less than the low end of its range gets
// S2's kcal_below_band with S2's numbers and open_meals, its empty planned
// meals. So a meal taken off a day is told as the energy the day is left with
// (spec OQ3 (a)) and can be kept. ev is Evaluate's over WindowTarget(s); dated
// from today on, like BoardSoftIssues. The planner never reads them.
func OpenDayIssues(s State, ev Evaluation) []Issue {
	today := s.Today.Format(time.DateOnly)
	pol := PolicyOf(s.Profile)
	type cell struct {
		date string
		slot int64
	}
	plated, withPlate := map[cell]bool{}, map[string]bool{}
	for _, p := range ev.Plates {
		plated[cell{p.Date, p.SlotID}], withPlate[p.Date] = true, true
	}
	open := map[string]int{}
	for _, c := range s.Cells {
		if d := c.Date.Format(time.DateOnly); c.Mode == availability.ModePlan && !plated[cell{d, c.SlotID}] {
			open[d]++
		}
	}
	out := []Issue{}
	for _, d := range ev.Days {
		if d.Complete || open[d.Date] == 0 || !withPlate[d.Date] || d.NutritionMissing || d.Kcal <= 0 || d.Date < today ||
			d.TargetKcal == nil || *d.TargetKcal <= 0 || d.Kcal >= *d.TargetKcal*pol.DayLow {
			continue
		}
		day, _ := time.Parse(time.DateOnly, d.Date)
		target := *d.TargetKcal
		out = append(out, issue("S2", CodeKcalBelowBand, SeveritySoft).onDate(day).
			with("kcal", math.Round(d.Kcal)).with("target_kcal", math.Round(target)).
			with("gap_to_target_kcal", math.Round(target-d.Kcal)).
			with("gap_to_range_kcal", math.Round(bandGap(d.Kcal, target*pol.DayLow, target*pol.DayHigh))).
			with("band_low_kcal", math.Round(target*pol.DayLow)).with("band_high_kcal", math.Round(target*pol.DayHigh)).
			with("open_meals", open[d.Date]))
	}
	return out
}

// IsOpenDay tells an OpenDayIssues hint from S2's own.
func IsOpenDay(is Issue) bool {
	_, open := is.Params["open_meals"]
	return is.Code == CodeKcalBelowBand && open
}

// WindowTarget is the target spanning every cell of s: the plan as the board
// sees it.
func WindowTarget(s State) Target {
	t := Target{Cells: make([]plate.CellKey, len(s.Cells))}
	for i, c := range s.Cells {
		t.Cells[i] = c.Key()
	}
	return t
}

func issue(rule, code string, sev Severity) Issue {
	return Issue{Rule: rule, Code: code, Severity: sev, Params: map[string]any{}}
}

func (i Issue) atCell(c plate.CellKey) Issue {
	slot := c.SlotID
	i.Date = c.Date.Format(time.DateOnly)
	i.SlotID = &slot
	return i
}

func (i Issue) onDate(d time.Time) Issue {
	i.Date = d.Format(time.DateOnly)
	return i
}

func (i Issue) onPlate(p Plate) Issue {
	i = i.atCell(p.Cell())
	if !p.Proposed() {
		id := p.ID
		i.PlateID = &id
	}
	return i
}

func (i Issue) onSession(s Session) Issue {
	i = i.atCell(s.CookCell())
	if s.Proposed() {
		i.Params["session_key"] = s.Key
	} else {
		id := s.ID
		i.SessionID = &id
	}
	return i
}

func (i Issue) with(k string, v any) Issue {
	i.Params[k] = v
	return i
}

// h1: every plan or routine cell in the target holds exactly one plate; no
// plate sits in a none cell and no uncooked session cooks on one (nobody is
// home to cook).
func (x *index) h1() []Issue {
	var out []Issue
	for _, c := range x.s.Cells {
		key := c.Key()
		if !x.inTarget(key) {
			continue
		}
		plates := x.byCell[idOf(key)]
		switch {
		case c.Mode == availability.ModeNone:
			for _, pi := range plates {
				out = append(out, issue("H1", CodePlateInNoneCell, SeverityViolation).onPlate(x.s.Plates[pi]))
			}
		case len(plates) == 0:
			out = append(out, issue("H1", CodeMissingPlate, SeverityViolation).atCell(key).with("mode", string(c.Mode)))
		case len(plates) > 1:
			out = append(out, issue("H1", CodeExtraPlate, SeverityViolation).atCell(key).with("count", len(plates)))
		}
	}
	for _, ss := range x.s.Sessions {
		if c, ok := x.cells[idOf(ss.CookCell())]; ok && c.Mode == availability.ModeNone && x.checked(ss) {
			out = append(out, issue("H1", CodeCookInNoneCell, SeverityViolation).onSession(ss))
		}
	}
	return out
}

// h2: cooking occasions per target day stay within the setting, and a day the
// household does not cook on (Profile.CookDays) holds none: each of its
// cooking times is a no_cooking_day issue on the meal that cooks (its batch or
// plate) with the dish. Leftovers of a batch cooked on another day, a recipe
// made without heat and a routine cell are no cooking time (addOccasion). The
// window cooks on at most plan.max_cook_days_per_week days, whatever the target
// is: its latest cooking days are the ones beyond, and each of their cooking
// times is a too_many_cook_days issue. A meal no batch may feed that a batch
// feeds is a no_batch_meal (noBatchIssues).
func (x *index) h2() []Issue {
	var out []Issue
	for _, d := range x.days {
		occ := x.occasions[dayOf(d)]
		if !x.s.Profile.CookDays.Cooks(d.Weekday()) {
			out = append(out, x.cookIssues(CodeNoCookingDay, occ)...)
			continue
		}
		if limit := x.s.Settings.MaxCookOccasionsPerDay; limit > 0 && len(occ) > limit {
			out = append(out, issue("H2", CodeTooManyCookOccasions, SeverityViolation).onDate(d).with("count", len(occ)).with("max", limit))
		}
	}
	out = append(out, x.noBatchIssues()...)
	limit, limited := x.s.weekCookLimit()
	if !limited {
		return out
	}
	days := x.cookDays()
	for i, d := range days {
		if i < limit || !x.s.Profile.CookDays.Cooks(d.Weekday()) {
			continue // a day without cooking has its own issue
		}
		for _, is := range x.cookIssues(CodeTooManyCookDays, x.occasions[dayOf(d)]) {
			out = append(out, is.with("days", len(days)).with("limit", limit))
		}
	}
	return out
}

// cookDays are the window's days with a cooking time, in order.
func (x *index) cookDays() []time.Time {
	return slices.DeleteFunc(x.s.Window.Days(), func(d time.Time) bool { return len(x.occasions[dayOf(d)]) == 0 })
}

// weekFull reports whether a cook on day d would be one more cooking day than
// the week may hold (plan.max_cook_days_per_week).
func (x *index) weekFull(d time.Time) bool {
	limit, limited := x.s.weekCookLimit()
	return limited && len(x.occasions[dayOf(d)]) == 0 && len(x.cookDays()) >= limit
}

// cookIssues is one H2 issue of code per cooking time of occ (one day's occasions), in
// slot order: on the first cook of the cell (a session before a fresh
// component), else on the confirmed plate that cooks there.
func (x *index) cookIssues(code string, occ map[cellID]bool) []Issue {
	cells := slices.SortedFunc(maps.Keys(occ), func(a, b cellID) int { return cmp.Compare(x.s.SlotOrder[a.slot], x.s.SlotOrder[b.slot]) })
	var out []Issue
	for _, c := range cells {
		is := issue("H2", code, SeverityViolation)
		placed := false
		for _, ev := range x.cooks {
			if idOf(ev.cell) == c && !x.coldCook(ev) {
				out, placed = append(out, x.onCookMeal(is, ev).with("food_id", ev.foodID)), true
				break
			}
		}
		if placed {
			continue
		}
		for _, pi := range x.byCell[c] {
			p := x.s.Plates[pi]
			if i := slices.IndexFunc(p.Components, func(cp Component) bool {
				_, linked := refOf(cp)
				return !linked && cp.Portions != nil && !x.s.Foods[cp.FoodID].NoHeat
			}); i >= 0 {
				out, placed = append(out, is.onPlate(p).with("food_id", p.Components[i].FoodID)), true
				break
			}
		}
		if !placed && len(x.byCell[c]) > 0 {
			out = append(out, is.onPlate(x.s.Plates[x.byCell[c][0]]))
		}
	}
	return out
}

// onCookMeal places is on the meal that cooks ev: the plate in the cook's
// cell that eats from it, so a saved batch and the same cook still proposed
// on that plate (a list of alternatives) give one issue; else on the cook.
func (x *index) onCookMeal(is Issue, ev cookEvent) Issue {
	if ev.session >= 0 {
		ss := x.s.Sessions[ev.session]
		for _, l := range x.links[ss.ref()] {
			if idOf(l.Cell) == idOf(ev.cell) {
				if pi, ok := x.byPlate[l.PlateID]; ok {
					return is.onPlate(x.s.Plates[pi])
				}
			}
		}
	}
	return x.onCook(is, ev)
}

// coldCook reports whether a cook takes no cooking time (addOccasion): made
// without heat, unless a generation counts the proposal's own.
func (x *index) coldCook(ev cookEvent) bool {
	if !x.s.Foods[ev.foodID].NoHeat {
		return false
	}
	added := ev.proposed
	if ev.session >= 0 {
		added = added && !x.s.Sessions[ev.session].coldFill
	}
	return !added || !x.s.coldCounts
}

// h3h4: the target's sessions are not over-consumed (H3) and their leftover
// and frozen plates sit after the cook cell and within keep days (H4), as
// plate.Warnings reports them. Freezing extends the keep days only of a dish
// that can be frozen.
func (x *index) h3h4() []Issue {
	var out []Issue
	for _, ss := range x.s.Sessions {
		if !x.checked(ss) {
			continue
		}
		links := x.links[ss.ref()]
		set := x.s.Settings.For(x.s.Foods[ss.FoodID].Freezable)
		for _, w := range plate.Warnings(ss.CookSession, links, x.keepDays(ss.FoodID), set, x.s.SlotOrder) {
			rule := "H3"
			if w.Code == plate.WarnLeftoverBeforeCook || w.Code == plate.WarnPastKeepDays {
				rule = "H4"
			}
			is := issue(rule, w.Code, SeverityViolation).onSession(ss)
			if w.PlateID != nil {
				p := x.s.Plates[x.byPlate[*w.PlateID]]
				sessionID := is.SessionID
				is = is.onPlate(p)
				is.SessionID = sessionID
			}
			out = append(out, is)
		}
	}
	return out
}

// meatDays lists, per day of the window, the omnivore foods on its plates
// (by id, first seen first): the days that count against
// meat_days_per_week_max. h5 and Evaluate share it.
func (x *index) meatDays() map[int][]int64 {
	out := map[int][]int64{}
	for _, p := range x.s.Plates {
		if !x.s.Window.Contains(p.Date) {
			continue
		}
		for _, c := range p.Components {
			if f, ok := x.food(c.FoodID); ok && f.DietClass == diet.Omnivore {
				d := dayOf(p.Date)
				if !slices.Contains(out[d], c.FoodID) {
					out[d] = append(out[d], c.FoodID)
				}
			}
		}
	}
	return out
}

// h5: every food on a target plate fits the diet type (BreaksDiet; an unknown
// class that is not known to break it is a warning), is no never item and
// holds none (CodeNeverFood) nor an allergen the restriction chips list
// (CodeAllergen, one per allergen), breaks no standing food rule (ruleIssues),
// and the window's days with an omnivore
// food stay within meat_days_per_week_max.
func (x *index) h5() []Issue {
	var out []Issue
	meatDays := x.meatDays()
	for _, p := range x.s.Plates {
		inTarget := x.inTarget(p.Cell())
		seen := map[int64]bool{}
		for _, c := range p.Components {
			f, ok := x.food(c.FoodID)
			if !ok {
				continue
			}
			if !inTarget || seen[c.FoodID] {
				continue
			}
			seen[c.FoodID] = true
			// An empty diet type allows everything.
			t := diet.Class(x.s.Profile.DietType)
			switch {
			case f.BreaksDiet(x.s.Profile.DietType):
				out = append(out, issue("H5", CodeDietIncompatible, SeverityViolation).onPlate(p).
					with("food_id", f.ID).with("diet_class", string(f.dietFloor())).with("diet_type", string(t)))
			case !diet.Valid(f.DietClass):
				out = append(out, issue("H5", CodeDietUnknown, SeverityWarning).onPlate(p).with("food_id", f.ID))
			}
			if f.NeverItem != "" {
				out = append(out, issue("H5", CodeNeverFood, SeverityViolation).onPlate(p).
					with("food_id", f.ID).with("name", f.Name).with("never", f.NeverItem))
			}
			for _, code := range x.s.Profile.heldAllergens(f) {
				out = append(out, issue("H5", CodeAllergen, SeverityViolation).onPlate(p).
					with("food_id", f.ID).with("name", f.Name).with("allergen", code).
					with("ingredient", f.Allergens[code]).with("restriction", x.s.Profile.Allergens[code]))
			}
		}
	}
	out = append(out, x.ruleIssues()...)
	if limit := x.s.Profile.MeatDaysPerWeekMax; limit != nil && len(meatDays) > *limit {
		out = append(out, issue("H5", CodeMeatDaysExceeded, SeverityViolation).
			onDate(x.s.Window.Start).with("days", len(meatDays)).with("max", *limit))
	}
	return out
}

// h6: the target names no confirmed row, and proposed sessions cook on a
// target cell.
func (x *index) h6() []Issue {
	var out []Issue
	for _, id := range x.t.PlateIDs {
		if pi, ok := x.byPlate[id]; ok && x.s.Plates[pi].Confirmed {
			out = append(out, issue("H6", CodeConfirmedInTarget, SeverityViolation).onPlate(x.s.Plates[pi]))
		}
	}
	for _, id := range x.t.SessionIDs {
		if si, ok := x.byRef[sessionRef{id: id}]; ok && x.s.Sessions[si].Confirmed {
			out = append(out, issue("H6", CodeConfirmedInTarget, SeverityViolation).onSession(x.s.Sessions[si]))
		}
	}
	for _, ss := range x.s.Sessions {
		if ss.Proposed() && !x.inTarget(ss.CookCell()) {
			out = append(out, issue("H6", CodeSessionOutsideTarget, SeverityViolation).onSession(ss))
		}
	}
	return out
}

// h7: every id exists, sessions and proposed components are recipes, links
// match their session's food, portions are positive, every plate has a
// component, and proposed plates sit on target cells that hold no confirmed
// plate.
func (x *index) h7() []Issue {
	var out []Issue
	for _, key := range x.dupKeys {
		out = append(out, issue("H7", CodeDuplicateSessionKey, SeverityViolation).with("session_key", key))
	}
	for _, ss := range x.s.Sessions {
		if !ss.Proposed() {
			continue
		}
		f, ok := x.food(ss.FoodID)
		switch {
		case !ok:
			out = append(out, issue("H7", CodeUnknownFood, SeverityViolation).onSession(ss).with("food_id", ss.FoodID))
		case f.Kind != food.KindComposed:
			out = append(out, issue("H7", CodeNotComposed, SeverityViolation).onSession(ss).with("food_id", ss.FoodID))
		}
		if !(ss.Portions > 0) || ss.FrozenPortions < 0 || ss.FrozenPortions > ss.Portions {
			out = append(out, issue("H7", CodeInvalidPortions, SeverityViolation).onSession(ss))
		}
	}
	for _, p := range x.s.Plates {
		if len(p.Components) == 0 {
			out = append(out, issue("H7", CodePlateWithoutComponent, SeverityViolation).onPlate(p))
		}
		if p.Proposed() {
			out = append(out, x.placement(p)...)
			if !(p.Eaters > 0) {
				out = append(out, issue("H7", CodeInvalidPortions, SeverityViolation).onPlate(p).with("eaters", p.Eaters))
			}
		}
		for _, c := range p.Components {
			out = append(out, x.component(p, c)...)
		}
	}
	return out
}

// placement checks where a proposed plate sits.
func (x *index) placement(p Plate) []Issue {
	for _, pi := range x.byCell[idOf(p.Cell())] {
		if x.s.Plates[pi].Confirmed {
			return []Issue{issue("H7", CodePlateOnConfirmedCell, SeverityViolation).onPlate(p)}
		}
	}
	if !x.inTarget(p.Cell()) {
		return []Issue{issue("H7", CodePlateOutsideTarget, SeverityViolation).onPlate(p)}
	}
	return nil
}

// component checks one component's food and session link.
func (x *index) component(p Plate, c Component) []Issue {
	f, ok := x.food(c.FoodID)
	if !ok {
		return []Issue{issue("H7", CodeUnknownFood, SeverityViolation).onPlate(p).with("food_id", c.FoodID)}
	}
	var out []Issue
	// A routine cell's plate copies its preset (D8), leaves included.
	if p.Proposed() && !x.routine(p.Cell()) {
		if f.Kind == food.KindComposed {
			switch {
			case c.Portions == nil || !(*c.Portions > 0):
				out = append(out, issue("H7", CodeInvalidPortions, SeverityViolation).onPlate(p).with("food_id", c.FoodID))
			case *c.Portions > MaxDishPortions+epsilon:
				out = append(out, issue("H7", CodePortionsOverCap, SeverityViolation).onPlate(p).
					with("food_id", c.FoodID).with("name", f.Name).with("portions", *c.Portions).with("max_portions", MaxDishPortions).
					with("hint", "Keep the dish at 1.5 portions per eater or less and close the energy gap with a side or a no-cook add-on; the S2/S3 issues of the day list the computed options."))
			}
		} else if c.Grams == nil || !(*c.Grams > 0) {
			// A leaf is allowed with grams (a no-cook item), never with portions.
			out = append(out, issue("H7", CodeNotComposed, SeverityViolation).onPlate(p).with("food_id", c.FoodID))
		}
	}
	r, linked := refOf(c)
	if !linked {
		return out
	}
	si, ok := x.byRef[r]
	switch {
	case !ok:
		is := issue("H7", CodeUnknownSession, SeverityViolation).onPlate(p)
		if r.key != "" {
			is = is.with("session_key", r.key)
		} else {
			is = is.with("session_id", r.id)
		}
		out = append(out, is)
	case x.s.Sessions[si].FoodID != c.FoodID:
		out = append(out, issue("H7", CodeSessionFoodMismatch, SeverityViolation).onPlate(p).
			with("food_id", c.FoodID).with("session_food_id", x.s.Sessions[si].FoodID))
	}
	return out
}

// h8: no cook the check judges cooks a main eaten, or cooked earlier, within
// variety_weeks. A run's result (a merged state) is judged on its proposed
// cooks in the target only: what it kept, such as the main of a side swap, is
// not its choice. Persisted data (the board) is judged on every unconfirmed
// cook in the target. Routine cells repeat by design and are skipped. When
// fewer eligible recipes exist than the window's unconfirmed cooks, repeats
// are warnings (variety_relaxed): the window decides, not the target, so a
// single-plate run relaxes the way the board does for the same plan. A dish that
// meets a standing want may come again (wantedAgain); one the standing rules leave
// a meal no other for is a warning too (ruledRepeat).
//
// On persisted data a cook whose only repeat is another cook (or a confirmed
// plate) inside the plan window is the user's own choice of the week, not a
// repeat of the history: a variety_repeat_week warning. A repeat from before
// the window stays the violation. A run's merged state keeps the violation.
func (x *index) h8() []Issue {
	weeks := x.s.Settings.VarietyWeeks
	if weeks <= 0 {
		return nil
	}
	span := 7 * weeks
	var subject []int
	needed, neededLight, neededCold, neededMain := 0, 0, 0, 0
	for i, ev := range x.cooks {
		f, ok := x.food(ev.foodID)
		if ev.confirmed || !ok || !f.Composed() || !varietyRole(f.Role) || x.routine(ev.cell) {
			continue
		}
		if x.s.Window.Contains(ev.cell.Date) {
			needed++
			if x.lightCook(ev) {
				neededLight++
				if f.NoHeat {
					neededCold++
				}
			}
			if x.mainCook(ev) {
				neededMain++
			}
		}
		if x.inTarget(ev.cell) && (ev.proposed || !x.merged) {
			subject = append(subject, i)
		}
	}
	if len(subject) == 0 {
		return nil
	}
	// A library with fewer eligible recipes than the window cooks relaxes the
	// rule to a warning. While a heuristic generation plans (keepApart, a
	// merged state) its mains are still kept apart for as many days as the
	// library has mains for (keptDays): a main repeated within those stays
	// a violation for the run's passes and repairs, marked kept_days, and
	// never stops the plan (savedIssues). Saved, it is the warning like the
	// others.
	relaxed := x.eligibleRecipes(weeks) < needed
	// The other way round: a lunch or dinner takes a main, never a standalone
	// recipe. When the window cooks more mains for them than the library has,
	// their repeats are relaxed, whatever standalone recipes are left.
	mainRelaxed := neededMain > x.eligibleMains(weeks)
	kept := 0
	if (relaxed || mainRelaxed) && x.merged && x.s.keepApart {
		kept = x.keptDays(span, needed-neededLight)
	}
	// A standalone recipe eaten at light slots only is a choice of those slots:
	// when the window cooks it more often than the library has such recipes, its repeats are
	// relaxed on their own, whatever the mains have (lunch and dinner keep
	// the rule above).
	lightRelaxed := neededLight > x.eligibleStandalone(weeks)
	// Where a slot takes no batch, a breakfast or snack often has only a recipe
	// made without heat: no lunch or dinner dish may feed it, or the day's
	// cooking time went to a dinner that needs its own. On a day that may not
	// cook with heat again those recipes alone are counted against the light
	// cooks that take one.
	coldRelaxed := len(x.s.NoBatch) > 0 && neededCold > x.eligible(span, coldCand)
	var out []Issue
	for _, i := range subject {
		ev := x.cooks[i]
		prev, repeat := x.repeatOf(i, ev.cell.Date.AddDate(0, 0, -span))
		if !repeat || x.wantedAgain(ev, span) {
			continue
		}
		code, sev := CodeVarietyRepeat, SeverityViolation
		near := false
		if relaxed || (mainRelaxed && x.mainCook(ev)) {
			if kept > 0 && !x.lightCook(ev) {
				_, near = x.repeatOf(i, ev.cell.Date.AddDate(0, 0, -kept))
			}
			if !near {
				code, sev = CodeVarietyRelaxed, SeverityWarning
			}
		}
		cold := coldRelaxed && x.s.Foods[ev.foodID].NoHeat && !x.heatLeft(ev.cell.Date)
		if (lightRelaxed || cold) && x.lightCook(ev) {
			code, sev = CodeVarietyRelaxed, SeverityWarning
		}
		if days := span; code == CodeVarietyRepeat {
			if near {
				days = kept
			}
			if x.ruledRepeat(ev, days) {
				code, sev, near = CodeVarietyRelaxed, SeverityWarning, false
			}
		}
		if !x.merged && code == CodeVarietyRepeat && x.s.Window.Contains(prev) {
			code, sev = CodeVarietyRepeatWeek, SeverityWarning
		}
		if !x.merged && code == CodeVarietyRepeat && x.s.Named[ev.foodID] {
			code, sev = CodeVarietyRepeatNamed, SeverityWarning
		}
		is := x.onCook(issue("H8", code, sev), ev).with("food_id", ev.foodID).with("last_eaten", prev.Format(time.DateOnly))
		if near {
			is = is.with(paramKeptDays, kept)
		}
		out = append(out, is)
	}
	return out
}

// trialOnce: a recipe on trial takes one cook per window, whatever the variety
// weeks and the role (NEW-1; Chef on). A proposed cook of one that another cook
// of the window already holds, persisted or an earlier proposed one, is a
// violation. A food the user named is the user's choice.
func (x *index) trialOnce() []Issue {
	if !x.merged || !x.s.Settings.ChefOn {
		return nil
	}
	var out []Issue
	for i, ev := range x.cooks {
		if !ev.proposed || ev.confirmed || x.routine(ev.cell) || !x.s.Foods[ev.foodID].Trial || x.s.Named[ev.foodID] {
			continue
		}
		for j, o := range x.cooks {
			if j == i || o.foodID != ev.foodID || x.routine(o.cell) || !x.s.Window.Contains(o.cell.Date) {
				continue
			}
			if !o.proposed || plate.Before(o.cell, ev.cell, x.s.SlotOrder) {
				out = append(out, x.onCook(issue("H8", CodeTrialRepeat, SeverityViolation), ev).with("food_id", ev.foodID))
				break
			}
		}
	}
	return out
}

// onCook places is on the cook's session, else its plate.
func (x *index) onCook(is Issue, ev cookEvent) Issue {
	if ev.session >= 0 {
		return is.onSession(x.s.Sessions[ev.session])
	}
	return is.onPlate(x.s.Plates[ev.plate])
}

// h9: the safety floor. A complete day with plates in the target whose kcal
// per eater fall below the policy's floor (75 % of its scaled target, and the
// absolute floor for a known sex, scaled the same way) is a violation. Days
// without a kcal target, with missing nutrition data or without a plate of
// the target are not judged; a day with no slot planned is not accounted at all (SB3).
func (x *index) h9() []Issue {
	var out []Issue
	for _, dk := range x.dayAccounts(x.days) {
		if dk.Target <= 0 || !dk.Complete || dk.NutritionMissing || dk.Kcal <= 0 || !x.plateInTarget(dk.Date) {
			continue
		}
		floor := dk.Floor(x.pol)
		if dk.Kcal < floor {
			is := issue("H9", CodeKcalBelowFloor, SeverityViolation).onDate(dk.Date).
				with("kcal", math.Round(dk.Kcal)).with("floor_kcal", math.Round(floor)).with("target_kcal", math.Round(dk.Scaled))
			if dk.Adjusted != dk.Scaled {
				is = is.with("shifted_target_kcal", math.Round(dk.Adjusted))
			}
			out = append(out, is)
		}
	}
	return out
}

// plateInTarget reports whether a plate of the target sits on date.
func (x *index) plateInTarget(date time.Time) bool {
	for _, p := range x.s.Plates {
		if dayOf(p.Date) == dayOf(date) && x.inTarget(p.Cell()) {
			return true
		}
	}
	return false
}

// paramKeptDays marks the variety_repeat of a relaxed window (h8): the dish
// was eaten or cooked within the days the library can keep its mains apart
// for (its value).
const paramKeptDays = "kept_days"

// savedIssues are the issues of a run's plan as the saved plan holds them: a
// repeat of a relaxed window (kept_days) is the variety_relaxed warning, so
// it never keeps a plan from being saved.
func savedIssues(issues []Issue) []Issue {
	for i, is := range issues {
		if _, relaxed := is.Params[paramKeptDays]; relaxed {
			issues[i].Code, issues[i].Severity = CodeVarietyRelaxed, SeverityWarning
			issues[i].Params = maps.Clone(is.Params)
			delete(issues[i].Params, paramKeptDays)
		}
	}
	return issues
}

// keptDays is how many days, up to span, the library can keep the window's
// mains apart for: the most days before the window for which the mains
// neither eaten nor cooked within them are as many as its main cooks.
func (x *index) keptDays(span, mains int) int {
	enough := func(days int) bool { return x.eligible(days, nil)-x.eligible(days, standaloneCand) >= mains }
	if !enough(0) {
		return 0
	}
	lo, hi := 0, span
	for lo < hi {
		if mid := (lo + hi + 1) / 2; enough(mid) {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	return lo
}

// repeatOf is the date cook i's dish was eaten or cooked before it, on or
// after since: the newer of its last meal up to today (LastEaten) and its
// newest plate before the state's plate range (State.EarlierMeals), else
// the earliest earlier cook of the state.
func (x *index) repeatOf(i int, since time.Time) (time.Time, bool) {
	ev := x.cooks[i]
	var prev time.Time
	if le := x.s.Foods[ev.foodID].LastEaten; le != nil && !le.Before(since) && le.Before(ev.cell.Date) {
		prev = *le
	}
	if d, ok := x.s.earlierMeal(ev.foodID, since); ok && d.After(prev) {
		prev = d
	}
	if !prev.IsZero() {
		return prev, true
	}
	return x.earlierCook(i, since)
}

// lastSeen is the newest date before date on which the dish of id was eaten
// or is planned (LastEaten, State.EarlierMeals, the state's cooks), zero
// when never.
func (x *index) lastSeen(id int64, date time.Time) time.Time {
	var last time.Time
	if le := x.s.Foods[id].LastEaten; le != nil && le.Before(date) {
		last = *le
	}
	if d, ok := x.s.earlierMeal(id, last); ok && d.After(last) {
		last = d
	}
	for _, o := range x.cooks {
		if x.s.dish(o.foodID) == x.s.dish(id) && o.cell.Date.Before(date) && o.cell.Date.After(last) && !x.routine(o.cell) {
			last = o.cell.Date
		}
	}
	return last
}

// varietyRepeats counts the cooks that repeat a dish of the variety weeks
// (H8), relaxed to a warning or not.
func varietyRepeats(ev Evaluation) (n int) {
	for _, is := range ev.Issues {
		if is.Rule == "H8" {
			n++
		}
	}
	return n
}

// earlierCook finds the earliest other cook of cook i's food at an earlier
// cell, on or after since (x.cooks is not date-sorted).
func (x *index) earlierCook(i int, since time.Time) (time.Time, bool) {
	ev := x.cooks[i]
	var first time.Time
	var found bool
	for j, o := range x.cooks {
		if j == i || x.s.dish(o.foodID) != x.s.dish(ev.foodID) || o.cell.Date.Before(since) || x.routine(o.cell) {
			continue
		}
		if plate.Before(o.cell, ev.cell, x.s.SlotOrder) && (!found || o.cell.Date.Before(first)) {
			first, found = o.cell.Date, true
		}
	}
	return first, found
}

// VarietySince is the first day whose eating makes a recipe ineligible for
// H8's count in the window starting on start: variety_weeks before it.
func VarietySince(start time.Time, varietyWeeks int) time.Time {
	return start.AddDate(0, 0, -7*varietyWeeks)
}

// DietRestricts reports whether diet type t can rule a recipe out of H8's
// eligible count. Without a type, or for omnivores, every class fits, so the
// count needs no diet classes.
func DietRestricts(t profile.DietType) bool {
	c := diet.Class(t)
	return c != "" && c != diet.Omnivore
}

// BreaksDiet reports whether f is known not to fit diet type t (H5): its
// class, or for an unknown one what its known ingredients make it at least. An
// empty type allows everything. False is no promise for an unknown class.
func (f FoodFacts) BreaksDiet(t profile.DietType) bool {
	floor := f.dietFloor()
	return t != "" && diet.Valid(floor) && !diet.Compatible(floor, diet.Class(t))
}

// dietFloor is the least restrictive class f is known to hold: its class, or
// DietAtLeast when that is unknown.
func (f FoodFacts) dietFloor() diet.Class { return diet.AtLeast(f.DietClass, f.DietAtLeast) }

// VarietyNeedsDiet reports whether H8's eligible count reads diet classes
// for profile p: the diet type can rule a recipe out, or a meat-day limit
// caps the omnivore ones.
func VarietyNeedsDiet(p Profile) bool {
	return DietRestricts(p.DietType) || p.MeatDaysPerWeekMax != nil
}

// eligibleRecipes counts the recipes H8 could pick for the window: mains
// that fit the diet and were neither eaten nor cooked (a draft of an earlier
// week, which H8 counts as a repeat too: the state's cooks and its
// EarlierMeals) within the variety weeks before its start. Omnivore recipes
// count only up to what the meat-day limit lets the
// window cook (meatCookCap). With the Chef on, a recipe GATE-2 blocks on
// weekdays (over the weekday time allowance) is a choice only for the
// window's weekend cooks (weekendCookCap); with minutes per day, one blocked on
// the shortest day only for the cooks of the longest days (planCell).
func (x *index) eligibleRecipes(weeks int) int { return x.eligible(7*weeks, nil) }

// eligibleStandalone is eligibleRecipes for the standalone recipes alone.
func (x *index) eligibleStandalone(weeks int) int { return x.eligible(7*weeks, standaloneCand) }

// eligibleMains is eligibleRecipes for the recipes a lunch or dinner takes.
func (x *index) eligibleMains(weeks int) int { return x.eligible(7*weeks, mainCand) }

// eligible counts them for the days before the window's start: all of them,
// or those only keeps.
func (x *index) eligible(days int, only func(eligCand) bool) int {
	since := x.s.Window.Start.AddDate(0, 0, -days)
	n, meat, slow, slowMeat := 0, 0, 0, 0
	counted := map[int64]bool{} // a variant group counts once
	for _, c := range x.eligibleCands() {
		if (only != nil && !only(c)) || (!c.last.IsZero() && !c.last.Before(since)) || counted[c.dish] {
			continue
		}
		counted[c.dish] = true
		switch {
		case c.blocked && c.meat:
			slowMeat++
		case c.blocked:
			slow++
		case c.meat:
			meat++
		default:
			n++
		}
	}
	slots := x.weekendCookCap()
	slow = min(slow, slots)
	slowMeat = min(slowMeat, slots-slow)
	return n + slow + min(meat+slowMeat, x.meatCookCap())
}

// eligCand is a recipe H8 could pick but for its history: last is the newest
// day it was eaten (LastEaten) or its dish cooked before the window (the
// state's cooks and EarlierMeals), zero when never.
type eligCand struct {
	dish                                    int64
	last                                    time.Time
	standalone, main, noHeat, blocked, meat bool
}

func standaloneCand(c eligCand) bool { return c.standalone }
func coldCand(c eligCand) bool       { return c.standalone && c.noHeat }
func mainCand(c eligCand) bool       { return c.main }

// eligibleCands lists them by food id, once per index: keptDays asks for the
// count of several spans.
func (x *index) eligibleCands() []eligCand {
	if x.haveElig {
		return x.elig
	}
	x.haveElig = true
	cooked := map[int64]time.Time{}
	note := func(id int64, d time.Time) {
		if k := x.s.dish(id); d.After(cooked[k]) {
			cooked[k] = d
		}
	}
	for _, ev := range x.cooks {
		if ev.cell.Date.Before(x.s.Window.Start) && !x.routine(ev.cell) {
			note(ev.foodID, ev.cell.Date)
		}
	}
	for _, m := range x.s.EarlierMeals {
		for _, id := range m.FoodIDs {
			note(id, m.Date)
		}
	}
	routine := x.routineFoods()
	// A standalone recipe is only a candidate where the window has a light
	// slot to eat it in; lunches and dinners take mains.
	light := false
	for _, c := range x.s.Cells {
		light = light || (c.Mode == availability.ModePlan && x.mealOf(c.SlotID) == mealLight)
	}
	weekday, weekend := x.planCell(false), x.planCell(true)
	for _, id := range slices.Sorted(maps.Keys(x.s.Foods)) {
		f := x.s.Foods[id]
		if !f.Composed() || f.Archived || f.Never || !varietyRole(f.Role) || routine[f.ID] || (!light && !isMain(f.Role, mealFull)) {
			continue
		}
		// An unknown class is only a warning (H5), so it stays eligible.
		if f.BreaksDiet(x.s.Profile.DietType) {
			continue
		}
		blocked := weekday != nil && x.s.slotBlocked(f, *weekday, x.s.householdPlates(f))
		if blocked && (weekend == nil || x.s.slotBlocked(f, *weekend, x.s.householdPlates(f))) {
			continue // GATE-2 blocks it in every cell
		}
		c := eligCand{dish: x.s.dish(f.ID), last: cooked[x.s.dish(f.ID)], standalone: f.Role == food.RoleStandalone, main: isMain(f.Role, mealFull), noHeat: f.NoHeat, blocked: blocked, meat: f.DietClass == diet.Omnivore}
		if f.LastEaten != nil && f.LastEaten.After(c.last) {
			c.last = *f.LastEaten
		}
		x.elig = append(x.elig, c)
	}
	return x.elig
}

// planCell is a plan cell of the window on a weekend day (or a weekday), nil
// without one: where GATE-2 applies that day's time allowance. With minutes per
// day (Profile.MinutesByDay) it is one of the cooking day with the most (or the
// fewest) minutes.
func (x *index) planCell(weekend bool) *plate.CellKey {
	var best *plate.CellKey
	for _, c := range x.s.Cells {
		if c.Mode != availability.ModePlan || !x.s.Window.Contains(c.Date) {
			continue
		}
		key := c.Key()
		if len(x.s.Profile.MinutesByDay) == 0 {
			if isWeekend(c.Date) == weekend {
				return &key
			}
			continue
		}
		if !x.s.Profile.CookDays.Cooks(c.Date.Weekday()) {
			continue
		}
		if m := x.s.KitchenLimit(c.Date, 1); best == nil || (weekend && m > x.s.KitchenLimit(best.Date, 1)) || (!weekend && m < x.s.KitchenLimit(best.Date, 1)) {
			best = &key
		}
	}
	return best
}

func isWeekend(d time.Time) bool {
	return d.Weekday() == time.Saturday || d.Weekday() == time.Sunday
}

// weekendCookCap is the most cooks the window's Saturday and Sunday can hold:
// per day its lunch and dinner plan cells, at most the day's cooking limit
// (cookLimit: none on a day the household does not cook). With minutes per day
// the days with the most minutes take the weekend's place (planCell).
func (x *index) weekendCookCap() int {
	long := isWeekend
	if len(x.s.Profile.MinutesByDay) > 0 {
		c := x.planCell(true)
		long = func(d time.Time) bool { return c != nil && x.s.KitchenLimit(d, 1) == x.s.KitchenLimit(c.Date, 1) }
	}
	perDay := map[time.Time]int{}
	for _, c := range x.s.Cells {
		if c.Mode == availability.ModePlan && x.s.Window.Contains(c.Date) && long(c.Date) && x.mealOf(c.SlotID) == mealFull {
			perDay[c.Date]++
		}
	}
	total := 0
	for d, n := range perDay {
		if limit, ok := x.s.cookLimit(d); ok {
			n = min(n, limit)
		}
		total += n
	}
	return total
}

// meatCookCap is the most cooks of omnivore recipes the window can hold
// within meat_days_per_week_max (H5): the meat days times the cooks a day
// takes (max_cook_occasions_per_day, else one per slot). Without a limit it
// is unbounded. A recipe H8 could pick but H5 forbids is no choice.
func (x *index) meatCookCap() int {
	limit := x.s.Profile.MeatDaysPerWeekMax
	if limit == nil {
		return math.MaxInt
	}
	perDay := x.s.Settings.MaxCookOccasionsPerDay
	if perDay <= 0 {
		perDay = len(x.s.SlotOrder)
	}
	return max(*limit, 0) * perDay
}

// mainCook reports whether the cook is a main a lunch or dinner eats: one of
// its plates sits in such a slot. Without plates yet it goes by the cook cell.
func (x *index) mainCook(ev cookEvent) bool {
	if f, ok := x.food(ev.foodID); !ok || !isMain(f.Role, mealFull) {
		return false
	}
	if ev.session >= 0 {
		if links := x.links[x.s.Sessions[ev.session].ref()]; len(links) > 0 {
			return slices.ContainsFunc(links, func(l plate.Link) bool { return x.mealOf(l.Cell.SlotID) == mealFull })
		}
	}
	return x.mealOf(ev.cell.SlotID) == mealFull
}

// lightCook reports whether the cook is a standalone recipe whose plates all
// sit in light slots (a batch of oats cooked beside a dinner but eaten at
// breakfast counts; oats on a dinner plate do not). Without plates yet it
// goes by the cook cell.
func (x *index) lightCook(ev cookEvent) bool {
	if f, ok := x.food(ev.foodID); !ok || f.Role != food.RoleStandalone {
		return false
	}
	if ev.session >= 0 {
		if links := x.links[x.s.Sessions[ev.session].ref()]; len(links) > 0 {
			for _, l := range links {
				if x.mealOf(l.Cell.SlotID) != mealLight {
					return false
				}
			}
			return true
		}
	}
	return x.mealOf(ev.cell.SlotID) == mealLight
}
