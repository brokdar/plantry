package planning

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jaltszeimer/plantry/backend/internal/domain/diet"
	"github.com/jaltszeimer/plantry/backend/internal/domain/plate"
)

// Cooking days (Profile.CookDays, H2 no_cooking_day). A day the household
// does not cook on holds no cooking time: its meals eat batches cooked on a
// cooking day (within keep days, H3/H4) or are made without heat (NoHeat).
// The planner reads the day's cooking limit as 0 there (State.cookLimit), so
// every pick that respects max_cook_occasions_per_day respects the cooking
// days too.

// closeDays keeps the window within the week's cooking days
// (plan.max_cook_days_per_week, H2 too_many_cook_days): of the open days that
// can cook, as many as the limit leaves beside the days that cook already may
// cook (pickCookDays), and the others are closed (State.closed): they have no
// cooking time, like a day the household does not cook on. Without a limit, or
// with one those days do not pass, nothing is closed.
func (h *planner) closeDays() {
	limit, limited := h.s.weekCookLimit()
	if !limited {
		return
	}
	can, n := h.freeDays(h.s.Window.Start), max(limit-h.cookDays(), 0)
	if len(can) <= n {
		return
	}
	picked := h.pickCookDays(can, n)
	h.s.closed = map[int]bool{}
	for _, d := range can {
		if !slices.ContainsFunc(picked, d.Equal) {
			h.s.closed[dayOf(d)] = true
		}
	}
}

// pickCookDays picks the n days of can to cook on. Every choice is tried (at
// most 35 of seven days), and the best one leaves the fewest open meals out of
// reach of a cooking day's batch (a lunch or dinner no batch may feed is in reach
// only on a cooking day), then has the most kitchen minutes, then the
// freshest leftovers (the days spread over the week), then the earliest days.
func (h *planner) pickCookDays(can []time.Time, n int) []time.Time {
	limit, _ := h.s.weekCookLimit()
	plates := 1
	if h.s.Settings.BatchCooking {
		plates = batchDayPlates
	}
	days := h.s.Window.Days()
	meals, own, reach := make([]int, len(days)), make([]int, len(days)), make([]int, len(days))
	for i, d := range days {
		for _, c := range h.open {
			if dayOf(c.Date) != dayOf(d) {
				continue
			}
			if h.s.NoBatch[c.SlotID] && h.x.mealOf(c.SlotID) == mealFull {
				own[i]++
			} else {
				meals[i]++
			}
		}
		reach[i] = h.batchReach(d, limit)
	}
	var best []time.Time
	var bestScore [3]int
	try := func(pick []time.Time) {
		score, last := [3]int{}, -1
		for i, d := range days {
			picked := slices.ContainsFunc(pick, d.Equal)
			if cooks := len(h.occasions[dayOf(d)]); picked || (cooks > 0 && !h.s.cookFull(d, cooks)) {
				last = i
			}
			if picked {
				score[1] -= h.s.KitchenLimit(d, plates)
			}
			if last != i {
				score[0] += own[i]
			}
			if last < 0 || i-last > reach[last] {
				score[0] += meals[i]
			} else {
				score[2] += (i - last) * (i - last)
			}
		}
		if best == nil || slices.Compare(score[:], bestScore[:]) < 0 {
			best, bestScore = slices.Clone(pick), score
		}
	}
	var choose func(from int, pick []time.Time)
	choose = func(from int, pick []time.Time) {
		if len(pick) == n {
			try(pick)
			return
		}
		for i := from; i < len(can); i++ {
			choose(i+1, append(pick, can[i]))
		}
	}
	choose(0, make([]time.Time, 0, n))
	return best
}

// batchReach is how many days after d a batch cooked on d still feeds a lunch
// or dinner: the keep days that `dishes` of the mains the day can cook without
// repeating one have (or all of them, when it can cook fewer), since the
// cooking days of a week do not all cook its longest-keeping dish. 0 without
// batch cooking.
func (h *planner) batchReach(d time.Time, dishes int) int {
	if !h.s.Settings.BatchCooking {
		return 0
	}
	var keep []int
	for _, f := range h.s.Foods {
		if slices.ContainsFunc(h.open, func(c plate.CellKey) bool {
			return dayOf(c.Date) == dayOf(d) && h.x.mealOf(c.SlotID) == mealFull && h.mainCandidate(f, c) && !h.repeatsAt(f, c)
		}) {
			keep = append(keep, h.s.Settings.KeepDays(f.KeepDays))
		}
	}
	if len(keep) == 0 {
		return 0
	}
	slices.Sort(keep)
	return keep[max(len(keep)-dishes, 0)]
}

