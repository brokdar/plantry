package planning

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/jaltszeimer/plantry/backend/internal/domain/availability"
	"github.com/jaltszeimer/plantry/backend/internal/domain/food"
	"github.com/jaltszeimer/plantry/backend/internal/domain/plate"
	"github.com/jaltszeimer/plantry/backend/internal/testhelper"
)

// One dish several days in a row (State.SameDish) on the pw week, Saturday
// 2026-12-19 to Friday.

func pwSameDish(in ChooseInput, days int, slots ...int64) ChooseInput {
	in.State.SameDish = map[int64]int{}
	for _, id := range slots {
		in.State.SameDish[id] = days
	}
	return in
}

// pwKeep sets the keep days of recipes.
func pwKeep(in ChooseInput, keep map[int64]int) ChooseInput {
	for id, n := range keep {
		f := in.State.Foods[id]
		f.KeepDays = &n
		in.State.Foods[id] = f
	}
	return in
}

// pwRuns are the slot's meals of the plan in order, as the number of meals in a
// row that eat from one batch.
func pwRuns(in ChooseInput, prop Proposal, slotID int64) []int {
	var out []int
	var last sessionRef
	for _, m := range Merge(in.State, in.Target, prop).slotMeals(slotID) {
		switch {
		case m.date.Before(in.State.Window.Start) || m.nth == 0:
		case len(out) > 0 && m.batch == last && last != sessionRef{}:
			out[len(out)-1]++
		default:
			out = append(out, 1)
		}
		last = m.batch
	}
	return out
}

// Every combination of the setting with cooking days, days a week, short
// minutes, one or two cooking times, batch cooking, a day's dish limit, meals
// without leftovers, freezing and the meat days of the week (the days asked for,
// freezing and the meat limit take turns): against the plan without the wish the
// one a run saves (wishCost) breaks no more hard rules, leaves no more days under
// the energy floor and no more meals empty, only few plans have to give up the
// wish for it, a run eats one batch and a batch feeds one run, and over all of
// them the lunches eat longer from one batch.
func TestHeuristic_SameDishDaysCostNoMealAndNoRule(t *testing.T) {
	testhelper.Slow(t, "plans a week with and without the wish for every combination of settings; one goroutine, nothing for -race to find")
	turn, linksWas, linksWith, dropped := 0, 0, 0, 0
	for _, noBatch := range [][]int64{nil, {pwDinner}, {pwBreakfast, pwSnack}, {pwBreakfast, pwSnack, pwDinner}} {
		for _, v := range pwVariants() {
			days, freeze, meat := []int{4, 5, 2}[turn%3], turn%2 == 1, []int{7, 2, 1, 3, 7}[turn%5]
			turn++
			t.Run(fmt.Sprintf("no batch %v, freezing %v, %d meat days, %d days, %s", noBatch, freeze, meat, days, v.name), func(t *testing.T) {
				input := func() ChooseInput {
					in := pwNoBatch(v.input(), noBatch...)
					in.State.Settings.FreezingEnabled = freeze
					in.State.Profile.MeatDaysPerWeekMax = &meat
					for id, f := range in.State.Foods {
						f.Freezable = f.Role == food.RoleMain && id%2 == 0
						in.State.Foods[id] = f
					}
					return pwKeep(in, map[int64]int{1: 4, 2: 1, 3: 2, 4: 4, 5: 1, pwSalad: 1})
				}
				was, with := input(), pwSameDish(input(), days, pwLunch)
				p0, _ := pwPlan(t, was)
				p1, _ := pwPlan(t, with)
				c0, c1 := wishCost(Merge(was.State, was.Target, p0), was.Target), wishCost(Merge(with.State, with.Target, p1), with.Target)
				if slices.Compare(c0[:], c1[:]) < 0 {
					dropped++
					p1 = p0
				}
				fed, runs := map[sessionRef]int{}, 0
				for _, m := range Merge(with.State, with.Target, p1).slotMeals(pwLunch) {
					if m.batch != (sessionRef{}) {
						fed[m.batch]++
					}
				}
				for _, n := range pwRuns(with, p1, pwLunch) {
					runs += b2i(n > 1)
					linksWith += n - 1
				}
				for _, n := range fed {
					runs -= b2i(n > 1)
				}
				assert.LessOrEqual(t, runs, 0, "a run eats one batch, and a batch feeds one run")
				for _, n := range pwRuns(was, p0, pwLunch) {
					linksWas += n - 1
				}
			})
		}
	}
	assert.Greater(t, linksWith, linksWas*3/2, "the lunches continue a batch far more often")
	assert.Less(t, dropped, turn/10, "plans that give up the wish")
}

