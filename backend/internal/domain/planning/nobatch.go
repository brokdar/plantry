package planning

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jaltszeimer/plantry/backend/internal/domain/availability"
	"github.com/jaltszeimer/plantry/backend/internal/domain/plate"
	"github.com/jaltszeimer/plantry/backend/internal/domain/slot"
)

// Meals no batch may feed (slot.TimeSlot.TakesBatch off, State.NoBatch, H2
// no_batch_meal). A lunch or dinner of such a slot is cooked in its own cell or
// made without heat; the batch cooked there may still feed the meals that take
// batches. A breakfast or snack of such a slot holds no lunch or dinner dish at
// all; breakfast recipes stay allowed, a batch of them too.

// NoBatchSlots are the slots that take no batch, as State.NoBatch holds them.
func NoBatchSlots(slots []slot.TimeSlot) map[int64]bool {
	var out map[int64]bool
	for i := range slots {
		if !slots[i].AllowsBatch() {
			if out == nil {
				out = map[int64]bool{}
			}
			out[slots[i].ID] = true
		}
	}
	return out
}

// refusesBatch reports whether no batch of f may feed a meal of the slot: f is
// a lunch or dinner dish and the slot takes no batch of one.
func (s State) refusesBatch(f FoodFacts, slotID int64) bool {
	return s.NoBatch[slotID] && f.Composed() && isMain(f.Role, mealFull)
}

// noBatchIssues is one no_batch_meal per target meal that breaks its slot's
// setting: a lunch or dinner that eats a main from a batch cooked in another
// cell, a breakfast or snack with a main, whatever cell cooks it.
func (x *index) noBatchIssues() []Issue {
	if len(x.s.NoBatch) == 0 {
		return nil
	}
	var out []Issue
	for _, p := range x.s.Plates {
		if !x.inTarget(p.Cell()) {
			continue
		}
		light := x.mealOf(p.SlotID) == mealLight
		i := slices.IndexFunc(p.Components, func(c Component) bool {
			if !x.s.refusesBatch(x.s.Foods[c.FoodID], p.SlotID) {
				return false
			}
			r, linked := refOf(c)
			si, known := x.byRef[r]
			return light || (linked && known && !x.s.Sessions[si].CookCell().Equal(p.Cell()))
		})
		if i < 0 {
			continue
		}
		is := issue("H2", CodeNoBatchMeal, SeverityViolation).onPlate(p).with("food_id", p.Components[i].FoodID)
		if light {
			is = is.with("context", "light")
		}
		out = append(out, is)
	}
	return out
}

// batchFeeds reports whether a batch of f can feed another planned meal at all:
// a lunch or dinner dish needs a slot that takes batches.
func (s State) batchFeeds(f FoodFacts) bool {
	return len(s.NoBatch) == 0 || !isMain(f.Role, mealFull) || slices.ContainsFunc(s.Cells, func(c Cell) bool {
		return c.Mode == availability.ModePlan && !s.NoBatch[c.SlotID]
	})
}

// mealDish reports whether f is a dish for the meal c: a lunch or dinner takes
// a main (a standalone recipe is a breakfast), a breakfast or snack anything
// but, where its slot takes no batch, a main.
func (h *planner) mealDish(f FoodFacts, c plate.CellKey) bool {
	m := h.x.mealOf(c.SlotID)
	return isMain(f.Role, m) && (m == mealFull || !h.s.refusesBatch(f, c.SlotID))
}

// ownCooks is how many of the day's open lunches and dinners other than c take
// no batch and still have no cooking time: each needs one of its own.
func (h *planner) ownCooks(c plate.CellKey) int {
	n := 0
	if h.s.Settings.BatchCooking && len(h.s.NoBatch) > 0 {
		for _, o := range h.open {
			if dayOf(o.Date) == dayOf(c.Date) && !o.Equal(c) && !h.done[idOf(o)] && h.s.NoBatch[o.SlotID] &&
				h.x.mealOf(o.SlotID) == mealFull && !h.occasions[dayOf(o.Date)][idOf(o)] && h.canCook(o) {
				n++
			}
		}
	}
	return n
}

// takesOwn reports whether a cook on c would take the cooking time a lunch or
// dinner of its day needs that takes no batch.
func (h *planner) takesOwn(c plate.CellKey) bool {
	limit, limited := h.s.cookLimit(c.Date)
	occ := h.occasions[dayOf(c.Date)]
	if !limited || len(occ) >= limit || occ[idOf(c)] {
		return false
	}
	n := h.ownCooks(c)
	return n > 0 && len(occ)+1+n > limit
}

