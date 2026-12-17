package planning

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/jaltszeimer/plantry/backend/internal/domain/availability"
	"github.com/jaltszeimer/plantry/backend/internal/domain/slot"
)

// The S2 band (a complete day's kcal outside the policy's day band of its
// scaled target is a soft issue, Evaluate) and the floors come from the
// nutrition policy (policy.go).
const (
	// ProteinMarginPts is how far below the profile's protein share a day
	// may fall before S3 reports it.
	ProteinMarginPts = 5.0
)

// DayKcal is one day's account per person: the planned macros, the day's
// target scaled to the meals that are planned (a day with a No-plate meal
// asks less) and the gap. Target, Scaled and Gap are zero without a kcal
// target.
type DayKcal struct {
	Date     time.Time
	Kcal     float64
	ProteinG float64
	FatG     float64
	CarbsG   float64
	FiberG   float64
	// FiberMissing: a food on the day lacks fibre data, so FiberG understates.
	FiberMissing bool
	Target       float64
	Scaled       float64
	// Adjusted is Scaled, or LightDayShare of it on a light day, or Scaled
	// shifted by the day's light and hearty meals (see shiftedTarget): the
	// target the day band is centred on. The floor stays on Scaled.
	Adjusted float64
	Gap      float64 // Adjusted - Kcal; positive: under target
	Planned  int
	Meals    int
	// Complete: every planned (non-routine) meal of the day holds a plate.
	Complete bool
	// Proposed: the day holds a plate of the proposal.
	Proposed bool
	// NutritionMissing: a food on the day's plates lacks nutrition data, so
	// the macros understate the day.
	NutritionMissing bool
	// Unplated counts routine cells without a plate: they hold no kcal to
	// count, so like a No-plate cell they ask nothing of the day.
	Unplated int
	// shares are the expected shares of the day's slots (SB2) and share the
	// planned part of the day: 1 minus the shares of the slots not planned (away,
	// default no plate, or routine without a plate). Zero share means an even
	// split over the day's cells (a state without slot bands).
	shares     map[int64]float64
	shareTotal float64
	share      float64
	// shift is, per planned non-routine slot, the kcal its expected share and
	// band move by because a routine meal of the day misses its own share
	// (SB5).
	shift map[int64]float64
	// AwayShare is the sum of the expected shares of the slots not planned.
	AwayShare float64
}

// Floor is the lowest kcal per person the day may hold (H9): 75 % of the
// scaled (normal) target, whatever light or hearty meals or an eat-less day
// moved the day's target to; the absolute floor never moves.
func (d DayKcal) Floor(p Policy) float64 {
	return p.Floor(d.Target, d.Share())
}

// Active is the number of meals the day's targets are judged on: the
// planned meals less the routine cells that hold no plate.
func (d DayKcal) Active() int { return d.Planned - d.Unplated }

// Share is the planned part of the day (SB3): the share of the day's kcal and
// protein target and of the floor. With slot bands it is 1 minus the expected
// shares of the slots not planned; without, Active as a part of all the meals.
func (d DayKcal) Share() float64 {
	if d.share > 0 {
		return d.share
	}
	return float64(d.Active()) / float64(d.Meals)
}

// mealShare is the kcal of one meal of slot id at its expected share of the
// day's full target (SB2): what a light meal's cap and a filling meal's minimum
// are measured from, ignoring marks and aways. Without slot bands it is the
// even share of the planned meals.
func (d DayKcal) mealShare(slotID int64) float64 {
	if sh, ok := d.shares[slotID]; ok && d.shareTotal > 0 {
		return d.Target*sh/d.shareTotal + d.shift[slotID]
	}
	if d.Active() == 0 {
		return 0
	}
	return d.Scaled / float64(d.Active())
}

// bandKcal is a slot's band on this day in kcal per eater: its min and max
// percent of the day's full target moved by the slot's SB5 shift.
func (d DayKcal) bandKcal(b slot.Band, slotID int64) (lo, hi float64) {
	return b.MinPct/100*d.Target + d.shift[slotID], b.MaxPct/100*d.Target + d.shift[slotID]
}