// A run ends at the week's meat days and fish meals, with those of the meals
// that are planned already, at a meal another plate holds and when the dish no
// longer keeps; the freezer carries it further.
func TestRunSpan(t *testing.T) {
	const chicken, spaetzle, other = 4, 1, 7
	keep := func(days, freezer int) func(*ChooseInput) {
		return func(in *ChooseInput) {
			*in = pwKeep(*in, map[int64]int{chicken: days, spaetzle: days})
			in.State.Settings.FreezingEnabled, in.State.Settings.FreezerKeepDays = freezer > 0, freezer
			for _, id := range []int64{chicken, spaetzle} {
				f := in.State.Foods[id]
				f.Freezable = true
				in.State.Foods[id] = f
			}
		}
	}
	meatDays := func(n int) func(*ChooseInput) {
		return func(in *ChooseInput) { in.State.Profile.MeatDaysPerWeekMax = &n }
	}
	fish := func(in *ChooseInput) {
		for _, id := range []int64{spaetzle, other} {
			f := in.State.Foods[id]
			f.Groups.FishG = 150
			in.State.Foods[id] = f
		}
	}
	planned := func(lunches, dinners []int) func(*ChooseInput) {
		return func(in *ChooseInput) { *in = pwEaten(*in, other, pwCell(-1, pwDinner), lunches, dinners) }
	}
	var cook plate.CellKey
	for _, c := range []struct {
		name   string
		dish   int64
		change []func(*ChooseInput)
		want   int
	}{
		{"as long as asked", chicken, nil, 5},
		{"as long as it keeps", chicken, []func(*ChooseInput){keep(2, 0)}, 3},
		{"the freezer carries it on", chicken, []func(*ChooseInput){keep(2, 90)}, 5},
		{"as long as the freezer keeps it", chicken, []func(*ChooseInput){keep(2, 3)}, 4},
		{"two meat days", chicken, []func(*ChooseInput){meatDays(2)}, 2},
		{"a planned dinner has one of them", chicken, []func(*ChooseInput){meatDays(2), planned(nil, []int{6})}, 1},
		{"on the run's own day", chicken, []func(*ChooseInput){meatDays(2), planned(nil, []int{1})}, 2},
		{"cooked at the dinner before, which has one too", chicken, []func(*ChooseInput){meatDays(2), func(*ChooseInput) { cook = pwCell(0, pwDinner) }}, 1},
		{"no meat, no meat limit", spaetzle, []func(*ChooseInput){meatDays(2)}, 5},
		{"two fish meals", spaetzle, []func(*ChooseInput){fish}, 2},
		{"a planned dinner has one of them too", spaetzle, []func(*ChooseInput){fish, planned(nil, []int{6})}, 1},
		{"up to a planned lunch", chicken, []func(*ChooseInput){planned([]int{2}, nil)}, 2},
	} {
		t.Run(c.name, func(t *testing.T) {
			in := pwSameDish(pwInput(pwLibrary), 5, pwLunch)
			keep(6, 0)(&in)
			cook = pwCell(0, pwLunch)
			for _, f := range c.change {
				f(&in)
			}
			assert.Len(t, newPlanner(in).runSpan(in.State.Foods[c.dish], cook, pwLunch, 5), c.want)
		})
	}
}

