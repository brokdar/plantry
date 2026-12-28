package planning

import (
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/jaltszeimer/plantry/backend/internal/domain/diet"
	"github.com/jaltszeimer/plantry/backend/internal/domain/food"
	"github.com/jaltszeimer/plantry/backend/internal/domain/plate"
)

// The week fit: the passes before it fill the week cell by cell and day by
// day, so nothing has yet asked whether the week as a whole is inside the
// nutrition policy. fitWeek does, on a finished plan of a window generate, and
// changes it step by step until it is (or nothing verified is left).

const (
	// maxFitSteps bounds the changes the pass keeps in one plan.
	maxFitSteps = 40
	// maxFitTrials bounds the full re-evaluations it spends on one plan.
	maxFitTrials = 2500
	// fitShare is the share of the week's miss a change must close to be
	// taken before a more disruptive kind is looked at.
	fitShare = 0.1
)

// weekMiss is how far a week is outside the nutrition policy, in percent
// points, by the policy's own priority: the week's kcal outside its band, the
// days' kcal outside theirs, the week's protein under its target, the days'
// protein under theirs, the fat and carb shares outside their ranges. Day
// figures are averaged over the counted days. All zero: the week is inside
// every band.
type weekMiss [6]float64

func (m weekMiss) total() float64 { return m[0] + m[1] + m[2] + m[3] + m[4] + m[5] }

// missOf reads the miss of ev from its week ledger and days; false while the
// week is not judged.
func missOf(ev Evaluation, pol Policy) (weekMiss, bool) {
	w := ev.Week
	if w == nil || w.Days < MinWeekDays {
		return weekMiss{}, false
	}
	outside := func(v, lo, hi float64) float64 { return math.Max(0, math.Max(lo-v, v-hi)) }
	var m weekMiss
	m[0] = outside(w.Pct, pol.WeekLow*100, pol.WeekHigh*100)
	if w.TargetProteinG > 0 {
		// The fit works towards the whole target: the least the checker
		// accepts (Policy.WeekProteinMin) is a tolerance, not the aim.
		m[2] = math.Max(0, 100-w.ProteinPct)
	}
	m[4], m[5] = outside(w.FatPct, pol.FatLow, pol.FatHigh), outside(w.CarbsPct, pol.CarbsLow, pol.CarbsHigh)
	counted := weekCounted(ev)
	for _, d := range ev.Days {
		if !counted[d.Date] {
			continue
		}
		m[1] += outside(d.Kcal / *d.TargetKcal * 100, pol.DayLow*100, pol.DayHigh*100) / float64(w.Days)
		if d.ProteinTargetG > 0 {
			m[3] += math.Max(0, ProteinDayMin*100-d.ProteinG/d.ProteinTargetG*100) / float64(w.Days)
		}
	}
	return m, true
}

// fitMove is one candidate change: the proposal after it and what it did.
type fitMove struct {
	prop Proposal
	what string
	// day is the day a portion step or a taken-off food is on.
	day time.Time
	// room is the refused key of a protein change's room-making part.
	room string
}

