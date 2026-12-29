package planning

import (
	"cmp"
	"fmt"
	"math"
	"regexp"
	"slices"
	"time"

	"github.com/jaltszeimer/plantry/backend/internal/domain/food"

	"github.com/jaltszeimer/plantry/backend/internal/domain/availability"
	"github.com/jaltszeimer/plantry/backend/internal/domain/diet"
	"github.com/jaltszeimer/plantry/backend/internal/domain/plate"
)

// The weekly meat budget and the fish meal (S7) as checklist items: Go
// computes the budget, lists the meat plates, and offers verified swaps of a
// meat main for a main with less meat (or a fish main). The planner's
// evaluate_plan and its repair feedback carry them (EvaluateWeek); the last
// guard before saving applies them (guardWeek).

const (
	// maxWeekOptions is how many swaps a week issue lists (one per plate).
	maxWeekOptions = 4
	// maxGuardSteps bounds the swaps the guard applies to one plan (a week has at most 14 main cells).
	maxGuardSteps = 14
	// maxGuardTries bounds the full re-evaluations the guard spends per plate.
	maxGuardTries = 6
)

// MeatBudget is the week's meat allowance per eater over the days being
// planned: the DGE limit prorated to them, less the meat on plates that stay.
type MeatBudget struct {
	Days    int
	LimitG  float64
	FixedG  float64
	BudgetG float64
}

// MeatBudgetOf computes the budget of s for the draft t replaces: the planned
// days are the window's days with a plan cell that are not away. False when
// the rule does not apply (a diet without meat, fewer than minDGEDays days).
func MeatBudgetOf(s State, t Target) (MeatBudget, bool) {
	if !meatAllowed(s) {
		return MeatBudget{}, false
	}
	m := Merge(s, t, Proposal{})
	x := newIndex(m, t)
	var days []time.Time
	seen := map[int]bool{}
	for _, c := range m.Cells {
		if d := dayOf(c.Date); c.Mode == availability.ModePlan && m.Window.Contains(c.Date) && !seen[d] {
			seen[d] = true
			days = append(days, c.Date)
		}
	}
	counted := map[int]bool{}
	for _, dk := range x.dayAccounts(days) {
		counted[dayOf(dk.Date)] = true
	}
	b := MeatBudget{Days: len(counted)}
	if b.Days < minDGEDays {
		return b, false
	}
	for _, p := range m.Plates {
		if counted[dayOf(p.Date)] && m.Window.Contains(p.Date) {
			b.FixedG += x.plateGroups(p).MeatG
		}
	}
	b.LimitG = DGEMeatMaxG * float64(b.Days) / weekDays
	b.BudgetG = math.Max(0, b.LimitG-b.FixedG)
	return b, true
}

// meatAllowed and fishAllowed: the household's diet type permits the food.
func meatAllowed(s State) bool {
	dt := diet.Class(s.Profile.DietType)
	return dt == "" || diet.Compatible(diet.Omnivore, dt)
}

func fishAllowed(s State) bool {
	dt := diet.Class(s.Profile.DietType)
	return dt == "" || diet.Compatible(diet.Pescetarian, dt)
}

// noFish matches an instruction that rules fish out (vegetarian, vegan, no
// fish): the guard then places no fish meal.
var noFish = regexp.MustCompile(`(?i)vegetar|vegan|fleischlos|meatless|(kein|ohne|no|without)\s+fisch|(no|without)\s+fish|fish.free`)

// plateGroups is the DGE food groups of a plate, per eater.
func (x *index) plateGroups(p Plate) FoodGroups {
	var g FoodGroups
	for _, c := range p.Components {
		if f, ok := x.s.Foods[c.FoodID]; ok {
			g = g.add(f.Groups.times(c.Multiplier()))
		}
	}
	return g
}

// weekCounted is the days (YYYY-MM-DD) the week ledger of ev counts.
func weekCounted(ev Evaluation) map[string]bool {
	withPlate := map[string]bool{}
	for _, p := range ev.Plates {
		withPlate[p.Date] = true
	}
	out := map[string]bool{}
	for _, d := range ev.Days {
		if d.Complete && withPlate[d.Date] && !d.NutritionMissing && d.Kcal > 0 && d.TargetKcal != nil && *d.TargetKcal > 0 {
			out[d.Date] = true
		}
	}
	return out
}

// weekPlates is the plates of the counted days with their meat grams, as
// the issue lists them.
func (x *index) weekPlates(counted map[string]bool) []map[string]any {
	var out []map[string]any
	for _, p := range x.s.Plates {
		if !counted[p.Date.Format(time.DateOnly)] || !x.s.Window.Contains(p.Date) {
			continue
		}
		g := x.plateGroups(p)
		if g.MeatG <= 0 {
			continue
		}
		main := ""
		if id := x.s.mainOf(p); id != 0 {
			main = foodName(x.s, id)
		}
		out = append(out, map[string]any{
			"date": p.Date.Format(time.DateOnly), "slot_id": p.SlotID, "slot": slotName(x.s, p.SlotID), "main": main,
			"meat_g": math.Round(g.MeatG), "fixed": p.Confirmed,
		})
	}
	slices.SortStableFunc(out, func(a, b map[string]any) int { return cmp.Compare(b["meat_g"].(float64), a["meat_g"].(float64)) })
	return out
}