// Lunch and dinner both ask for a run: a batch that feeds one of them for days does
// not feed the other for days too.
func TestHeuristic_LunchAndDinnerRunOnTwoDishes(t *testing.T) {
	in := pwSameDish(pwKeep(pwInput(pwLibrary), map[int64]int{1: 6, 3: 6, 4: 6}), 3, pwLunch, pwDinner)
	prop, _ := pwPlan(t, in)
	s := Merge(in.State, in.Target, prop)
	assert.Contains(t, pwRuns(in, prop, pwLunch), 3)
	assert.Contains(t, pwRuns(in, prop, pwDinner), 3)
	for _, ss := range prop.Sessions {
		ref := sessionRef{key: ss.Key}
		assert.LessOrEqual(t, min(fedMeals(s.slotMeals(pwLunch), ref), fedMeals(s.slotMeals(pwDinner), ref)), 1, "%s", in.State.Foods[ss.FoodID].Name)
	}
}

// Seven lunches on one dish that could go on for ever: the next batch of the same
// dish starts no new run, and the week's dish limit shows.
func TestHeuristic_TheSameDishAgainIsNoNewRun(t *testing.T) {
	in := pwSameDish(pwKeep(pwInput(pwWithout(2, 3, 4, 5, 6, 7, 8, 9, 10, 11)), map[int64]int{1: 3}), 4, pwLunch)
	in.State.Settings.MaxDishMealsPerWeek, in.State.Settings.VarietyWeeks = 2, 0
	prop, ev := pwPlan(t, in)
	assert.Zero(t, pwEmpty(in, prop)[pwLunch])
	i := slices.IndexFunc(ev.Issues, func(is Issue) bool { return is.Code == CodeDishRepeats })
	assert.GreaterOrEqual(t, i, 0)
	assert.Equal(t, 7-4+7, ev.Issues[i].Params["meals"], "the lunches past the run, and the dinners")
}

// The lunch of an ordinary week (S8 at its default 3) eats two batches, each
// cooked on the run's first day or the day before, and no dish is over the
// weekly limit; a dish the household likes better but that keeps a day only does
// not cut the run.
func TestHeuristic_SameDishRunIsOneBatch(t *testing.T) {
	t.Parallel()
	in := pwKeep(pwInput(pwLibrary), map[int64]int{1: 4, 3: 4, 6: 4, 2: 1, 5: 1, 9: 1})
	for _, id := range []int64{2, 5, 9} {
		f := in.State.Foods[id]
		f.Staple, f.Favorite, f.Taste = true, true, 5
		in.State.Foods[id] = f
	}
	was, _ := pwPlan(t, in)
	assert.Greater(t, len(pwRuns(in, was, pwLunch)), 3, "without the wish the lunches change often")

	in = pwSameDish(in, 4, pwLunch)
	prop, ev := pwPlan(t, in)
	assert.Empty(t, violations(ev.Issues))
	assert.Equal(t, []int{4, 3}, pwRuns(in, prop, pwLunch))
	for _, is := range ev.Issues {
		assert.NotEqual(t, CodeDishRepeats, is.Code)
	}
	s := Merge(in.State, in.Target, prop)
	for _, first := range []int{0, 4} {
		cook := s.Sessions[newIndex(s, in.Target).byRef[s.slotMeals(pwLunch)[first].batch]].CookCell()
		assert.False(t, cook.Date.Before(pwCell(first-1, 0).Date), "day %d: cooked %v", first, cook)
	}
}

// Of the dishes that keep, the run gets one with enough protein for its days,
// also where a leaner one keeps longer: at least 0.8 of the day target's grams
// per kcal.
func TestHeuristic_SameDishRunHoldsProtein(t *testing.T) {
	main := func(share float64) int64 {
		in := pwSameDish(pwKeep(pwInput(pwWithout(2, 3, 4, 5, 7, 8, 9, 10, 11)), map[int64]int{1: 4, 6: 3}), 5, pwLunch)
		perKg, weight := 1.6, 70.0
		in.State.Profile.ProteinGPerKg, in.State.Profile.WeightKg = &perKg, &weight
		perKcal := PolicyOf(in.State.Profile).DayProteinTargetG(1) / *in.State.Profile.KcalTarget
		for id, of := range map[int64]float64{1: share, 6: 1.2} {
			f := in.State.Foods[id]
			f.Macros.Protein = of * perKcal * f.Macros.Kcal
			in.State.Foods[id] = f
		}
		prop, _ := pwPlan(t, in)
		return prop.Sessions[0].FoodID
	}
	assert.EqualValues(t, 1, main(0.81), "it keeps longer")
	assert.EqualValues(t, 6, main(0.79), "and is no dish for five days without protein")
}