// fitWeek brings a generated week toward the nutrition policy. Each step lists
// the changes kind by kind, least disruptive first (portions, then a portion
// exchange inside a day, then room made for a protein food, then taking a side
// or add-on off, then another dish on the same cooking time), applies each to
// a copy, re-evaluates the whole plan and keeps the one that leaves the week
// closest to its goals (fitKeeps). It stops when the week is inside every
// band, when no change is verified, or at its bounds. Only the proposal's own
// plates change, and never a new dish (newDish). One plain-words note per
// change.
func fitWeek(in ChooseInput, prop Proposal) (Proposal, []string) {
	base, t := in.State, in.Target
	if k := base.Profile.KcalTarget; k == nil || *k <= 0 || len(prop.Plates) == 0 {
		return prop, nil
	}
	pol := PolicyOf(base.Profile)
	skip := idSet(append(slices.Clone(in.Exclude), in.Avoid...))
	out := prop
	ev := evaluateLean(Merge(base, t, out), t)
	var notes []string
	// left is the budget of evaluations: every change judged takes one, and so
	// does every evaluation a protein change needs to find its food.
	left, small := maxFitTrials, false
	// refused are the changes a step judged and fitKeeps refused, by what they
	// do: they are judged again only once no other change is left (retry), so
	// the trials go to changes not judged yet and not to the same refusals at
	// every step.
	refused, retry := map[string]bool{}, false
	for range maxFitSteps {
		miss, ok := missOf(ev, pol)
		if !ok || miss.total() < 1e-9 {
			break
		}
		x := newIndex(Merge(base, t, out), t)
		// The least disruptive kind of change that closes a fair share of the
		// miss wins; when none does, the change that closes the most.
		type pick struct {
			mv   fitMove
			ev   Evaluation
			miss weekMiss
		}
		var best *pick
		fair := false
		protein := func(p Proposal) []fitMove {
			if miss[2]+miss[3] < 1e-9 {
				return nil
			}
			short := map[string]bool{}
			for _, d := range ev.Days {
				short[d.Date] = d.ProteinTargetG > 0 && d.ProteinG < d.ProteinTargetG
			}
			return x.proteinMoves(in, p, short, refused, retry, &left)
		}
		dishes := func(p Proposal) []fitMove {
			if small && best != nil {
				return nil
			}
			return x.dishMoves(p, skip)
		}
		for _, list := range []func(Proposal) []fitMove{x.portionMoves, x.exchangeMoves, protein, x.dropMoves, dishes} {
			if left == 0 {
				break
			}
			var top *pick
			same := map[string]int{}
			for _, mv := range list(out) {
				same[mv.what]++
				key := fmt.Sprintf("%s #%d", mv.what, same[mv.what])
				if left == 0 {
					break
				}
				if refused[key] && !retry {
					continue
				}
				left--
				after := evaluateLean(Merge(base, t, mv.prop), t)
				m, ok := fitKeeps(ev, after, pol)
				refused[key] = !ok
				if mv.room != "" {
					refused[mv.room] = !ok
				}
				if ok && (top == nil || m.total() < top.miss.total()-1e-9) {
					top = &pick{mv, after, m}
				}
			}
			if top == nil {
				continue
			}
			fair = miss.total()-top.miss.total() >= fitShare*miss.total()
			if fair {
				best = top
				break
			}
			if best == nil || top.miss.total() < best.miss.total()-1e-9 {
				best = top
			}
		}
		if best == nil {
			if retry || left == 0 {
				break
			}
			retry = true
			continue
		}
		retry = false
		// No kind had a fair share to give: from here on another dish (the
		// most trials by far) is looked at only when no other kind gains.
		small = small || !fair
		bestEv, bestMiss := best.ev, best.miss
		notes = append(notes, "Week goals: "+best.mv.what+": "+fitWhy(miss, bestMiss, ev, bestEv)+".")
		out, ev = best.mv.prop, bestEv
	}
	return out, notes
}

// fitKeeps reports whether the plan after a change is better, with its miss:
// the week is closer to its goals as a whole, the highest-ranked figure that
// moved got better (carbs are never bought with kcal or protein), and nothing
// else got worse: no new hard or soft issue, no dish further past its cap, no
// more repeats of the weeks before, no more meat or fish past the weekly food rules, no cooking time added to any
// day, no day lost to missing nutrition data.
func fitKeeps(before, after Evaluation, pol Policy) (weekMiss, bool) {
	mb, _ := missOf(before, pol)
	ma, ok := missOf(after, pol)
	if !ok || !after.keepsBatches(before) || after.Week.Days < before.Week.Days || ma.total() >= mb.total()-1e-9 {
		return ma, false
	}
	// Fat and carbs rank together, last.
	rb, ra := [5]float64{mb[0], mb[1], mb[2], mb[3], mb[4] + mb[5]}, [5]float64{ma[0], ma[1], ma[2], ma[3], ma[4] + ma[5]}
	for i := range ra {
		if d := ra[i] - rb[i]; math.Abs(d) > 1e-6 {
			if d > 0 {
				return ma, false
			}
			break
		}
	}
	// Only the calories may cost a goal that was met.
	for i := 2; i < len(ma); i++ {
		if mb[i] < 1e-9 && ma[i] > 1e-9 && ma[0]+ma[1] > mb[0]+mb[1]-1e-9 {
			return ma, false
		}
	}
	hard, soft := hardKeys(before.Issues), softIssues(before.Issues)
	for _, is := range after.Issues {
		switch is.Severity {
		case SeverityViolation:
			if !hard[issueID(is)] {
				return ma, false
			}
		case SeveritySoft:
			if fitScored(is) {
				continue
			}
			was, had := soft[softKey(is)]
			if !had || (is.Code == CodeDishRepeats && anyF(is.Params["meals"]) > anyF(was.Params["meals"])) {
				return ma, false
			}
		}
	}
	// A small library relaxes the variety rule to a warning: the count of
	// dishes that repeat the weeks before still must not grow.
	if varietyRepeats(after) > varietyRepeats(before) {
		return ma, false
	}
	b, a := before.Week, after.Week
	if a.MeatG > b.MeatG+1e-9 && a.MeatG > DGEMeatMaxG*float64(a.Days)/weekDays {
		return ma, false
	}
	if a.FishMeals > b.FishMeals && a.FishMeals > DGEFishMaxMeals {
		return ma, false
	}
	cooks := map[string]int{}
	for _, d := range before.Days {
		cooks[d.Date] = d.CookOccasions
	}
	for _, d := range after.Days {
		if d.CookOccasions > cooks[d.Date] {
			return ma, false
		}
	}
	return ma, true
}

