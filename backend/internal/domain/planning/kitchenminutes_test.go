package planning_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/domain/food"
	"github.com/jaltszeimer/plantry/backend/internal/domain/planning"
	"github.com/jaltszeimer/plantry/backend/internal/domain/profile"
)

func kitchenIssues(ev planning.Evaluation) []planning.Issue {
	var out []planning.Issue
	for _, is := range ev.Issues {
		if is.Code == planning.CodeKitchenMinutes {
			out = append(out, is)
		}
	}
	return out
}

// timed is a main with a preparation and a cooking time; prep < 0 leaves the
// preparation time unrecorded.
func timed(id int64, name string, prep, cook int) planning.FoodFacts {
	f := recipe(id, name, food.RoleMain, "vegan", 600)
	f.ReferencePortions = 1
	f.Minutes = cook
	if prep >= 0 {
		f.PrepMinutes, f.PrepKnown, f.Minutes = prep, true, prep+cook
	}
	return f
}

// KIT-1: the kitchen minutes count a recipe's preparation time unless the
// kitchen counts preparation and cooking together. A recipe without a
// recorded preparation time counts with the only time it has, one without
// any time never.
func TestKitchenMinutes_CountPreparationOrTotal(t *testing.T) {
	s := baseState()
	braise := timed(101, "Braise", 15, 90)
	noPrep := timed(102, "Imported", -1, 45)
	zeroPrep := timed(103, "Baked potatoes", 0, 60)
	unknown := timed(104, "No times", -1, 0)

	assert.Equal(t, 15, s.KitchenMinutes(braise), "preparation only is the default")
	assert.Equal(t, 45, s.KitchenMinutes(noPrep), "no preparation time recorded: its whole time")
	assert.Equal(t, 0, s.KitchenMinutes(zeroPrep), "a recorded 0 is 0")
	assert.Equal(t, 0, s.KitchenMinutes(unknown))

	s.Profile.MinutesCount = profile.CountPreparation
	assert.Equal(t, 15, s.KitchenMinutes(braise))
	s.Profile.MinutesCount = profile.CountTotal
	assert.Equal(t, 105, s.KitchenMinutes(braise))
	assert.Equal(t, 60, s.KitchenMinutes(zeroPrep))
	assert.Equal(t, 0, s.KitchenMinutes(unknown))
	assert.Equal(t, 0, s.KitchenMinutes(planning.FoodFacts{Kind: food.KindLeaf, Minutes: 10}), "a leaf is not cooked")
}

// The heuristic's soft preference follows the count: the favourite braise
// (15 min of preparation, 90 in the oven) fits a 30 minute weekday when only
// the preparation counts and yields to the quick dish when all of it does.
func TestHeuristic_TimeAllowanceFollowsTheCount(t *testing.T) {
	build := func(count profile.MinutesCount, chef bool) planning.State {
		s := baseState()
		s.Profile.MinutesWeekday, s.Profile.MinutesWeekend, s.Profile.MinutesCount = 30, 60, count
		s.Settings.ChefOn = chef
		slow := timed(101, "Braise", 15, 90)
		slow.Favorite = true
		s.Foods = map[int64]planning.FoodFacts{101: slow, 102: timed(102, "Stir-fry", 20, 5)}
		return s
	}
	pick := func(s planning.State) int64 {
		p := choose(t, planning.ChooseInput{State: s, Target: targetCells(cell(tue, dinner))})
		require.Len(t, p.Sessions, 1)
		return p.Sessions[0].FoodID
	}
	assert.EqualValues(t, 101, pick(build("", false)), "the default counts the preparation")
	assert.EqualValues(t, 101, pick(build(profile.CountPreparation, false)))
	assert.EqualValues(t, 102, pick(build(profile.CountTotal, false)), "105 minutes are over 30")
	// GATE-2 (Chef on) reads the same minutes.
	assert.EqualValues(t, 101, pick(build(profile.CountPreparation, true)))
	assert.EqualValues(t, 102, pick(build(profile.CountTotal, true)))
}