// reopenDay opens the closed day d when the days that cook and the ones from d
// on that still may leave the week's limit a cooking day: a day meant to cook
// was fed by batches, or nothing could be cooked on it.
func (h *planner) reopenDay(d time.Time) {
	if limit, _ := h.s.weekCookLimit(); h.s.closed[dayOf(d)] && h.cookDays()+len(h.freeDays(d)) < limit {
		delete(h.s.closed, dayOf(d))
	}
}

// freeDays are the days from from on that may cook and do not yet, and on which
// a recipe can be cooked for a meal left to plan.
func (h *planner) freeDays(from time.Time) []time.Time {
	var out []time.Time
	for _, c := range h.open {
		if h.done[idOf(c)] || c.Date.Before(from) || len(h.occasions[dayOf(c.Date)]) > 0 || !h.s.cooksOn(c.Date) || slices.ContainsFunc(out, c.Date.Equal) {
			continue
		}
		if h.canCook(c) {
			out = append(out, c.Date)
		}
	}
	return out
}

// canCook reports whether any recipe may be cooked for c (its kind of meal,
// the diet, the minutes of its day with the Chef on).
func (h *planner) canCook(c plate.CellKey) bool {
	for _, f := range h.s.Foods {
		if h.mainCandidate(f, c) {
			return true
		}
	}
	return false
}

// tooShort are the open cells whose day is too short for every recipe: when
// one stays empty, the plan's own note names the minutes.
func (h *planner) tooShort() []plate.CellKey {
	return slices.DeleteFunc(slices.Clone(h.open), func(c plate.CellKey) bool { return h.canCook(c) || h.onlyTimeBlocks(c) == 0 })
}

// carryAhead cooks prop's batches for the lunches and dinners of the next week
// before its first cooking day too (State.Ahead): each such meal no batch
// feeds yet (aheadMeals) adds its portions to the latest batch of a main that
// still feeds it within its keep days (or frozen, when freezing is on and the
// main freezes). It runs on the finished plan: a dish swapped later would leave
// the portions without their batch. The portions stay on the batch, with no
// plate: the next week's generation reads the batch as an earlier session with
// free portions and eats it first (pickSupply). A saved week is never changed
// by a later one. A plate of the next week eats a portion of the main per eater
// and no side of it (an earlier batch feeds its main only), so only the main
// grows.
func carryAhead(s State, t Target, prop Proposal) Proposal {
	if !s.Settings.BatchCooking || len(s.Ahead) == 0 {
		return prop
	}
	// load is how many of the next week's meals that S8 counts the dish has with
	// c, those of a run apart (runExempt): what this week ate of its days is no
	// longer free.
	load := func(merged State, dish int64, fed []plate.CellKey, c plate.CellKey) int {
		meals := map[int64]int{c.SlotID: 1}
		for _, o := range fed {
			meals[o.SlotID]++
		}
		n := 0
		for id, m := range meals {
			free := s.runDays(id)
			if free > 0 {
				free = max(0, free-inARow(merged.slotMeals(id), s.mealDish(dish), s.Window.End.AddDate(0, 0, 1)))
			}
			n += max(0, m-free)
		}
		return n
	}
	count := func(fed map[int][]plate.CellKey) (n int) {
		for _, cells := range fed {
			n += len(cells)
		}
		return n
	}
	// grow adds the portions for the first of the unfed meals a batch can feed: the
	// batch of the run the meal goes on with, then the latest whose dish the week
	// holds less often than S8 allows, then, before the meal stays empty, the one
	// it holds the fewest times.
	grow := func(merged State, fed map[int][]plate.CellKey, unfed []aheadMeal) (Proposal, bool) {
		type feeder struct{ i, over int }
		for _, u := range unfed {
			var can []feeder
			for i, ss := range merged.Sessions {
				if _, ok := carries(s, ss.FoodID, ss.CookSession, u.cell); !ok || !ss.Proposed() || (u.run != i && u.behind) {
					continue
				}
				over := max(0, load(merged, ss.FoodID, fed[i], u.cell)-s.Settings.MaxDishMeals())
				if over > 0 && (u.behind || !s.fewDays()) {
					continue
				}
				if u.run == i && over == 0 {
					over = -1
				}
				can = append(can, feeder{i, over})
			}
			slices.SortStableFunc(can, func(a, b feeder) int {
				return cmp.Or(cmp.Compare(a.over, b.over), plate.Compare(merged.Sessions[b.i].CookCell(), merged.Sessions[a.i].CookCell(), s.SlotOrder))
			})
			for _, f := range can {
				kind, _ := carries(s, merged.Sessions[f.i].FoodID, merged.Sessions[f.i].CookSession, u.cell)
				i := slices.IndexFunc(prop.Sessions, func(ps ProposedSession) bool { return ps.Key == merged.Sessions[f.i].Key })
				next := prop
				next.Sessions = slices.Clone(prop.Sessions)
				next.Sessions[i].Portions += s.Profile.HouseholdPortions
				if kind == plate.KindFrozen {
					next.Sessions[i].FrozenPortions += s.Profile.HouseholdPortions
				}
				// The meals share the portions out again: one more must be fed.
				if more, _ := aheadMeals(Merge(s, t, next), t); count(more) > count(fed) {
					return next, true
				}
			}
		}
		return prop, false
	}
	for grew := true; grew; {
		merged := Merge(s, t, prop)
		fed, unfed := aheadMeals(merged, t)
		if s.fewDays() {
			prop = freshBatches(s, prop, unfed)
			merged = Merge(s, t, prop)
		}
		prop, grew = grow(merged, fed, unfed)
	}
	return prop
}

