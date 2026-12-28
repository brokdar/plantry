package planning

import (
	"maps"
	"slices"
	"time"

	"github.com/jaltszeimer/plantry/backend/internal/domain/food"
	"github.com/jaltszeimer/plantry/backend/internal/domain/plate"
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

// KitchenLimit is the kitchen minutes of day d when its largest cook feeds
// plates plates (profile.Kitchen.Allowance: a batch cook day is a cook for at
// least batchDayPlates plates). 0: none set.
func (s State) KitchenLimit(d time.Time, plates int) int {
	p := s.Profile
	if p.MinutesWeekday == 0 {
		return 0
	}
	k := profile.Kitchen{MinutesWeekday: p.MinutesWeekday, MinutesWeekend: p.MinutesWeekend, MinutesByDay: p.MinutesByDay}
	return k.Allowance(d.Weekday(), plates >= batchDayPlates)
}

// cookPlates is the plates a cook feeds, for the batch cook day's minutes: the
// plates that eat its session, and never fewer than the planner's own count
// when it picked the recipe (its reference portions over the household's
// portions or the eaters of the plate on the cook's cell; 1 without batch
// cooking), so a generated week is not marked for what the planner allowed.
func (x *index) cookPlates(ev cookEvent) int {
	f := x.s.Foods[ev.foodID]
	n := x.s.householdPlates(f)
	if ev.session >= 0 {
		n = max(n, len(x.links[x.s.Sessions[ev.session].ref()]))
	}
	if !x.s.Settings.BatchCooking || !x.s.batchFeeds(f) {
		return n
	}
	for _, pi := range x.byCell[idOf(ev.cell)] {
		if e := x.s.Plates[pi].Eaters; e > 0 {
			n = max(n, int((f.ReferencePortions+epsilon)/e))
		}
	}
	return n
}

// kitchenDay is what the cooks of one day take of its kitchen minutes.
type kitchenDay struct {
	date time.Time
	// minutes of all cooks, and of each cook cell (by slot).
	minutes int
	cells   map[int64]int
	// plates is the most plates one cook of the day feeds (cookPlates).
	plates int
}

// kitchenDays is the kitchen minutes each day of the window cooks. Cooks on
// routine cells are the household's own habit and do not count, as for H2;
// a recipe without minutes counts nothing.
func (x *index) kitchenDays() map[int]*kitchenDay {
	days := map[int]*kitchenDay{}
	for _, ev := range x.cooks {
		m := x.s.KitchenMinutes(x.s.Foods[ev.foodID])
		if m == 0 || !x.s.Window.Contains(ev.cell.Date) || x.routine(ev.cell) {
			continue
		}
		d := days[dayOf(ev.cell.Date)]
		if d == nil {
			d = &kitchenDay{date: ev.cell.Date, cells: map[int64]int{}}
			days[dayOf(ev.cell.Date)] = d
		}
		d.minutes += m
		d.cells[ev.cell.SlotID] += m
		d.plates = max(d.plates, x.cookPlates(ev))
	}
	return days
}

// overDayWith reports whether one more cook of f for the plate on c, with no
// session of its own, takes c's day over its kitchen minutes (days:
// kitchenDays of x; less: the minutes of a cook of the day that f replaces).
func (x *index) overDayWith(days map[int]*kitchenDay, f FoodFacts, c plate.CellKey, less int) bool {
	m := x.s.KitchenMinutes(f)
	if m == 0 || x.routine(c) {
		return false
	}
	used, plates := 0, x.cookPlates(cookEvent{foodID: f.ID, cell: c, session: -1})
	if d := days[dayOf(c.Date)]; d != nil {
		used, plates = d.minutes-less, max(plates, d.plates)
	}
	limit := x.s.KitchenLimit(c.Date, plates)
	return limit > 0 && used+m > limit
}

// kitchenIssues reports S11 `kitchen_minutes_exceeded` for every day of the
// window whose cooks together take more kitchen minutes than the day has: one
// issue a day, in date order, no options. The day's minutes are the planner's
// own (KitchenLimit). Params: minutes
// (the day's), max, count (what the minutes count) and, when one meal's
// cooking alone is over, its slot_id.
func (x *index) kitchenIssues() []Issue {
	if x.s.Profile.MinutesWeekday == 0 {
		return nil
	}
	days := x.kitchenDays()
	count := x.s.Profile.MinutesCount
	if count == "" {
		count = profile.CountPreparation
	}
	var out []Issue
	for _, key := range slices.Sorted(maps.Keys(days)) {
		d := days[key]
		limit := x.s.KitchenLimit(d.date, d.plates)
		if d.minutes <= limit {
			continue
		}
		var slot int64
		for _, id := range slices.Sorted(maps.Keys(d.cells)) {
			if d.cells[id] > limit && (slot == 0 || d.cells[id] > d.cells[slot]) {
				slot = id
			}
		}
		is := issue("S11", CodeKitchenMinutes, SeveritySoft).onDate(d.date).
			with("minutes", d.minutes).with("max", limit).with("count", string(count))
		if slot != 0 {
			is = is.with("slot_id", slot)
		}
		out = append(out, is)
	}
	return out
}

// kitchenPart is one thing of a proposal the day's kitchen minutes depend on:
// a session (its key, food and cook cell), a plate (its cell and eaters) or a
// component (its food and the session it eats).
type kitchenPart struct {
	key      string
	food     int64
	day      int
	slot     int64
	portions float64
}

// kitchenUse is the kitchen minutes the plan so far cooks on day d and the
// most plates one of those cooks feeds: the state and the proposal together.
// It is kept while the proposal's sessions, plates and components are the same.
func (h *planner) kitchenUse(d time.Time) (minutes, plates int) {
	if h.s.Profile.MinutesWeekday == 0 {
		return 0, 0
	}
	now := h.kitchenNow[:0]
	for _, ss := range h.prop.Sessions {
		now = append(now, kitchenPart{key: ss.Key, food: ss.FoodID, day: dayOf(ss.CookDate), slot: ss.CookSlotID})
	}
	for _, p := range h.prop.Plates {
		now = append(now, kitchenPart{day: dayOf(p.Date), slot: p.SlotID, portions: p.Eaters})
		for _, c := range p.Components {
			now = append(now, kitchenPart{key: c.SessionKey, food: c.FoodID, slot: c.SessionID, portions: c.Portions})
		}
	}
	if h.kitchen == nil || !slices.Equal(now, h.kitchenOf) {
		h.kitchen = newIndex(Merge(h.s, h.in.Target, h.prop), h.in.Target).kitchenDays()
		h.kitchenOf, now = now, h.kitchenOf
	}
	h.kitchenNow = now
	if k := h.kitchen[dayOf(d)]; k != nil {
		return k.minutes, k.plates
	}
	return 0, 0
}

// overDay reports whether one more cook of f on c takes c's day over its
// kitchen minutes, counting what the plan already cooks that day (extra: the
// minutes of cooks not in the proposal yet). A preference, never a gate: where
// nothing fits the meal is still filled and the day's hint says so. A recipe
// without minutes never counts.
func (h *planner) overDay(f FoodFacts, c plate.CellKey, extra int) bool {
	m := h.s.KitchenMinutes(f)
	if m == 0 {
		return false
	}
	used, plates := h.kitchenUse(c.Date)
	limit := h.s.KitchenLimit(c.Date, max(plates, h.batchPlates(f, c)))
	return limit > 0 && used+extra+m > limit
}

// reserved is a cook the walk expects on a day after the pick it is at: the
// cell it is cooked for and the least kitchen minutes a recipe for it takes.
type reserved struct {
	cell    plate.CellKey
	minutes int
}

// reserveFor is the kitchen minutes the meals after c still need on c's day:
// the reserved cooks whose cell is not filled yet.
func (h *planner) reserveFor(c plate.CellKey) int {
	n := 0
	for _, r := range h.reserve[idOf(c)] {
		if !h.done[idOf(r.cell)] {
			n += r.minutes
		}
	}
	return n
}

// kitchenReserve reads from a finished walk which cooks came on each cook
// cell's day after the cell's own: the main of a later meal of the day and a
// light meal cooked ahead beside it. Each counts with the least kitchen minutes
// a recipe for its cell takes (fresh is a planner that has not walked), a side
// with none: a plate may go without.
func kitchenReserve(ran, fresh *planner) map[cellID][]reserved {
	eats := map[string][]plate.CellKey{}
	for _, p := range ran.prop.Plates {
		for _, c := range p.Components {
			if c.SessionKey != "" {
				eats[c.SessionKey] = append(eats[c.SessionKey], plate.CellKey{Date: p.Date, SlotID: p.SlotID})
			}
		}
	}
	least := func(c plate.CellKey, light bool) int {
		m := -1
		for _, f := range fresh.s.Foods {
			if (f.Role == food.RoleStandalone) != light || (!light && !isMain(f.Role, mealFull)) || !fresh.mainCandidate(f, c) {
				continue
			}
			if k := fresh.s.KitchenMinutes(f); m < 0 || k < m {
				m = k
			}
		}
		return max(m, 0)
	}
	out := map[cellID][]reserved{}
	var cooked []plate.CellKey
	for _, ss := range ran.prop.Sessions {
		at := plate.CellKey{Date: ss.CookDate, SlotID: ss.CookSlotID}
		f := ran.s.Foods[ss.FoodID]
		first := !slices.ContainsFunc(cooked, at.Equal)
		for _, c := range cooked {
			if dayOf(c.Date) != dayOf(at.Date) {
				continue
			}
			var r reserved
			switch cells := eats[ss.Key]; {
			case c.Equal(at) && len(cells) > 0 && !slices.ContainsFunc(cells, c.Equal):
				r = reserved{cell: cells[0], minutes: least(cells[0], f.Role == food.RoleStandalone)}
			case !c.Equal(at) && first && !sideRole(f.Role):
				r = reserved{cell: at, minutes: least(at, f.Role == food.RoleStandalone)}
			default:
				continue
			}
			if r.minutes > 0 {
				out[idOf(c)] = append(out[idOf(c)], r)
			}
		}
		if first {
			cooked = append(cooked, at)
		}
	}
	return out
}

// kitchenWalks is how often the walk is repeated for the kitchen minutes.
const kitchenWalks = 2

// planWithinMinutes walks again when the plan cooks a day over its kitchen
// minutes (KIT-1): every pick of the next walk leaves room for the cooks the
// walks before put on its day afterwards (kitchenReserve). A later plan is
// kept when it has fewer such days and fills no fewer meals; the walks end
// when one tells nothing new.
func planWithinMinutes(in ChooseInput, h *planner, prop Proposal) (*planner, Proposal) {
	over := func(p Proposal) int { return len(newIndex(Merge(in.State, in.Target, p), in.Target).kitchenIssues()) }
	was, ran := over(prop), h
	reserve := map[cellID][]reserved{}
	for range kitchenWalks {
		if was == 0 {
			break
		}
		next := newPlanner(in)
		next.forced = h.forced
		grew := false
		for c, rs := range kitchenReserve(ran, next) {
			for _, r := range rs {
				if !slices.ContainsFunc(reserve[c], func(o reserved) bool { return o.cell.Equal(r.cell) }) {
					reserve[c], grew = append(reserve[c], r), true
				}
			}
		}
		if !grew {
			break
		}
		next.reserve = reserve
		again, err := next.plan()
		if err != nil {
			break
		}
		ran = next
		if next.empty = next.stranded; in.State.fewDays() {
			next.empty, next.crowded = next.unfed(again)
		}
		if n := over(again); n < was && len(again.Plates) >= len(prop.Plates) && len(next.empty) <= len(h.empty) {
			h, prop, was = next, again, n
		}
	}
	return h, prop
}
