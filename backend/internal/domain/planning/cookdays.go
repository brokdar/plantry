package planning

import (
	"fmt"
	"strings"
	"time"

	"github.com/jaltszeimer/plantry/backend/internal/domain/food"
)

// Cooking days (Profile.CookDays, H2 no_cooking_day). A day the household
// does not cook on holds no cooking time: its meals eat batches cooked on a
// cooking day (within keep days, H3/H4) or are made without heat (NoHeat).
// The planner reads the day's cooking limit as 0 there (State.cookLimit), so
// every pick that respects max_cook_occasions_per_day respects the cooking
// days too.

// userCookBreak reports whether is cooks on a day the household does not cook
// on with a row the run did not make: a pinned meal or batch (it has an id; a
// proposed one has none). Such a break was the user's before the run, stays
// open on that meal and never keeps a plan from being saved.
func userCookBreak(is Issue) bool {
	return is.Code == CodeNoCookingDay && (is.SessionID != nil || is.PlateID != nil)
}

// cookDayWords are the cooking-day note in the notes' languages: [0] the days
// and the meals, [1] why with batch cooking, [2] why when the longest-keeping
// main does not keep that long, [3] why without batch cooking.
var cookDayWords = map[string][4]string{
	"en": {
		"You cook on %s only: %s stay empty.",
		" No batch of a cooking day could feed them and no dish made without heat fits.",
		" Leftovers would have to keep %d days, and the main that keeps longest in your library keeps %d.",
		" Batch cooking is off, so on the other days only dishes made without heat can be planned, and none fits.",
	},
	"de": {
		"Du kochst nur %s: %s bleiben leer.",
		" Kein Vorrat eines Kochtags reicht dafür, und kein Gericht ohne Kochen passt.",
		" Reste müssten %d Tage halten, und das am längsten haltbare Hauptgericht deiner Rezepte hält %d.",
		" Vorkochen ist aus, deshalb gehen an den anderen Tagen nur Gerichte ohne Kochen, und keines passt.",
	},
}

// cookDayLines say which planned meals stay empty on days the household does
// not cook on, and why: the setting, and what is missing.
func cookDayLines(s State, t Target, lang string) []string {
	if s.Profile.CookDays == 0 || len(s.Profile.CookDays.Days()) == 7 {
		return nil
	}
	var empty []string
	gap := 0
	for _, c := range emptyMeals(s, t) {
		if s.Profile.CookDays.Cooks(c.Date.Weekday()) {
			continue
		}
		empty = append(empty, cellIn(s, c.Date, c.SlotID, lang))
		gap = max(gap, daysSinceCooking(s, c.Date))
	}
	if len(empty) == 0 {
		return nil
	}
	w := cookDayWords[lang]
	var days []string
	for d := range 7 {
		if wd := time.Weekday((d + 1) % 7); s.Profile.CookDays.Cooks(wd) {
			days = append(days, lightWords[lang].weekdays[wd])
		}
	}
	and := map[string]string{"en": " and ", "de": " und "}[lang]
	if n := len(empty) - maxCookDayMeals; n > 0 {
		empty = append(empty[:maxCookDayMeals], fmt.Sprintf(map[string]string{"en": "%d more meals", "de": "%d weitere Mahlzeiten"}[lang], n))
	}
	line := fmt.Sprintf(w[0], joinAnd(days, and), joinAnd(empty, and))
	switch keep := longestKeep(s); {
	case !s.Settings.BatchCooking:
		line += w[3]
	case keep < gap:
		line += fmt.Sprintf(w[2], gap, keep)
	default:
		line += w[1]
	}
	return []string{line}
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