// swapMode says what a swap is for.
type swapMode int

const (
	swapMeat     swapMode = iota // less meat on the plate's main
	swapFish                     // a fish main
	swapDistinct                 // any other main (a day's lunch and dinner must differ)
)

// weekSwap is one verified replacement of the main of the plate at index pi.
type weekSwap struct {
	pi, old   int
	c         altCand
	a         Alternative
	oldMeatG  float64 // the replaced main's meat per eater
	newMeatG  float64
	plateMeat float64
	// side and sideFood: with plate fit on, the plate's side component that
	// is re-picked for the new main and the new side (0: the sides stay).
	side     int
	sideFood int64
}

// sidePicker picks the side for main on the plate at cell c beside its
// other sides (the heuristic's pickSide, PLATE-5: a main swap re-picks the
// side); nil (plate fit off) leaves the sides as they are.
type sidePicker func(c plate.CellKey, main int64, others []int64) (int64, bool)

// sidePickerFor is the side picker of in's state over the proposal's
// sessions (their side rotation), nil when plate fit is off.
func sidePickerFor(in ChooseInput, prop Proposal) sidePicker {
	if !in.State.Settings.PlateFit {
		return nil
	}
	h := newPlanner(in)
	h.prop = cloneProposal(prop) // the day's other plates (sideToday)
	for _, ss := range prop.Sessions {
		h.used[ss.FoodID]++
		h.usedDish[h.s.dish(ss.FoodID)]++
	}
	return func(c plate.CellKey, main int64, others []int64) (int64, bool) {
		// A light meal keeps its side: a re-pick would only add to it.
		if h.s.lightMeal(c.Date, c.SlotID) {
			return 0, false
		}
		id, ok := h.pickSide(c, main, others, 0, "")
		if ok {
			h.used[id]++
			h.usedDish[h.s.dish(id)]++ // the rotation counts each re-pick
		}
		return id, ok
	}
}

// sideOf is the index of plate p's re-pickable side (a proposed side recipe
// beside the main at old) with the plate's other foods, -1 when none.
func (x *index) sideOf(p Plate, old int) (int, []int64) {
	si := -1
	var others []int64
	for i, c := range p.Components {
		if i == old {
			continue
		}
		if f := x.s.Foods[c.FoodID]; si < 0 && c.SessionKey != "" && f.Composed() && sideRole(f.Role) {
			si = i
			continue
		}
		others = append(others, c.FoodID)
	}
	return si, others
}

// withSide is s with plate pi's side si replaced by food for the plate
// alone, cooked at at (nil: fresh, as a main without a session); the old
// side's batch shrinks by the plate's portions.
func (s State) withSide(pi, si int, food int64, at *plate.CellKey) State {
	p := s.Plates[pi]
	oc := p.Components[si]
	n := p.Eaters * oc.Multiplier()
	next := s
	next.Plates = slices.Clone(s.Plates)
	next.Sessions = slices.Clone(s.Sessions)
	for k, ss := range next.Sessions {
		if ss.Key == oc.SessionKey {
			next.Sessions[k].Portions -= n
			next.Sessions[k].FrozenPortions = min(ss.FrozenPortions, max(next.Sessions[k].Portions, 0))
			if next.Sessions[k].Portions <= epsilon {
				next.Sessions = slices.Delete(next.Sessions, k, k+1)
			}
			break
		}
	}
	nc := Component{FoodID: food, Portions: oc.Portions, Proposed: true}
	if at != nil {
		next.Sessions = append(next.Sessions, Session{
			CookSession: plate.CookSession{FoodID: food, CookDate: at.Date, CookSlotID: at.SlotID, Portions: n},
			Key:         altSideKey,
		})
		nc.SessionKey = altSideKey
	}
	np := p
	np.Components = slices.Clone(p.Components)
	np.Components[si] = nc
	next.Plates[pi] = np
	return next
}

// altSideKey keys the re-picked side's session in a swap's trial state.
const altSideKey = "alt-side"

// swapPlates are the indices of the plates a swap may change, largest meat
// first (then date): draft plates of the counted days on a full-meal cell
// that hold a composed main. proposedOnly keeps the proposal's own plates.
func (x *index) swapPlates(counted map[string]bool, mode swapMode, proposedOnly bool) []int {
	var out []int
	for i, p := range x.s.Plates {
		if p.Confirmed || (proposedOnly && !p.Proposed()) || !x.s.Window.Contains(p.Date) || !counted[p.Date.Format(time.DateOnly)] ||
			x.routine(p.Cell()) || x.mealOf(p.SlotID) != mealFull || x.mainIndex(p) < 0 {
			continue
		}
		if mode == swapMeat && x.plateGroups(p).MeatG <= 0 {
			continue
		}
		out = append(out, i)
	}
	slices.SortStableFunc(out, func(a, b int) int {
		pa, pb := x.s.Plates[a], x.s.Plates[b]
		return cmp.Or(cmp.Compare(x.plateGroups(pb).MeatG, x.plateGroups(pa).MeatG), pa.Date.Compare(pb.Date), cmp.Compare(x.s.SlotOrder[pa.SlotID], x.s.SlotOrder[pb.SlotID]))
	})
	return out
}