// freshBatches gives each main that prop cooks for one plate alone (a swap's)
// a batch of its own where that would feed one of the unfed meals, so that it
// can grow.
func freshBatches(s State, prop Proposal, unfed []aheadMeal) Proposal {
	for i, p := range prop.Plates {
		for j, c := range p.Components {
			cook := plate.CookSession{FoodID: c.FoodID, CookDate: p.Date, CookSlotID: p.SlotID}
			if p.PlateID != 0 || c.SessionKey != "" || c.SessionID != 0 || c.Portions <= 0 || !slices.ContainsFunc(unfed, func(u aheadMeal) bool {
				_, ok := carries(s, c.FoodID, cook, u.cell)
				return ok && !u.behind
			}) {
				continue
			}
			prop = cloneProposal(prop)
			key := fmt.Sprintf("ahead-%d", i+1)
			prop.Sessions = append(prop.Sessions, ProposedSession{Key: key, FoodID: c.FoodID, CookDate: p.Date, CookSlotID: p.SlotID, Portions: c.Portions * p.eaters(s), Reason: "cooked for the next week too"})
			prop.Plates[i].Components[j].SessionKey = key
		}
	}
	return prop
}

// aheadMeal is a meal of the next week no batch has a portion for: run is the
// index of the batch whose run it would go on with, -1 without one, and behind
// says that only that batch may feed it (State.AheadRun).
type aheadMeal struct {
	cell   plate.CellKey
	run    int
	behind bool
}

// aheadMeals gives the lunches and dinners of State.Ahead the free portions of
// the plan s's batches, saved and proposed, as the next week's generation eats
// them (pickSupply): in order, each from the first of eatFirst that has enough. A
// meal of a slot with a run without a portion names the batch it would go on
// with, and one behind State.Ahead is named for that batch only. fed holds the
// meals per index of s.Sessions, unfed the meals left.
func aheadMeals(s State, t Target) (fed map[int][]plate.CellKey, unfed []aheadMeal) {
	x := newIndex(s, t)
	fed = map[int][]plate.CellKey{}
	// runs is, per slot with a run, the batch of its latest meal (-1: none) and
	// how many meals in a row ate its dish.
	type run struct{ batch, meals int }
	runs := map[int64]run{}
	for id := range s.SameDish {
		for _, m := range s.slotMeals(id) {
			if si, ok := x.byRef[m.batch]; !m.date.After(s.Window.End) && s.runDays(id) > 0 {
				runs[id] = run{-1, m.nth}
				if ok {
					runs[id] = run{si, m.nth}
				}
			}
		}
	}
	// goesOn is the batch whose run c goes on with, -1 without one.
	goesOn := func(c plate.CellKey) int {
		r, ok := runs[c.SlotID]
		if !ok || r.batch < 0 || r.meals >= s.runDays(c.SlotID) {
			return -1
		}
		if _, ok := carries(s, s.Sessions[r.batch].FoodID, s.Sessions[r.batch].CookSession, c); !ok {
			return -1
		}
		return r.batch
	}
	free := map[int]map[plate.LinkKind]float64{}
	for i, ss := range s.Sessions {
		if s.barred(s.Foods[ss.FoodID]) == "" {
			left, frozen := x.spare(ss)
			free[i] = map[plate.LinkKind]float64{plate.KindLeftover: left, plate.KindFrozen: frozen}
		}
	}
	n := s.Profile.HouseholdPortions
	meat := map[int]bool{} // the next week's meat days so far (H5)
	for at, c := range slices.Concat(s.Ahead, s.AheadRun) {
		if x.mealOf(c.SlotID) != mealFull {
			continue
		}
		best, kind, until := -1, plate.LinkKind(""), time.Time{}
		for i, ss := range s.Sessions {
			k, ok := carries(s, ss.FoodID, ss.CookSession, c)
			if !ok || free[i][k]+epsilon < n || (s.fewDays() && !meat[dayOf(c.Date)] && s.meatOver(ss.FoodID, len(meat)+1)) {
				continue
			}
			if u := s.until(s.Foods[ss.FoodID], ss.CookSession, k); best < 0 || s.eatFirst(ss.CookSession, s.Sessions[best].CookSession, u, until) {
				best, kind, until = i, k, u
			}
		}
		if best < 0 {
			if on, behind := goesOn(c), at >= len(s.Ahead); on >= 0 || !behind {
				unfed = append(unfed, aheadMeal{c, on, behind})
			}
			runs[c.SlotID] = run{batch: -1}
			continue
		}
		free[best][kind] -= n
		if s.Foods[s.Sessions[best].FoodID].DietClass == diet.Omnivore {
			meat[dayOf(c.Date)] = true
		}
		fed[best] = append(fed[best], c)
		r := runs[c.SlotID]
		if r.batch < 0 || s.mealDish(s.Sessions[r.batch].FoodID) != s.mealDish(s.Sessions[best].FoodID) {
			r.meals = 0
		}
		runs[c.SlotID] = run{best, r.meals + 1}
	}
	return fed, unfed
}

