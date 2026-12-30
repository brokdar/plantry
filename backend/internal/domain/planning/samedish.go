package planning

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/jaltszeimer/plantry/backend/internal/domain/availability"
	"github.com/jaltszeimer/plantry/backend/internal/domain/diet"
	"github.com/jaltszeimer/plantry/backend/internal/domain/food"
	"github.com/jaltszeimer/plantry/backend/internal/domain/plate"
	"github.com/jaltszeimer/plantry/backend/internal/domain/slot"
)

// One dish for several days (slot.TimeSlot.SameDishDays, State.SameDish). A
// lunch or dinner of such a slot eats the same dish from one batch for up to
// that many of its meals in a row (a run); then another dish follows. It is a
// wish, not a rule: nothing marks a shorter run, a note names it, and a week the
// wish would cost a rule or a meal is planned without it (wishCost).

// SameDishSlots are the slots that ask for a run, as State.SameDish holds them.
func SameDishSlots(slots []slot.TimeSlot) map[int64]int {
	var out map[int64]int
	for i := range slots {
		if n := slots[i].SameDish(); n > 0 {
			if out == nil {
				out = map[int64]int{}
			}
			out[slots[i].ID] = n
		}
	}
	return out
}

// runDays is how many meals in a row the slot eats from one batch, 0 when the
// planner decides. Without batch cooking no batch feeds two meals.
func (s State) runDays(slotID int64) int {
	if !s.Settings.BatchCooking {
		return 0
	}
	return s.SameDish[slotID]
}

// runProteinShare is how much of the day target's protein per kcal the dish of a
// run holds at least where another dish does: under it the other meals of the
// days cannot make up for it. It is a tuned value, not one from the research: set
// on the six default households of the lab, then checked on five others.
const runProteinShare = 0.8

// runProteinPerKcal is runProteinShare in grams per kcal, 0 without both targets.
func (s State) runProteinPerKcal() float64 {
	if k := s.Profile.KcalTarget; k != nil && *k > 0 {
		return runProteinShare * PolicyOf(s.Profile).DayProteinTargetG(1) / *k
	}
	return 0
}

// slotMeal is a planned meal of a slot by the dish and the batch of its main: nth
// is its place among the slot's meals in a row that eat the dish, 0 for an empty
// meal or one without a dish.
type slotMeal struct {
	date     time.Time
	dish     int64
	batch    sessionRef
	food     int64
	nth      int
	proposed bool
}

// slotMeals are the meals of the slot in date order, the empty ones of the plan
// cells and those of the days a run can reach over the window's ends too
// (State.Around). Days without a planned meal of the slot are left out: a run
// goes on behind them.
func (s State) slotMeals(slotID int64) []slotMeal {
	var out []slotMeal
	from, to := s.Window.Start.AddDate(0, 0, -slot.MaxSameDishDays), s.Window.End.AddDate(0, 0, slot.MaxSameDishDays)
	filled := map[int]bool{}
	for _, p := range slices.Concat(s.Plates, s.Around) {
		if p.SlotID != slotID || p.Date.Before(from) || p.Date.After(to) {
			continue
		}
		m := slotMeal{date: p.Date, food: s.mainOf(p), proposed: p.Proposed()}
		m.dish = s.mealDish(m.food)
		if i := slices.IndexFunc(p.Components, func(c Component) bool { return c.FoodID == m.food }); i >= 0 {
			m.batch, _ = refOf(p.Components[i])
		}
		out, filled[dayOf(p.Date)] = append(out, m), true
	}
	for _, c := range s.Cells {
		if c.SlotID == slotID && c.Mode == availability.ModePlan && !filled[dayOf(c.Date)] {
			out = append(out, slotMeal{date: c.Date})
		}
	}
	slices.SortStableFunc(out, func(a, b slotMeal) int { return a.date.Compare(b.date) })
	for i := range out {
		if out[i].dish != 0 {
			out[i].nth = 1
			if i > 0 && out[i-1].dish == out[i].dish {
				out[i].nth += out[i-1].nth
			}
		}
	}
	return out
}

