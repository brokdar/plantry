package planning

import (
	"fmt"
	"math/rand"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/domain/plate"
	"github.com/jaltszeimer/plantry/backend/internal/domain/profile"
	"github.com/jaltszeimer/plantry/backend/internal/testhelper"
)

// Households that cook on a few days of the week (Profile.CookDays): no lunch or
// dinner stays empty that a batch which keeps could feed.

// pwFew is a week of a household that cooks on the days, with every main made
// without a freezer label; its next week is not planned (State.Ahead).
func pwFew(days ...int) ChooseInput {
	in := pwCold(pwInput(pwLibrary), false)
	in.State.Profile.CookDays, in.State.coldCounts, in.State.keepApart = profile.CookDaysOf(days), true, true
	return pwAhead(in)
}

// pwAhead sets State.Ahead as the state builder does: the next week's meals
// before its first cooking day.
func pwAhead(in ChooseInput) ChooseInput {
	in.State.Ahead = nil
	for d := in.State.Window.End.AddDate(0, 0, 1); !in.State.Profile.CookDays.Cooks(d.Weekday()); d = d.AddDate(0, 0, 1) {
		for _, sl := range []int64{pwBreakfast, pwLunch, pwDinner} {
			in.State.Ahead = append(in.State.Ahead, plate.CellKey{Date: d, SlotID: sl})
		}
	}
	return in
}

// pwFewPlan is the week as a generation saves it, with the portions for the
// next week.
func pwFewPlan(t *testing.T, in ChooseInput) (Proposal, State, Evaluation) {
	t.Helper()
	prop, _ := pwPlan(t, in)
	prop = carryAhead(in.State, in.Target, prop)
	merged := Merge(in.State, in.Target, prop)
	return prop, merged, Evaluate(merged, in.Target)
}

// pwNextWeek is the input of the week after the saved one: its batches are
// stored and its plates stand before the window.
func pwNextWeek(in ChooseInput, merged State) ChooseInput {
	s := merged
	refs := map[string]int64{}
	for i := range s.Sessions {
		s.Sessions[i].ID = int64(i + 1)
		if s.Sessions[i].Key != "" {
			refs[s.Sessions[i].Key], s.Sessions[i].Key = int64(i+1), ""
		}
	}
	for i := range s.Plates {
		s.Plates[i].ID = int64(i + 1)
		for j, c := range s.Plates[i].Components {
			if id, ok := refs[c.SessionKey]; ok {
				s.Plates[i].Components[j].SessionID, s.Plates[i].Components[j].SessionKey = id, ""
			}
			s.Plates[i].Components[j].Proposed = false
		}
	}
	s.Window.Start, s.Window.End = s.Window.Start.AddDate(0, 0, 7), s.Window.End.AddDate(0, 0, 7)
	s.Cells = slices.Clone(s.Cells)
	for i := range s.Cells {
		s.Cells[i].Date = s.Cells[i].Date.AddDate(0, 0, 7)
	}
	next := in
	next.Target.Cells = slices.Clone(in.Target.Cells)
	for i := range next.Target.Cells {
		next.Target.Cells[i].Date = next.Target.Cells[i].Date.AddDate(0, 0, 7)
	}
	next.State = s
	return pwAhead(next)
}

// unfedByABatch lists the empty lunches and dinners of the plan, and the ones
// of the next week without a portion, that a batch the plan cooks could feed
// within the hard rules.
func unfedByABatch(s State, t Target) []string {
	x := newIndex(s, t)
	h := newPlanner(ChooseInput{State: s, Target: t})
	cells := emptyMeals(s, t)
	_, unfed := aheadMeals(s, t)
	for _, u := range unfed {
		if !u.behind {
			cells = append(cells, u.cell)
		}
	}
	var out []string
	for _, c := range cells {
		if x.mealOf(c.SlotID) != mealFull {
			continue
		}
		for _, ss := range s.Sessions {
			_, ok := carries(s, ss.FoodID, ss.CookSession, c)
			if ok && ss.Proposed() && plate.Before(ss.CookCell(), c, s.SlotOrder) && !h.overMeat(s.Foods[ss.FoodID], c) {
				out = append(out, fmt.Sprintf("%s/%d: %s of %s", c.Date.Format("Mon 02"), c.SlotID, s.Foods[ss.FoodID].Name, ss.CookDate.Format("Mon 02")))
			}
		}
	}
	return out
}

