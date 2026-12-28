package planning

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/jaltszeimer/plantry/backend/internal/domain/availability"
	"github.com/jaltszeimer/plantry/backend/internal/domain/diet"
	"github.com/jaltszeimer/plantry/backend/internal/domain/food"
	"github.com/jaltszeimer/plantry/backend/internal/domain/plate"
	"github.com/jaltszeimer/plantry/backend/internal/domain/slot"
)

// One dish for several days (slot.TimeSlot.SameDishDays, State.SameDish). A
// lunch or dinner of such a slot eats the same dish from one batch for up to
// that many of its meals in a row (a run); then another dish follows. It is a
// wish, not a rule: nothing marks a shorter run, a note says why.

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
// days cannot make up for it.
const runProteinShare = 0.8

// runProteinPerKcal is runProteinShare in grams per kcal, 0 without both targets.
func (s State) runProteinPerKcal() float64 {
	if k := s.Profile.KcalTarget; k != nil && *k > 0 {
		return runProteinShare * PolicyOf(s.Profile).DayProteinTargetG(1) / *k
	}
	return 0
}

// batchMeal is a meal of a slot with a run, by the dish and the batch of its main.
type batchMeal struct {
	dish  int64
	slot  int64
	batch sessionRef
}

// runMeals counts the plates of the slots with a run per batch that feeds
// their main, all of the state's (total) and the window's (in). A main without
// a batch is no part of a run.
func (x *index) runMeals() (total, in map[batchMeal]int) {
	total, in = map[batchMeal]int{}, map[batchMeal]int{}
	for _, p := range x.s.Plates {
		if x.s.runDays(p.SlotID) == 0 {
			continue
		}
		if k, ok := x.s.batchMealOf(p); ok {
			total[k]++
			if x.s.Window.Contains(p.Date) {
				in[k]++
			}
		}
	}
	return total, in
}

func (s State) batchMealOf(p Plate) (batchMeal, bool) {
	main := s.mainOf(p)
	i := slices.IndexFunc(p.Components, func(c Component) bool { return c.FoodID == main })
	if main == 0 || i < 0 {
		return batchMeal{}, false
	}
	r, linked := refOf(p.Components[i])
	return batchMeal{dish: s.mealDish(main), slot: p.SlotID, batch: r}, linked
}

// runExempt is how many of the window's meals of each dish S8 leaves out: the
// meals of a run, up to the days its slot asks for.
func (x *index) runExempt() map[int64]int {
	out := map[int64]int{}
	if len(x.s.SameDish) == 0 {
		return out
	}
	total, in := x.runMeals()
	for k, n := range in {
		if total[k] > 1 {
			out[k.dish] += min(n, x.s.runDays(k.slot))
		}
	}
	return out
}

// runLinks is how many of the window's meals continue a run: they eat the
// batch another meal of their slot ate before. A pass that improves the plan
// must not lower it (Evaluation.runs).
func (x *index) runLinks() int {
	if len(x.s.SameDish) == 0 {
		return 0
	}
	total, in := x.runMeals()
	links := 0
	for k, n := range in {
		links += min(n, min(total[k], x.s.runDays(k.slot))-1)
	}
	return links
}

// batchRuns counts the meals of the slot the batch feeds so far.
func (h *planner) batchRuns(sup *supply, slotID int64) int {
	want := sessionRef{id: sup.id}
	if sup.proposed >= 0 {
		want = sessionRef{key: h.prop.Sessions[sup.proposed].Key}
	}
	n := 0
	for _, p := range h.s.Plates {
		if p.SlotID == slotID {
			k, ok := h.s.batchMealOf(p)
			n += b2i(ok && k.batch == want)
		}
	}
	if want.key == "" {
		for _, pp := range h.prop.Plates {
			n += b2i(pp.SlotID == slotID && slices.ContainsFunc(pp.Components, func(c ProposedComponent) bool { return c.SessionID == want.id }))
		}
		return n
	}
	for _, pp := range h.prop.Plates {
		n += b2i(pp.SlotID == slotID && slices.ContainsFunc(pp.Components, func(c ProposedComponent) bool { return c.SessionKey == want.key }))
	}
	return n
}