// DayKcals computes the account of every day with a cell in t that has at
// least one planned (non-No-plate) meal, proposed or not. Nil without a kcal
// target. A routine plate counts toward Kcal.
func DayKcals(s State, t Target) []DayKcal {
	k := s.Profile.KcalTarget
	if k == nil || *k <= 0 {
		return nil
	}
	x := newIndex(s, t)
	return x.dayAccounts(x.days)
}

// dayAccounts is the account of each of days that has a planned meal: the
// one place that sums a day's plates, with or without a kcal target.
func (x *index) dayAccounts(days []time.Time) []DayKcal {
	all := len(days) > 0 && len(days) == len(x.days) && &days[0] == &x.days[0]
	if all && x.haveAcc {
		return slices.Clone(x.accounts)
	}
	out := x.computeAccounts(days)
	if all {
		x.accounts, x.haveAcc = slices.Clone(out), true
	}
	return out
}

func (x *index) computeAccounts(days []time.Time) []DayKcal {
	s := x.s
	var k float64
	if t := s.Profile.KcalTarget; t != nil && *t > 0 {
		k = *t
	}
	var out []DayKcal
	// Cells and plates by day, grouped once: the account is asked for in
	// loops (every way the search tries), so the per-day scans stay short.
	wanted := make(map[int]bool, len(days))
	for _, d := range days {
		wanted[dayOf(d)] = true
	}
	cellsBy, platesBy := map[int][]Cell{}, map[int][]Plate{}
	for _, c := range s.Cells {
		if dd := dayOf(c.Date); wanted[dd] {
			cellsBy[dd] = append(cellsBy[dd], c)
		}
	}
	for _, p := range s.Plates {
		if dd := dayOf(p.Date); wanted[dd] {
			platesBy[dd] = append(platesBy[dd], p)
		}
	}
	for _, d := range days {
		dk := DayKcal{Date: d, Target: k, Complete: true}
		lightBase, heartyBase := 0.0, 0.0
		cells, dayPlates := cellsBy[dayOf(d)], platesBy[dayOf(d)]
		dk.shares, dk.shareTotal = daySlotShares(s, cells)
		dk.shift = x.routineShift(&dk, cells, dayPlates)
		totalShare, unplanned, atHome, hasFull := 0.0, 0.0, false, false
		for _, c := range cells {
			dk.Meals++
			hasFull = hasFull || x.mealOf(c.SlotID) == mealFull
			totalShare += dk.shares[c.SlotID]
			if c.Mode == availability.ModeNone {
				unplanned += dk.shares[c.SlotID]
				continue
			}
			dk.Planned++
			// Food at home: a planned non-routine meal, or a routine meal-kind
			// slot that holds a plate (V63 c). The kind decides, not the name.
			if c.Mode != availability.ModeRoutine || (x.mealOf(c.SlotID) == mealFull && len(x.byCell[idOf(c.Key())]) > 0) {
				atHome = true
			}
			switch {
			case s.lightMeal(c.Date, c.SlotID):
				lightBase += dk.mealShare(c.SlotID)
			case s.heartyMeal(c.Date, c.SlotID):
				heartyBase += dk.mealShare(c.SlotID)
			}
			if len(x.byCell[idOf(c.Key())]) == 0 {
				if c.Mode == availability.ModeRoutine {
					dk.Unplated++
					unplanned += dk.shares[c.SlotID]
				} else {
					dk.Complete = false
				}
			}
		}
		// A day away (nothing planned) and a routine-only day (every lunch and
		// dinner away, none or an unplated routine, and only routines left, such
		// as a routine breakfast; spec v1.5 SB3, V63 c) are not judged: no floor,
		// no H9, no range, not in the week.
		// The no-food-at-home rule needs a meal-kind slot on the day: a household
		// of light-kind slots only (breakfast only) is judged on what it plans.
		if dk.Active() == 0 || (hasFull && !atHome) {
			continue
		}
		if totalShare > 0 {
			dk.share = (totalShare - unplanned) / totalShare
			dk.AwayShare = unplanned / totalShare
		}
		dk.Scaled = k * dk.Share()
		dk.Adjusted = dk.Scaled
		lightReq, isLight := s.dayRequest(d, "")
		heartyReq, isHearty := s.dayRequest(d, LevelHearty)
		switch {
		case isLight && lightReq.TargetKcal > 0: // the number the user named (P-3)
			dk.Adjusted = lightReq.TargetKcal
		case isHearty && heartyReq.TargetKcal > 0:
			dk.Adjusted = heartyReq.TargetKcal
		case isLight:
			dk.Adjusted *= LightDayShare
		case isHearty:
			dk.Adjusted *= HeartyDayShare
		case lightBase+heartyBase > 0:
			dk.Adjusted = x.pol.shiftedTarget(dk.Scaled, lightBase, heartyBase)
		}
		if dk.Adjusted < dk.Scaled {
			// A light day is never asked to go below the floor, so the week
			// is not measured against a target the hard floor forbids.
			dk.Adjusted = min(dk.Scaled, max(dk.Adjusted, x.pol.Floor(k, dk.Share())))
		}
		for _, p := range dayPlates {
			for _, c := range p.Components {
				if f, ok := x.food(c.FoodID); ok {
					m := c.Multiplier()
					dk.Kcal += f.Macros.Kcal * m
					dk.ProteinG += f.Macros.Protein * m
					dk.FatG += f.Macros.Fat * m
					dk.CarbsG += f.Macros.Carbs * m
					dk.FiberG += f.Macros.Fiber * m
					dk.FiberMissing = dk.FiberMissing || f.FiberMissing
					dk.NutritionMissing = dk.NutritionMissing || !f.NutritionComplete
				}
			}
			dk.Proposed = dk.Proposed || (p.Proposed() && x.inTarget(p.Cell()))
		}
		dk.Gap = dk.Adjusted - dk.Kcal
		out = append(out, dk)
	}
	return out
}