// A side that keeps a day is on the plates it reaches; the later meals of the
// run eat the dish without it, and nothing is cooked that no meal eats.
func TestHeuristic_SameDishRunOutlastsItsSide(t *testing.T) {
	in := pwSameDish(pwKeep(pwInput(pwWithout(2, 4, 5, 7, 8, 9, 10, 11)), map[int64]int{1: 4, 3: 4, 6: 4, pwSalad: 1}), 4, pwLunch)
	prop, ev := pwPlan(t, in)
	assert.Empty(t, violations(ev.Issues))
	runs := pwRuns(in, prop, pwLunch)
	assert.Equal(t, 4, slices.Max(runs), "%v", runs)
	eaten := map[string]float64{}
	with, without := 0, 0
	for _, p := range prop.Plates {
		for _, c := range p.Components {
			eaten[c.SessionKey] += c.Portions * p.Eaters
		}
		if p.SlotID == pwLunch {
			with += b2i(len(p.Components) > 1)
			without += b2i(len(p.Components) == 1)
		}
	}
	assert.Positive(t, with)
	assert.Positive(t, without)
	for _, ss := range prop.Sessions {
		assert.InDelta(t, eaten[ss.Key], ss.Portions, 0.01, "%s is cooked as much as it is eaten", in.State.Foods[ss.FoodID].Name)
	}
}

// pwEaten is the pw week whose lunches of the days eat the batch of a dish cooked
// on cook, and its dinners of the dinner days too.
func pwEaten(in ChooseInput, dish int64, cook plate.CellKey, lunches, dinners []int) ChooseInput {
	one := 1.0
	id := int64(len(in.State.Sessions) + 1)
	in.State.Sessions = append(in.State.Sessions, Session{CookSession: plate.CookSession{ID: id, FoodID: dish, CookDate: cook.Date, CookSlotID: cook.SlotID, Portions: 20}})
	add := func(c plate.CellKey) {
		in.State.Plates = append(in.State.Plates, Plate{ID: int64(len(in.State.Plates) + 1), Date: c.Date, SlotID: c.SlotID, Eaters: 1, Components: []Component{{FoodID: dish, SessionID: id, Portions: &one}}})
	}
	for _, d := range lunches {
		add(pwCell(d, pwLunch))
	}
	for _, d := range dinners {
		add(pwCell(d, pwDinner))
	}
	return in
}

// S8: up to the days the slot asks for, the first meals of a dish in a row do not
// count, whatever batches they eat; the dinners of the dish, the meals past those
// days, a lunch on its own and a second run of the dish do.
func TestCheck_TheMealsOfARunAreNoRepeats(t *testing.T) {
	sat := pwCell(0, pwLunch)
	for _, c := range []struct {
		name string
		in   ChooseInput
		days int
		want int // meals that count
	}{
		{"five lunches without the setting", pwEaten(pwInput(pwLibrary), 1, sat, []int{0, 1, 2, 3, 4}, nil), 0, 5},
		{"five lunches of five", pwEaten(pwInput(pwLibrary), 1, sat, []int{0, 1, 2, 3, 4}, nil), 5, 0},
		{"four dinners beside them", pwEaten(pwInput(pwLibrary), 1, sat, []int{0, 1, 2, 3, 4}, []int{0, 1, 2, 3}), 5, 4},
		{"past the days asked for", pwEaten(pwInput(pwLibrary), 1, sat, []int{0, 1, 2, 3, 4, 5}, nil), 2, 4},
		{"a second batch goes on", pwEaten(pwEaten(pwInput(pwLibrary), 1, sat, []int{0, 1, 2, 3}, nil), 1, pwCell(4, pwLunch), []int{4, 5, 6}, nil), 4, 3},
		{"a single lunch", pwEaten(pwInput(pwLibrary), 1, sat, []int{0}, []int{0, 1}), 4, 3},
		{"again after another dish", pwEaten(pwEaten(pwInput(pwLibrary), 1, sat, []int{0, 1, 3, 4, 5}, nil), 3, pwCell(2, pwLunch), []int{2}, nil), 4, 2},
		{"again after an empty lunch", pwEaten(pwInput(pwLibrary), 1, sat, []int{0, 1, 3, 4, 5}, nil), 4, 2},
		{"the last lunch of last week's run", pwEaten(pwInput(pwLibrary), 1, pwCell(-3, pwLunch), []int{-3, -2, -1, 0}, []int{0, 1}), 4, 2},
		{"and one past it", pwEaten(pwInput(pwLibrary), 1, pwCell(-3, pwLunch), []int{-3, -2, -1, 0, 1}, nil), 4, 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			in := c.in
			if c.days > 0 {
				in = pwSameDish(in, c.days, pwLunch)
			}
			assert.Equal(t, c.want, newIndex(in.State, in.Target).dishMeals()[1])
			assert.Equal(t, c.want, newPlanner(in).dishMeals(1), "the planner counts as the check does")
		})
	}
}