// S11: a day whose cooks take more kitchen minutes than it has is one soft
// issue on the day, with the minutes, the limit, what is counted and the
// meal that alone is over; it follows the count, never has options, is shown
// on the board and is no hard issue.
func TestKitchenMinutesIssue_PerModeAndDay(t *testing.T) {
	build := func(count profile.MinutesCount, plates ...planning.ProposedPlate) planning.Evaluation {
		s := baseState()
		s.Profile.MinutesWeekday, s.Profile.MinutesWeekend, s.Profile.MinutesCount = 30, 60, count
		s.Settings.MaxCookOccasionsPerDay = 2
		s.Foods[101] = timed(101, "Braise", 15, 90)
		s.Foods[102] = timed(102, "Stir-fry", 20, 5)
		s.Foods[103] = timed(103, "Layer cake", 50, 30)
		tgt := windowTarget(s)
		return planning.Evaluate(planning.Merge(s, tgt, planning.Proposal{Plates: plates}), tgt)
	}

	assert.Empty(t, kitchenIssues(build("", pplate(tue, dinner, fresh(101)))), "15 minutes of preparation fit 30")

	got := kitchenIssues(build(profile.CountTotal, pplate(tue, dinner, fresh(101))))
	require.Len(t, got, 1, "105 minutes in all do not")
	is := got[0]
	assert.Equal(t, "S11", is.Rule)
	assert.Equal(t, planning.SeveritySoft, is.Severity)
	assert.Equal(t, tue, is.Date)
	assert.Nil(t, is.SlotID, "a day's issue")
	assert.Empty(t, is.Options)
	assert.EqualValues(t, 105, is.Params["minutes"])
	assert.EqualValues(t, 30, is.Params["max"])
	assert.Equal(t, "total", is.Params["count"])
	assert.EqualValues(t, dinner, is.Params["slot_id"], "the dinner alone is over")

	// Two cooks that only together are over: the day's sum, no single meal.
	got = kitchenIssues(build("", pplate(tue, lunch, fresh(101)), pplate(tue, dinner, fresh(102))))
	require.Len(t, got, 1)
	assert.EqualValues(t, 35, got[0].Params["minutes"])
	assert.Equal(t, "preparation", got[0].Params["count"])
	assert.NotContains(t, got[0].Params, "slot_id")

	// One issue a day, in date order; the weekend has its own minutes.
	got = kitchenIssues(build("", pplate(wed, dinner, fresh(103)), pplate(tue, dinner, fresh(103)), pplate(sat, dinner, fresh(103))))
	require.Len(t, got, 2, "50 minutes fit Saturday's 60")
	assert.Equal(t, []string{tue, wed}, []string{got[0].Date, got[1].Date})

	ev := build("", pplate(tue, dinner, fresh(103)))
	board := planning.BoardSoftIssues(planning.State{}, ev.Issues)
	assert.Len(t, kitchenIssues(planning.Evaluation{Issues: board}), 1, "the board shows it")
}

// No kitchen minutes known (a hand-built state): no issue.
func TestKitchenMinutesIssue_NoneWithoutMinutes(t *testing.T) {
	s := baseState()
	s.Foods[103] = timed(103, "Layer cake", 50, 30)
	tgt := windowTarget(s)
	ev := planning.Evaluate(planning.Merge(s, tgt, planning.Proposal{Plates: []planning.ProposedPlate{pplate(tue, dinner, fresh(103))}}), tgt)
	assert.Empty(t, kitchenIssues(ev))
}

// The issue reads the minutes the planner granted: a recipe for at least
// three plates makes its day a batch cook day with the weekend minutes, so a
// generated week is not marked for what the planner allowed on purpose.
func TestKitchenMinutesIssue_SameAllowanceAsThePlanner(t *testing.T) {
	build := func(batch bool, ref float64) planning.State {
		s := baseState()
		s.Settings.BatchCooking = batch
		s.Profile.MinutesWeekday, s.Profile.MinutesWeekend = 30, 60
		slow := timed(101, "Big pot", 45, 60)
		slow.ReferencePortions, slow.Favorite = ref, true
		fast := timed(102, "Stir-fry", 20, 5)
		fast.ReferencePortions = ref
		s.Foods = map[int64]planning.FoodFacts{101: slow, 102: fast}
		return s
	}
	for _, tc := range []struct {
		name   string
		s      planning.State
		picks  int64
		issues int
	}{
		{"a batch for 3 plates gets the weekend minutes", build(true, 3), 101, 0},
		{"a batch for 2 plates does not, so the planner takes the quick dish", build(true, 2), 102, 0},
		{"without batch cooking neither", build(false, 3), 102, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tgt := targetCells(cell(tue, dinner))
			p := choose(t, planning.ChooseInput{State: tc.s, Target: tgt})
			require.Len(t, p.Sessions, 1)
			assert.Equal(t, tc.picks, p.Sessions[0].FoodID)
			ev := planning.Evaluate(planning.Merge(tc.s, tgt, p), tgt)
			assert.Len(t, kitchenIssues(ev), tc.issues)
		})
	}

	// By hand the same pot for two plates is over a weekday's 30 minutes.
	s := build(true, 2)
	tgt := windowTarget(s)
	ev := planning.Evaluate(planning.Merge(s, tgt, planning.Proposal{Plates: []planning.ProposedPlate{pplate(tue, dinner, fresh(101))}}), tgt)
	got := kitchenIssues(ev)
	require.Len(t, got, 1)
	assert.EqualValues(t, 45, got[0].Params["minutes"])
	assert.EqualValues(t, 30, got[0].Params["max"])

	// For three it is a batch cook day: 45 minutes fit the weekend's 60.
	s = build(true, 3)
	ev = planning.Evaluate(planning.Merge(s, tgt, planning.Proposal{Plates: []planning.ProposedPlate{pplate(tue, dinner, fresh(101))}}), tgt)
	assert.Empty(t, kitchenIssues(ev))
}