// aheadReach is how many of the next week's meals the window cooks for
// (State.Ahead) a batch the plan cooks could feed.
func (s State) aheadReach() (n int) {
	if !s.fewDays() || len(s.Ahead) == 0 {
		return 0
	}
	x := index{s: s}
	for _, c := range s.Ahead {
		n += b2i(x.mealOf(c.SlotID) == mealFull && slices.ContainsFunc(s.Sessions, func(ss Session) bool {
			if !ss.Proposed() {
				return false
			}
			_, ok := carries(s, ss.FoodID, ss.CookSession, c)
			return ok
		}))
	}
	return n
}

// keepsBatches reports whether a change keeps every meal that continues a run
// (State.SameDish), every meal of the next week a batch reaches and every want met.
func (e Evaluation) keepsBatches(before Evaluation) bool {
	return e.runs >= before.runs && e.ahead >= before.ahead && slices.Compare(e.wants[:], before.wants[:]) >= 0
}

// eatFirst reports whether a meal eats from batch a before batch b, both of an
// earlier week: the latest cooked one, on a household that cooks on some days
// only the one that spoils first (untilA, untilB), so that the other still
// feeds the days no fresh batch reaches.
func (s *State) eatFirst(a, b plate.CookSession, untilA, untilB time.Time) bool {
	if c := untilA.Compare(untilB); s.fewDays() && c != 0 {
		return c < 0
	}
	return plate.Before(b.CookCell(), a.CookCell(), s.SlotOrder)
}

// until is the last day a batch of f cooked as cook feeds a meal as kind.
func (s *State) until(f FoodFacts, cook plate.CookSession, kind plate.LinkKind) time.Time {
	if kind == plate.KindFrozen {
		return cook.CookDate.AddDate(0, 0, s.Settings.FreezerKeepDays)
	}
	return cook.CookDate.AddDate(0, 0, s.Settings.KeepDays(f.KeepDays))
}

// meatOver reports whether the dish on days days of a week is over its meat days
// (H5).
func (s *State) meatOver(foodID int64, days int) bool {
	limit := s.Profile.MeatDaysPerWeekMax
	return limit != nil && days > *limit && s.Foods[foodID].DietClass == diet.Omnivore
}

// carries reports how a batch of food cooked as cook may feed the meal c of
// the next week: as a leftover within the main's keep days, or frozen when
// freezing is on, the main freezes and c is within the freezer keep days.
func carries(s State, foodID int64, cook plate.CookSession, c plate.CellKey) (plate.LinkKind, bool) {
	f := s.Foods[foodID]
	if !f.Composed() || !isMain(f.Role, mealFull) || s.refusesAt(f, c) {
		return "", false
	}
	switch k := plate.Classify(c, cook, s.Settings.KeepDays(f.KeepDays)); k {
	case plate.KindLeftover:
		return k, true
	case plate.KindFrozen:
		return k, s.Settings.FreezingEnabled && f.Freezable && !c.Date.After(cook.CookDate.AddDate(0, 0, s.Settings.FreezerKeepDays))
	}
	return "", false
}

// cookDayNames are the household's cooking days in English, Monday first
// ("Wednesday and Sunday"), for the planner prompt and the repair text.
func cookDayNames(s State) string {
	var days []string
	for d := range 7 {
		if wd := time.Weekday((d + 1) % 7); s.Profile.CookDays.Cooks(wd) {
			days = append(days, wd.String())
		}
	}
	return joinAnd(days, " and ")
}