// No pass that improves the finished plan may break a run for it.
func TestGuards_KeepTheRun(t *testing.T) {
	week := &WeekEval{Days: 7}
	run, broken := Evaluation{Week: week, runs: 3}, Evaluation{Week: week, runs: 2}
	assert.True(t, guardKeepsDay(run, run, nil, nil))
	assert.False(t, guardKeepsDay(run, broken, nil, nil))
	assert.False(t, guardKeeps(run, broken, nil, nil, 0))
}

// The last batch of the week goes on into the next one: the meals of State.Ahead
// and, behind them, those the run still reaches; without them it ends there.
func TestCarryAhead_ARunGoesOn(t *testing.T) {
	fri := pwCell(6, pwDinner)
	portions := func(days, keep int, taken ...float64) float64 {
		in := pwSameDish(pwKeep(pwInput(pwLibrary), map[int64]int{1: keep}), days, pwLunch)
		in.State.Profile.CookDays = pwSunWed
		in.State.Ahead = []plate.CellKey{pwCell(7, pwLunch)}
		for i := range 5 {
			in.State.AheadRun = append(in.State.AheadRun, pwCell(8+i, pwLunch))
		}
		for _, n := range taken { // the rest of an earlier batch
			in.State.Sessions = []Session{{CookSession: plate.CookSession{ID: 1, FoodID: 6, CookDate: fri.Date.AddDate(0, 0, -1), CookSlotID: pwDinner, Portions: n}}}
		}
		prop := carryAhead(in.State, in.Target, Proposal{
			Sessions: []ProposedSession{{Key: "s1", FoodID: 1, CookDate: fri.Date, CookSlotID: fri.SlotID, Portions: 1}},
			Plates:   []ProposedPlate{{Date: fri.Date, SlotID: fri.SlotID, Eaters: 1, Components: []ProposedComponent{{FoodID: 1, Portions: 1, SessionKey: "s1"}}}},
		})
		return prop.Sessions[0].Portions - 1
	}
	assert.InDelta(t, 1, portions(0, 4), 0, "the planner decides: only the meal that waits for a batch")
	assert.InDelta(t, 4, portions(5, 4), 0, "as long as it keeps")
	assert.InDelta(t, 2, portions(2, 4), 0, "no longer than asked")
	assert.InDelta(t, 5, portions(5, 6), 0, "no longer than asked")
	assert.InDelta(t, 0, portions(5, 4, 1), 0, "an earlier batch has the first meal: the run is that one's")
}