// The heuristic counts the day, not the cook: a day with two cooking times
// takes two dishes that together stay within its minutes, also where the
// first pick alone would fit and leave the second no room (the favourite's 25
// of 30 minutes). Where the library has nothing that fits, both meals are
// still planned and the day carries the hint.
func TestHeuristic_KeepsTheDayWithinItsKitchenMinutes(t *testing.T) {
	build := func(foods ...planning.FoodFacts) (planning.State, planning.Target) {
		s := baseState()
		s.Settings.BatchCooking, s.Settings.MaxCookOccasionsPerDay = false, 2
		s.Profile.MinutesWeekday, s.Profile.MinutesWeekend = 30, 60
		s.Foods = map[int64]planning.FoodFacts{}
		for _, f := range foods {
			s.Foods[f.ID] = f
		}
		return s, targetCells(cell(tue, lunch), cell(tue, dinner))
	}
	slow := timed(101, "Gratin", 25, 40)
	slow.Favorite = true

	s, tgt := build(slow, timed(102, "Stir-fry", 10, 5), timed(103, "Omelette", 10, 5))
	p := choose(t, planning.ChooseInput{State: s, Target: tgt})
	require.Len(t, p.Plates, 2)
	var cooked []int64
	for _, ss := range p.Sessions {
		cooked = append(cooked, ss.FoodID)
	}
	assert.ElementsMatch(t, []int64{102, 103}, cooked, "25 + 10 minutes are over 30, 10 + 10 are not")
	assert.Empty(t, kitchenIssues(planning.Evaluate(planning.Merge(s, tgt, p), tgt)))

	s, tgt = build(slow, timed(102, "Stir-fry", 20, 5))
	p = choose(t, planning.ChooseInput{State: s, Target: tgt})
	require.Len(t, p.Plates, 2, "nothing fits: the meals are planned all the same")
	got := kitchenIssues(planning.Evaluate(planning.Merge(s, tgt, p), tgt))
	require.Len(t, got, 1)
	assert.EqualValues(t, 45, got[0].Params["minutes"])
}

// A plan whose only dish is over the kitchen minutes is still saved in full:
// the rule is soft and a run never fails on it.
func TestKitchenMinutesIssue_NeverStopsAPlan(t *testing.T) {
	s := baseState()
	s.Profile.MinutesWeekday, s.Profile.MinutesWeekend = 20, 20
	s.Foods = map[int64]planning.FoodFacts{103: timed(103, "Layer cake", 50, 30)}
	tgt := targetCells(cell(tue, dinner))
	p := choose(t, planning.ChooseInput{State: s, Target: tgt})
	require.Len(t, p.Plates, 1, "the meal is planned")
	m := planning.Merge(s, tgt, p)
	ev := planning.Evaluate(m, tgt)
	require.Len(t, kitchenIssues(ev), 1)
	for _, is := range planning.Check(m, tgt) {
		assert.NotEqual(t, planning.CodeKitchenMinutes, is.Code, "not a hard rule")
	}
	assert.Zero(t, ev.Totals.Violations)
}

func kitchenIssue(date string, minutes, limit int) planning.Issue {
	return planning.Issue{
		Rule: "S11", Code: planning.CodeKitchenMinutes, Severity: planning.SeveritySoft,
		Date: date, Params: map[string]any{"minutes": minutes, "max": limit, "count": "preparation"},
	}
}

// Keep: the key is the rule and its day; a kept day asks again once it takes
// ten more minutes, not for five.
func TestKitchenMinutesIssue_AcceptKeyAndWorseStep(t *testing.T) {
	is := kitchenIssue(tue, 50, 30)
	assert.Equal(t, "S11|kitchen_minutes_exceeded|"+tue+"|0", planning.AcceptKey(is))
	withSlot := kitchenIssue(tue, 50, 30)
	withSlot.Params["slot_id"] = dinner
	assert.Equal(t, planning.AcceptKey(is), planning.AcceptKey(withSlot), "the meal named is no part of the key")
	assert.NotEqual(t, planning.AcceptKey(is), planning.AcceptKey(kitchenIssue(wed, 50, 30)))

	b, ok := planning.Badness(is)
	require.True(t, ok)
	assert.InDelta(t, 20, b, 1e-9)
	assert.InDelta(t, 10, planning.WorseStep(planning.CodeKitchenMinutes), 1e-9)

	acc := accepted(is)
	assert.True(t, acc.Covers(kitchenIssue(tue, 50, 30)))
	assert.True(t, acc.Covers(kitchenIssue(tue, 55, 30)), "five more minutes are the same break")
	assert.False(t, acc.Covers(kitchenIssue(tue, 60, 30)), "ten more ask again")
	assert.False(t, acc.Covers(kitchenIssue(wed, 50, 30)), "another day")

	assert.False(t, planning.Worsened(is, kitchenIssue(tue, 55, 30)))
	assert.True(t, planning.Worsened(is, kitchenIssue(tue, 60, 30)))
	d := acc.Diff([]planning.Issue{is}, []planning.Issue{kitchenIssue(tue, 62, 30)})
	assert.Len(t, d.Worsened, 1, "a hand edit that adds twelve minutes reports it")
}