// inARow is how many meals of ms right before the day eat the dish in a row.
func inARow(ms []slotMeal, dish int64, day time.Time) int {
	n := 0
	for _, m := range ms {
		if m.date.Before(day) {
			n = 0
			if m.dish == dish {
				n = m.nth
			}
		}
	}
	return n
}

// runExempt is how many of the window's meals of each dish S8 leaves out: per
// slot with a run its longest one, of two meals or more and up to the days the
// slot asks for, whatever batches it eats.
func (x *index) runExempt() map[int64]int {
	out := map[int64]int{}
	for id := range x.s.SameDish {
		ms, n, longest := x.s.slotMeals(id), 0, map[int64]int{}
		for i, m := range ms {
			if m.nth <= 1 {
				n = 0
			}
			if m.nth == 0 || (m.nth == 1 && (i+1 == len(ms) || ms[i+1].nth != 2)) {
				continue
			}
			n += b2i(m.nth <= x.s.runDays(id) && x.s.Window.Contains(m.date))
			longest[m.dish] = max(longest[m.dish], n)
		}
		for dish, n := range longest {
			out[dish] += n
		}
	}
	return out
}

// wishesRun reports whether the target plans an empty meal of a slot with a run.
func (s State) wishesRun(t Target) bool {
	return len(s.SameDish) > 0 && slices.ContainsFunc(newPlanner(ChooseInput{State: s, Target: t}).open, func(c plate.CellKey) bool { return s.runDays(c.SlotID) > 0 })
}

// runLinks is how many of the window's meals continue a run: they eat the batch
// the slot's meal before ate. A pass that improves the plan must not lower it
// (Evaluation.runs).
func (x *index) runLinks() int {
	links := 0
	for id := range x.s.SameDish {
		ms := x.s.slotMeals(id)
		for i, m := range ms {
			links += b2i(m.nth > 1 && m.nth <= x.s.runDays(id) && m.batch != sessionRef{} && m.batch == ms[i-1].batch && x.s.Window.Contains(m.date))
		}
	}
	return links
}

// ref names the batch of sup as the merged plan does.
func (h *planner) ref(sup *supply) sessionRef {
	if sup.proposed >= 0 {
		return sessionRef{key: h.prop.Sessions[sup.proposed].Key}
	}
	return sessionRef{id: sup.id}
}

// fedMeals is how many of ms eat the batch.
func fedMeals(ms []slotMeal, batch sessionRef) (n int) {
	for _, m := range ms {
		n += b2i(m.batch == batch)
	}
	return n
}

// feedsRun reports whether the batch already feeds the run of another slot
// than slotID in the plan s: a dish is not both lunch and dinner for days.
func feedsRun(s State, batch sessionRef, slotID int64) bool {
	for id := range s.SameDish {
		if id != slotID && fedMeals(s.slotMeals(id), batch) > 1 {
			return true
		}
	}
	return false
}

// lasts is how many days after its cook a batch of f may feed a meal: as long as
// it keeps, or as the freezer allows.
func (s State) lasts(f FoodFacts) int {
	keep := s.Settings.KeepDays(f.KeepDays)
	if s.Settings.FreezingEnabled && f.Freezable {
		return max(keep, s.Settings.FreezerKeepDays)
	}
	return keep
}

