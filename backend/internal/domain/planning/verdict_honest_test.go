package planning_test

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/domain/availability"
	"github.com/jaltszeimer/plantry/backend/internal/domain/planning"
	"github.com/jaltszeimer/plantry/backend/internal/domain/profile"
)

// withoutDinners takes the dinner plate off the first n days of s.
func withoutDinners(s planning.State, n int) planning.State {
	dates := map[string]bool{}
	for _, d := range s.Window.Days()[:n] {
		dates[d.Format("2006-01-02")] = true
	}
	var kept []planning.Plate
	for _, p := range s.Plates {
		if p.SlotID == dinner && dates[p.Date.Format("2006-01-02")] {
			continue
		}
		kept = append(kept, p)
	}
	s.Plates = kept
	return s
}

func TestVerdicts_AWeekNothingJudgedIsNotFits(t *testing.T) {
	// Every day holds two of its three meals: no day is judged, nothing is off.
	s := withoutDinners(verdictState(week7(nil)...), 7)
	ev, week, days := verdicts(s, nil)
	requireVerdictIsIssues(t, ev, week, days)
	assert.Empty(t, days)
	assert.Zero(t, week.Days)
	assert.Equal(t, 7, week.UnjudgedDays)
	assert.Equal(t, planning.VerdictUnjudged, week.State, "a week nothing was judged in does not fit")
}

func TestVerdicts_APlannedDayNotJudgedIsNotFits(t *testing.T) {
	// Six days fit; Saturday's dinner is empty, so Saturday is not judged.
	s := withoutDinners(verdictState(week7(nil)...), 1)
	_, week, days := verdicts(s, nil)
	assert.NotContains(t, days, sat)
	assert.Equal(t, 6, week.Days)
	assert.Equal(t, 1, week.UnjudgedDays)
	assert.Equal(t, planning.VerdictUnjudged, week.State)

	// Two judged days are no week: nothing judged the week as a whole.
	_, week, _ = verdicts(verdictState(fitDay, fitDay), nil)
	assert.Empty(t, week.Figures)
	assert.Equal(t, planning.VerdictUnjudged, week.State)

	// A day that is off still makes the week off.
	s = withoutDinners(verdictState(week7(map[int]verdictDay{3: {1500, 75}})...), 1)
	_, week, _ = verdicts(s, nil)
	assert.Equal(t, planning.VerdictOff, week.State)
}

// withoutLastDay takes every plate off the window's last day.
func withoutLastDay(s planning.State) planning.State {
	last := s.Window.Days()[6]
	s.Plates = slices.DeleteFunc(slices.Clone(s.Plates), func(p planning.Plate) bool { return p.Date.Equal(last) })
	return s
}

func TestVerdicts_ADraftDayWithEveryMealEmptyIsNotFits(t *testing.T) {
	// A draft whose Friday is empty: the board marks its three meals.
	s := withoutLastDay(verdictState(week7(nil)...))
	ev, week, _ := verdicts(s, nil)
	assert.Equal(t, 6, week.Days)
	assert.Equal(t, 1, week.UnjudgedDays, "the empty planned day is not judged")
	assert.Equal(t, planning.VerdictUnjudged, week.State)
	assert.Zero(t, week.Breaks, "an empty meal is no break")
	assert.Equal(t, 3, ev.Days[6].EmptyMeals)

	// A day before today is history, not an empty meal.
	past := s
	past.Today = s.Window.Days()[6].AddDate(0, 0, 1)
	_, week, _ = verdicts(past, nil)
	assert.Zero(t, week.UnjudgedDays)

	// Without a kcal target nothing is judged, and no day is called open.
	noGoal := withoutDinners(s, 1)
	noGoal.Profile.KcalTarget = nil
	_, week, _ = verdicts(noGoal, nil)
	assert.Zero(t, week.Days)
	assert.Zero(t, week.UnjudgedDays)

	// Routine and away cells are no empty meals.
	last := s.Window.Days()[6]
	for i, c := range s.Cells {
		if c.Date.Equal(last) {
			s.Cells[i].Mode = availability.ModeRoutine
			if c.SlotID == dinner {
				s.Cells[i].Mode = availability.ModeNone
			}
		}
	}
	_, week, _ = verdicts(s, nil)
	assert.Zero(t, week.UnjudgedDays)

	// A hand-planned window may leave a day empty: the board marks nothing.
	s = withoutLastDay(verdictState(week7(nil)...))
	for i := range s.Plates {
		s.Plates[i].Confirmed = true
	}
	for i := range s.Sessions {
		s.Sessions[i].Confirmed = true
	}
	_, week, _ = verdicts(s, nil)
	assert.Zero(t, week.UnjudgedDays)

	// A week with no plate at all is not planned yet, not seven days unjudged.
	s.Plates = nil
	_, week, _ = verdicts(s, nil)
	assert.Zero(t, week.Days)
	assert.Zero(t, week.UnjudgedDays)
}

