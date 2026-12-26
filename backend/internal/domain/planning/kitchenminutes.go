package planning

import (
	"maps"
	"slices"
	"time"

	"github.com/jaltszeimer/plantry/backend/internal/domain/profile"
)

// The kitchen minutes (KIT-1) are the time the household has for cooking on a
// day. Which of a recipe's times they count is the kitchen's own choice
// (Profile.MinutesCount): the preparation time (the minutes somebody has to
// do something, the default) or preparation and cooking time together.

// KitchenMinutes is the minutes a cook of f counts against the kitchen
// minutes, 0 when the recipe has no time recorded (unknown minutes never
// exceed them). A recipe without a recorded preparation time counts with the
// only time it has: an import that knows one time only stores it as the
// cooking time, so nothing says how much of it is hands-on.
func (s State) KitchenMinutes(f FoodFacts) int {
	if !f.Composed() || f.Minutes <= 0 {
		return 0
	}
	if s.Profile.MinutesCount == profile.CountTotal || !f.PrepKnown {
		return f.Minutes
	}
	return f.PrepMinutes
}

// kitchenLimit is the kitchen minutes of a cook on d that feeds plates
// plates: the weekday ones, the weekend ones on Saturday and Sunday and on a
// batch cook day (a recipe for at least batchDayPlates plates). 0: none set.
func (s State) kitchenLimit(d time.Time, plates int) int {
	p := s.Profile
	if p.MinutesWeekday == 0 {
		return 0
	}
	if wd := d.Weekday(); wd == time.Saturday || wd == time.Sunday || plates >= batchDayPlates {
		return p.MinutesWeekend
	}
	return p.MinutesWeekday
}

// cookPlates is the plates the recipe of a cook is for, as the planner counts
// them when it grants a batch cook day the weekend minutes: its reference
// portions over the household's portions or, when they differ, the eaters of
// the plate on the cook's cell (1 without batch cooking).
func (x *index) cookPlates(ev cookEvent) int {
	f := x.s.Foods[ev.foodID]
	n := x.s.householdPlates(f)
	if !x.s.Settings.BatchCooking {
		return n
	}
	for _, pi := range x.byCell[idOf(ev.cell)] {
		if e := x.s.Plates[pi].Eaters; e > 0 {
			n = max(n, int((f.ReferencePortions+epsilon)/e))
		}
	}
	return n
}

// kitchenIssues reports S11 `kitchen_minutes_exceeded` for every day of the
// window whose cooks together take more kitchen minutes than the day has: one
// issue a day, in date order, no options. The day's minutes are the planner's
// own (kitchenLimit: a batch cook day gets the weekend ones), so a generated
// week is not marked for what the planner allowed. Params: minutes (the
// day's), max, count (what the minutes count) and, when one meal's cooking
// alone is over, its slot_id. Cooks on routine cells are the household's own
// habit and do not count, as for H2.
func (x *index) kitchenIssues() []Issue {
	if x.s.Profile.MinutesWeekday == 0 {
		return nil
	}
	type dayUse struct {
		date   time.Time
		plates int
		cells  map[int64]int
	}
	days := map[int]*dayUse{}
	for _, ev := range x.cooks {
		m := x.s.KitchenMinutes(x.s.Foods[ev.foodID])
		if m == 0 || !x.s.Window.Contains(ev.cell.Date) || x.routine(ev.cell) {
			continue
		}
		d := days[dayOf(ev.cell.Date)]
		if d == nil {
			d = &dayUse{date: ev.cell.Date, cells: map[int64]int{}}
			days[dayOf(ev.cell.Date)] = d
		}
		d.cells[ev.cell.SlotID] += m
		d.plates = max(d.plates, x.cookPlates(ev))
	}
	count := x.s.Profile.MinutesCount
	if count == "" {
		count = profile.CountPreparation
	}
	var out []Issue
	for _, key := range slices.Sorted(maps.Keys(days)) {
		d := days[key]
		limit := x.s.kitchenLimit(d.date, d.plates)
		total := 0
		var slot int64
		for _, id := range slices.Sorted(maps.Keys(d.cells)) {
			total += d.cells[id]
			if d.cells[id] > limit && (slot == 0 || d.cells[id] > d.cells[slot]) {
				slot = id
			}
		}
		if total <= limit {
			continue
		}
		is := issue("S11", CodeKitchenMinutes, SeveritySoft).onDate(d.date).
			with("minutes", total).with("max", limit).with("count", string(count))
		if slot != 0 {
			is = is.with("slot_id", slot)
		}
		out = append(out, is)
	}
	return out
}
