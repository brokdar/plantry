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

// carryAhead cooks the window's batches for the lunches and dinners of the
// next week before its first cooking day too (State.Ahead): each such meal
// adds its portions to the latest batch of a main that still feeds it within
// its keep days (or frozen, when freezing is on and the main freezes). The
// portions stay on the batch, with no plate: the next week's generation reads
// the batch as an earlier session with free portions and eats it first
// (pickSupply). A saved week is never changed by a later one. A plate of the
// next week eats a portion of the main per eater and no side of it (an
// earlier batch feeds its main only), so only the main grows.
func (h *planner) carryAhead() {
	if !h.s.Settings.BatchCooking {
		return
	}
	cell := func(ps ProposedSession) plate.CellKey { return plate.CellKey{Date: ps.CookDate, SlotID: ps.CookSlotID} }
	meals := map[int]int{} // the next week's meals each batch is cooked for (S8 caps them)
	for _, c := range h.s.Ahead {
		if h.x.mealOf(c.SlotID) != mealFull {
			continue
		}
		best, kind := -1, plate.LinkKind("")
		for i, ps := range h.prop.Sessions {
			cook := plate.CookSession{FoodID: ps.FoodID, CookDate: ps.CookDate, CookSlotID: ps.CookSlotID}
			if k, ok := carries(h.s, ps.FoodID, cook, c); ok && meals[i] < h.s.Settings.MaxDishMeals() && (best < 0 || plate.Before(cell(h.prop.Sessions[best]), cell(ps), h.order)) {
				best, kind = i, k
			}
		}
		if best < 0 {
			continue
		}
		meals[best]++
		n := h.s.Profile.HouseholdPortions
		h.prop.Sessions[best].Portions += n
		if kind == plate.KindFrozen {
			h.prop.Sessions[best].FrozenPortions += n
		}
	}
}

// carries reports how a batch of food cooked as cook may feed the meal c of
// the next week: as a leftover within the main's keep days, or frozen when
// freezing is on, the main freezes and c is within the freezer keep days.
func carries(s State, foodID int64, cook plate.CookSession, c plate.CellKey) (plate.LinkKind, bool) {
	f := s.Foods[foodID]
	if !f.Composed() || !isMain(f.Role, mealFull) {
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
// next week too. barred are the meals a batch would have fed that the
// household must not eat (planner.barredCells).
func cookDayLines(s State, t Target, lang string, barred ...plate.CellKey) []string {
	if !s.someDays() {
		return nil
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
	var days []string
	for d := range 7 {
		if wd := time.Weekday((d + 1) % 7); s.Profile.CookDays.Cooks(wd) {
			days = append(days, lightWords[lang].weekdays[wd])
		}
	}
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
		if n := len(empty) - maxCookDayMeals; n > 0 {
			empty = append(empty[:maxCookDayMeals], fmt.Sprintf(map[string]string{"en": "%d more meals", "de": "%d weitere Mahlzeiten"}[lang], n))
		}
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

// carryLines name the window's batches that are cooked for the next week's
// meals before its first cooking day too (carryAhead): their free portions
// that still feed those meals, given to the latest batch first.
func carryLines(s State, t Target, lang string) []string {
	if !s.Settings.BatchCooking || len(s.Ahead) == 0 {
		return nil
	}
	x := newIndex(s, t)
	free := map[int]float64{}
	for i, ss := range s.Sessions {
		if ss.Proposed() {
			free[i] = ss.Portions - x.usage(ss).Total
		}
	}
	fed := map[int][]string{}
	n := s.Profile.HouseholdPortions
	for _, c := range s.Ahead {
		if x.mealOf(c.SlotID) != mealFull {
			continue
		}
		best := -1
		for i := range free {
			ss := s.Sessions[i]
			if _, ok := carries(s, ss.FoodID, ss.CookSession, c); !ok || free[i]+epsilon < n {
				continue
			}
			if best < 0 || plate.Before(s.Sessions[best].CookCell(), ss.CookCell(), s.SlotOrder) {
				best = i
			}
		}
		if best >= 0 {
			free[best] -= n
			fed[best] = append(fed[best], cellIn(s, c.Date, c.SlotID, lang))
		}
	}
	and := map[string]string{"en": " and ", "de": " und "}[lang]
	var out []string
	for i, ss := range s.Sessions {
		if cells := fed[i]; len(cells) > 0 {
			out = append(out, fmt.Sprintf(cookDayWords[lang][7], s.Foods[ss.FoodID].Name, cellIn(s, ss.CookDate, ss.CookSlotID, lang), joinAnd(cells, and)))
		}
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