// spoiled lists the plan's portions, mains and sides, eaten after the days their
// dish keeps, the freezer counted only for a dish that can be frozen.
func spoiled(s State) []string {
	x := newIndex(s, Target{})
	var out []string
	for _, p := range s.Plates {
		for _, c := range p.Components {
			ref, _ := refOf(c)
			i, ok := x.byRef[ref]
			if !ok {
				continue
			}
			ss := s.Sessions[i]
			f, days := s.Foods[ss.FoodID], x.keepDays(ss.FoodID)
			if s.Settings.FreezingEnabled && f.Freezable {
				days = max(days, s.Settings.FreezerKeepDays)
			}
			if p.Date.After(ss.CookDate.AddDate(0, 0, days)) {
				out = append(out, fmt.Sprintf("%s/%d: %s of %s", p.Date.Format("Mon 02"), p.SlotID, f.Name, ss.CookDate.Format("Mon 02")))
			}
		}
	}
	return out
}

// Over cooking days, cooking times a day, freezing, the week's dish limit, slots
// without batches and the same dish on several days, two weeks in a row: no
// lunch or dinner stays empty while a batch of the plan could feed it, nothing is
// eaten after it stopped keeping, no rule breaks but the empty meals, and every
// portion cooked has its meal.
func TestFewDays_NoMealStaysEmptyBesideABatch(t *testing.T) {
	testhelper.Slow(t, "plans two weeks for every combination of settings; one goroutine, nothing for -race to find")
	keep := map[int64]int{1: 4, 2: 1, 3: 2, 4: 3, 5: 1, 6: 5, 7: 2, 8: 4, 9: 3, 10: 1}
	for name, days := range map[string][]int{"Wed and Sun": {2, 6}, "Sun": {6}, "Fri to Sun": {4, 5, 6}} {
		for i := range 32 {
			on := func(bit int) bool { return i>>bit&1 == 1 }
			t.Run(fmt.Sprintf("%s/twice=%t frozen=%t limit2=%t lunchFresh=%t same=%t", name, on(0), on(1), on(2), on(3), on(4)), func(t *testing.T) {
				in := pwKeep(pwFew(days...), keep)
				for id, f := range in.State.Foods {
					f.Freezable = id%2 == 0
					in.State.Foods[id] = f
				}
				set := &in.State.Settings
				set.MaxCookOccasionsPerDay += b2i(on(0))
				set.FreezingEnabled = on(1)
				if on(2) {
					set.MaxDishMealsPerWeek = 2
				}
				if on(3) {
					in = pwNoBatch(in, pwLunch)
				}
				if on(4) {
					in = pwSameDish(in, 3, pwDinner)
				}
				for week := range 2 {
					prop, merged, ev := pwFewPlan(t, in)
					assert.Empty(t, unfedByABatch(merged, in.Target), "week %d", week+1)
					assert.Empty(t, spoiled(merged), "week %d", week+1)
					for _, is := range violations(ev.Issues) {
						assert.Contains(t, []string{CodeMissingPlate, CodeKcalBelowFloor}, is.Code, "week %d: %s", week+1, is.Date)
					}
					x := newIndex(merged, in.Target)
					fed, _ := aheadMeals(merged, in.Target)
					for i, ss := range merged.Sessions {
						if ss.Proposed() && isMain(merged.Foods[ss.FoodID].Role, mealFull) {
							assert.InDelta(t, float64(len(fed[i])), ss.Portions-x.usage(ss).Total, 0.01, "week %d: portions of %s without a meal", week+1, merged.Foods[ss.FoodID].Name)
						}
					}
					require.NotEmpty(t, prop.Plates)
					in = pwNextWeek(in, merged)
				}
			})
		}
	}
}

