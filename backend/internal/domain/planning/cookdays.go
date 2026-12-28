package planning

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jaltszeimer/plantry/backend/internal/domain/food"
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
	// S8 caps the next week's meals a batch is cooked for, those of a run apart
	// (runExempt).
	capped := func(fed []plate.CellKey, c plate.CellKey) bool {
		meals := map[int64]int{c.SlotID: 1}
		for _, o := range fed {
			meals[o.SlotID]++
		}
		n := 0
		for id, m := range meals {
			n += max(0, m-s.runDays(id))
		}
		return n > s.Settings.MaxDishMeals()
	}
	prop.Sessions = slices.Clone(prop.Sessions)
	for grew := true; grew; {
		merged := Merge(s, t, prop)
		fed, unfed := aheadMeals(merged, t)
		grew = false
		for _, u := range unfed {
			c, best, kind := u.cell, -1, plate.LinkKind("")
			for i, ss := range merged.Sessions {
				if k, ok := carries(s, ss.FoodID, ss.CookSession, c); ok && ss.Proposed() && (u.run == i || !u.behind) && !capped(fed[i], c) &&
					(u.run == i || best < 0 || plate.Before(merged.Sessions[best].CookCell(), ss.CookCell(), s.SlotOrder)) {
					if best, kind = i, k; u.run == i {
						break
					}
				}
			}
			if best < 0 {
				continue
			}
			i := slices.IndexFunc(prop.Sessions, func(ps ProposedSession) bool { return ps.Key == merged.Sessions[best].Key })
			prop.Sessions[i].Portions += s.Profile.HouseholdPortions
			if kind == plate.KindFrozen {
				prop.Sessions[i].FrozenPortions += s.Profile.HouseholdPortions
			}
			grew = true // the meals share the portions out again
			break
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
// them (pickSupply): in order, each from the latest batch that has enough. A
// meal of a slot with a run eats first from the batch of the meal before it, and
// the meals after it, also behind State.Ahead, eat on from its batch (eatOn).
// fed holds the meals per index of s.Sessions, unfed the meals left.
func aheadMeals(s State, t Target) (fed map[int][]plate.CellKey, unfed []aheadMeal) {
	x := newIndex(s, t)
	fed = map[int][]plate.CellKey{}
	runs, _ := x.runMeals()
	last := map[int64]int{} // per slot with a run, the batch of its latest meal
	count := func(i int, slotID int64) int {
		n := 0
		for k, m := range runs {
			if k.slot == slotID && k.batch == s.Sessions[i].ref() {
				n += m
			}
		}
		for _, c := range fed[i] {
			n += b2i(c.SlotID == slotID)
		}
		return n
	}
	// goesOn is the batch whose run c goes on with, -1 without one.
	goesOn := func(c plate.CellKey) int {
		want := s.runDays(c.SlotID)
		if want == 0 {
			return -1
		}
		i, ok := last[c.SlotID]
		if !ok {
			i = -1
			if ref, ok := lastBatch(s, c); ok {
				if si, known := x.byRef[ref]; known {
					i = si
				}
			}
		}
		if i < 0 || count(i, c.SlotID) >= want {
			return -1
		}
		if _, ok := carries(s, s.Sessions[i].FoodID, s.Sessions[i].CookSession, c); !ok {
			return -1
		}
		return i
	}
	free := map[int]map[plate.LinkKind]float64{}
	for i, ss := range s.Sessions {
		if s.barred(s.Foods[ss.FoodID]) == "" {
			left, frozen := x.spare(ss)
			free[i] = map[plate.LinkKind]float64{plate.KindLeftover: left, plate.KindFrozen: frozen}
		}
	}
	n := s.Profile.HouseholdPortions
	eaten := map[cellID]bool{}
	give := func(i int, c plate.CellKey) bool {
		k, ok := carries(s, s.Sessions[i].FoodID, s.Sessions[i].CookSession, c)
		if !ok || free[i][k]+epsilon < n {
			return false
		}
		free[i][k] -= n
		fed[i] = append(fed[i], c)
		eaten[idOf(c)], last[c.SlotID] = true, i
		return true
	}
	cells := slices.Concat(s.Ahead, s.AheadRun)
	for at, c := range cells {
		if x.mealOf(c.SlotID) != mealFull || eaten[idOf(c)] {
			continue
		}
		run, behind := goesOn(c), at >= len(s.Ahead)
		if run >= 0 && give(run, c) {
			continue
		}
		if behind {
			if run >= 0 {
				unfed = append(unfed, aheadMeal{c, run, true})
			}
			last[c.SlotID] = -1
			continue
		}
		best := -1
		for i, ss := range s.Sessions {
			if k, ok := carries(s, ss.FoodID, ss.CookSession, c); ok && free[i][k]+epsilon >= n &&
				(best < 0 || plate.Before(s.Sessions[best].CookCell(), ss.CookCell(), s.SlotOrder)) {
				best = i
			}
		}
		if best < 0 {
			unfed = append(unfed, aheadMeal{cell: c, run: run})
			last[c.SlotID] = -1
			continue
		}
		give(best, c)
		for _, o := range cells[at+1:] {
			if o.SlotID == c.SlotID && s.runDays(c.SlotID) > 0 && (count(best, c.SlotID) >= s.runDays(c.SlotID) || !give(best, o)) {
				break
			}
		}
	}
	return fed, unfed
}

// carries reports how a batch of food cooked as cook may feed the meal c of
// the next week: as a leftover within the main's keep days, or frozen when
// freezing is on, the main freezes and c is within the freezer keep days.
func carries(s State, foodID int64, cook plate.CookSession, c plate.CellKey) (plate.LinkKind, bool) {
	f := s.Foods[foodID]
	if !f.Composed() || !isMain(f.Role, mealFull) || s.refusesBatch(f, c.SlotID) {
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
// and the meals, [1] why with batch cooking, [2] why when the longest-keeping
// main does not keep that long, [3] why without batch cooking, [4] the meals
// after the week's first cooking day when [0] named the ones before it, [5]
// why for the meals before it, [6] why when a cooking day may cook once, [7]
// a batch cooked for the next week too, [8] is [5] when a batch of last week
// is left that they must not eat (barredBatchLines names it).
var cookDayWords = map[string][9]string{
	"en": {
		"You cook on %s only: %s stay empty.",
		" No batch of a cooking day could feed them and no dish made without heat fits.",
		" Leftovers would have to keep %d days, and the main that keeps longest in your library keeps %d.",
		" Batch cooking is off, so on the other days only dishes made without heat can be planned, and none fits.",
		"%s stay empty too.",
		" These days come before this week's first cooking day, and nothing cooked last week is left for them.",
		` "Cooking sessions per day" is 1, so a cooking day cooks one dish: at 2 it can cook a second dish for them.`,
		"%s cooked on %s is enough for next week's %s too: next week's plan eats it first.",
		" These days come before this week's first cooking day.",
	},
	"de": {
		"Du kochst nur %s: %s bleiben leer.",
		" Kein Vorrat eines Kochtags reicht dafür, und kein Gericht ohne Kochen passt.",
		" Reste müssten %d Tage halten, und das am längsten haltbare Hauptgericht deiner Rezepte hält %d.",
		" Vorkochen ist aus, deshalb gehen an den anderen Tagen nur Gerichte ohne Kochen, und keines passt.",
		"%s bleiben auch leer.",
		" Diese Tage liegen vor dem ersten Kochtag dieser Woche, und von letzter Woche ist nichts Gekochtes für sie übrig.",
		` „Kochtermine pro Tag“ steht auf 1, deshalb kocht ein Kochtag ein Gericht: bei 2 kann er ein zweites für sie kochen.`,
		"%s (gekocht %s) reicht auch für %s der nächsten Woche: der Plan der nächsten Woche isst es zuerst.",
		" Diese Tage liegen vor dem ersten Kochtag dieser Woche.",
	},
}

// cookDayOne turns a cookDayWords line about one meal into the singular.
var cookDayOne = map[string]*strings.Replacer{
	"en": strings.NewReplacer(" stay empty", " stays empty", "These days come", "This day comes", "feed them", "feed it", "for them", "for it"),
	"de": strings.NewReplacer(" bleiben", " bleibt", "Diese Tage liegen", "Dieser Tag liegt", "für sie", "dafür"),
}

// cookDayLines say which planned meals stay empty on days the household does
// not cook on, and why: the setting, and what is missing. The meals before the
// week's first cooking day are named apart: only a batch of the week before
// can feed them (carryAhead). A last line names the batches cooked for the
// next week too, also where the household cooks every day (fedAhead). barred are the meals a batch would have fed that the
// household must not eat (planner.barredCells).
func cookDayLines(s State, t Target, lang string, barred ...plate.CellKey) []string {
	if !s.someDays() {
		return carryLines(s, t, lang)
	}
	first := s.Window.Start
	for !s.Profile.CookDays.Cooks(first.Weekday()) && !first.After(s.Window.End) {
		first = first.AddDate(0, 0, 1)
	}
	var before, after []plate.CellKey
	for _, c := range emptyMeals(s, t) {
		switch {
		case s.Profile.CookDays.Cooks(c.Date.Weekday()):
		case c.Date.Before(first) && s.Settings.BatchCooking:
			before = append(before, c)
		default:
			after = append(after, c)
		}
	}
	w := cookDayWords[lang]
	days := cookDayShort(s, lang)
	and := map[string]string{"en": " and ", "de": " und "}[lang]
	keep := longestKeep(s)
	var out []string
	for i, cells := range [][]plate.CellKey{before, after} {
		if len(cells) == 0 {
			continue
		}
		var empty []string
		gap := 0
		for _, c := range cells {
			empty = append(empty, cellIn(s, c.Date, c.SlotID, lang))
			gap = max(gap, daysSinceCooking(s, c.Date))
		}
		empty = moreMeals(empty, lang)
		line := fmt.Sprintf(w[0], joinAnd(days, and), joinAnd(empty, and))
		if len(out) > 0 {
			line = fmt.Sprintf(w[4], joinAnd(empty, and))
		}
		switch {
		case !s.Settings.BatchCooking:
			line += w[3]
		case i == 0:
			if slices.ContainsFunc(cells, func(c plate.CellKey) bool { return slices.Contains(barred, c) }) {
				line += w[8]
			} else {
				line += w[5]
			}
			if keep < gap {
				line += fmt.Sprintf(w[2], gap, keep)
			}
		case keep < gap:
			line += fmt.Sprintf(w[2], gap, keep)
		case s.Settings.MaxCookOccasionsPerDay == 1:
			line += w[6]
		default:
			line += w[1]
		}
		if len(cells) == 1 {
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
		line += cookDayWords[lang][6]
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
		out = append(out, fmt.Sprintf(cookDayWords[lang][7], s.Foods[ss.FoodID].Name, cellIn(s, ss.CookDate, ss.CookSlotID, lang), joinAnd(cells, and)))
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

// longestKeep is the most keep days of a main the planner may cook.
func longestKeep(s State) int {
	out := 0
	for _, f := range s.Foods {
		if f.Composed() && f.Role == food.RoleMain && !f.Archived && !f.Never {
			out = max(out, s.Settings.KeepDays(f.KeepDays))
		}
	}
	return out
}