// routineShift is SB5: a routine meal counts with its real kcal, and its gap
// to its expected share is spread over the planned non-routine slots in
// proportion to their expected shares. Away, default-none and routine slots
// without a plate stay assumed at their share. Nil when there is nothing to move.
func (x *index) routineShift(dk *DayKcal, cells []Cell, plates []Plate) map[int64]float64 {
	if dk.Target <= 0 || dk.shareTotal <= 0 {
		return nil
	}
	real := map[int64]float64{}
	for _, p := range plates {
		for _, c := range p.Components {
			if f, ok := x.food(c.FoodID); ok {
				real[p.SlotID] += f.Macros.Kcal * c.Multiplier()
			}
		}
	}
	// E is what the planned non-routine meals hold: the day target less the
	// unplanned shares and the routine meals' real kcal.
	e, planned, routine := dk.Target, 0.0, false
	for _, c := range cells {
		switch c.Mode {
		case availability.ModeNone:
			e -= dk.Target * dk.shares[c.SlotID] / dk.shareTotal
		case availability.ModeRoutine:
			if len(x.byCell[idOf(c.Key())]) == 0 {
				e -= dk.Target * dk.shares[c.SlotID] / dk.shareTotal
				continue
			}
			e -= real[c.SlotID]
			routine = true
		default:
			planned += dk.shares[c.SlotID]
		}
	}
	if !routine || planned <= 0 {
		return nil
	}
	e = math.Max(e, 0)
	out := map[int64]float64{}
	for _, c := range cells {
		if c.Mode == availability.ModeRoutine || c.Mode == availability.ModeNone {
			continue
		}
		out[c.SlotID] = e*dk.shares[c.SlotID]/planned - dk.Target*dk.shares[c.SlotID]/dk.shareTotal
	}
	return out
}