// cookDayWords are the cooking-day note in the notes' languages: [0] the days
// and the meals, [1] the meals that stay empty for another reason, [2] a batch
// cooked for the next week too, [3] what one more cooking time a day gives, [4]
// what freezing gives, [5] what another cooking day gives, [6] what freezing
// gives when it is too late for this week.
var cookDayWords = map[string][7]string{
	"en": {
		"You cook on %s only: %s stay empty.",
		"%s stay empty too.",
		"%s cooked on %s is enough for next week's %s too: next week's plan eats it first.",
		` "Cooking sessions per day" is 1, so a cooking day cooks one dish: at 2 it can cook a second dish for them.`,
		" With freezing on, portions frozen on the cooking day before can feed them.",
		" Another cooking day closer to them can feed them.",
		" With freezing on, portions frozen this week can feed them from next week on.",
	},
	"de": {
		"Du kochst nur %s: %s bleiben leer.",
		"%s bleiben auch leer.",
		"%s (gekocht %s) reicht auch für %s der nächsten Woche: der Plan der nächsten Woche isst es zuerst.",
		` „Kochtermine pro Tag“ steht auf 1, deshalb kocht ein Kochtag ein Gericht: bei 2 kann er ein zweites für sie kochen.`,
		" Mit Einfrieren können am Kochtag davor eingefrorene Portionen für sie reichen.",
		" Ein weiterer Kochtag näher an ihnen kann für sie reichen.",
		" Mit Einfrieren können diese Woche eingefrorene Portionen ab nächster Woche für sie reichen.",
	},
}

// emptyWords say why a meal between the cooking days stays empty (whyEmpty).
// {days} is the days a dish would have to keep, {keep} the most a dish of the
// library keeps, {weeks} the variety weeks.
var emptyWords = map[string]map[emptyReason]string{
	"en": {
		emptyNoBatches: " Batch cooking is off, so on the other days only dishes made without heat can be planned, and none fits.",
		emptyBarred:    " These days come before this week's first cooking day.",
		emptyNoneLeft:  " These days come before this week's first cooking day, and nothing cooked last week is left for them.",
		emptyKeep:      " Leftovers would have to keep {days} days, and the main that keeps longest in your library keeps {keep}.",
		emptyVariety:   " Leftovers would have to keep {days} days, and every main that keeps that long is on the plan already, this week or in the last {weeks} weeks.",
		emptyMeat:      " Leftovers would have to keep {days} days, and the mains that keep that long would go over your meat days.",
		emptyColdUsed:  " Every recipe made without heat that fits there was already on the plan in the last {weeks} weeks.",
		emptyOther:     " No batch of a cooking day could feed them and no dish made without heat fits.",
	},
	"de": {
		emptyNoBatches: " Vorkochen ist aus, deshalb gehen an den anderen Tagen nur Gerichte ohne Kochen, und keines passt.",
		emptyBarred:    " Diese Tage liegen vor dem ersten Kochtag dieser Woche.",
		emptyNoneLeft:  " Diese Tage liegen vor dem ersten Kochtag dieser Woche, und von letzter Woche ist nichts Gekochtes für sie übrig.",
		emptyKeep:      " Reste müssten {days} Tage halten, und das am längsten haltbare Hauptgericht deiner Rezepte hält {keep}.",
		emptyVariety:   " Reste müssten {days} Tage halten, und jedes Hauptgericht, das so lange hält, steht schon auf dem Plan, diese Woche oder in den letzten {weeks} Wochen.",
		emptyMeat:      " Reste müssten {days} Tage halten, und mit den Hauptgerichten, die so lange halten, wären es zu viele Fleischtage.",
		emptyColdUsed:  " Jedes Rezept ohne Kochen, das dort passt, stand in den letzten {weeks} Wochen schon auf dem Plan.",
		emptyOther:     " Kein Vorrat eines Kochtags reicht dafür, und kein Gericht ohne Kochen passt.",
	},
}

// cookDayOne turns a cooking-day line about one meal into the singular.
var cookDayOne = map[string]*strings.Replacer{
	"en": strings.NewReplacer(" stay empty", " stays empty", "These days come", "This day comes", "feed them", "feed it", "for them", "for it", "closer to them", "closer to it"),
	"de": strings.NewReplacer(" bleiben", " bleibt", "Diese Tage liegen", "Dieser Tag liegt", "für sie", "dafür", "näher an ihnen", "näher daran"),
}

// emptyReason is why a meal between the cooking days stays empty.
type emptyReason int