// newDish reports whether food id is one of the week's new dishes (an
// untried explore recipe, a placed ready find among them): the week guard
// never swaps it out (FIND-3). The weekly meat and fish rules are soft and
// the household asked for the dish; the hard rules already held when the
// planner placed it.
func (x *index) newDish(id int64) bool {
	f, ok := x.s.Foods[id]
	return ok && f.Explore()
}

// mainIndex is the index of the plate's composed main component, -1 without.
func (x *index) mainIndex(p Plate) int {
	for i := range p.Components {
		if f, ok := x.s.Foods[p.Components[i].FoodID]; ok && f.Composed() && isMainComp(x.s, p, i) {
			return i
		}
	}
	return -1
}

// swapsFor lists the verified swaps for the plates pis (base is the
// evaluation of the state), plate by plate in the given order and, within a
// plate, best first. A swap replaces the plate's main by a main with less
// meat (swapMeat) or by a fish main (swapFish); it is verified by applying it
// to a copy and re-evaluating (tryAlt): no new hard issue and no new soft
// issue, the day stays in its band (or no farther from it than it was), the
// portion cap holds. skip are foods that may not be placed.
func (x *index) swapsFor(t Target, base Evaluation, pis []int, mode swapMode, skip map[int64]bool) []weekSwap {
	hard, soft := hardKeys(base.Issues), softKeys(base.Issues)
	cookedInWindow := map[int64]bool{}
	for _, ev := range x.cooks {
		if x.s.Window.Contains(ev.cell.Date) {
			cookedInWindow[ev.foodID] = true
		}
	}
	dayPct := map[string]float64{}
	for _, d := range base.Days {
		if d.TargetKcal != nil && *d.TargetKcal > 0 {
			dayPct[d.Date] = d.Kcal / *d.TargetKcal * 100
		}
	}
	var out []weekSwap
	for _, pi := range pis {
		p := x.s.Plates[pi]
		old := x.mainIndex(p)
		oc := p.Components[old]
		of := x.s.Foods[oc.FoodID]
		oldMeat := of.Groups.MeatG * oc.Multiplier()
		plateMeat := x.plateGroups(p).MeatG
		oldKcal := of.Macros.Kcal * oc.Multiplier()
		si, others := x.sideOf(p, old)
		picked := map[int64]int64{} // re-picked side per new main
		var found []weekSwap
		for _, c := range x.s.altCandidates(x, p, old, AltRequest{What: AltMain}) {
			// Cooking the other dish on another cell is a second dish for one cook: not a way
			// out of a repeated main.
			if skip[c.food.ID] || (c.session != nil && c.grow > 0) || (mode == swapDistinct && c.cookAt != nil) {
				continue
			}
			for _, comp := range portionVariants(c.comp, c.food, oldKcal) {
				c.comp = comp
				m := comp.Multiplier()
				newMeat := c.food.Groups.MeatG * m
				switch {
				case mode == swapMeat && newMeat >= oldMeat-1e-9:
					continue
				case mode == swapFish && c.food.Groups.FishG*m < minMealG:
					continue
				}
				try := func(s State) (Alternative, bool) {
					a, why, _ := s.tryAlt(t, pi, old, nil, c, base, hard, soft, len(x.occasions[dayOf(p.Date)]), cookedInWindow, false)
					return a, why == "" && len(a.NewIssues) == 0 && (!a.rank.addsCook || mode == swapDistinct) && x.dayHolds(a, dayPct[p.Date.Format(time.DateOnly)])
				}
				sw := weekSwap{pi: pi, old: old, c: c, oldMeatG: oldMeat, newMeatG: newMeat, plateMeat: plateMeat}
				var ok bool
				clash := false
				if x.repick != nil && si >= 0 && c.session == nil {
					clash, _ = x.s.sideFit(c.food.ID, others, x.s.Foods[p.Components[si].FoodID])
				}
				if !clash {
					sw.a, ok = try(x.s)
				}
				// PLATE-5: a side that clashes with the new main, or a plate the
				// old side leaves short, gets the side picked for the new main.
				if !ok && x.repick != nil && si >= 0 && c.session == nil {
					nf, seen := picked[c.food.ID]
					if !seen {
						nf, _ = x.repick(plate.CellKey{Date: p.Date, SlotID: p.SlotID}, c.food.ID, others)
						picked[c.food.ID] = nf
					}
					if nf != 0 && nf != p.Components[si].FoodID {
						if sw.a, ok = try(x.s.withSide(pi, si, nf, c.cookAt)); ok {
							sw.side, sw.sideFood = si, nf
						}
					}
				}
				if !ok {
					continue
				}
				found = append(found, sw)
			}
		}
		slices.SortStableFunc(found, func(a, b weekSwap) int {
			return cmp.Or(
				boolCmp(a.a.rank.addsCook, b.a.rank.addsCook),
				boolCmp(a.a.rank.weekCook, b.a.rank.weekCook),
				cmp.Compare(math.Round(a.newMeatG/50), math.Round(b.newMeatG/50)),
				cmp.Compare(math.Round(b.a.PlateProteinG/5), math.Round(a.a.PlateProteinG/5)),
				cmp.Compare(a.newMeatG, b.newMeatG),
				cmp.Compare(math.Abs(a.a.DayPct-100), math.Abs(b.a.DayPct-100)),
				cmp.Compare(a.a.rank.source, b.a.rank.source),
				// Of dishes alike in all of that the one eaten or planned longest ago.
				x.lastSeen(a.c.food.ID, p.Date).Compare(x.lastSeen(b.c.food.ID, p.Date)),
				cmp.Compare(a.c.food.ID, b.c.food.ID),
			)
		})
		// One swap per food and plate: the best of its portion variants and sources.
		listed := map[int64]bool{}
		found = slices.DeleteFunc(found, func(s weekSwap) bool {
			if listed[s.c.food.ID] {
				return true
			}
			listed[s.c.food.ID] = true
			return false
		})
		out = append(out, found...)
	}
	return out
}