// fitScored reports whether a soft issue is one of the figures the miss is
// built from (day and week kcal, protein, the fat and carb shares): the score
// judges those, so a change may open one while the week as a whole gains.
func fitScored(is Issue) bool {
	switch is.Rule {
	case "S2", "S3", "S4", "S5":
		return true
	}
	return false
}

// fitWhy says what a kept change did to the week, by the figure it moved most.
func fitWhy(mb, ma weekMiss, before, after Evaluation) string {
	top := 0
	for i := range mb {
		if mb[i]-ma[i] > mb[top]-ma[top] {
			top = i
		}
	}
	b, a := before.Week, after.Week
	switch top {
	case 0:
		return fmt.Sprintf("the week's energy goes from %.0f %% to %.0f %% of its target", b.Pct, a.Pct)
	case 1:
		return "a day comes closer to its energy range"
	case 2:
		return fmt.Sprintf("the week's protein goes from %.0f g to %.0f g a day (target %.0f g)", b.AvgProteinG, a.AvgProteinG, a.TargetProteinG)
	case 3:
		return "a day comes closer to its protein target"
	}
	return fmt.Sprintf("the week's fat and carbs go from %.1f %% and %.1f %% of the energy to %.1f %% and %.1f %%", b.FatPct, b.CarbsPct, a.FatPct, a.CarbsPct)
}

// fitPlate reports whether the pass may change proposal plate p: a plate the
// run created, in the window, not on a routine cell.
func (x *index) fitPlate(p ProposedPlate) bool {
	return p.PlateID == 0 && x.s.Window.Contains(p.Date) && !x.routine(plate.CellKey{Date: p.Date, SlotID: p.SlotID})
}

func (x *index) propLabel(p ProposedPlate) string {
	return p.Date.Weekday().String() + " " + slotName(x.s, p.SlotID)
}

// portionStep sets the portions of recipe component ci of proposal plate pi
// to n (its batch follows, so H3 holds).
type portionStep struct {
	pi, ci int
	n      float64
}

// portionSteps are a quarter portion more or less of every recipe on the
// proposal's plates, within the portion limits fitDay uses. A new dish of the
// week keeps its portions, here and in every other kind of change.
func (x *index) portionSteps(in Proposal) []portionStep {
	var out []portionStep
	for pi, p := range in.Plates {
		if !x.fitPlate(p) {
			continue
		}
		for ci, c := range p.Components {
			f, ok := x.s.Foods[c.FoodID]
			if !ok || !f.Composed() || f.Macros.Kcal <= 0 || c.SessionID != 0 || c.Portions <= 0 || x.newDish(f.ID) {
				continue
			}
			floor := wayPortionShared
			if c.SessionKey == "" {
				floor = wayPortionMin
			}
			for _, n := range []float64{c.Portions - roundPortions, c.Portions + roundPortions} {
				// A meal asked to be light never grows.
				if n >= floor-epsilon && n <= MaxDishPortions+epsilon && (n < c.Portions || !x.s.lightMeal(p.Date, p.SlotID)) {
					out = append(out, portionStep{pi, ci, n})
				}
			}
		}
	}
	return out
}

// withPortions is in after steps, and what they did in words.
func (x *index) withPortions(in Proposal, steps ...portionStep) fitMove {
	next := cloneProposal(in)
	what := ""
	for i, st := range steps {
		p := next.Plates[st.pi]
		c := &p.Components[st.ci]
		for si := range next.Sessions {
			if next.Sessions[si].Key == c.SessionKey {
				next.Sessions[si].Portions += p.eaters(x.s) * (st.n - c.Portions)
			}
		}
		if i > 0 {
			what += ", "
		}
		what += fmt.Sprintf("%s: %s from %s to %s portions", x.propLabel(p), food.Quote(x.s.Foods[c.FoodID].Name), num(c.Portions), num(st.n))
		c.Portions = st.n
	}
	return fitMove{prop: next, what: what, day: in.Plates[steps[0].pi].Date}
}