const (
	emptyOther     emptyReason = iota
	emptyNoBatches             // batch cooking is off
	emptyBarred                // the household must not eat the batch that is left (barredBatchLines names it)
	emptyNoneLeft              // before the first cooking day, and nothing cooked the week before is left
	emptyKeep                  // no main keeps that long
	emptyVariety               // the mains that do are on the plan already (H8)
	emptyMeat                  // the mains that do would go over the meat days (H5)
	emptyColdUsed              // a breakfast or snack whose recipes made without heat are used up
)

// emptyWhy is why a meal stays empty and the setting that would feed it: the
// index of its line in cookDayWords, 0 for none.
type emptyWhy struct {
	why  emptyReason
	help int
}

// whyEmpty is why the meal c of a day without cooking stays empty in the
// finished plan h was made of, with the days a batch would have to keep for it
// and the most a main keeps. A setting is named only when a dish of the library
// would then feed the meal within every other rule: one that changes what a
// cooking day cooks only when this run plans that day.
func (h *planner) whyEmpty(c plate.CellKey, barred []plate.CellKey) (why emptyWhy, gap, keep int) {
	gap = daysSinceCooking(h.s, c.Date)
	from := plate.CellKey{Date: c.Date.AddDate(0, 0, -gap), SlotID: c.SlotID}
	// some reports whether the household may cook such a main on o for c.
	some := func(o plate.CellKey, ok func(FoodFacts) bool) bool {
		for _, f := range h.s.Foods {
			if isMain(f.Role, mealFull) && h.mainCandidate(f, o) && !h.s.refusesAt(f, c) && ok(f) {
				return true
			}
		}
		return false
	}
	keeps := func(f FoodFacts) bool {
		days := h.s.Settings.KeepDays(f.KeepDays)
		if h.s.Settings.FreezingEnabled && f.Freezable {
			days = max(days, h.s.Settings.FreezerKeepDays)
		}
		keep = max(keep, days)
		return days >= gap
	}
	cooked := func(f FoodFacts) bool {
		return slices.ContainsFunc(h.s.Sessions, func(ss Session) bool { return ss.FoodID == f.ID && ss.CookDate.Equal(from.Date) })
	}
	free := func(f FoodFacts, o plate.CellKey) bool { return !h.repeatsAt(f, o) && !h.overMeat(f, c) }
	plans := func(d time.Time) bool {
		return !h.x.weekFull(d) && slices.ContainsFunc(h.x.t.Cells, func(o plate.CellKey) bool { return o.Date.Equal(d) })
	}
	switch {
	case !h.s.Settings.BatchCooking:
		return emptyWhy{why: emptyNoBatches}, gap, keep
	case h.x.mealOf(c.SlotID) == mealLight:
		if h.s.Settings.VarietyWeeks > 0 && h.coldUsedUp(h.x, c) {
			why.why = emptyColdUsed
		}
		return why, gap, keep
	case slices.ContainsFunc(barred, c.Equal):
		return emptyWhy{why: emptyBarred}, gap, keep
	case from.Date.Before(h.s.Window.Start) && !h.cookedSince(from.Date):
		return emptyWhy{why: emptyNoneLeft}, gap, keep
	case h.x.weekFull(from.Date): // the week's limit keeps the day from cooking
		return why, gap, keep
	case !some(from, keeps):
		if keep < gap {
			why.why = emptyKeep
		}
	case !some(from, func(f FoodFacts) bool { return keeps(f) && !h.repeatsAt(f, from) }):
		why.why = emptyVariety
	case !some(from, func(f FoodFacts) bool { return keeps(f) && free(f, from) }):
		why.why = emptyMeat
	case from.Date.Before(h.s.Window.Start): // last week's cooking is done
		return emptyWhy{why: emptyNoneLeft}, gap, keep
	case h.s.Settings.MaxCookOccasionsPerDay == 1 && len(h.x.occasions[dayOf(from.Date)]) > 0 && plans(from.Date):
		return emptyWhy{help: 3}, gap, keep
	}
	next := plate.CellKey{Date: from.Date.AddDate(0, 0, 7), SlotID: c.SlotID}
	canFreeze := !h.s.Settings.FreezingEnabled && gap <= h.s.Settings.FreezerKeepDays
	switch {
	case canFreeze && plans(from.Date) && some(from, func(f FoodFacts) bool {
		return f.Freezable && (free(f, from) || (cooked(f) && !h.overMeat(f, c)))
	}):
		why.help = 4
	case canFreeze && from.Date.Before(h.s.Window.Start) && plans(next.Date) && some(next, func(f FoodFacts) bool {
		return f.Freezable && (free(f, next) || cooked(f))
	}):
		why.help = 6
	case !h.x.weekFull(c.Date) && some(c, func(f FoodFacts) bool { return free(f, c) }):
		why.help = 5
	}
	return why, gap, keep
}