// portionVariants are the portions a replacement main is tried at: the
// replaced main's, and the amount that keeps its kcal (a lighter dish needs
// more of it), within the portion cap.
func portionVariants(c Component, f FoodFacts, oldKcal float64) []Component {
	out := []Component{c}
	if f.Macros.Kcal <= 0 || oldKcal <= 0 || c.Portions == nil {
		return out
	}
	n := clamp(math.Round(oldKcal/f.Macros.Kcal/roundPortions)*roundPortions, optPortionMin, MaxDishPortions)
	if math.Abs(n-*c.Portions) < 1e-9 {
		return out
	}
	v := c
	v.Portions = &n
	return append(out, v)
}

// dayHolds reports whether the day after the swap is inside the policy band,
// or no farther from its target than before (pct of the target, 0: no target).
func (x *index) dayHolds(a Alternative, before float64) bool {
	if a.DayPct == 0 {
		return true
	}
	if a.DayPct >= x.pol.DayLow*100-1e-9 && a.DayPct <= x.pol.DayHigh*100+1e-9 {
		return true
	}
	return math.Abs(a.DayPct-100) <= math.Abs(before-100)+1e-9
}

// weekOptions are the issue options of the week's meat (swapMeat) or fish
// meal (swapFish): the best swap of each of up to maxWeekOptions plates.
func (x *index) weekOptions(ev Evaluation, t Target, mode swapMode) []Option {
	counted := weekCounted(ev)
	var opts []Option
	for _, pi := range x.swapPlates(counted, mode, x.merged) {
		swaps := x.swapsFor(t, ev, []int{pi}, mode, nil)
		if len(swaps) == 0 {
			continue
		}
		opts = append(opts, x.swapOption(swaps[0]))
		if len(opts) == maxWeekOptions {
			break
		}
	}
	if opts == nil {
		opts = []Option{}
	}
	return opts
}

// cellLabel is "Tuesday dinner".
func (x *index) cellLabel(p Plate) string {
	return p.Date.Weekday().String() + " " + slotName(x.s, p.SlotID)
}

// swapOption writes a swap as an issue option. A persisted plate gets the
// apply_changes ops; a proposed one (no id yet) an explicit replace op that
// names the cell, the recipe, its portions and where it cooks.
func (x *index) swapOption(sw weekSwap) Option {
	p := x.s.Plates[sw.pi]
	o := x.altOption(sw.a, p, 0)
	o.KcalDelta = 0
	if p.Proposed() {
		o.PlateID = nil
		op := OptionOp{Op: "replace", Date: o.Date, SlotID: o.SlotID, FoodID: sw.c.food.ID, Portions: sw.c.comp.Portions, SessionID: sw.a.SessionID, CookAt: sw.a.CookAt}
		o.Op, o.Ops = op, nil
	}
	o.Portions = sw.c.comp.Portions
	o.MeatSavedG = math.Round(sw.oldMeatG - sw.newMeatG)
	of := x.s.Foods[x.s.Plates[sw.pi].Components[sw.old].FoodID]
	how := "cook it fresh on that cell"
	switch {
	case sw.a.SessionID != nil:
		how = "eat it from the batch already cooked"
	case sw.a.CookAt != nil:
		how = fmt.Sprintf("cook it on %s %s", weekdayDate(dateOf(sw.a.CookAt.Date)), slotName(x.s, sw.a.CookAt.SlotID))
	}
	what := fmt.Sprintf("%.0f g meat", sw.newMeatG)
	if g := sw.c.food.Groups.FishG * sw.c.comp.Multiplier(); g >= minMealG {
		what = fmt.Sprintf("%.0f g fish, %s", g, what)
	}
	o.Why = fmt.Sprintf("%s: replace %s (%.0f g meat) by %s (%s, %s portions; %s); day %.0f kcal (%.0f%% of its target), no hard rule broken",
		x.cellLabel(p), food.Quote(of.Name), sw.oldMeatG, food.Quote(sw.c.food.Name), what, num(*sw.c.comp.Portions), how, sw.a.DayKcal, sw.a.DayPct)
	return o
}