func TestVerdicts_AnOpenHardBreakIsNotFits(t *testing.T) {
	for _, tc := range []struct {
		name string
		open func(*planning.State)
		rule string
	}{
		{"diet", func(s *planning.State) {
			s.Profile.DietType = profile.DietVegetarian
			f := s.Foods[100]
			f.DietClass = "omnivore"
			s.Foods[100] = f
		}, "H5"},
		{"cooking times", func(s *planning.State) { s.Settings.MaxCookOccasionsPerDay = 2 }, "H2"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := verdictState(week7(nil)...)
			tc.open(&s)
			ev, week, days := verdicts(s, nil)
			requireVerdictIsIssues(t, ev, week, days)
			var breaks []planning.Issue
			for _, is := range ev.Issues {
				if is.Rule == tc.rule && is.Severity == planning.SeverityViolation {
					breaks = append(breaks, is)
				}
			}
			require.NotEmpty(t, breaks)
			assert.Equal(t, planning.VerdictFits, week.FigureState(), "the calories and macros fit")
			assert.Equal(t, len(breaks), week.Breaks)
			assert.Equal(t, planning.VerdictOff, week.State, "an open hard break is not fits")

			// Kept, the breaks are kept: they no longer count, and are not fine.
			acc := planning.Accepted{}
			for _, is := range breaks {
				a := planning.Accept(is)
				acc[a.Key] = a
			}
			_, week, _ = verdicts(s, acc)
			assert.Zero(t, week.Breaks)
			assert.Equal(t, len(breaks), week.BreaksKept)
			assert.Equal(t, planning.VerdictFits, week.State)
		})
	}
}

func TestOpenDayIssues_ADayWithAnEmptyMealUnderItsRange(t *testing.T) {
	s := verdictState(week7(nil)...)
	assert.Empty(t, planning.OpenDayIssues(s, planning.Evaluate(s, windowTarget(s))), "complete days are S2's")

	// Saturday's dinner taken off: 1200 of 1800 kcal, under the 1620 kcal low end.
	s = withoutDinners(s, 1)
	ev := planning.Evaluate(s, windowTarget(s))
	assert.Empty(t, softOf(ev, "S2"), "S2 does not judge a day with an empty meal")
	got := planning.OpenDayIssues(s, ev)
	require.Len(t, got, 1)
	is := got[0]
	assert.Equal(t, [4]string{"S2", planning.CodeKcalBelowBand, string(planning.SeveritySoft), sat}, [4]string{is.Rule, is.Code, string(is.Severity), is.Date})
	assert.Nil(t, is.SlotID)
	assert.Equal(t, map[string]any{
		"kcal": 1200.0, "target_kcal": 1800.0, "gap_to_target_kcal": 600.0, "gap_to_range_kcal": 420.0,
		"band_low_kcal": 1620.0, "band_high_kcal": 1980.0, "open_meals": 1,
	}, is.Params)

	// A day before today is history.
	s.Today = day(sun)
	assert.Empty(t, planning.OpenDayIssues(s, planning.Evaluate(s, windowTarget(s))))
}