// portionMoves are each portion step alone, and half of every no-cook add-on.
func (x *index) portionMoves(in Proposal) []fitMove {
	var out []fitMove
	for _, st := range x.portionSteps(in) {
		out = append(out, x.withPortions(in, st))
	}
	for pi, p := range in.Plates {
		if !x.fitPlate(p) {
			continue
		}
		for ci, c := range p.Components {
			if g := math.Round(c.Grams/2/roundGrams) * roundGrams; x.leafAdd(p, ci) && !x.newDish(c.FoodID) && c.SessionID == 0 && g >= minAddGrams && g < c.Grams {
				next := cloneProposal(in)
				next.Plates[pi].Components[ci].Grams = g
				out = append(out, fitMove{prop: next, what: fmt.Sprintf("%s: %s from %s g to %s g", x.propLabel(p), food.Quote(x.s.Foods[c.FoodID].Name), num(c.Grams), num(g))})
			}
		}
	}
	return out
}

// exchangeMoves take a quarter portion off one recipe of a day and put one on
// another: the day's energy about stays while its protein, fat and carbs move.
func (x *index) exchangeMoves(in Proposal) []fitMove {
	steps := x.portionSteps(in)
	var out []fitMove
	for _, a := range steps {
		for _, b := range steps {
			pa, pb := in.Plates[a.pi], in.Plates[b.pi]
			if dayOf(pa.Date) == dayOf(pb.Date) && [2]int{a.pi, a.ci} != [2]int{b.pi, b.ci} &&
				a.n < pa.Components[a.ci].Portions && b.n > pb.Components[b.ci].Portions {
				out = append(out, x.withPortions(in, a, b))
			}
		}
	}
	return out
}

// proteinMoves make room on a day and fill it with protein: a quarter portion
// off one recipe, or a side or add-on taken off, and in its place the
// planner's own verified protein food for the day (addNoCook: a day under its
// protein target, a food that fits its plate, the day's and the week's kcal
// bands hold).
//
// short are the days under their protein target. A room-making change that
// found no food, or whose change was not kept, is in refused under its room
// key and is skipped until the retry (see fitWeek). Every evaluation the
// search for a food needs comes out of left, the fit's budget. The day's cap
// on protein adds holds over the passes before: an add-on the plan already
// has counts as one when it brings RelMinProteinG or more.
func (x *index) proteinMoves(in ChooseInput, prop Proposal, short, refused map[string]bool, retry bool, left *int) []fitMove {
	room := x.dropMoves(prop)
	for _, st := range x.portionSteps(prop) {
		if st.n < prop.Plates[st.pi].Components[st.ci].Portions {
			room = append(room, x.withPortions(prop, st))
		}
	}
	var out []fitMove
	for _, mv := range room {
		key := "room: " + mv.what
		if !short[mv.day.Format(time.DateOnly)] || (refused[key] && !retry) {
			continue
		}
		refused[key] = true
		h := newPlanner(in)
		h.adds, h.prop, h.evals = map[int]*dayAdds{}, cloneProposal(mv.prop), left
		had := h.addsOf(mv.day)
		for _, p := range mv.prop.Plates {
			for ci, c := range p.Components {
				if dayOf(p.Date) == dayOf(mv.day) && x.leafAdd(p, ci) {
					had.used[p.SlotID] = true
					if x.s.Foods[c.FoodID].Macros.Protein*c.Grams/100 >= RelMinProteinG {
						had.protein++
					}
				}
			}
		}
		if !h.addNoCook(mv.day, true, 0) {
			continue
		}
		for pi, p := range h.prop.Plates {
			n := len(p.Components)
			if n == len(mv.prop.Plates[pi].Components) {
				continue
			}
			// A change of protein worth making (RelMinProteinG), not a vegetable.
			add := p.Components[n-1]
			if f := x.s.Foods[add.FoodID]; f.Macros.Protein*(add.Portions+add.Grams/100) >= RelMinProteinG && !x.dupAdd(p) {
				out = append(out, fitMove{prop: h.prop, what: fmt.Sprintf("%s, %s: %s added", mv.what, x.propLabel(p), food.Quote(f.Name)), room: key})
			}
		}
	}
	return out
}