// runSpan is the run a batch of f cooked on cook can feed: the slot's next
// open meals from the cook on, at most want of them, as long as the dish lasts,
// the week's fish and meat limits allow and no meal comes in between that the
// batch does not feed.
func (h *planner) runSpan(f FoodFacts, cook plate.CellKey, slotID int64, want int) (cells []covered) {
	useBy, until := cook.Date.AddDate(0, 0, h.s.Settings.KeepDays(f.KeepDays)), cook.Date.AddDate(0, 0, h.s.lasts(f))
	if f.Groups.FishG >= minMealG {
		want = min(want, max(1, DGEFishMaxMeals-h.dgeState().fishMeals))
	}
	meat := maps.Clone(h.meatDaysAt(f, cook))
	limit := h.s.Profile.MeatDaysPerWeekMax
	omni := limit != nil && f.DietClass == diet.Omnivore
	if omni && h.s.Window.Contains(cook.Date) {
		meat[dayOf(cook.Date)] = true
	}
	for _, c := range h.s.Cells {
		o := c.Key()
		if o.SlotID != slotID || c.Mode != availability.ModePlan || !h.s.Window.Contains(o.Date) || plate.Before(o, cook, h.order) {
			continue
		}
		if h.done[idOf(o)] || !h.x.inTarget(o) || len(h.x.byCell[idOf(o)]) > 0 || h.s.barredAt(f, o) || (!o.Equal(cook) && slices.ContainsFunc(h.openWants(o), func(r planFoodRule) bool { return !r.foods[f.ID] })) {
			if len(cells) == 0 {
				continue
			}
			break
		}
		if omni {
			meat[dayOf(o.Date)] = true
			if len(meat) > *limit && !o.Equal(cook) {
				break
			}
		}
		if o.Date.After(until) || len(cells) >= want || (h.isForced(o) && !o.Equal(cook)) {
			break
		}
		cells = append(cells, covered{cell: o, eaters: h.eaters(o.Date), frozen: o.Date.After(useBy)})
	}
	return cells
}

// runAt is the slot whose run a cook on c starts: c's own, or the one whose
// next open meal comes before every other lunch or dinner that can still cook.
func (h *planner) runAt(c plate.CellKey) (int64, bool) {
	if h.s.runDays(c.SlotID) > 0 {
		return c.SlotID, true
	}
	for _, id := range slices.Sorted(maps.Keys(h.s.SameDish)) {
		i := slices.IndexFunc(h.open, func(o plate.CellKey) bool {
			return o.SlotID == id && !h.done[idOf(o)] && plate.Before(c, o, h.order)
		})
		if i >= 0 && h.s.runDays(id) > 0 && !slices.ContainsFunc(h.open[:i], func(q plate.CellKey) bool { return plate.Before(c, q, h.order) && h.cooksLater(q, c) }) {
			return id, true
		}
	}
	return 0, false
}

// cooksLater reports whether the open lunch or dinner q could still cook once c
// has.
func (h *planner) cooksLater(q, c plate.CellKey) bool {
	if h.done[idOf(q)] || h.x.mealOf(q.SlotID) != mealFull {
		return false
	}
	occ, days := len(h.occasions[dayOf(q.Date)]), h.cookDays()
	if !h.occasions[dayOf(c.Date)][idOf(c)] {
		if dayOf(q.Date) == dayOf(c.Date) {
			occ++
		}
		days += b2i(len(h.occasions[dayOf(c.Date)]) == 0)
	}
	if h.s.cookFull(q.Date, occ) || (occ == 0 && h.in.MaxCookDays > 0 && days >= h.in.MaxCookDays) {
		return false
	}
	return !h.yields(q) && h.canCook(q)
}