func dateOf(s string) time.Time {
	d, _ := time.Parse(time.DateOnly, s)
	return d
}

// weekOptionsFor gives the week's meat and fish issues of ev their swap
// options or, when none is verified, no_fix_found and its reason. It runs once
// ev holds every issue, so the swaps are judged against all of them.
func (x *index) weekOptionsFor(ev *Evaluation, t Target) {
	for i := range ev.Issues {
		switch ev.Issues[i].Code {
		case CodeWeekMeatAboveDGE:
			ev.Issues[i].Params["plates"] = x.weekPlates(weekCounted(*ev))
			x.weekFix(*ev, t, &ev.Issues[i], swapMeat)
		case CodeWeekFishBelowDGE:
			x.weekFix(*ev, t, &ev.Issues[i], swapFish)
		}
	}
}

func (x *index) weekFix(ev Evaluation, t Target, is *Issue, mode swapMode) {
	opts := x.weekOptions(ev, t, mode)
	if len(opts) > 0 {
		is.Options = recommendFirst(opts)
		return
	}
	is.NoFixFound = true
	if mode == swapMeat {
		is.NoFixReason = "no main with less meat fits any plate of the week without breaking a hard rule or leaving its day's energy band; leave the meat as it is or ask the user"
		return
	}
	is.NoFixReason = "no fish main fits any plate of the week (a cell where a fresh cook fits, the day's energy band, the hard rules); leave it or ask the user"
}

// guardWeek is the last guard before a generated plan is saved (as capPortions
// is for the portion cap): while the week holds more meat than its budget it
// swaps the main of the plate with the most meat for a verified main with less
// meat (largest meat plate first), then places one fish meal when the week has
// none and a verified placement exists. Each swap is applied to the proposal
// and the whole plan re-evaluated: it is kept only when it adds no hard or
// soft issue, lowers the week's meat (or adds the fish meal) and keeps the
// weekly protein at its target or no lower than it was. Only the
// proposal's own plates change, and never a new dish (newDish). skip are
// foods the target may not hold. repick (plate fit on) re-picks the side of a
// swapped main (PLATE-5). One plain-words note per change.
func guardWeek(base State, t Target, in Proposal, skip map[int64]bool, instruction string, repick sidePicker) (Proposal, []string) {
	out := in
	var notes []string
	step := func(mode swapMode) bool {
		merged := Merge(base, t, out)
		ev := evaluateLean(merged, t) // the guard reads codes and figures, never options
		w := ev.Week
		if w == nil || w.Days < minDGEDays {
			return false
		}
		x := newIndex(merged, t)
		x.repick = repick
		hard, soft := hardKeys(ev.Issues), softKeys(ev.Issues)
		if next, note, ok := x.swapBatch(base, t, out, ev, hard, soft, mode, skip); ok {
			out = next
			notes = append(notes, note)
			return true
		}
		for _, pi := range x.swapPlates(weekCounted(ev), mode, true) {
			if p := x.s.Plates[pi]; x.newDish(p.Components[x.mainIndex(p)].FoodID) {
				continue
			}
			tries := 0
			for _, sw := range x.swapsFor(t, ev, []int{pi}, mode, skip) {
				if tries++; tries > maxGuardTries {
					break
				}
				next, ok := applySwap(out, merged, sw)
				if !ok {
					continue
				}
				after := evaluateLean(Merge(base, t, next), t)
				if !guardKeeps(ev, after, hard, soft, mode) {
					continue
				}
				out = next
				notes = append(notes, x.swapNote(sw, ev, after, mode))
				return true
			}
		}
		return false
	}
	budget := func() bool {
		ev := evaluateLean(Merge(base, t, out), t)
		return ev.Week != nil && ev.Week.Days >= minDGEDays && meatAllowed(base) && ev.Week.MeatG > DGEMeatMaxG*float64(ev.Week.Days)/weekDays+1e-9
	}
	for i := 0; i < maxGuardSteps && budget(); i++ {
		if !step(swapMeat) {
			break
		}
	}
	if ev := evaluateLean(Merge(base, t, out), t); fishAllowed(base) && !noFish.MatchString(instruction) && ev.Week != nil && ev.Week.Days >= minDGEDays && ev.Week.FishMeals == 0 {
		step(swapFish)
	}
	return out, notes
}