// feedsRun reports whether the batch already feeds the run of another slot
// than slotID: a dish is not both lunch and dinner for days.
func (h *planner) feedsRun(sup *supply, slotID int64) bool {
	for id := range h.s.SameDish {
		if id != slotID && h.batchRuns(sup, id) > 1 {
			return true
		}
	}
	return false
}

// runSpan is the run a batch of f cooked on cook can feed: the slot's next
// open meals from the cook on, at most want of them, as long as the dish keeps
// (or the freezer allows) and no meal comes in between that eats another
// batch. ahead is how many meals of the next week follow them (State.Ahead).
func (h *planner) runSpan(f FoodFacts, cook plate.CellKey, slotID int64, want int) (cells []covered, ahead int) {
	cs := plate.CookSession{FoodID: f.ID, CookDate: cook.Date, CookSlotID: cook.SlotID}
	fits := func(o plate.CellKey) (frozen, ok bool) {
		if plate.Classify(o, cs, h.s.Settings.KeepDays(f.KeepDays)) == plate.KindFrozen {
			return true, h.s.Settings.FreezingEnabled && f.Freezable && !o.Date.After(cook.Date.AddDate(0, 0, h.s.Settings.FreezerKeepDays))
		}
		return false, true
	}
	if f.Groups.FishG >= minMealG {
		want = min(want, max(1, DGEFishMaxMeals-h.dgeState().fishMeals))
	}
	meat := maps.Clone(h.meatDays)
	limit := h.s.Profile.MeatDaysPerWeekMax
	omni := limit != nil && f.DietClass == diet.Omnivore
	if omni && h.s.Window.Contains(cook.Date) {
		meat[dayOf(cook.Date)] = true
	}
	last := h.lastRunCell(slotID)
	for _, o := range h.open {
		if o.SlotID != slotID || plate.Before(o, cook, h.order) || (h.done[idOf(o)] && len(cells) == 0) {
			continue
		}
		frozen, ok := fits(o)
		if omni && h.s.Window.Contains(o.Date) {
			meat[dayOf(o.Date)] = true
			ok = ok && (len(meat) <= *limit || o.Equal(cook))
		}
		if !ok || len(cells) >= want || h.done[idOf(o)] || (h.isForced(o) && !o.Equal(cook)) {
			return cells, 0
		}
		cells = append(cells, covered{cell: o, eaters: h.eaters(o.Date), frozen: frozen})
	}
	if len(cells) > 0 && !cells[len(cells)-1].cell.Equal(last) {
		return cells, 0
	}
	for _, o := range h.aheadRun(slotID) {
		if _, ok := fits(o); !ok || len(cells)+ahead >= want {
			break
		}
		ahead++
	}
	return cells, ahead
}

// lastRunCell is the slot's last planned meal of the window.
func (h *planner) lastRunCell(slotID int64) plate.CellKey {
	var last plate.CellKey
	for _, c := range h.s.Cells {
		if c.SlotID == slotID && c.Mode == availability.ModePlan && h.s.Window.Contains(c.Date) {
			last = c.Key()
		}
	}
	return last
}

// aheadRun are the slot's meals of the next week the window's batches may feed
// and no run of the window reaches yet.
func (h *planner) aheadRun(slotID int64) []plate.CellKey {
	var out []plate.CellKey
	for _, c := range slices.Concat(h.s.Ahead, h.s.AheadRun) {
		if c.SlotID == slotID {
			out = append(out, c)
		}
	}
	return out[min(h.aheadTaken[slotID], len(out)):]
}

// runAt is the slot whose run a cook on c starts: c's own, or the one whose
// next open meal can wait for no later cook. That meal cooks for itself where
// the batch then lasts longer.
func (h *planner) runAt(c plate.CellKey) (int64, bool) {
	if len(h.s.SameDish) == 0 {
		return 0, false
	}
	if h.s.runDays(c.SlotID) > 0 {
		return c.SlotID, true
	}
	for _, id := range slices.Sorted(maps.Keys(h.s.SameDish)) {
		if h.s.runDays(id) == 0 {
			continue
		}
		o, inWindow, ok := h.nextRunMeal(c, id)
		if !ok || slices.ContainsFunc(h.open, func(q plate.CellKey) bool {
			return plate.Before(c, q, h.order) && plate.Before(q, o, h.order) && h.cooksLater(q, c)
		}) {
			continue
		}
		if inWindow && h.cooksLater(o, c) && h.bestRun(o, id) > h.bestRun(c, id) {
			continue
		}
		return id, true
	}
	return 0, false
}