// growRun lets c, the next open meal of a slot with a run, and the meals after
// it eat a batch of the plan that cooks more for them: the one that feeds the
// longest run, of those the latest. A batch the slot ate for the days it asks
// for, or that another slot eats for days, feeds c alone, and only when c cannot
// cook itself (maxed).
func (h *planner) growRun(c plate.CellKey, maxed bool) bool {
	var best *supply
	var run []covered
	s := Merge(h.s, h.in.Target, h.prop)
	ms := s.slotMeals(c.SlotID)
	for _, sup := range h.supplies {
		if sup.proposed < 0 || !h.supplySuits(sup, c) || h.supplyOverMeat(sup, c) || h.supplyAtFishCap(sup) || h.exclude[sup.food] {
			continue
		}
		want := h.s.runDays(c.SlotID) - fedMeals(ms, h.ref(sup))
		if want < 1 || feedsRun(s, h.ref(sup), c.SlotID) {
			if !maxed {
				continue
			}
			want = 1
		}
		span := h.runSpan(h.s.Foods[sup.food], sup.cook.CookCell(), c.SlotID, want)
		if len(span) == 0 || !span[0].cell.Equal(c) {
			continue
		}
		if best == nil || len(span) > len(run) || (len(span) == len(run) && plate.Before(best.cook.CookCell(), sup.cook.CookCell(), h.order)) {
			best, run = sup, span
		}
	}
	if best == nil {
		return false
	}
	best.keep = h.s.Settings.KeepDays(h.s.Foods[best.food].KeepDays) // the run may outlast the side
	for _, o := range run {
		h.eat(best, o.cell, o.eaters, true)
	}
	return true
}

// coverRun are the meals of the run a cook of the food on c feeds, c included
// when it is one of them.
func (h *planner) coverRun(c plate.CellKey, foodID int64) []covered {
	f := h.s.Foods[foodID]
	slotID, ok := h.runAt(c)
	if !ok || !isMain(f.Role, mealFull) {
		return nil
	}
	cells := h.runSpan(f, c, slotID, h.s.runDays(slotID))
	for i := range cells {
		cells[i].run = true
	}
	return cells
}

// runAhead are the meals behind ahead, the next week's meals the window's
// batches may cook for, that a run may go on with (State.AheadRun).
func (b *Builder) runAhead(ctx context.Context, s State, ahead []availability.Cell) ([]availability.Cell, error) {
	days := 0
	for id := range s.SameDish {
		days = max(days, s.runDays(id))
	}
	if days == 0 || len(ahead) == 0 {
		return nil, nil
	}
	from := ahead[len(ahead)-1].Date.AddDate(0, 0, 1)
	to := minDate(s.Window.End.AddDate(0, 0, 7), from.AddDate(0, 0, days-1))
	if to.Before(from) {
		return nil, nil
	}
	cells, err := b.d.Cells.Resolve(ctx, from, to)
	if err != nil {
		return nil, fmt.Errorf("resolve availability: %w", err)
	}
	return slices.DeleteFunc(cells, func(c availability.Cell) bool {
		return c.Mode != availability.ModePlan || s.runDays(c.SlotID) == 0
	}), nil
}

// sameDishWords are the note of the runs shorter than their slot asks for: [0]
// the slot, the days and the runs, [1] a run, [2] its dish keeps no longer, [3]
// the week's fish limit, [4] the household's meat days; [5] no main keeps
// longer, [6] the ones that do are on the plan this week or were in the variety
// weeks; [7] without batch cooking; [8] a week planned without the wish and
// [9] to [11] why (wishCost).
var sameDishWords = map[string][12]string{
	"en": {
		"You asked for the same dish %[2]d days in a row for %[1]s. Shorter this week: %[3]s.",
		"%s until %s, %s",
		" (keeps %s after cooking)",
		" (at most %d fish meals a week)",
		" (at most %d meat days a week)",
		" No main the plan may use keeps longer than %s.",
		" The mains that keep longer are on the plan this week or were in the last %d weeks.",
		"You asked for the same dish %[2]d days in a row for %[1]s, but batch cooking is off, so no batch feeds several days.",
		"You asked for the same dish %[2]d days in a row for %[1]s. This plan is made without it: with it %[3]s.",
		"a fixed rule would have been broken",
		"more days would have stayed under their minimum energy",
		"more meals would have stayed empty",
	},
	"de": {
		"Für %[1]s möchtest du %[2]d Tage hintereinander dasselbe Gericht. Kürzer diese Woche: %[3]s.",
		"%s bis %s, %s",
		" (hält nach dem Kochen %s)",
		" (höchstens %d Fischmahlzeiten pro Woche)",
		" (höchstens %d Fleischtage pro Woche)",
		" Kein Hauptgericht, das der Plan nehmen darf, hält länger als %s.",
		" Die Hauptgerichte, die länger halten, stehen diese Woche auf dem Plan oder standen in den letzten %d Wochen darauf.",
		"Für %[1]s möchtest du %[2]d Tage hintereinander dasselbe Gericht, aber Vorkochen ist aus, deshalb reicht kein Vorrat für mehrere Tage.",
		"Für %[1]s möchtest du %[2]d Tage hintereinander dasselbe Gericht. Dieser Plan ist ohne diesen Wunsch gemacht: Mit ihm %[3]s.",
		"wäre eine feste Regel gebrochen",
		"wären mehr Tage unter dem Tagesminimum geblieben",
		"wären mehr Mahlzeiten leer geblieben",
	},
}