// hungry is how many open lunches and dinners of day d may eat from a batch and
// find none: a cook for one of them feeds them all.
func (h *planner) hungry(d time.Time) int {
	n := 0
	for _, o := range h.open {
		if dayOf(o.Date) == dayOf(d) && !h.done[idOf(o)] && !h.s.NoBatch[o.SlotID] && h.x.mealOf(o.SlotID) == mealFull &&
			h.supplyFor(o, h.eaters(o.Date)) == nil && h.growable(o) == nil {
			n++
		}
	}
	return n
}

// yields reports whether the lunch or dinner c, which may eat from a batch,
// leaves the cooking time to a meal of its day that may not (takesOwn).
func (h *planner) yields(c plate.CellKey) bool {
	return h.x.mealOf(c.SlotID) == mealFull && !h.s.NoBatch[c.SlotID] && h.takesOwn(c)
}

// fedAhead leaves of the next week's cells those the window's batches may cook
// for (State.Ahead): the ones up to last, the day before its first cooking day,
// and those of that cooking day when its lunches and dinners that take no batch
// need all of its cooking times, so that the others would find neither a batch
// nor a time to cook.
func (s State) fedAhead(cells []availability.Cell, last time.Time) []availability.Cell {
	own := 0
	for _, c := range cells {
		if c.Date.After(last) && c.Mode == availability.ModePlan && s.NoBatch[c.SlotID] && s.SlotKind[c.SlotID] != slot.KindLight {
			own++
		}
	}
	if limit, limited := s.cookLimit(last.AddDate(0, 0, 1)); s.Settings.BatchCooking && limited && own >= limit {
		return cells
	}
	return slices.DeleteFunc(cells, func(c availability.Cell) bool { return c.Date.After(last) })
}

// feedsNoMeal reports whether a cook on the breakfast or snack c would take the
// cooking time its day's lunch or dinner needs (starves) without feeding that
// meal: c holds no lunch or dinner dish, or the meal takes no batch. It then
// waits for what lunch and dinner leave.
func (h *planner) feedsNoMeal(c plate.CellKey) bool {
	return h.x.mealOf(c.SlotID) == mealLight && h.starves(c) && (h.s.NoBatch[c.SlotID] || h.takesOwn(c))
}

// noBatchWords are the notes of the meals left empty in slots that take no
// batch: [0] lunches and dinners, [1] breakfasts and snacks, then what limits
// the cooking there: [2] the household's cooking days, [3] the cooking times a
// day, or [4] the variety weeks, where only a repeat was left.
var noBatchWords = map[string][5]string{
	"en": {
		`%s stay empty: "Eats from batches" is off for %s, so only a dish cooked on the day for that meal or one made without heat can fill it, and none was possible.`,
		`%s stay empty: "Eats from batches" is off for %s, so no lunch or dinner dish is planned there, and no breakfast or snack recipe was possible.`,
		" You cook on %s only.",
		` "Cooking sessions per day" is %d.`,
		" Every recipe made without heat that fits there was already on the plan in the last %d weeks.",
	},
	"de": {
		"%s bleiben leer: „Isst vom Vorrat“ ist für %s aus, deshalb geht dort nur ein Gericht, das am selben Tag für diese Mahlzeit gekocht oder ohne Kochen gemacht wird, und keines war möglich.",
		"%s bleiben leer: „Isst vom Vorrat“ ist für %s aus, deshalb kommt dort kein Mittag- oder Abendgericht auf den Plan, und kein Frühstücks- oder Snackrezept war möglich.",
		" Du kochst nur %s.",
		" „Kochtermine pro Tag“ steht auf %d.",
		" Jedes Rezept ohne Kochen, das dort passt, stand in den letzten %d Wochen schon auf dem Plan.",
	},
}

// noBatchEmpty are the empty meals of the plan s in slots that take no batch. A
// lunch or dinner is one only with batch cooking on: without it no batch could
// feed the meal anyway.
func noBatchEmpty(s State, t Target) []plate.CellKey {
	if len(s.NoBatch) == 0 {
		return nil
	}
	return slices.DeleteFunc(emptyMeals(s, t), func(c plate.CellKey) bool { return !s.emptyForNoBatch(c.SlotID) })
}

// emptyForNoBatch reports whether an empty meal of the slot is one a batch
// might have filled but for the slot's setting.
func (s State) emptyForNoBatch(slotID int64) bool {
	return s.NoBatch[slotID] && (s.Settings.BatchCooking || s.SlotKind[slotID] == slot.KindLight)
}