// dupAdd reports whether p holds an add-on its main holds already, at
// dupMainGrams a portion or more (S9). The main is the one the saved plate
// will have (plate.DerivePosition: its first recipe of role main, standalone
// or none): the evaluation of a proposal knows only a lunch or dinner main,
// so on a breakfast or snack the fit asks for itself.
func (x *index) dupAdd(p ProposedPlate) bool {
	mi := slices.IndexFunc(p.Components, func(c ProposedComponent) bool {
		f := x.s.Foods[c.FoodID]
		return f.Composed() && (f.Role == "" || f.Role == food.RoleMain || f.Role == food.RoleStandalone)
	})
	if mi < 0 {
		return false
	}
	main := x.s.Foods[p.Components[mi].FoodID]
	return slices.ContainsFunc(p.Components, func(c ProposedComponent) bool { return c.Grams > 0 && main.Leaves[c.FoodID] >= dupMainGrams })
}

// leafAdd reports whether component ci of p is a no-cook add-on: a leaf by
// weight beside a recipe (S9's reading; a plate of leaves only has none).
func (x *index) leafAdd(p ProposedPlate, ci int) bool {
	c := p.Components[ci]
	if f := x.s.Foods[c.FoodID]; f.Composed() || c.Grams <= 0 {
		return false
	}
	return slices.ContainsFunc(p.Components, func(o ProposedComponent) bool { return x.s.Foods[o.FoodID].Composed() })
}

// dropMoves take one add-on or one side recipe off a plate; the side's batch
// shrinks by what the plate ate.
func (x *index) dropMoves(in Proposal) []fitMove {
	var out []fitMove
	for pi, p := range in.Plates {
		if !x.fitPlate(p) {
			continue
		}
		for ci, c := range p.Components {
			f, ok := x.s.Foods[c.FoodID]
			side := f.Composed() && sideRole(f.Role)
			if !ok || c.SessionID != 0 || (!side && !x.leafAdd(p, ci)) || x.newDish(f.ID) {
				continue
			}
			next := cloneProposal(in)
			next.Plates[pi].Components = slices.Delete(next.Plates[pi].Components, ci, ci+1)
			for si, ss := range next.Sessions {
				if c.SessionKey == "" || ss.Key != c.SessionKey {
					continue
				}
				next.Sessions[si].Portions = ss.Portions - p.eaters(x.s)*c.Portions
				next.Sessions[si].FrozenPortions = min(ss.FrozenPortions, max(next.Sessions[si].Portions, 0))
				if next.Sessions[si].Portions <= epsilon {
					next.Sessions = slices.Delete(next.Sessions, si, si+1)
				}
				break
			}
			out = append(out, fitMove{prop: reanchorOrphans(in, next, x.s.SlotOrder), what: fmt.Sprintf("%s: %s taken off", x.propLabel(p), food.Quote(f.Name)), day: p.Date})
		}
	}
	return out
}