// wishCost counts what the wish may not cost in the plan s: broken hard rules,
// days under their energy floor (H9) and empty meals, in the order they weigh.
func wishCost(s State, t Target) (n [3]int) {
	for _, is := range openHard(s, t) {
		switch is.Code {
		case CodeKcalBelowFloor:
			n[1]++
		case CodeMissingPlate:
			n[2]++
		default:
			n[0]++
		}
	}
	return n
}

// wishDroppedNote says that the plan is made without the wish and what it would
// have cost more; "" when it costs nothing more.
func wishDroppedNote(s State, with, without [3]int, lang string) string {
	why := slices.IndexFunc([]int{0, 1, 2}, func(i int) bool { return with[i] != without[i] })
	if why < 0 || with[why] < without[why] {
		return ""
	}
	var out []string
	for _, id := range slices.Sorted(maps.Keys(s.SameDish)) {
		if s.plansSlot(id) {
			out = append(out, fmt.Sprintf(sameDishWords[lang][8], slotWord(s, id, lang), s.SameDish[id], sameDishWords[lang][9+why]))
		}
	}
	return strings.Join(out, "\n")
}

// plansSlot reports whether the window plans a meal of the slot.
func (s State) plansSlot(id int64) bool {
	return slices.ContainsFunc(s.Cells, func(c Cell) bool {
		return c.SlotID == id && c.Mode == availability.ModePlan && s.Window.Contains(c.Date)
	})
}

// dayCount is n days in words ("1 day", "3 Tage").
func dayCount(n int, lang string) string {
	w := map[string][2]string{"en": {"1 day", "%d days"}, "de": {"1 Tag", "%d Tage"}}[lang]
	if n == 1 {
		return w[0]
	}
	return fmt.Sprintf(w[1], n)
}

// sameDishRunLines name, per slot with a run, the runs of the plan s that are
// shorter than the slot asks for, with the reason where the plan shows one, and
// whether a main lasts longer. A run the week's end cuts, or one that ends before
// an empty meal, and one that this run of the planner did not plan on both sides
// of its end are not named.
func sameDishRunLines(s State, t Target, lang string) []string {
	w := sameDishWords[lang]
	x := newIndex(s, t)
	var out []string
	for _, id := range slices.Sorted(maps.Keys(s.SameDish)) {
		if !s.Settings.BatchCooking {
			if s.plansSlot(id) {
				out = append(out, fmt.Sprintf(w[7], slotWord(s, id, lang), s.SameDish[id]))
			}
			continue
		}
		short, longest := x.shortRuns(id, lang)
		if len(short) == 0 {
			continue
		}
		line := fmt.Sprintf(w[0], slotWord(s, id, lang), s.SameDish[id], strings.Join(short, "; "))
		since, longer, free := s.Window.Start.AddDate(0, 0, -7*s.Settings.VarietyWeeks), false, false
		for _, f := range s.Foods {
			if f.Composed() && f.Role == food.RoleMain && !f.Archived && s.barred(f) == "" && s.lasts(f) > longest {
				longer = true
				free = free || x.lastSeen(f.ID, s.Window.End.AddDate(0, 0, 1)).Before(since)
			}
		}
		switch {
		case longest < 0: // no run ended because its dish keeps no longer
		case !longer:
			line += fmt.Sprintf(w[5], dayCount(longest, lang))
		case !free && s.Settings.VarietyWeeks > 0:
			line += fmt.Sprintf(w[6], s.Settings.VarietyWeeks)
		}
		out = append(out, line)
	}
	return out
}