// noBatchLines say which meals (noBatchEmpty of the plan s) stay empty in slots
// that take no batch, naming the setting, the slots and what limits the cooking
// on those days (h: the planner of the run, for the days its week limit
// closed). The other notes on empty meals leave these meals out: what they say
// a batch could have done is not true here.
func (h *planner) noBatchLines(s State, t Target, cells []plate.CellKey, lang string) []string {
	w, and := noBatchWords[lang], map[string]string{"en": " and ", "de": " und "}[lang]
	x := newIndex(s, t)
	var out []string
	for i, light := range []bool{false, true} {
		var names, slots []string
		offDay, closed, used, repeats := false, false, false, false
		for _, c := range cells {
			if (x.mealOf(c.SlotID) == mealLight) != light {
				continue
			}
			names = append(names, cellIn(s, c.Date, c.SlotID, lang))
			if n := slotWord(s, c.SlotID, lang); !slices.Contains(slots, n) {
				slots = append(slots, n)
			}
			switch {
			case s.Settings.VarietyWeeks > 0 && h.coldUsedUp(x, c):
				repeats = true
			case !s.Profile.CookDays.Cooks(c.Date.Weekday()):
				offDay = true
			case h.s.closed[dayOf(c.Date)] || x.weekFull(c.Date):
				closed = true
			case s.cookFull(c.Date, len(x.occasions[dayOf(c.Date)])):
				used = true
			}
		}
		if len(names) == 0 {
			continue
		}
		line := fmt.Sprintf(w[i], joinAnd(moreMeals(names, lang), and), joinAnd(slots, and))
		if len(names) == 1 {
			line = cookDayOne[lang].Replace(line)
		}
		if offDay {
			line += fmt.Sprintf(w[2], joinAnd(cookDayShort(s, lang), and))
		}
		if closed {
			line += " " + s.weekCookHead(lang)
		}
		if used {
			line += fmt.Sprintf(w[3], s.Settings.MaxCookOccasionsPerDay)
		}
		if repeats {
			line += fmt.Sprintf(w[4], s.Settings.VarietyWeeks)
		}
		out = append(out, line)
	}
	return out
}

// coldUsedUp reports whether the library has recipes made without heat for the
// empty meal c and the plan or the variety weeks before it hold every one: such
// a recipe needs no cooking time, only the variety rule (H8) keeps it out.
func (h *planner) coldUsedUp(x *index, c plate.CellKey) bool {
	since, found := c.Date.AddDate(0, 0, -7*h.s.Settings.VarietyWeeks), false
	for _, f := range h.s.Foods {
		if !f.NoHeat || !h.mainCandidate(f, c) {
			continue
		}
		if x.lastSeen(f.ID, h.s.Window.End.AddDate(0, 0, 1)).Before(since) {
			return false
		}
		found = true
	}
	return found
}

// cookDayShort are the household's cooking days, short, Monday first.
func cookDayShort(s State, lang string) []string {
	var days []string
	for d := range 7 {
		if wd := time.Weekday((d + 1) % 7); s.Profile.CookDays.Cooks(wd) {
			days = append(days, lightWords[lang].weekdays[wd])
		}
	}
	return days
}

// noBatchRule is the hard rule of the planner prompt, "" when every planned
// slot takes batches.
func noBatchRule(s State) string {
	var full, light []string
	x := index{s: s}
	for _, c := range s.Cells {
		if !s.NoBatch[c.SlotID] || c.Mode != availability.ModePlan {
			continue
		}
		list := &full
		if x.mealOf(c.SlotID) == mealLight {
			list = &light
		}
		if n := slotName(s, c.SlotID); !slices.Contains(*list, n) {
			*list = append(*list, n)
		}
	}
	var parts []string
	if len(full) > 0 {
		parts = append(parts, fmt.Sprintf("%s eats no leftovers: cook a recipe on that very cell (its session may still feed the other meals later) or choose one made without heat", strings.Join(full, ", ")))
	}
	if len(light) > 0 {
		parts = append(parts, fmt.Sprintf("%s holds standalone recipes only (a batch of one is fine), never a main, neither as leftovers nor cooked there", strings.Join(light, ", ")))
	}
	if len(parts) == 0 {
		return ""
	}
	return "H2 the user lets no batch of a lunch or dinner dish feed these meals (no_batch_meal): " + strings.Join(parts, "; ") + ".\n"
}
