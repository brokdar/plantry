package planning_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/domain/food"
	"github.com/jaltszeimer/plantry/backend/internal/domain/planning"
)

// byDayState is a household with 15 minutes on Tuesday and 90 on Wednesday
// and two mains: the favourite takes 45 minutes, the other 10, each a batch
// of refPortions. By weekday and weekend alone (30 and 60) a batch of three
// plates may take 60 minutes on a Tuesday.
func byDayState(chef bool, refPortions float64) planning.State {
	s := baseState()
	s.Settings.ChefOn, s.Settings.BatchCooking = chef, refPortions > 1
	s.Profile.MinutesWeekday, s.Profile.MinutesWeekend = 30, 60
	s.Profile.MinutesByDay = []int{15, 15, 90, 15, 15, 60, 90}
	slow := timed(101, "Slow", 45, 0)
	slow.Favorite, slow.ReferencePortions = true, refPortions
	fast := timed(102, "Fast", 10, 0)
	fast.ReferencePortions = refPortions
	s.Foods = map[int64]planning.FoodFacts{101: slow, 102: fast}
	return s
}

// KIT-1: with minutes per day each day's own count, for a batch too, in the
// soft preference and in GATE-2 (Chef on) alike.
func TestHeuristic_MinutesByDay(t *testing.T) {
	for _, chef := range []bool{false, true} {
		for _, tc := range []struct {
			name, date string
			portions   float64
			wants      int64
		}{
			{"Tuesday's 15 minutes take the quick dish", tue, 1, 102},
			{"Wednesday's 90 take the favourite", wed, 1, 101},
			{"a batch gets no more on Tuesday", tue, 3, 102},
			{"a batch on Wednesday", wed, 3, 101},
		} {
			t.Run(tc.name, func(t *testing.T) {
				p := choose(t, planning.ChooseInput{State: byDayState(chef, tc.portions), Target: targetCells(cell(tc.date, dinner))})
				require.Len(t, p.Sessions, 1)
				assert.Equal(t, tc.wants, p.Sessions[0].FoodID)
			})
		}
	}
	// Without minutes per day the batch keeps the weekend's 60 on a Tuesday.
	s := byDayState(false, 3)
	s.Profile.MinutesByDay = nil
	p := choose(t, planning.ChooseInput{State: s, Target: targetCells(cell(tue, dinner))})
	require.Len(t, p.Sessions, 1)
	assert.EqualValues(t, 101, p.Sessions[0].FoodID)
}

// S11 names the day's own minutes: 45 of a batch are over Tuesday's 15 and
// within Wednesday's 90.
func TestKitchenMinutesIssue_MinutesByDay(t *testing.T) {
	s := byDayState(false, 3)
	tgt := windowTarget(s)
	ev := planning.Evaluate(planning.Merge(s, tgt, planning.Proposal{Plates: []planning.ProposedPlate{
		pplate(tue, dinner, fresh(101)), pplate(wed, dinner, fresh(101)),
	}}), tgt)
	got := kitchenIssues(ev)
	require.Len(t, got, 1)
	assert.Equal(t, tue, got[0].Date)
	assert.EqualValues(t, 45, got[0].Params["minutes"])
	assert.EqualValues(t, 15, got[0].Params["max"])
}

// H8 with the Chef on and minutes per day: a dish only the longest days have
// time for is no choice for the short ones, so a repeat there is a warning
// (the library is too small), as with weekday and weekend minutes.
func TestH8_MinutesByDayCountSlowDishesForTheLongDaysOnly(t *testing.T) {
	build := func(byDay []int) []planning.Issue {
		s := byDayState(true, 1)
		s.Profile.MinutesByDay = byDay
		for id := int64(103); id < 110; id++ {
			s.Foods[id] = timed(id, "Slow too", 45, 0)
		}
		s.Foods[102] = func() planning.FoodFacts {
			f := recipe(102, "Fast", food.RoleMain, "vegan", 600)
			f.Minutes = 10
			return f
		}()
		tgt := windowTarget(s)
		var plates []planning.ProposedPlate
		for _, d := range []string{mon, tue, thu, fri} {
			plates = append(plates, pplate(d, dinner, fresh(102)))
		}
		var out []planning.Issue
		for _, is := range planning.Check(planning.Merge(s, tgt, planning.Proposal{Plates: plates}), tgt) {
			if is.Rule == "H8" {
				out = append(out, is)
			}
		}
		return out
	}
	severities := func(list []planning.Issue) map[planning.Severity]bool {
		out := map[planning.Severity]bool{}
		for _, is := range list {
			out[is.Severity] = true
		}
		return out
	}
	assert.Equal(t, map[planning.Severity]bool{planning.SeverityWarning: true}, severities(build([]int{90, 15, 15, 15, 15, 15, 15})), "only Monday has time for the slow dishes")
	assert.Equal(t, map[planning.Severity]bool{planning.SeverityViolation: true}, severities(build([]int{90, 90, 90, 90, 90, 90, 90})), "every day has")
}