// swapBatch replaces a whole proposed batch: every plate that eats session S
// as its main gets the new dish, which S now cooks on the same cell, so the
// same meals stay fed and no cooking day or time is added. Candidates with the
// least meat (swapMeat) or a fish main (swapFish) are tried in order; the first
// whose whole plan passes guardKeeps wins. Batches that feed one plate are the
// plate swap's.
func (x *index) swapBatch(base State, t Target, in Proposal, before Evaluation, hard, soft map[string]bool, mode swapMode, skip map[int64]bool) (Proposal, string, bool) {
	type use struct{ pi, ci int }
	type batch struct {
		si   int
		uses []use
		meat float64
	}
	var batches []batch
	for si, ss := range in.Sessions {
		of := x.s.Foods[ss.FoodID]
		if (mode == swapMeat && of.Groups.MeatG <= 0) || x.newDish(ss.FoodID) {
			continue
		}
		b := batch{si: si}
		ok := true
		for pi, pl := range in.Plates {
			for ci, c := range pl.Components {
				if c.SessionKey != ss.Key {
					continue
				}
				mi := slices.IndexFunc(x.s.Plates, func(p Plate) bool { return p.ID == -int64(pi+1) })
				if pl.PlateID != 0 || mi < 0 || x.mainIndex(x.s.Plates[mi]) != ci || x.mealOf(pl.SlotID) != mealFull {
					ok = false
				}
				b.uses = append(b.uses, use{pi, ci})
				b.meat += of.Groups.MeatG * c.Portions
			}
		}
		if ok && len(b.uses) >= 2 {
			batches = append(batches, b)
		}
	}
	slices.SortStableFunc(batches, func(a, b batch) int { return cmp.Compare(b.meat, a.meat) })
	for _, b := range batches {
		ss := in.Sessions[b.si]
		of := x.s.Foods[ss.FoodID]
		var cands []FoodFacts
		for _, f := range x.cookCands(ss.FoodID, plate.CellKey{Date: ss.CookDate, SlotID: ss.CookSlotID}, skip) {
			if !isMain(f.Role, mealFull) {
				continue
			}
			switch {
			case mode == swapMeat && f.Groups.MeatG >= of.Groups.MeatG-1e-9:
				continue
			case mode == swapFish && f.Groups.FishG < minMealG:
				continue
			}
			cands = append(cands, f)
		}
		slices.SortStableFunc(cands, func(a, c FoodFacts) int {
			return cmp.Or(cmp.Compare(a.Groups.MeatG, c.Groups.MeatG), cmp.Compare(math.Abs(a.Macros.Kcal-of.Macros.Kcal), math.Abs(c.Macros.Kcal-of.Macros.Kcal)), x.lastSeen(a.ID, ss.CookDate).Compare(x.lastSeen(c.ID, ss.CookDate)), cmp.Compare(a.ID, c.ID))
		})
		sk, others := x.batchSide(in, b.uses[0].pi, b.uses[0].ci)
		for tries, f := range cands {
			if tries >= maxGuardTries*3 {
				break
			}
			next := cloneProposal(in)
			next.Sessions[b.si].FoodID = f.ID
			for _, u := range b.uses {
				c := &next.Plates[u.pi].Components[u.ci]
				p := clamp(math.Round(of.Macros.Kcal*c.Portions/f.Macros.Kcal/roundPortions)*roundPortions, optPortionMin, MaxDishPortions)
				next.Sessions[b.si].Portions += next.Plates[u.pi].eaters(x.s) * (p - c.Portions)
				c.FoodID, c.Portions = f.ID, p
			}
			kept, clash := false, false
			if x.repick != nil && sk >= 0 {
				clash, _ = x.s.sideFit(f.ID, others, x.s.Foods[in.Sessions[sk].FoodID])
			}
			if !clash {
				kept = guardKeeps(before, evaluateLean(Merge(base, t, next), t), hard, soft, mode)
			}
			// PLATE-5: the batch's side is re-picked for the new main when it
			// clashes or leaves the plates short.
			if !kept && x.repick != nil && sk >= 0 {
				old := in.Sessions[sk]
				if nf, ok := x.repick(plate.CellKey{Date: old.CookDate, SlotID: old.CookSlotID}, f.ID, others); ok && nf != old.FoodID && !batchHolds(next, old.Key, nf) {
					next.Sessions[sk].FoodID = nf
					for pi := range next.Plates {
						for ci, c := range next.Plates[pi].Components {
							if c.SessionKey == old.Key {
								next.Plates[pi].Components[ci].FoodID = nf
							}
						}
					}
					kept = guardKeeps(before, evaluateLean(Merge(base, t, next), t), hard, soft, mode)
				}
			}
			if !kept {
				continue
			}
			what := "less meat"
			if mode == swapFish {
				what = "a fish meal"
			}
			return next, fmt.Sprintf("Weekly %s: the batch of %s (%d meals, cooked %s) replaced by %s on the same cook cell for %s.",
				map[swapMode]string{swapMeat: "meat", swapFish: "fish"}[mode], of.Name, len(b.uses), weekdayDate(ss.CookDate), f.Name, what), true
		}
	}
	return in, "", false
}

