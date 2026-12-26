package agent

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/jaltszeimer/plantry/backend/internal/domain/planning"
	"github.com/jaltszeimer/plantry/backend/internal/domain/planview"
)

func floorIssue(kcal float64) planning.Issue {
	return planning.Issue{
		Rule: "H9", Code: planning.CodeKcalBelowFloor, Severity: planning.SeverityViolation, Date: "2027-01-01",
		Params: map[string]any{"kcal": kcal, "floor_kcal": 1500.0},
	}
}

// The guard's reason for a day that would fall under its minimum says what
// the day holds now and, when the user keeps it under its minimum, that this
// is the amount they chose to keep (lab B4, C3: "would fall to 998 kcal" hid
// that the day held 1191 kcal and was kept so).
func TestFloorWhy_TellsTheCurrentValueAndWhatIsKept(t *testing.T) {
	t.Parallel()
	day := func(kcal float64, issues ...planning.Issue) planning.Evaluation {
		return planning.Evaluation{Days: []planning.DayEval{{Date: "2027-01-01", Kcal: kcal}}, Issues: issues}
	}
	en, de := floorWhy(floorIssue(1400), day(1650), nil)
	assert.Equal(t, "Fri 1 Jan would fall from 1650 kcal to 1400 kcal, under its minimum of 1500 kcal", en)
	assert.Equal(t, "Freitag, 1. Jan. würde von 1650 kcal auf 1400 kcal fallen, unter den Mindestwert von 1500 kcal", de)

	en, de = floorWhy(floorIssue(998), day(1191, floorIssue(1191)), nil)
	assert.Equal(t, "Fri 1 Jan would fall from 1191 kcal to 998 kcal, further under its minimum of 1500 kcal", en)
	assert.Equal(t, "Freitag, 1. Jan. würde von 1191 kcal auf 998 kcal fallen, weiter unter den Mindestwert von 1500 kcal", de)

	en, de = floorWhy(floorIssue(998), day(1191, floorIssue(1191)), acceptedOf(floorIssue(1191)))
	assert.Equal(t, "Fri 1 Jan would fall from 1191 kcal to 998 kcal, further under its minimum of 1500 kcal than the 1191 kcal you chose to keep", en)
	assert.Equal(t, "Freitag, 1. Jan. würde von 1191 kcal auf 998 kcal fallen, weiter unter den Mindestwert von 1500 kcal als die 1191 kcal, die du so behalten wolltest", de)

	// No day to compare with, or no fall (the minimum moved): the plain reason.
	plainEN, plainDE := hardWhyL(floorIssue(998))
	en, de = floorWhy(floorIssue(998), planning.Evaluation{}, nil)
	assert.Equal(t, plainEN, en)
	assert.Equal(t, plainDE, de)
	en, _ = floorWhy(floorIssue(998), day(998), nil)
	assert.Equal(t, plainEN, en)
}

// The lint's view of the plan page: goals back a number on any turn, measured
// figures only while nothing was saved, and a kept break names its weekday.
func TestPlanNumbersOf(t *testing.T) {
	t.Parallel()
	assert.Empty(t, planNumbersOf(nil).goals)
	kept := planning.Issue{Rule: "H2", Code: planning.CodeTooManyCookOccasions, Severity: planning.SeverityViolation, Date: "2026-12-29", Params: map[string]any{"count": 2.0, "max": 1.0}}
	open := planning.Issue{Rule: "H2", Code: planning.CodeTooManyCookOccasions, Severity: planning.SeverityViolation, Date: "2026-12-31", Params: map[string]any{"count": 2.0, "max": 1.0}}
	acc := planning.Accept(kept)
	p := &planview.Plan{
		Targets: &planview.Targets{Kcal: 2200, ProteinG: 165, FatG: 73.3, CarbsG: 220},
		Verdict: &planning.WeekVerdict{Verdict: planning.Verdict{Figures: []planning.Figure{
			{Quantity: planning.QuantityKcal, State: planning.FigureHigh, Value: 2354, Target: 2200, Low: 2090, High: 2310},
			{Quantity: planning.QuantityProtein, State: planning.FigureLow, Value: 90.8, Target: 165, Low: 165},
		}}},
		Days: []planview.Day{
			{Date: time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC), Verdict: &planning.Verdict{Figures: []planning.Figure{{Quantity: planning.QuantityKcal, State: planning.FigureLow, Value: 1191, Target: 2000, Low: 1800, High: 2100, Kept: true}}}},
			{Date: time.Date(2027, 1, 2, 0, 0, 0, 0, time.UTC)},
		},
		Issues: []planning.Issue{kept, open}, Accepted: planning.Accepted{acc.Key: acc},
	}
	n := planNumbersOf(p)
	for _, g := range []string{"2200", "165", "73", "220", "2090", "2310", "2000", "1800", "2100"} {
		assert.True(t, n.goals[g], "goal %s", g)
	}
	assert.False(t, n.goals["2354"], "a measured figure is no goal")
	for _, f := range []string{"2354", "90.8", "1191"} {
		assert.True(t, n.figures[f], "figure %s", f)
	}
	assert.Equal(t, map[string]bool{"Fri": true, "Tue": true}, n.keptDays, "the kept day figure and the kept break, not the open one on Thursday")
}