// On a day without cooking a breakfast is made without heat before it eats the
// batch of the lunches and dinners. The meals no batch reaches come first, and
// one recipe stays fresh for the next week's.
func TestFewDays_ABreakfastIsMadeWithoutHeatBeforeItEatsTheBatch(t *testing.T) {
	in := pwKeep(pwFew(2, 6), map[int64]int{pwOats: 1, pwMuesli: 1, pwQuark: 1})
	for week, want := range [][]string{{"Tue"}, nil} { // the third recipe waits for the next Saturday
		_, merged, _ := pwFewPlan(t, in)
		var heat []string
		for _, c := range in.Target.Cells {
			if c.SlotID != pwBreakfast || in.State.Profile.CookDays.Cooks(c.Date.Weekday()) {
				continue
			}
			i := slices.IndexFunc(merged.Plates, func(p Plate) bool { return p.Cell().Equal(c) })
			require.GreaterOrEqual(t, i, 0, "week %d: %s", week+1, c.Date.Format("Mon"))
			if !merged.Foods[merged.Plates[i].Components[0].FoodID].NoHeat {
				heat = append(heat, c.Date.Format("Mon"))
			}
		}
		assert.Equal(t, want, heat, "week %d: breakfasts that eat a lunch or dinner dish", week+1)
		in = pwNextWeek(in, merged)
	}
}

// Four weeks in a row use up the dishes that keep, in households drawn at
// random. A walk that feeds more meals by breaking a rule is not taken (the run
// could not save it), a portion raised on a frozen meal is frozen too, and
// nothing is eaten after it stopped keeping.
func TestFewDays_NoMealIsFedByABrokenRule(t *testing.T) {
	testhelper.Slow(t, "plans four weeks for each of 24 random households; one goroutine, nothing for -race to find")
	sets := [][]int{{0}, {2}, {6}, {2, 6}, {0, 3}, {4, 5, 6}}
	for _, seed := range []int64{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 19, 35, 44, 45, 121, 145, 161, 169, 248} { // the last nine failed before
		t.Run(fmt.Sprint(seed), func(t *testing.T) {
			r := rand.New(rand.NewSource(seed))
			in := pwFew(sets[r.Intn(len(sets))]...)
			for id := range int64(11) {
				f := in.State.Foods[id+1]
				keep := 1 + r.Intn(4)
				f.KeepDays, f.Freezable = &keep, r.Intn(2) == 0
				in.State.Foods[id+1] = f
			}
			for range r.Intn(4) {
				delete(in.State.Foods, 1+r.Int63n(11))
			}
			set := &in.State.Settings
			set.FreezingEnabled = r.Intn(2) == 0
			set.MaxCookOccasionsPerDay, set.MaxDishMealsPerWeek = 1+r.Intn(2), 3+r.Intn(3)
			for week := range 4 {
				_, merged, ev := pwFewPlan(t, in)
				for _, is := range violations(savedIssues(ev.Issues)) {
					assert.Contains(t, []string{CodeMissingPlate, CodeKcalBelowFloor}, is.Code, "week %d: %s", week+1, is.Date)
				}
				assert.Empty(t, spoiled(merged), "week %d", week+1)
				in = pwNextWeek(in, merged)
			}
		})
	}
}