// batchHolds reports whether a plate eating from session key already holds
// food: re-picking the batch's side to it would double it on that plate.
func batchHolds(p Proposal, key string, food int64) bool {
	return slices.ContainsFunc(p.Plates, func(pl ProposedPlate) bool {
		return slices.ContainsFunc(pl.Components, func(c ProposedComponent) bool { return c.SessionKey == key }) &&
			slices.ContainsFunc(pl.Components, func(c ProposedComponent) bool { return c.FoodID == food && c.SessionKey != key })
	})
}

// batchSide is the index of the proposed side session beside the main at
// (pi, ci) when it feeds only plates of that main's batch, with the plate's
// other foods; -1 without a re-picker or such a side.
func (x *index) batchSide(in Proposal, pi, ci int) (int, []int64) {
	if x.repick == nil {
		return -1, nil
	}
	mainKey := in.Plates[pi].Components[ci].SessionKey
	for _, c := range in.Plates[pi].Components {
		si := slices.IndexFunc(in.Sessions, func(s ProposedSession) bool { return s.Key == c.SessionKey })
		if c.SessionKey == "" || c.SessionKey == mainKey || si < 0 {
			continue
		}
		if f := x.s.Foods[c.FoodID]; !f.Composed() || !sideRole(f.Role) {
			continue
		}
		for _, pl := range in.Plates {
			eats := func(k string) bool {
				return slices.ContainsFunc(pl.Components, func(c ProposedComponent) bool { return c.SessionKey == k })
			}
			if eats(c.SessionKey) && !eats(mainKey) {
				return -1, nil
			}
		}
		var others []int64
		for _, o := range in.Plates[pi].Components {
			if o.SessionKey != mainKey && o.SessionKey != c.SessionKey {
				others = append(others, o.FoodID)
			}
		}
		return si, others
	}
	return -1, nil
}

// guardKeeps reports whether the plan after a swap is better: no new hard or
// soft issue, less meat (or a fish meal), weekly protein not pushed under its
// target.
func guardKeeps(before, after Evaluation, hard, soft map[string]bool, mode swapMode) bool {
	for _, is := range after.Issues {
		switch is.Severity {
		case SeverityViolation:
			if !hard[issueID(is)] {
				return false
			}
		case SeveritySoft:
			if !soft[softKey(is)] {
				return false
			}
		}
	}
	b, a := before.Week, after.Week
	if a == nil || b == nil || cookDays(after) > cookDays(before) || !after.keepsBatches(before) {
		return false
	}
	// A small library relaxes the variety rule to a warning: the count of
	// dishes that repeat the weeks before still must not grow.
	if varietyRepeats(after) > varietyRepeats(before) {
		return false
	}
	// The planner works towards the whole protein target, not the least the
	// checker accepts (Policy.WeekProteinMin): a swap never takes the week
	// under its target, or further under it.
	if a.TargetProteinG > 0 && a.ProteinPct < math.Min(b.ProteinPct, 100)-1e-9 {
		return false
	}
	if mode == swapFish {
		return a.FishMeals > b.FishMeals
	}
	// Less meat is not worth a fish week: a swap never takes the fish
	// meals past the DGE limit (one already past it never grows).
	if a.FishMeals > b.FishMeals && a.FishMeals > DGEFishMaxMeals {
		return false
	}
	return a.MeatG < b.MeatG-1e-9
}

