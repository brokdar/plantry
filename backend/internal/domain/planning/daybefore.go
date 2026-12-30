package planning

import (
	"maps"
	"slices"

	"github.com/jaltszeimer/plantry/backend/internal/domain/plate"
)

// dayBefore is a cook a walk makes on the day before the meal its batch feeds, of a
// dish of foods (cookDayBefore).
type dayBefore struct {
	cook, meal plate.CellKey
	foods      map[int64]bool
}

// dayBeforeWalks is how many walks that help no want cookDayBefore makes at most.
const dayBeforeWalks = 3

// cookDayBefore walks the target again for the wants of a day that the plan misses
// because the day has no cooking time left for them: a dish wanted on that day is
// cooked the day before. It keeps a walk that meets more wants, none of those met
// until now missed, and that costs nothing dayCost counts but a cooking time the day
// before has left. in then holds its cooks.
func cookDayBefore(in ChooseInput, h *planner, prop Proposal) (ChooseInput, *planner, Proposal) {
	if len(in.State.foodRules) == 0 || !in.State.Settings.BatchCooking || in.noAhead {
		return in, h, prop
	}
	kept, wants := Merge(in.State, in.Target, Proposal{}).wants(), Merge(in.State, in.Target, prop).wants()
	var was *dayCost // of prop, made for the first walk
	failed := 0
	for i := range wants {
		if wants[i].met || wants[i].rule.weekly() {
			continue
		}
		for _, b := range h.daysBefore(i, wants, kept) {
			if failed == dayBeforeWalks {
				return in, h, prop
			}
			if was == nil {
				c := dayCostOf(in, prop, true)
				was = &c
			}
			try := in
			try.before = append(slices.Clone(in.before), b)
			if th, tp, err := walkWeek(try); err == nil {
				got, c := Merge(in.State, in.Target, tp).wants(), dayCostOf(in, tp, true)
				if got[i].met && !losesWant(wants, got) && !c.dearer(*was, in.MaxCookDays == 0) {
					in, h, prop, wants, was = try, th, tp, got, &c
					break
				}
			}
			failed++
		}
	}
	return in, h, prop
}

// aheadHolds reports whether the plan with a cook on the day before meets a want that the
// plain one misses, misses none that one meets and is not dearer.
func (in ChooseInput) aheadHolds(ahead, plain Proposal) bool {
	got, was := Merge(in.State, in.Target, ahead).wants(), Merge(in.State, in.Target, plain).wants()
	return losesWant(got, was) && !losesWant(was, got) && !dayCostOf(in, ahead, true).dearer(dayCostOf(in, plain, true), in.MaxCookDays == 0)
}

// dearer reports whether c repeats more dishes on a day than was or loses anything
// else (lost). A cooking time more is none where the wish limits no cooking days (free).
func (c dayCost) dearer(was dayCost, free bool) bool {
	return c.repeats > was.repeats || slices.ContainsFunc(c.lost(was), func(why string) bool { return !free || why != "cooking_times" })
}

// losesWant reports whether a want met in was, of the same week, is missed in got.
func losesWant(was, got []ruleMeal) bool {
	for i := range was {
		if was[i].met && !got[i].met {
			return true
		}
	}
	return false
}

// daysBefore are the cooks on the day before that may meet the missed want n: for a
// lunch or dinner c of its day the wanted dishes that keep until c and leave the other
// meals no more than one dish cooked on the day can meet, with the wants met now. A cook
// that takes the last cooking time of the day before stays where it is and keeps what
// its own meals want. What a kept meal meets (kept) asks for nothing.
func (h *planner) daysBefore(n int, wants, kept []ruleMeal) (out []dayBefore) {
	date := wants[n].cells[0].Date
	eve, day := date.AddDate(0, 0, -1), dayOf(date)
	if !h.s.cooksOn(date) || !h.s.cookFull(date, len(h.occasions[day])) || h.s.cookFull(eve, len(h.x.occasions[day-1])) {
		return nil
	}
	on := func(day int) (meals []plate.CellKey) {
		return slices.DeleteFunc(slices.Clone(h.open), func(o plate.CellKey) bool { return dayOf(o.Date) != day })
	}
	light := func(o plate.CellKey) bool { return h.x.mealOf(o.SlotID) != mealFull }
	meals := slices.DeleteFunc(on(day), light)
	var asked, own []ruleMeal // of the day, and of the day before
	for j, m := range wants {
		if d := dayOf(m.cells[0].Date); m.rule.weekly() || kept[j].met || (!m.met && j != n) {
			continue
		} else if d == day {
			asked = append(asked, m)
		} else if d == day-1 {
			own = append(own, m)
		}
	}
	// meets is the wants of the day a dish meets on one of the meals, a bit for each.
	meets := func(id int64, meals ...plate.CellKey) (bits uint64) {
		for j, m := range asked {
			if m.rule.foods[id] && slices.ContainsFunc(m.cells, func(c plate.CellKey) bool { return slices.ContainsFunc(meals, c.Equal) }) {
				bits |= 1 << j
			}
		}
		return bits
	}
	busy := h.s.cookFull(eve, len(h.occasions[day-1]))
	for _, cook := range on(day - 1) {
		if !h.occasions[day-1][idOf(cook)] && (busy || light(cook)) {
			continue
		}
		before := func(c plate.CellKey) bool { return plate.Before(c, cook, h.order) }
		fed := 1 + len(slices.DeleteFunc(slices.DeleteFunc(on(day-1), light), before)) // the meals the batch feeds
		for i, c := range meals {
			rest := slices.Delete(slices.Clone(meals), i, i+1)
			second := map[uint64]bool{0: true} // what a dish cooked on the day meets
			for id, f := range h.s.Foods {
				if bits := meets(id, rest...); bits != 0 && !second[bits] && !h.s.cookFull(date, len(h.x.occasions[day])) {
					second[bits] = slices.ContainsFunc(rest, func(o plate.CellKey) bool { return h.freshAt(f, o, asked) })
				}
			}
			foods := map[int64]bool{}
			for id, f := range h.s.Foods {
				bits := meets(id, c)
				both := func(b uint64) bool { return second[b] && bits|b == 1<<len(asked)-1 }
				if bits != 0 && slices.ContainsFunc(slices.Collect(maps.Keys(second)), both) &&
					fed <= h.s.Settings.MaxDishMeals() && (f.Groups.FishG < minMealG || fed <= DGEFishMaxMeals) &&
					h.freshAt(f, cook, asked) && !h.s.refusesAt(f, c) && h.s.feedsUntil(f, cook, c) &&
					!slices.ContainsFunc(own, func(m ruleMeal) bool { return !before(m.cells[0]) && !m.rule.foods[id] }) {
					foods[id] = true
				}
			}
			if len(foods) > 0 {
				out = append(out, dayBefore{cook, c, foods})
			}
		}
	}
	return out
}

// freshAt reports whether f can be cooked on c and repeats no dish, or one that a
// standing want of these names and so takes again.
func (h *planner) freshAt(f FoodFacts, c plate.CellKey, wants []ruleMeal) bool {
	return h.mainCandidate(f, c) && !h.s.tooSlow(f, c) && (!h.repeatsAt(f, c) || slices.ContainsFunc(wants, func(m ruleMeal) bool {
		return m.rule.Standing && m.rule.names() && m.rule.foods[f.ID]
	}))
}

// cookedBefore are the dishes one of which the walk cooks for the meal c the day before.
func (h *planner) cookedBefore(c plate.CellKey) map[int64]bool {
	for _, b := range h.in.before {
		if b.meal.Equal(c) {
			return b.foods
		}
	}
	return nil
}
