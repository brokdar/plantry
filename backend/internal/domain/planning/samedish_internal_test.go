package planning

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/domain/food"
	"github.com/jaltszeimer/plantry/backend/internal/domain/plate"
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
	s := Merge(in.State, in.Target, prop)
	var out []int
	var last sessionRef
	for _, d := range s.Window.Days() {
		for _, p := range s.Plates {
			if p.SlotID != slotID || !p.Date.Equal(d) {
				continue
			}
			k, ok := s.batchMealOf(p)
			if ok && len(out) > 0 && k.batch == last {
				out[len(out)-1]++
			} else {
				out = append(out, 1)
			}
			last = k.batch
		}
	}
	return out
}

// Every combination of the setting with cooking days, days a week, short
// minutes, one or two cooking times, batch cooking, a day's dish limit, meals
// without leftovers and freezing (the days asked for and freezing take turns): no
// hard rule breaks that does not break without it, no more meals stay empty, no
// batch comes back after another one, and over all of them the lunches eat longer
// from one batch.
func TestHeuristic_SameDishDaysCostNoMealAndNoRule(t *testing.T) {
	turn, linksWas, linksWith := 0, 0, 0
	for _, noBatch := range [][]int64{nil, {pwDinner}, {pwBreakfast, pwSnack}, {pwBreakfast, pwSnack, pwDinner}} {
		for _, v := range pwVariants() {
			days, freeze := []int{4, 5, 2}[turn%3], turn%2 == 1
			turn++
			t.Run(fmt.Sprintf("no batch %v, freezing %v, %d days, %s", noBatch, freeze, days, v.name), func(t *testing.T) {
				input := func() ChooseInput {
					in := pwNoBatch(v.input(), noBatch...)
					in.State.Settings.FreezingEnabled = freeze
					for id, f := range in.State.Foods {
						f.Freezable = f.Role == food.RoleMain && id%2 == 0
						in.State.Foods[id] = f
					}
					return pwKeep(in, map[int64]int{1: 4, 2: 1, 3: 2, 4: 4, 5: 1, pwSalad: 1})
				}
				was, with := input(), pwSameDish(input(), days, pwLunch)
				p0, e0 := pwPlan(t, was)
				p1, e1 := pwPlan(t, with)
				count := func(ev Evaluation) map[string]int {
					n := map[string]int{}
					for _, is := range violations(ev.Issues) {
						n[is.Code]++
					}
					return n
				}
				had := count(e0)
				for code, n := range count(e1) {
					assert.LessOrEqual(t, n, had[code], "%s", code)
				}
				sum := func(m map[int64]int) (n int) {
					for _, v := range m {
						n += v
					}
					return n
				}
				assert.LessOrEqual(t, sum(pwEmpty(with, p1)), sum(pwEmpty(was, p0)), "empty meals")
				fed := map[sessionRef]int{}
				merged := Merge(with.State, with.Target, p1)
				for _, p := range merged.Plates {
					if k, ok := merged.batchMealOf(p); ok && p.SlotID == pwLunch {
						fed[k.batch]++
					}
				}
				runs := 0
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
}

// The lunch of an ordinary week (S8 at its default 3) eats two batches, each
// cooked on the run's first day or the day before, and no dish is over the
// weekly limit; a dish the household likes better but that keeps a day only does
// not cut the run.
func TestHeuristic_SameDishRunIsOneBatch(t *testing.T) {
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
	x := newIndex(s, in.Target)
	for _, first := range []int{0, 4} {
		k, ok := s.batchMealOf(s.Plates[x.byCell[idOf(pwCell(first, pwLunch))][0]])
		require.True(t, ok)
		cook := s.Sessions[x.byRef[k.batch]].CookCell()
		assert.False(t, cook.Date.Before(pwCell(first-1, 0).Date), "day %d: cooked %v", first, cook)
	}
}

// Of the dishes that keep, the run gets one with enough protein for its days,
// also where a leaner one keeps longer.
func TestHeuristic_SameDishRunHoldsProtein(t *testing.T) {
	main := func(protein float64) int64 {
		in := pwSameDish(pwKeep(pwInput(pwWithout(2, 3, 4, 5, 7, 8, 9, 10, 11)), map[int64]int{1: 4, 6: 3}), 5, pwLunch)
		perKg, weight := 1.6, 70.0
		in.State.Profile.ProteinGPerKg, in.State.Profile.WeightKg = &perKg, &weight
		for id, g := range map[int64]float64{1: protein, 6: 60} {
			f := in.State.Foods[id]
			f.Macros.Protein = g
			in.State.Foods[id] = f
		}
		prop, _ := pwPlan(t, in)
		return prop.Sessions[0].FoodID
	}
	assert.EqualValues(t, 1, main(60), "it keeps longer")
	assert.EqualValues(t, 6, main(15), "and is no dish for five days without protein")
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

// S8 (limit 3): up to the days the slot asks for, the meals of a run do not
// count, the dinners of the dish and the meals past those days do; meals of one
// dish from different batches are no run.
func TestCheck_TheMealsOfARunAreNoRepeats(t *testing.T) {
	sat := pwCell(0, pwLunch)
	for _, c := range []struct {
		name string
		in   ChooseInput
		days int
		want int // meals of the issue, 0: none
	}{
		{"five lunches without the setting", pwEaten(pwInput(pwLibrary), 1, sat, []int{0, 1, 2, 3, 4}, nil), 0, 5},
		{"five lunches of five", pwEaten(pwInput(pwLibrary), 1, sat, []int{0, 1, 2, 3, 4}, nil), 5, 0},
		{"three dinners beside them", pwEaten(pwInput(pwLibrary), 1, sat, []int{0, 1, 2, 3, 4}, []int{0, 1, 2}), 5, 0},
		{"four dinners beside them", pwEaten(pwInput(pwLibrary), 1, sat, []int{0, 1, 2, 3, 4}, []int{0, 1, 2, 3}), 5, 4},
		{"past the days asked for", pwEaten(pwInput(pwLibrary), 1, sat, []int{0, 1, 2, 3, 4, 5}, nil), 2, 4},
		{"a batch each", pwEaten(pwEaten(pwEaten(pwEaten(pwInput(pwLibrary), 1, sat, []int{0}, nil), 1, pwCell(1, pwLunch), []int{1}, nil), 1, pwCell(2, pwLunch), []int{2}, nil), 1, pwCell(3, pwLunch), []int{3}, nil), 5, 4},
	} {
		t.Run(c.name, func(t *testing.T) {
			in := c.in
			if c.days > 0 {
				in = pwSameDish(in, c.days, pwLunch)
			}
			got := 0
			for _, is := range newIndex(in.State, in.Target).dishIssues() {
				got = is.Params["meals"].(int)
			}
			assert.Equal(t, c.want, got)
			assert.Equal(t, newIndex(in.State, in.Target).dishMeals()[1], newPlanner(in).dishMeals(1), "the planner counts as the check does")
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
	assert.Equal(t, []string{"You asked for the same dish 4 days in a row for lunch. Shorter this week: Cheese spaetzle until Mon, 3 days (keeps 2 days after cooking). No main in your library keeps longer than 2 days."}, line(none, "en"))

	other := draft(pwEaten(pwEaten(week(map[int64]int{1: 4, 3: 4}), 1, pwCell(0, pwLunch), []int{0, 1}, nil), 3, pwCell(1, pwDinner), []int{2, 3, 4, 5}, nil))
	assert.Equal(t, []string{"You asked for the same dish 4 days in a row for lunch. Shorter this week: Cheese spaetzle until Sun, 2 days (another rule of the plan came first)."}, line(other, "en"))

	other.State.Settings.BatchCooking = false
	assert.Equal(t, []string{"You asked for the same dish 4 days in a row for lunch, but batch cooking is off, so no batch feeds several days."}, line(other, "en"))
	assert.Equal(t, []string{"Für Mittagessen möchtest du 4 Tage hintereinander dasselbe Gericht, aber Vorkochen ist aus, deshalb reicht kein Vorrat für mehrere Tage."}, line(other, "de"))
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