// A week is planned again while a kept Sunday dinner holds the day's one cooking
// time, at breakfast: the dish for the days after it cooks in that time too.
func TestFewDays_AKeptCookTakesTheDishForTheDaysAfterBesideIt(t *testing.T) {
	in := pwFew(2, 6)
	in = pwEaten(in, 1, pwCell(1, pwBreakfast), nil, []int{1})
	in.State.Sessions[0].Portions = 1
	in.Target.Cells = slices.DeleteFunc(slices.Clone(in.Target.Cells), pwCell(1, pwDinner).Equal)
	_, merged, _ := pwFewPlan(t, in)
	for _, c := range emptyMeals(merged, in.Target) {
		assert.Equal(t, "Sat", c.Date.Format("Mon"), "only the first Saturday, with nothing cooked before it, stays empty")
	}
}

// One dish cooked on Sunday, the household's only cooking day, and kept for the
// whole week feeds every lunch and dinner until the next one: the week's dish
// limit (S8, 3 meals here) gives way to meals that would stay empty. Two dishes
// share them.
func TestFewDays_TheDishLimitGivesWayToAnEmptyMeal(t *testing.T) {
	for sessions, most := range map[int]int{1: 14, 2: 8} {
		in := pwFew(6)
		in.State.Settings.DefaultKeepDays = 6
		in.State.Settings.MaxCookOccasionsPerDay = sessions
		require.Equal(t, 3, in.State.Settings.MaxDishMeals())
		_, merged, _ := pwFewPlan(t, in)
		for _, c := range emptyMeals(merged, in.Target) {
			assert.Equal(t, "Sat", c.Date.Format("Mon"), "only the first Saturday, with nothing cooked before it, stays empty")
		}
		fed, unfed := aheadMeals(merged, in.Target)
		assert.Empty(t, unfed, "the next Saturday eats Sunday's batch")
		meals, all := map[int64]int{}, 0
		for i, ss := range merged.Sessions {
			meals[ss.FoodID] += len(fed[i])
		}
		for _, p := range merged.Plates {
			if p.SlotID != pwBreakfast {
				meals[merged.mainOf(p)]++
			}
		}
		for id, n := range meals {
			assert.LessOrEqual(t, n, most, merged.Foods[id].Name)
			all += n
		}
		assert.Equal(t, 14, all, "Sunday to Saturday")
	}
}

// A cooking day with one cooking time cooks the dish that keeps until the next
// one, not the one that ranks first and spoils before.
func TestFewDays_TheOnlyDishOfTheDayKeepsForTheDaysAfter(t *testing.T) {
	short := map[int64]int{}
	for id := range int64(11) {
		short[id+1] = 1
	}
	short[6], short[8], short[9] = 3, 3, 3
	in := pwKeep(pwFew(2, 6), short)
	_, merged, _ := pwFewPlan(t, in)
	for _, c := range emptyMeals(merged, in.Target) {
		assert.Equal(t, "Sat", c.Date.Format("Mon"), "only the first Saturday, with nothing cooked before it, stays empty")
	}
	_, unfed := aheadMeals(merged, in.Target)
	assert.Empty(t, unfed, "the next Saturday eats Wednesday's dish")
}

// A side that keeps shorter than its main does not leave the meals after it
// empty: they eat the main without the side.
func TestFewDays_AShortSideDoesNotEndTheBatch(t *testing.T) {
	in := pwKeep(pwFew(2, 6), map[int64]int{pwSalad: 0})
	_, merged, _ := pwFewPlan(t, in)
	for _, c := range emptyMeals(merged, in.Target) {
		assert.Equal(t, "Sat", c.Date.Format("Mon"))
	}
	sides := 0
	for _, p := range merged.Plates {
		for _, c := range p.Components {
			sides += b2i(c.FoodID == pwSalad)
		}
	}
	assert.Positive(t, sides, "the cooking days still serve it")
}