// dishMoves replace the dish of one proposed cook by another of the same kind
// (a main by a main, a breakfast or snack recipe by one, a side by a side of
// its role) on the same cooking time: every plate that ate the old dish eats
// the new one at the portions that keep its kcal, so the same meals stay fed
// and no cooking time is added. A new dish of the week is never replaced or
// placed, nor a food the run may not hold or the household would rather not
// get; the variety rules judge each candidate in the evaluation (H8, S8).
func (x *index) dishMoves(in Proposal, skip map[int64]bool) []fitMove {
	type use struct{ pi, ci int }
	type unit struct {
		si   int // the proposed session, -1 for a recipe cooked for its plate alone
		cook plate.CellKey
		uses []use
	}
	var units []unit
	for si, ss := range in.Sessions {
		u := unit{si: si, cook: plate.CellKey{Date: ss.CookDate, SlotID: ss.CookSlotID}}
		for pi, p := range in.Plates {
			for ci, c := range p.Components {
				if c.SessionKey == ss.Key {
					u.uses = append(u.uses, use{pi, ci})
				}
			}
		}
		units = append(units, u)
	}
	for pi, p := range in.Plates {
		for ci, c := range p.Components {
			if c.SessionKey == "" && c.SessionID == 0 && x.s.Foods[c.FoodID].Composed() {
				units = append(units, unit{si: -1, cook: plate.CellKey{Date: p.Date, SlotID: p.SlotID}, uses: []use{{pi, ci}}})
			}
		}
	}
	var out []fitMove
	for _, u := range units {
		if len(u.uses) == 0 || slices.ContainsFunc(u.uses, func(v use) bool { return !x.fitPlate(in.Plates[v.pi]) }) {
			continue
		}
		first := in.Plates[u.uses[0].pi]
		of := x.s.Foods[first.Components[u.uses[0].ci].FoodID]
		if x.newDish(of.ID) || of.Macros.Kcal <= 0 {
			continue
		}
		for _, f := range x.cookCands(of.ID, u.cook, skip) {
			same := f.Role == of.Role && (sideRole(f.Role) || f.Role == food.RoleStandalone)
			mains := isMain(of.Role, mealFull) && isMain(f.Role, mealFull)
			if (!same && !mains) || f.Explore() || x.s.RatherNot[f.ID] || !f.NutritionComplete ||
				x.s.cookCellOver(u.cook, f, of.ID) {
				continue
			}
			what := fmt.Sprintf("%s: %s replaced by %s", x.propLabel(first), food.Quote(of.Name), food.Quote(f.Name))
			if len(u.uses) > 1 {
				what = fmt.Sprintf("%s (%d meals, cooked %s) replaced by %s on the same cooking time", food.Quote(of.Name), len(u.uses), weekdayDate(u.cook.Date), food.Quote(f.Name))
			}
			// At the portions that keep each plate's kcal, and a quarter under
			// them: rounding up must not cost a day its range.
			for _, less := range []float64{0, roundPortions} {
				next := cloneProposal(in)
				if u.si >= 0 {
					next.Sessions[u.si].FoodID = f.ID
				}
				held, lower := false, less == 0
				for _, v := range u.uses {
					p := &next.Plates[v.pi]
					c := &p.Components[v.ci]
					held = held || slices.ContainsFunc(p.Components, func(o ProposedComponent) bool { return o.FoodID == f.ID }) || x.misfit(*p, v.ci, f)
					even := math.Round(of.Macros.Kcal*c.Portions/f.Macros.Kcal/roundPortions) * roundPortions
					floor := min(c.Portions, optPortionMin)
					n := clamp(even-less, floor, MaxDishPortions)
					lower = lower || n < clamp(even, floor, MaxDishPortions)
					// A meal asked to be light never grows, by another dish either.
					held = held || (f.Macros.Kcal*n > of.Macros.Kcal*c.Portions+epsilon && x.s.lightMeal(p.Date, p.SlotID))
					if u.si >= 0 {
						next.Sessions[u.si].Portions += p.eaters(x.s) * (n - c.Portions)
					}
					c.FoodID, c.Portions = f.ID, n
					// The new dish must not hold a food the plate has beside it (S9).
					held = held || x.dupAdd(*p)
				}
				if !held && lower {
					out = append(out, fitMove{prop: next, what: what})
				}
			}
		}
	}
	return out
}

// misfit reports whether f in place of component ci clashes with the plate's
// other cooked foods (plate fit: a side beside its main, a main beside its
// sides).
func (x *index) misfit(p ProposedPlate, ci int, f FoodFacts) bool {
	if !x.s.Settings.PlateFit {
		return false
	}
	main := x.s.proposedMain(p)
	var others []int64
	for i, c := range p.Components {
		if i != ci && c.FoodID != main {
			others = append(others, c.FoodID)
		}
	}
	if sideRole(f.Role) {
		clash, _ := x.s.sideFit(main, others, f)
		return clash
	}
	for _, id := range others {
		if g := x.s.Foods[id]; g.Composed() && sideRole(g.Role) {
			if clash, _ := x.s.sideFit(f.ID, slices.DeleteFunc(slices.Clone(others), func(o int64) bool { return o == id }), g); clash {
				return true
			}
		}
	}
	return false
}

// cookCands are the recipes that may replace old on the cook cell at, by food
// id: none the run may not hold (skip), none archived or refused, none outside
// the household's diet, none without energy data, none over the cell's time
// allowance (GATE-2).
func (x *index) cookCands(old int64, at plate.CellKey, skip map[int64]bool) []FoodFacts {
	var household diet.Class
	if DietRestricts(x.s.Profile.DietType) {
		household = diet.Class(x.s.Profile.DietType)
	}
	ids := make([]int64, 0, len(x.s.Foods))
	for id := range x.s.Foods {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	var out []FoodFacts
	for _, id := range ids {
		f := x.s.Foods[id]
		if id == old || skip[id] || !f.Composed() || f.Archived || f.Never || f.Macros.Kcal <= 0 || !fitsDiet(f.DietClass, household) ||
			x.s.slotBlocked(f, at, x.s.householdPlates(f)) {
			continue
		}
		out = append(out, f)
	}
	return out
}