// writeDayBudgets is the Go-computed day budget table of the planner prompt
// (p17): per day with a meal to plan, the kcal target after light and hearty
// requests, its band, the safety floor, the kcal already fixed (routine and
// confirmed plates), the open meals and what each needs to reach the floor
// and the target, and the light cap or hearty minimum of marked meals. The
// model reads the budget instead of doing the arithmetic.
func writeDayBudgets(b *strings.Builder, x *index) {
	k := x.s.Profile.KcalTarget
	if k == nil || *k <= 0 {
		return
	}
	open := map[int][]string{}
	for _, c := range x.s.Cells {
		if c.Mode == availability.ModePlan && x.inTarget(c.Key()) && len(x.byCell[idOf(c.Key())]) == 0 {
			open[dayOf(c.Date)] = append(open[dayOf(c.Date)], slotName(x.s, c.SlotID))
		}
	}
	first := true
	for _, dk := range x.dayAccounts(x.days) {
		meals := open[dayOf(dk.Date)]
		if len(meals) == 0 && dk.Active() == dk.Meals {
			continue
		}
		if first {
			b.WriteString("\nDay budgets per person (computed; do not redo the arithmetic). target is after light and hearty requests, band is the S2 range, floor is H9 (hard), fixed is routine and confirmed kcal, open lists the meals to plan with the kcal each needs for the floor and for the target:\n")
			first = false
		}
		fixed := math.Round(dk.Kcal)
		fmt.Fprintf(b, "- %s: target %.0f (band %.0f-%.0f), floor %.0f, fixed %.0f", weekdayDate(dk.Date), dk.Adjusted,
			dk.Adjusted*x.pol.DayLow, dk.Adjusted*x.pol.DayHigh, dk.Floor(x.pol), fixed)
		if dk.Active() != dk.Meals {
			fmt.Fprintf(b, ", %d of %d meals planned", dk.Active(), dk.Meals)
		}
		if n := float64(len(meals)); n > 0 {
			fmt.Fprintf(b, ", open %s: each needs >=%.0f for the floor, ~%.0f for the target", strings.Join(meals, "+"),
				math.Max(0, (dk.Floor(x.pol)-fixed)/n), math.Max(0, (dk.Adjusted-fixed)/n))
		}
		for _, l := range x.s.Light {
			if l.Date != dk.Date.Format(time.DateOnly) || l.Scope != LightScopeMeal {
				continue
			}
			if l.Hearty() {
				fmt.Fprintf(b, ", %s hearty >=%.0f", l.Slot, HeartyMealShare*dk.mealShare(x.s.slotByName(l.Slot)))
			} else {
				fmt.Fprintf(b, ", %s light <=%.0f", l.Slot, dk.mealCap(x.s.slotByName(l.Slot)))
			}
		}
		b.WriteByte('\n')
	}
}

// kcalNote is the run-notes line of the proposed days that land below the
// S2 band ("" when none does). The gaps are offered to the user afterwards;
// the chooser is never asked to close them.
func kcalNote(s State, t Target, locale string) string {
	lang := noteLang(locale)
	var parts []string
	pol := PolicyOf(s.Profile)
	for _, d := range DayKcals(s, t) {
		if d.Complete && d.Proposed && !d.NutritionMissing && !s.lightDay(d.Date) && d.Kcal < d.Adjusted*pol.DayLow {
			parts = append(parts, fmt.Sprintf(noteTexts[lang].belowPart, noteDay(d.Date, lang), kcalNum(d.Gap, lang)))
		}
	}
	if len(parts) == 0 {
		return ""
	}
	return noteTexts[lang].belowTarget + strings.Join(parts, ", ")
}

// floorNote is the run-notes line of the days left below the safety floor
// (H9) after the repairs ("" when none is).
func floorNote(s State, t Target, locale string) string {
	lang := noteLang(locale)
	var parts []string
	for _, is := range newIndex(s, t).h9() {
		day, _ := time.Parse(time.DateOnly, is.Date)
		kcal, _ := is.Params["kcal"].(float64)
		floor, _ := is.Params["floor_kcal"].(float64)
		parts = append(parts, fmt.Sprintf(noteTexts[lang].floorP, noteDay(day, lang), kcalNum(kcal, lang), kcalNum(floor, lang)))
	}
	if len(parts) == 0 {
		return ""
	}
	return noteTexts[lang].floor + strings.Join(parts, ", ")
}

// daySlotShares are the expected shares of the slots of one day's cells as the
// state has them (an even weight of 1 when it has none) and their sum: a slot's
// part of the day is its weight over the sum (SB2, normalised over the day's
// cells).
func daySlotShares(s State, cells []Cell) (weights map[int64]float64, total float64) {
	weights = make(map[int64]float64, len(cells))
	for _, c := range cells {
		v, ok := s.SlotShare[c.SlotID]
		if !ok {
			v = 1
		}
		weights[c.SlotID] = v
		total += v
	}
	return weights, total
}

// slotByName is the id of the slot named name (lunch, dinner); 0 if none.
func (s State) slotByName(name string) int64 {
	for id := range s.SlotNames {
		if s.slotIs(id, name) {
			return id
		}
	}
	return 0
}