// The household's meat days are a hard rule: a meal stays empty rather than
// break it, also when a batch with meat could feed it.
func TestFewDays_TheMeatDaysHold(t *testing.T) {
	two := 2
	in := pwKeep(pwFew(2, 6), map[int64]int{1: 1, 2: 1, 3: 1, 6: 1, 8: 1, 9: 1, 10: 1})
	in.State.Profile.MeatDaysPerWeekMax = &two
	_, merged, ev := pwFewPlan(t, in)
	for _, is := range violations(ev.Issues) {
		assert.Equal(t, CodeMissingPlate, is.Code)
	}
	assert.NotEmpty(t, emptyMeals(merged, in.Target))
}

// The next week has meat days too: cooking on Fridays only, the dish for all its
// days until the next Friday has no meat, and a batch with meat is not cooked for
// more of them than the household eats meat on.
func TestFewDays_TheNextWeeksMeatDaysHold(t *testing.T) {
	two := 2
	in := pwFew(4)
	in.State.Settings.DefaultKeepDays = 6
	in.State.Profile.MeatDaysPerWeekMax = &two
	for _, id := range []int64{4, 5, 7} { // the household likes meat best
		f := in.State.Foods[id]
		f.Favorite, f.Staple = true, true
		in.State.Foods[id] = f
	}
	_, merged, _ := pwFewPlan(t, in)
	fed, unfed := aheadMeals(merged, in.Target)
	assert.Empty(t, unfed)
	for i, cells := range fed {
		if len(cells) > 4 {
			assert.NotEqual(t, "omnivore", string(merged.Foods[merged.Sessions[i].FoodID].DietClass), merged.Foods[merged.Sessions[i].FoodID].Name)
		}
	}

	fri := pwCell(6, pwDinner)
	prop := carryAhead(in.State, in.Target, Proposal{
		Sessions: []ProposedSession{{Key: "s1", FoodID: 4, CookDate: fri.Date, CookSlotID: fri.SlotID, Portions: 1}},
		Plates:   []ProposedPlate{{Date: fri.Date, SlotID: fri.SlotID, Eaters: 1, Components: []ProposedComponent{{FoodID: 4, Portions: 1, SessionKey: "s1"}}}},
	})
	assert.InDelta(t, 5, prop.Sessions[0].Portions, 0, "lunch and dinner of two days")
}

// Of last week's batches the one that spoils first is eaten first, so that the
// other still feeds the days no fresh batch reaches. A household that cooks
// every day eats the latest first.
func TestFewDays_WhatSpoilsFirstIsEatenFirst(t *testing.T) {
	first := func(days ...int) string {
		in := pwKeep(pwInput(pwLibrary), map[int64]int{6: 2, 8: 4})
		in.State.Profile.CookDays = profile.CookDaysOf(days)
		in.State.Sessions = []Session{
			{CookSession: plate.CookSession{ID: 1, FoodID: 6, CookDate: pwStart.AddDate(0, 0, -1), CookSlotID: pwLunch, Portions: 2}},
			{CookSession: plate.CookSession{ID: 2, FoodID: 8, CookDate: pwStart.AddDate(0, 0, -1), CookSlotID: pwDinner, Portions: 2}},
		}
		return in.State.Foods[newPlanner(in).pickSupply(pwCell(0, pwLunch), 1, false).food].Name
	}
	assert.Equal(t, "Lentil stew", first(2, 6))
	assert.Equal(t, "Risotto", first(0, 1, 2, 3, 4, 5, 6))
}

// No pass that improves the finished plan may swap the dish the next week's
// first days need, and a main the swaps cook for one plate gets a batch.
func TestFewDays_TheNextWeeksBatchOutlivesTheSwaps(t *testing.T) {
	week := &WeekEval{Days: 7}
	fed, starved := Evaluation{Week: week, ahead: 4}, Evaluation{Week: week, ahead: 2}
	assert.True(t, guardKeepsDay(fed, fed, nil, nil))
	assert.False(t, guardKeepsDay(fed, starved, nil, nil))
	assert.False(t, guardKeeps(fed, starved, nil, nil, 0))

	in := pwFew(2, 6)
	in.State.Ahead = []plate.CellKey{pwCell(7, pwLunch), pwCell(7, pwDinner)}
	fri := pwCell(6, pwDinner)
	prop := carryAhead(in.State, in.Target, Proposal{Plates: []ProposedPlate{{Date: fri.Date, SlotID: fri.SlotID, Eaters: 1, Components: []ProposedComponent{{FoodID: 1, Portions: 1}}}}})
	require.Len(t, prop.Sessions, 1)
	assert.InDelta(t, 3, prop.Sessions[0].Portions, 0)
}