// shortRuns names the slot's runs of the week that are too short, with why, and
// gives the most days a dish of those keeps that ended for it (-1: none did). A
// reason is one that held for the next meal: the dish did not last until it, or
// it would have been one fish meal or meat day too many beside the other meals.
func (x *index) shortRuns(slotID int64, lang string) (names []string, longest int) {
	s, w := x.s, sameDishWords[lang]
	ms := s.slotMeals(slotID)
	longest = -1
	for i := 1; i < len(ms); i++ {
		m, next := ms[i-1], ms[i]
		if !m.proposed || !next.proposed || m.nth == 0 || m.nth >= s.runDays(slotID) || next.nth != 1 {
			continue
		}
		f, why := s.Foods[m.food], ""
		fish, meat := x.fishAndMeat(plate.CellKey{Date: next.date, SlotID: slotID})
		limit := s.Profile.MeatDaysPerWeekMax
		si, batch := x.byRef[m.batch]
		switch {
		case batch && next.date.After(s.Sessions[si].CookDate.AddDate(0, 0, s.lasts(f))):
			longest = max(longest, s.lasts(f))
			why = fmt.Sprintf(w[2], dayCount(s.lasts(f), lang))
		case f.Groups.FishG >= minMealG && fish >= DGEFishMaxMeals:
			why = fmt.Sprintf(w[3], DGEFishMaxMeals)
		case limit != nil && f.DietClass == diet.Omnivore && !meat[dayOf(next.date)] && len(meat) >= *limit:
			why = fmt.Sprintf(w[4], *limit)
		}
		names = append(names, fmt.Sprintf(w[1], f.Name, noteDay(m.date, lang), dayCount(m.nth, lang))+why)
	}
	return names, longest
}

// fishAndMeat are the window's fish meals and meat days without the meal c.
func (x *index) fishAndMeat(c plate.CellKey) (fish int, meat map[int]bool) {
	meat = map[int]bool{}
	for _, p := range x.s.Plates {
		if !x.s.Window.Contains(p.Date) || p.Cell().Equal(c) {
			continue
		}
		fish += b2i(x.plateGroups(p).FishG >= minMealG)
		if slices.ContainsFunc(p.Components, func(c Component) bool { return x.s.Foods[c.FoodID].DietClass == diet.Omnivore }) {
			meat[dayOf(p.Date)] = true
		}
	}
	return fish, meat
}

// sameDishRule is the wish in the planner prompt, "" when no planned slot asks
// for the same dish for several days.
func sameDishRule(s State) string {
	var parts []string
	for _, id := range slices.Sorted(maps.Keys(s.SameDish)) {
		if n := s.runDays(id); n > 0 && s.plansSlot(id) {
			parts = append(parts, fmt.Sprintf("%s: %d days in a row", slotName(s, id), n))
		}
	}
	if len(parts) == 0 {
		return ""
	}
	return "The user wishes the same recipe for several days at these meals (" + strings.Join(parts, "; ") + "). Feed those days from one session with portions for all of them, cooked at the lunch or dinner before the first of them or at the first itself; use a recipe that keeps that long, else plan as many days as it keeps, then change to another recipe. These plates do not count for S8. It is a wish: every hard rule, a plate for every fill cell and each day's energy and protein come first.\n"
}