// cookedSince reports whether the days from d until the window cooked or ate a
// main of lunch or dinner.
func (h *planner) cookedSince(d time.Time) bool {
	for id, dates := range h.seen {
		if isMain(h.s.Foods[id].Role, mealFull) && slices.ContainsFunc(dates, func(at time.Time) bool { return !at.Before(d) && at.Before(h.s.Window.Start) }) {
			return true
		}
	}
	return false
}

// cookDayLines say which planned meals stay empty on days the household does
// not cook on, and why (whyEmpty), one line per reason. A last line names the
// batches cooked for the next week too, also where the household cooks every
// day (fedAhead). barred are the meals a batch would have fed that the
// household must not eat (planner.barredCells).
func cookDayLines(s State, t Target, lang string, barred ...plate.CellKey) []string {
	if !s.someDays() {
		return carryLines(s, t, lang)
	}
	type group struct {
		emptyWhy
		cells     []string
		gap, keep int
	}
	var groups []*group
	h := newPlanner(ChooseInput{State: s, Target: t})
	for _, c := range emptyMeals(s, t) {
		if s.Profile.CookDays.Cooks(c.Date.Weekday()) {
			continue
		}
		why, gap, keep := h.whyEmpty(c, barred)
		i := slices.IndexFunc(groups, func(g *group) bool { return g.emptyWhy == why })
		if i < 0 {
			i, groups = len(groups), append(groups, &group{emptyWhy: why})
		}
		g := groups[i]
		g.cells, g.gap, g.keep = append(g.cells, cellIn(s, c.Date, c.SlotID, lang)), max(g.gap, gap), max(g.keep, keep)
	}
	w := cookDayWords[lang]
	and := map[string]string{"en": " and ", "de": " und "}[lang]
	var out []string
	for i, g := range groups {
		empty := joinAnd(moreMeals(g.cells, lang), and)
		line := fmt.Sprintf(w[1], empty)
		if i == 0 {
			line = fmt.Sprintf(w[0], joinAnd(cookDayShort(s, lang), and), empty)
		}
		if g.help != 3 { // the line of the cooking times says why as well
			line += strings.NewReplacer("{days}", strconv.Itoa(g.gap), "{keep}", strconv.Itoa(g.keep), "{weeks}", strconv.Itoa(s.Settings.VarietyWeeks)).Replace(emptyWords[lang][g.why])
		}
		if g.help > 0 {
			line += w[g.help]
		}
		if len(g.cells) == 1 {
			line = cookDayOne[lang].Replace(line)
		}
		out = append(out, line)
	}
	return append(out, carryLines(s, t, lang)...)
}

// weekCookWords are the notes of the week's cooking-day limit: [0] the limit,
// [1] the same when the run's wish gives it, [2] the days that cook and the
// meals left empty, [3] why with batch cooking, [4] why without it, [5] a wish
// that goes over the setting, [6] one day of the limit and [7] several.
var weekCookWords = map[string][8]string{
	"en": {
		`You cook on at most %s a week ("Cooking days per week").`,
		`Your wish allows at most %s this week.`,
		" The week cooks on %s: %s stay empty.",
		" No batch cooked before could feed them and no dish made without heat fits.",
		" Batch cooking is off, so on the other days only dishes made without heat can be planned, and none fits.",
		`The week cooks on %d days because your wish allows up to %d; your setting "Cooking days per week" is %d, so the plan marks the meals beyond it.`,
		"1 day", "%d days",
	},
	"de": {
		"Du kochst an höchstens %s pro Woche („Kochtage pro Woche“).",
		"Dein Wunsch erlaubt diese Woche Kochen an höchstens %s.",
		" Gekocht wird am %s: %s bleiben leer.",
		" Kein Vorrat der Tage davor reicht dafür, und kein Gericht ohne Kochen passt.",
		" Vorkochen ist aus, deshalb gehen an den anderen Tagen nur Gerichte ohne Kochen, und keines passt.",
		"Diese Woche wird an %d Tagen gekocht, weil dein Wunsch bis zu %d erlaubt; deine Einstellung „Kochtage pro Woche“ steht auf %d, darum markiert der Plan die Mahlzeiten darüber.",
		"einem Tag", "%d Tagen",
	},
}