// S8 holds for the next week's meals beyond the days asked for: cooking on
// Sundays only, a batch that keeps for all of them is cooked for the run and as
// many more meals as the limit allows.
func TestCarryAhead_PastTheRunTheDishLimitHolds(t *testing.T) {
	fri := pwCell(6, pwDinner)
	for days, want := range map[int]float64{0: 3, 2: 5, 4: 7} {
		in := pwSameDish(pwKeep(pwInput(pwLibrary), map[int64]int{1: 9}), days, pwLunch)
		for i := range 7 {
			in.State.Ahead = append(in.State.Ahead, pwCell(7+i, pwLunch))
		}
		prop := carryAhead(in.State, in.Target, Proposal{
			Sessions: []ProposedSession{{Key: "s1", FoodID: 1, CookDate: fri.Date, CookSlotID: fri.SlotID, Portions: 1}},
			Plates:   []ProposedPlate{{Date: fri.Date, SlotID: fri.SlotID, Eaters: 1, Components: []ProposedComponent{{FoodID: 1, Portions: 1, SessionKey: "s1"}}}},
		})
		assert.InDelta(t, want, prop.Sessions[0].Portions-1, 0, "%d days", days)
	}
}

// The note names each run that is shorter than asked with the reason that ended
// it, and nothing when none is.
func TestSameDishRunLines(t *testing.T) {
	week := func(keep map[int64]int, lib ...int64) ChooseInput {
		in := pwKeep(pwInput(pwWithout(lib...)), keep)
		in.State.Settings.DefaultKeepDays = 1
		in = pwSameDish(in, 4, pwLunch)
		return in
	}
	draft := func(in ChooseInput) ChooseInput {
		for i := range in.State.Plates {
			in.State.Plates[i].ID *= -1 // planned by the run
		}
		return in
	}
	line := func(in ChooseInput, lang string) []string { return sameDishRunLines(in.State, in.Target, lang) }

	full := draft(pwEaten(pwEaten(week(map[int64]int{1: 4, 3: 4}), 1, pwCell(0, pwLunch), []int{0, 1, 2, 3}, nil), 3, pwCell(3, pwDinner), []int{4, 5, 6}, nil))
	assert.Empty(t, line(full, "en"), "the week's end cuts the second run, not the plan")

	short := draft(pwEaten(pwEaten(week(map[int64]int{1: 2, 3: 4}), 1, pwCell(0, pwLunch), []int{0, 1, 2}, nil), 3, pwCell(2, pwDinner), []int{3, 4, 5, 6}, nil))
	assert.Equal(t, []string{"You asked for the same dish 4 days in a row for lunch. Shorter this week: Cheese spaetzle until Mon, 3 days (keeps 2 days after cooking). The mains that keep longer are on the plan this week or were in the last 3 weeks."}, line(short, "en"))
	assert.Equal(t, []string{"Für Mittagessen möchtest du 4 Tage hintereinander dasselbe Gericht. Kürzer diese Woche: Cheese spaetzle bis Mo, 3 Tage (hält nach dem Kochen 2 Tage). Die Hauptgerichte, die länger halten, stehen diese Woche auf dem Plan oder standen in den letzten 3 Wochen darauf."}, line(short, "de"))

	none := draft(pwEaten(pwEaten(week(map[int64]int{1: 2, 3: 2}), 1, pwCell(0, pwLunch), []int{0, 1, 2}, nil), 3, pwCell(2, pwDinner), []int{3, 4}, nil))
	assert.Equal(t, []string{"You asked for the same dish 4 days in a row for lunch. Shorter this week: Cheese spaetzle until Mon, 3 days (keeps 2 days after cooking). No main the plan may use keeps longer than 2 days."}, line(none, "en"))

	other := draft(pwEaten(pwEaten(week(map[int64]int{1: 4, 3: 4}), 1, pwCell(0, pwLunch), []int{0, 1}, nil), 3, pwCell(1, pwDinner), []int{2, 3, 4, 5}, nil))
	assert.Equal(t, []string{"You asked for the same dish 4 days in a row for lunch. Shorter this week: Cheese spaetzle until Sun, 2 days."}, line(other, "en"))

	never := draft(pwEaten(pwEaten(week(map[int64]int{1: 2, 3: 2, 6: 5}), 1, pwCell(0, pwLunch), []int{0, 1, 2}, nil), 3, pwCell(2, pwDinner), []int{3, 4}, nil))
	f := never.State.Foods[6]
	f.Never = true
	never.State.Foods[6] = f
	assert.Contains(t, line(never, "en")[0], "No main the plan may use keeps longer than 2 days.")
	assert.Contains(t, line(never, "de")[0], "Kein Hauptgericht, das der Plan nehmen darf, hält länger als 2 Tage.")

	gap := draft(pwEaten(pwEaten(week(map[int64]int{1: 6, 3: 6}), 1, pwCell(0, pwLunch), []int{0, 1, 3, 4}, nil), 3, pwCell(2, pwLunch), []int{2}, nil))
	assert.Equal(t, []string{"You asked for the same dish 4 days in a row for lunch. Shorter this week: Cheese spaetzle until Sun, 2 days; Falafel until Mon, 1 day."}, line(gap, "en"), "the lunches after the gap are no part of the run")

	two := 2
	meat := week(map[int64]int{4: 2, 3: 4})
	meat.State.Profile.MeatDaysPerWeekMax, meat.State.Settings.FreezingEnabled = &two, true
	f = meat.State.Foods[4]
	f.Freezable = true
	meat.State.Foods[4] = f
	meat = draft(pwEaten(pwEaten(meat, 4, pwCell(-2, pwLunch), []int{0, 1}, nil), 3, pwCell(2, pwLunch), []int{2, 3, 4, 5}, nil))
	assert.Equal(t, []string{"You asked for the same dish 4 days in a row for lunch. Shorter this week: Chicken veg pan until Sun, 2 days (at most 2 meat days a week)."}, line(meat, "en"), "the freezer would have carried it on")

	fish := week(map[int64]int{1: 6, 3: 6})
	f = fish.State.Foods[1]
	f.Groups.FishG = 150
	fish.State.Foods[1] = f
	fish = draft(pwEaten(pwEaten(fish, 1, pwCell(0, pwLunch), []int{0, 1}, nil), 3, pwCell(2, pwLunch), []int{2, 3, 4, 5}, nil))
	assert.Contains(t, line(fish, "en")[0], "Cheese spaetzle until Sun, 2 days (at most 2 fish meals a week).")

	one := draft(pwEaten(pwEaten(pwEaten(week(map[int64]int{1: 2, 3: 0, 6: 4}), 1, pwCell(0, pwLunch), []int{0, 1}, nil), 3, pwCell(2, pwLunch), []int{2}, nil), 6, pwCell(3, pwLunch), []int{3, 4, 5, 6}, nil))
	for i, p := range one.State.Plates {
		if !p.Date.Equal(pwCell(2, pwLunch).Date) {
			one.State.Plates[i].ID *= -1 // saved before
		}
	}
	assert.Empty(t, line(one, "en"), "a replanned lunch: the run was cut on request")

	other.State.Settings.BatchCooking = false
	assert.Equal(t, []string{"You asked for the same dish 4 days in a row for lunch, but batch cooking is off, so no batch feeds several days."}, line(other, "en"))
	assert.Equal(t, []string{"Für Mittagessen möchtest du 4 Tage hintereinander dasselbe Gericht, aber Vorkochen ist aus, deshalb reicht kein Vorrat für mehrere Tage."}, line(other, "de"))
	for i := range other.State.Cells {
		if other.State.Cells[i].SlotID == pwLunch {
			other.State.Cells[i].Mode = availability.ModeNone
		}
	}
	assert.Empty(t, line(other, "en"), "no lunch is planned")
}

// The model is told of the wish only when a planned slot has it and batches are
// cooked.
func TestRenderPrompt_NamesTheSameDishDays(t *testing.T) {
	in := pwInput(pwLibrary)
	plain := RenderPrompt(in)
	assert.NotContains(t, plain, "same recipe for several days")
	p := RenderPrompt(pwSameDish(in, 4, pwLunch))
	assert.Contains(t, p, "The user wishes the same recipe for several days at these meals (lunch: 4 days in a row). ")
	assert.Equal(t, plain, strings.Replace(p, sameDishRule(pwSameDish(in, 4, pwLunch).State), "", 1), "and nothing else changes")
	in.State.Settings.BatchCooking = false
	assert.NotContains(t, RenderPrompt(pwSameDish(in, 4, pwLunch)), "same recipe for several days")
}