// applySwap writes sw into the proposal: the replaced main's component
// becomes the new recipe at its portions (fresh, from a batch, or cooked on
// its own new session), and the proposed session the old main ate from
// shrinks by what the plate no longer eats (or goes when nothing is left).
func applySwap(in Proposal, merged State, sw weekSwap) (Proposal, bool) {
	p := merged.Plates[sw.pi]
	i := int(-p.ID) - 1
	if i < 0 || i >= len(in.Plates) || in.Plates[i].PlateID != 0 || sw.old >= len(in.Plates[i].Components) {
		return in, false
	}
	out := in
	out.Plates = slices.Clone(in.Plates)
	out.Sessions = slices.Clone(in.Sessions)
	pl := out.Plates[i]
	pl.Components = slices.Clone(pl.Components)
	oc := pl.Components[sw.old]
	nc := ProposedComponent{FoodID: sw.c.food.ID}
	if sw.c.comp.Portions != nil {
		nc.Portions = *sw.c.comp.Portions
	}
	if sw.c.comp.Grams != nil {
		// A leaf (batch variation's fresh side) is placed by weight.
		nc.Grams = *sw.c.comp.Grams
	}
	switch {
	case sw.c.cookAt != nil:
		key := fmt.Sprintf("swap-%d", len(out.Sessions)+1)
		for slices.ContainsFunc(out.Sessions, func(s ProposedSession) bool { return s.Key == key }) {
			key += "x"
		}
		out.Sessions = append(out.Sessions, ProposedSession{
			Key: key, FoodID: sw.c.food.ID, CookDate: sw.c.cookAt.Date, CookSlotID: sw.c.cookAt.SlotID,
			Portions: nc.Portions * p.Eaters, Reason: "cooked for the swapped main",
		})
		nc.SessionKey = key
	case sw.c.session != nil:
		nc.SessionID = sw.c.session.ID
	}
	if oc.SessionKey != "" {
		for k, ss := range out.Sessions {
			if ss.Key != oc.SessionKey {
				continue
			}
			out.Sessions[k].Portions = ss.Portions - p.Eaters*oc.Portions
			out.Sessions[k].FrozenPortions = min(ss.FrozenPortions, max(out.Sessions[k].Portions, 0))
			if out.Sessions[k].Portions <= epsilon {
				out.Sessions = slices.Delete(out.Sessions, k, k+1)
			}
			break
		}
	}
	pl.Components[sw.old] = nc
	if sw.sideFood != 0 {
		// The re-picked side is cooked with the new main for this plate.
		sc := pl.Components[sw.side]
		key := ""
		if sw.c.cookAt != nil {
			key = fmt.Sprintf("swap-%d", len(out.Sessions)+1)
			for slices.ContainsFunc(out.Sessions, func(s ProposedSession) bool { return s.Key == key }) {
				key += "x"
			}
			out.Sessions = append(out.Sessions, ProposedSession{
				Key: key, FoodID: sw.sideFood, CookDate: sw.c.cookAt.Date, CookSlotID: sw.c.cookAt.SlotID,
				Portions: sc.Portions * p.Eaters, Reason: "cooked as the side of the swapped main",
			})
		}
		for k, ss := range out.Sessions {
			if ss.Key != sc.SessionKey {
				continue
			}
			out.Sessions[k].Portions = ss.Portions - p.Eaters*sc.Portions
			out.Sessions[k].FrozenPortions = min(ss.FrozenPortions, max(out.Sessions[k].Portions, 0))
			if out.Sessions[k].Portions <= epsilon {
				out.Sessions = slices.Delete(out.Sessions, k, k+1)
			}
			break
		}
		pl.Components[sw.side] = ProposedComponent{FoodID: sw.sideFood, Portions: sc.Portions, SessionKey: key}
	}
	out.Plates[i] = pl
	return reanchorOrphans(in, out, merged.SlotOrder), true
}

// reanchorOrphans moves the cook of every proposed session that the swap left
// without a plate on its cook cell to the earliest plate that still eats it,
// like R1 does for saved batches: a batch cooked on a cell where nothing eats
// it fresh would show its leftovers with no cooking day. A session that was
// cooked ahead before the swap (no plate on its cook cell in in) stays.
func reanchorOrphans(in, out Proposal, order plate.SlotOrder) Proposal {
	fed := func(p Proposal, ss ProposedSession) (at bool, first *ProposedPlate) {
		for i, pl := range p.Plates {
			if !slices.ContainsFunc(pl.Components, func(c ProposedComponent) bool { return c.SessionKey == ss.Key }) {
				continue
			}
			if pl.Date.Equal(ss.CookDate) && pl.SlotID == ss.CookSlotID {
				return true, nil
			}
			if first == nil || plate.Before(plate.CellKey{Date: pl.Date, SlotID: pl.SlotID}, plate.CellKey{Date: first.Date, SlotID: first.SlotID}, order) {
				first = &p.Plates[i]
			}
		}
		return false, first
	}
	for k, ss := range out.Sessions {
		if at, _ := fed(out, ss); at {
			continue
		}
		wasAt := false
		for _, old := range in.Sessions {
			if old.Key == ss.Key {
				wasAt, _ = fed(in, old)
			}
		}
		if !wasAt {
			continue
		}
		if _, first := fed(out, ss); first != nil {
			out.Sessions[k].CookDate, out.Sessions[k].CookSlotID = first.Date, first.SlotID
		}
	}
	return out
}

// swapNote is the run note of one guard swap.
func (x *index) swapNote(sw weekSwap, before, after Evaluation, mode swapMode) string {
	p := x.s.Plates[sw.pi]
	old := x.s.Foods[p.Components[sw.old].FoodID].Name
	if mode == swapFish {
		return fmt.Sprintf("Weekly fish: %s: %s replaced by %s so the week holds a fish meal (the weekly food rules ask for one).", x.cellLabel(p), food.Quote(old), food.Quote(sw.c.food.Name))
	}
	return fmt.Sprintf("Weekly meat: %s: %s replaced by %s to bring the week's meat from %.0f g toward its limit of %.0f g (now %.0f g).",
		x.cellLabel(p), food.Quote(old), food.Quote(sw.c.food.Name), before.Week.MeatG, DGEMeatMaxG*float64(before.Week.Days)/weekDays, after.Week.MeatG)
}