// weekCookLine says which planned meals stay empty in a week whose cooking-day
// limit kept days from cooking (planner.closeDays), and names the setting or
// the wish it comes from; "" for none. With batch cooking a meal of a cooking
// day whose cooking times are used is one of them too: another cooking day
// could have fed it (a short run names it in emptyMealLines). A week under its
// limit has the note when the limit closed a day (closed). A meal of other has
// its own reason.
func weekCookLine(s State, t Target, lang string, closed bool, other ...plate.CellKey) string {
	x := newIndex(s, t)
	limit, limited := s.weekCookLimit()
	if n := len(x.cookDays()); !limited || n == 0 || (n < limit && !closed) {
		return ""
	}
	var empty, days []string
	used := false
	for _, c := range emptyMeals(s, t) {
		n := len(x.occasions[dayOf(c.Date)])
		full := n > 0 && s.Settings.BatchCooking && distinctDays(t) >= minDGEDays && s.cookFull(c.Date, n)
		if (n > 0 && !full) || !s.Profile.CookDays.Cooks(c.Date.Weekday()) || slices.ContainsFunc(other, c.Equal) {
			continue
		}
		used = used || full
		empty = append(empty, cellIn(s, c.Date, c.SlotID, lang))
	}
	if len(empty) == 0 {
		return ""
	}
	for _, d := range x.cookDays() {
		days = append(days, lightWords[lang].weekdays[d.Weekday()])
	}
	w := weekCookWords[lang]
	why := w[3]
	if !s.Settings.BatchCooking {
		why = w[4]
	}
	and := map[string]string{"en": " and ", "de": " und "}[lang]
	line := fmt.Sprintf(w[2], joinAnd(days, and), joinAnd(moreMeals(empty, lang), and)) + why
	if used && s.Settings.MaxCookOccasionsPerDay == 1 {
		line += cookDayWords[lang][3]
	}
	if len(empty) == 1 {
		line = cookDayOne[lang].Replace(line)
	}
	return s.weekCookHead(lang) + line
}

// weekCookHead names the week's cooking-day limit and where it comes from, the
// setting or the run's wish.
func (s State) weekCookHead(lang string) string {
	w := weekCookWords[lang]
	head, count := w[0], w[6]
	if s.wishLifts() {
		head = w[1]
	}
	if limit, _ := s.weekCookLimit(); limit > 1 {
		count = fmt.Sprintf(w[7], limit)
	}
	return fmt.Sprintf(head, count)
}

// weekWishLine says that the week cooks on more days than the setting because
// the run's wish allows it; "" when it does not.
func weekWishLine(s State, lang string) string {
	n := len(newIndex(s, Target{}).cookDays())
	if !s.wishLifts() || n <= s.Settings.MaxCookDaysPerWeek {
		return ""
	}
	return fmt.Sprintf(weekCookWords[lang][5], n, s.WishCookDays, s.Settings.MaxCookDaysPerWeek)
}

// moreMeals shortens a list of meals to maxCookDayMeals and how many more.
func moreMeals(cells []string, lang string) []string {
	n := len(cells) - maxCookDayMeals
	if n <= 0 {
		return cells
	}
	return append(cells[:maxCookDayMeals:maxCookDayMeals], fmt.Sprintf(map[string]string{"en": "%d more meals", "de": "%d weitere Mahlzeiten"}[lang], n))
}

// carryLines name the run's batches that are cooked for the next week's meals
// before its first cooking day too (carryAhead).
func carryLines(s State, t Target, lang string) []string {
	if !s.Settings.BatchCooking || len(s.Ahead) == 0 {
		return nil
	}
	fed, _ := aheadMeals(s, t)
	and := map[string]string{"en": " and ", "de": " und "}[lang]
	var out []string
	for i, ss := range s.Sessions {
		if len(fed[i]) == 0 || !ss.Proposed() {
			continue
		}
		var cells []string
		for _, c := range fed[i] {
			cells = append(cells, cellIn(s, c.Date, c.SlotID, lang))
		}
		out = append(out, fmt.Sprintf(cookDayWords[lang][2], s.Foods[ss.FoodID].Name, cellIn(s, ss.CookDate, ss.CookSlotID, lang), joinAnd(cells, and)))
	}
	return out
}

// maxCookDayMeals bounds the meals the cooking-day note names.
const maxCookDayMeals = 6

// joinAnd joins items as "a, b and c".
func joinAnd(items []string, and string) string {
	if len(items) < 2 {
		return strings.Join(items, "")
	}
	return strings.Join(items[:len(items)-1], ", ") + and + items[len(items)-1]
}

// daysSinceCooking is how many days lie between d and the latest cooking day
// before it (at most 7: every week has one).
func daysSinceCooking(s State, d time.Time) int {
	for n := 1; n < 7; n++ {
		if s.Profile.CookDays.Cooks(d.AddDate(0, 0, -n).Weekday()) {
			return n
		}
	}
	return 7
}