// nextRunMeal is the slot's first open meal after c, in the window or, behind
// the window's last one, among the next week's that wait for its batches
// (State.Ahead).
func (h *planner) nextRunMeal(c plate.CellKey, slotID int64) (o plate.CellKey, inWindow, ok bool) {
	for _, o := range h.open {
		if o.SlotID == slotID && !h.done[idOf(o)] && plate.Before(c, o, h.order) {
			return o, true, true
		}
	}
	if ahead := h.aheadRun(slotID); len(ahead) > 0 && slices.ContainsFunc(h.s.Ahead, ahead[0].Equal) {
		return ahead[0], false, true
	}
	return plate.CellKey{}, false, false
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

// bestRun is the longest run of the slot a cook on c can feed with a dish the
// plan does not hold, the variety weeks allow and the day has the minutes for.
func (h *planner) bestRun(c plate.CellKey, slotID int64) int {
	best := 0
	for _, f := range h.s.Foods {
		if !h.mainCandidate(f, c) || f.Role != food.RoleMain || h.usedDish[h.s.dish(f.ID)] > 0 || h.recent(f.ID, c.Date, h.keptDays()) || h.overDay(f, c, 0) {
			continue
		}
		cells, ahead := h.runSpan(f, c, slotID, h.s.runDays(slotID))
		best = max(best, len(cells)+ahead)
	}
	return best
}

// growRun lets c, the next open meal of a slot with a run, and the meals after
// it eat a batch of the plan that cooks more for them: the one that feeds the
// longest run, of those the latest. A batch that already fed its run, or whose
// dish another slot eats for days, feeds c alone, and only when c cannot cook
// itself (maxed); one that is worth less than a cook on c gives way to it.
func (h *planner) growRun(c plate.CellKey, maxed bool) bool {
	var best *supply
	var run []covered
	for _, sup := range h.supplies {
		if sup.proposed < 0 || !h.supplySuits(sup, c) || h.supplyOverMeat(sup, c) || h.supplyAtFishCap(sup) || h.exclude[sup.food] {
			continue
		}
		want := h.s.runDays(c.SlotID) - h.batchRuns(sup, c.SlotID)
		if want < 1 || h.feedsRun(sup, c.SlotID) {
			if !maxed {
				continue
			}
			want = 1
		}
		span, _ := h.runSpan(h.s.Foods[sup.food], sup.cook.CookCell(), c.SlotID, want)
		if len(span) == 0 || !span[0].cell.Equal(c) || (len(span)+h.batchRuns(sup, c.SlotID) < 2 && h.supplyAtDishCap(sup, c)) {
			continue
		}
		if best == nil || len(span) > len(run) || (len(span) == len(run) && plate.Before(best.cook.CookCell(), sup.cook.CookCell(), h.order)) {
			best, run = sup, span
		}
	}
	if best == nil || (!maxed && len(run) < h.bestRun(c, c.SlotID)) {
		return false
	}
	best.keep = h.s.Settings.KeepDays(h.s.Foods[best.food].KeepDays) // the run may outlast the side
	for _, o := range run {
		h.eat(best, o.cell, o.eaters, true)
	}
	return true
}

// eatOn lets the meals after c eat on from the cooked batch c eats from, up to
// the days the slot asks for, while it has portions left.
func (h *planner) eatOn(sup *supply, c plate.CellKey) {
	n := h.s.runDays(c.SlotID)
	if n == 0 {
		return
	}
	left := n - h.batchRuns(sup, c.SlotID)
	for _, o := range h.open {
		if o.SlotID != c.SlotID || !plate.Before(c, o, h.order) {
			continue
		}
		if left <= 0 || h.done[idOf(o)] || h.isForced(o) || !h.feeds(sup, o, h.eaters(o.Date)) || h.supplyOverMeat(sup, o) {
			return
		}
		h.eat(sup, o, h.eaters(o.Date), false)
		left--
	}
}

// continues is the saved batch the slot's meal before c ate, while its run is
// shorter than the slot asks for.
func (h *planner) continues(sup *supply, c plate.CellKey) bool {
	n := h.s.runDays(c.SlotID)
	if n == 0 || sup.proposed >= 0 || h.batchRuns(sup, c.SlotID) >= n {
		return false
	}
	ref, ok := lastBatch(h.s, c)
	return ok && ref == sessionRef{id: sup.id}
}

// lastBatch is the batch that feeds the main of the last plate before c in its
// slot.
func lastBatch(s State, c plate.CellKey) (sessionRef, bool) {
	var last *Plate
	for i, p := range s.Plates {
		if p.SlotID == c.SlotID && p.Date.Before(c.Date) && (last == nil || last.Date.Before(p.Date)) {
			last = &s.Plates[i]
		}
	}
	if last == nil {
		return sessionRef{}, false
	}
	k, ok := s.batchMealOf(*last)
	return k.batch, ok
}

// coverRun are the meals of the run a cook of the food on c feeds, c included
// when it is one of them, and what it goes on with next week (aheadTaken).
func (h *planner) coverRun(c plate.CellKey, foodID int64) []covered {
	f := h.s.Foods[foodID]
	slotID, ok := h.runAt(c)
	if !ok || !isMain(f.Role, mealFull) {
		return nil
	}
	cells, ahead := h.runSpan(f, c, slotID, h.s.runDays(slotID))
	h.aheadTaken[slotID] += ahead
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
// the slot, the days and the runs, [1] a run and why it ends, [2] the dish keeps
// no longer, [3] the week's fish limit, [4] the household's meat days, [5] any
// other reason; [6] the library has no main that keeps longer, [7] the ones that
// do are on the plan this week or were in the variety weeks; [8] without batch
// cooking.
var sameDishWords = map[string][9]string{
	"en": {
		"You asked for the same dish %[2]d days in a row for %[1]s. Shorter this week: %[3]s.",
		"%s until %s, %s (%s)",
		"keeps %s after cooking",
		"at most %d fish meals a week",
		"at most %d meat days a week",
		"another rule of the plan came first",
		" No main in your library keeps longer than %s.",
		" The mains that keep longer are on the plan this week or were in the last %d weeks.",
		"You asked for the same dish %[2]d days in a row for %[1]s, but batch cooking is off, so no batch feeds several days.",
	},
	"de": {
		"Für %[1]s möchtest du %[2]d Tage hintereinander dasselbe Gericht. Kürzer diese Woche: %[3]s.",
		"%s bis %s, %s (%s)",
		"hält nach dem Kochen %s",
		"höchstens %d Fischmahlzeiten pro Woche",
		"höchstens %d Fleischtage pro Woche",
		"eine andere Regel des Plans ging vor",
		" Kein Hauptgericht deiner Rezepte hält länger als %s.",
		" Die Hauptgerichte, die länger halten, stehen diese Woche auf dem Plan oder standen in den letzten %d Wochen darauf.",
		"Für %[1]s möchtest du %[2]d Tage hintereinander dasselbe Gericht, aber Vorkochen ist aus, deshalb reicht kein Vorrat für mehrere Tage.",
	},
}

// dayCount is n days in words ("1 day", "3 Tage").
func dayCount(n int, lang string) string {
	w := map[string][2]string{"en": {"1 day", "%d days"}, "de": {"1 Tag", "%d Tage"}}[lang]
	if n == 1 {
		return w[0]
	}
	return fmt.Sprintf(w[1], n)
}

// sameDishRunLines say, per slot with a run, which runs of the plan s are
// shorter than the slot asks for and why, and whether the library has a main
// that keeps longer. A run the week's end cuts, or one that ends before an empty
// meal or a meal the run did not plan, is not named.
func sameDishRunLines(s State, t Target, lang string) []string {
	w := sameDishWords[lang]
	x := newIndex(s, t)
	var out []string
	for _, id := range slices.Sorted(maps.Keys(s.SameDish)) {
		if !s.Settings.BatchCooking {
			out = append(out, fmt.Sprintf(w[8], slotWord(s, id, lang), s.SameDish[id]))
			continue
		}
		short, longest := x.shortRuns(id, lang)
		if len(short) == 0 {
			continue
		}
		line := fmt.Sprintf(w[0], slotWord(s, id, lang), s.SameDish[id], strings.Join(short, "; "))
		since, longer, free := s.Window.Start.AddDate(0, 0, -7*s.Settings.VarietyWeeks), false, false
		for _, f := range s.Foods {
			if f.Composed() && f.Role == food.RoleMain && !f.Archived && !f.Never && !f.BreaksDiet(s.Profile.DietType) && s.Settings.KeepDays(f.KeepDays) > longest {
				longer = true
				free = free || x.lastSeen(f.ID, s.Window.End.AddDate(0, 0, 1)).Before(since)
			}
		}
		switch {
		case longest < 0: // no run ended because its dish keeps no longer
		case !longer:
			line += fmt.Sprintf(w[6], dayCount(longest, lang))
		case !free && s.Settings.VarietyWeeks > 0:
			line += fmt.Sprintf(w[7], s.Settings.VarietyWeeks)
		}
		out = append(out, line)
	}
	return out
}

// shortRuns names the slot's runs of the week that are too short, with why, and
// gives the most days a dish of those keeps that ended for it (-1: none did).
func (x *index) shortRuns(slotID int64, lang string) (names []string, longest int) {
	s, w := x.s, sameDishWords[lang]
	var cells []plate.CellKey
	for _, c := range s.Cells {
		if c.SlotID == slotID && c.Mode == availability.ModePlan && s.Window.Contains(c.Date) {
			cells = append(cells, c.Key())
		}
	}
	plateAt := func(c plate.CellKey) (Plate, bool) {
		if is := x.byCell[idOf(c)]; len(is) > 0 && s.mainOf(s.Plates[is[0]]) != 0 {
			return s.Plates[is[0]], true
		}
		return Plate{}, false
	}
	total, _ := x.runMeals()
	longest = -1
	for i := 1; i < len(cells); i++ {
		c := cells[i-1]
		p, ok := plateAt(c)
		next, filled := plateAt(cells[i])
		if !ok || !filled || !next.Proposed() {
			continue
		}
		k, linked := s.batchMealOf(p)
		if n, on := s.batchMealOf(next); linked && on && n == k {
			continue // the run goes on
		}
		f, days, cook := s.Foods[s.mainOf(p)], 1, c.Date
		if linked {
			days = total[k]
			if si, known := x.byRef[k.batch]; known {
				cook = s.Sessions[si].CookDate
			}
		}
		if days >= s.runDays(slotID) {
			continue
		}
		keep, limit := s.Settings.KeepDays(f.KeepDays), s.Profile.MeatDaysPerWeekMax
		why := w[5]
		switch {
		case cells[i].Date.After(cook.AddDate(0, 0, keep)):
			longest = max(longest, keep)
			why = fmt.Sprintf(w[2], dayCount(keep, lang))
		case f.Groups.FishG >= minMealG && days >= DGEFishMaxMeals:
			why = fmt.Sprintf(w[3], DGEFishMaxMeals)
		case limit != nil && f.DietClass == diet.Omnivore && len(x.meatDays()) >= *limit:
			why = fmt.Sprintf(w[4], *limit)
		}
		names = append(names, fmt.Sprintf(w[1], f.Name, noteDay(c.Date, lang), dayCount(days, lang), why))
	}
	return names, longest
}

// sameDishRule is the wish in the planner prompt, "" when no planned slot asks
// for the same dish for several days.
func sameDishRule(s State) string {
	var parts []string
	for _, id := range slices.Sorted(maps.Keys(s.SameDish)) {
		if n := s.runDays(id); n > 0 && slices.ContainsFunc(s.Cells, func(c Cell) bool { return c.SlotID == id && c.Mode == availability.ModePlan }) {
			parts = append(parts, fmt.Sprintf("%s: %d days in a row", slotName(s, id), n))
		}
	}
	if len(parts) == 0 {
		return ""
	}
	return "The user wishes the same recipe for several days at these meals (" + strings.Join(parts, "; ") + "). Feed those days from one session with portions for all of them, cooked at the lunch or dinner before the first of them or at the first itself; use a recipe that keeps that long, else plan as many days as it keeps, then change to another recipe. These plates do not count for S8. It is a wish: every hard rule, a plate for every fill cell and each day's energy and protein come first.\n"
}