// The note gives the reason that is true, with the setting that helps only
// where it does: one line per reason.
func TestCookDayLines_TheReasonIsTheTrueOne(t *testing.T) {
	all := func(n int) map[int64]int {
		out := map[int64]int{}
		for id := range int64(11) {
			out[id+1] = n
		}
		return out
	}
	freezes := func(in *ChooseInput) {
		f := in.State.Foods[3]
		f.Freezable = true
		in.State.Foods[3] = f
	}
	// lines are the notes of a week cooked on Wednesday whose Sunday lunch,
	// four days later, is empty.
	lines := func(set func(in *ChooseInput), lang string) string {
		in := pwKeep(pwInput(pwLibrary), all(1))
		in.State.Profile.CookDays = profile.CookDaysOf([]int{2})
		in = pwEaten(in, 1, pwCell(-3, pwLunch), []int{-3}, nil)
		in.Target.Cells = []plate.CellKey{pwCell(1, pwLunch), pwCell(1, pwDinner)}
		set(&in)
		return strings.Join(cookDayLines(in.State, in.Target, lang), "\n")
	}
	for _, c := range []struct {
		name, en, de string
		set          func(in *ChooseInput)
	}{
		{
			"no dish keeps that long", "Leftovers would have to keep 4 days, and the main that keeps longest in your library keeps 1. Another cooking day closer to them can feed them.",
			"Reste müssten 4 Tage halten, und das am längsten haltbare Hauptgericht deiner Rezepte hält 1. Ein weiterer Kochtag näher an ihnen kann für sie reichen.",
			func(*ChooseInput) {},
		},
		{
			"freezing would do", "keeps 1. With freezing on, portions frozen on the cooking day before can feed them.",
			"hält 1. Mit Einfrieren können am Kochtag davor eingefrorene Portionen für sie reichen.",
			func(in *ChooseInput) {
				freezes(in)
				in.Target.Cells = []plate.CellKey{pwCell(4, pwDinner), pwCell(6, pwLunch), pwCell(6, pwDinner)}
			},
		},
		{
			"last week's cooking day cannot freeze any more", "keeps 1. With freezing on, portions frozen this week can feed them from next week on.",
			"hält 1. Mit Einfrieren können diese Woche eingefrorene Portionen ab nächster Woche für sie reichen.",
			func(in *ChooseInput) {
				freezes(in)
				in.Target.Cells = append(in.Target.Cells, pwCell(4, pwDinner))
			},
		},
		{
			"the run does not plan the cooking day", "keeps 1. Another cooking day closer to them can feed them.",
			"hält 1. Ein weiterer Kochtag näher an ihnen kann für sie reichen.",
			freezes,
		},
		{
			"the week's cooking days are used up", "keeps 1.", "hält 1.",
			func(in *ChooseInput) {
				in.State.Settings.MaxCookDaysPerWeek = 1
				*in = pwEaten(*in, 2, pwCell(4, pwLunch), []int{4}, nil)
			},
		},
		{
			"the dishes that keep are used up", "Leftovers would have to keep 4 days, and every main that keeps that long is on the plan already, this week or in the last 3 weeks.",
			"jedes Hauptgericht, das so lange hält, steht schon auf dem Plan, diese Woche oder in den letzten 3 Wochen.",
			func(in *ChooseInput) {
				pwKeep(*in, map[int64]int{6: 4})
				in.State.EarlierMeals = []HistoryPlate{{Date: pwStart.AddDate(0, 0, -8), SlotID: pwLunch, FoodIDs: []int64{6}}}
			},
		},
		{
			"a second dish would do", `Fri lunch and Fri dinner stay empty. "Cooking sessions per day" is 1, so a cooking day cooks one dish: at 2 it can cook a second dish for them.`,
			"Fr Mittagessen und Fr Abendessen bleiben leer. „Kochtermine pro Tag“ steht auf 1, deshalb kocht ein Kochtag ein Gericht: bei 2 kann er ein zweites für sie kochen.",
			func(in *ChooseInput) {
				pwKeep(*in, map[int64]int{6: 4})
				*in = pwEaten(*in, 2, pwCell(4, pwLunch), []int{4}, nil)
				in.Target.Cells = []plate.CellKey{pwCell(4, pwDinner), pwCell(6, pwLunch), pwCell(6, pwDinner)}
			},
		},
		{
			"only the empty meals are planned", "Fri lunch and Fri dinner stay empty. No batch of a cooking day could feed them and no dish made without heat fits.",
			"Fr Mittagessen und Fr Abendessen bleiben leer. Kein Vorrat eines Kochtags reicht dafür, und kein Gericht ohne Kochen passt.",
			func(in *ChooseInput) {
				pwKeep(*in, map[int64]int{6: 4})
				*in = pwEaten(*in, 2, pwCell(4, pwLunch), []int{4}, nil)
				in.Target.Cells = []plate.CellKey{pwCell(6, pwLunch), pwCell(6, pwDinner)}
			},
		},
		{
			"last week's cooking is eaten", "These days come before this week's first cooking day, and nothing cooked last week is left for them.",
			"und von letzter Woche ist nichts Gekochtes für sie übrig.",
			func(in *ChooseInput) { pwKeep(*in, map[int64]int{6: 4}) },
		},
		{
			"only meat keeps that long", "and the mains that keep that long would go over your meat days.",
			"und mit den Hauptgerichten, die so lange halten, wären es zu viele Fleischtage.",
			func(in *ChooseInput) {
				pwKeep(*in, map[int64]int{7: 4})
				none := 0
				in.State.Profile.MeatDaysPerWeekMax = &none
			},
		},
		{
			"nothing was cooked", "and nothing cooked last week is left for them.",
			"und von letzter Woche ist nichts Gekochtes für sie übrig.",
			func(in *ChooseInput) { in.State.Sessions, in.State.Plates = nil, nil },
		},
		{
			"batch cooking is off", "Batch cooking is off, so on the other days only dishes made without heat can be planned, and none fits.",
			"Vorkochen ist aus, deshalb gehen an den anderen Tagen nur Gerichte ohne Kochen, und keines passt.",
			func(in *ChooseInput) { in.State.Settings.BatchCooking = false },
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			en := lines(c.set, "en")
			assert.Contains(t, en, c.en)
			assert.Contains(t, lines(c.set, "de"), c.de)
			assert.NotContains(t, en, "\n", "one line for one reason")
			if c.name == "the week's cooking days are used up" {
				assert.NotContains(t, en, "Another cooking day")
			}
			assert.Equal(t, strings.Contains(c.en, "With freezing on"), strings.Contains(en, "With freezing on"), en)
			assert.Equal(t, c.name == "a second dish would do", strings.Contains(en, "Cooking sessions per day"))
			assert.Equal(t, c.name == "nothing was cooked" || c.name == "last week's cooking is eaten", strings.Contains(en, "nothing cooked last week is left"))
		})
	}
	one := lines(func(in *ChooseInput) { in.Target.Cells = in.Target.Cells[:1] }, "en")
	assert.Contains(t, one, "Sun lunch stays empty.")
	assert.Contains(t, one, "Another cooking day closer to it can feed it.")
}
