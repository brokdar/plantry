package agent

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/domain/planning"
	"github.com/jaltszeimer/plantry/backend/internal/domain/planview"
	"github.com/jaltszeimer/plantry/backend/internal/domain/plate"
	"github.com/jaltszeimer/plantry/backend/internal/domain/window"
)

// The report says "fits", "off", "just under" and "kept" as the verdict of
// the plan page does: from the checker's issues, never from a comparison of
// its own.

// weekEv is a week of 7 judged days averaging pct percent of 2000 kcal and
// protein grams against 100, with the issues the checker has for it.
func weekEv(pct, protein float64, issues ...planning.Issue) planning.Evaluation {
	target := 2000.0
	ev := planning.Evaluation{Issues: issues, Week: &planning.WeekEval{
		Days: 7, AvgKcal: pct / 100 * target, TargetKcal: target, Pct: pct,
		AvgProteinG: protein, TargetProteinG: 100, ProteinPct: protein,
	}}
	return ev
}

func weekKcalLow(pct float64) planning.Issue {
	return planning.Issue{
		Rule: "S4", Code: planning.CodeWeekKcalBelowBand, Severity: planning.SeveritySoft,
		Params: map[string]any{"pct": pct, "band_low_pct": 95.0, "band_high_pct": 105.0},
	}
}

func weekProteinLow(g float64) planning.Issue {
	return planning.Issue{
		Rule: "S3", Code: planning.CodeWeekProteinLow, Severity: planning.SeveritySoft,
		Params: map[string]any{"avg_protein_g": g, "target_protein_g": 100.0},
	}
}

func weekLines(before, after planning.Evaluation, acc planning.Accepted) []string {
	in := reportInput{facts: &factSink{}, before: before, after: after, acc: acc}
	weekFacts(in, planning.State{}, planning.State{})
	return enLines(in.facts)
}

// Off is the checker's answer. 94.7 % of the target is under the week's range
// for the checker and the plan page; the report's own half-point tolerance
// called it inside and told nothing.
func TestWeekFacts_EnergyIsOffWhereTheCheckerSaysSo(t *testing.T) {
	t.Parallel()
	got := weekLines(weekEv(98, 100), weekEv(94.7, 100, weekKcalLow(94.7)), nil)
	assert.Equal(t, []string{"For the week: average energy is 94.7% of the target (was 98%); the week's range is 95–105%."}, got)
}

// Fits: no issue, no line, however far the average moved inside its range.
func TestWeekFacts_FitsTellsNothing(t *testing.T) {
	t.Parallel()
	assert.Empty(t, weekLines(weekEv(104, 100), weekEv(96, 100), nil))
}

// The step only asks whether this change moved the week noticeably: off
// before and after, and moved by less than three points, is an earlier
// warning, not news of the change.
func TestWeekFacts_StepIsOnlyAboutTheMove(t *testing.T) {
	t.Parallel()
	assert.Empty(t, weekLines(weekEv(94, 100, weekKcalLow(94)), weekEv(92, 100, weekKcalLow(92)), nil), "two points")
	assert.Empty(t, weekLines(weekEv(100, 99, weekProteinLow(99)), weekEv(100, 96, weekProteinLow(96)), nil), "three grams")
}

func weekKcalHigh(pct float64) planning.Issue {
	return planning.Issue{
		Rule: "S4", Code: planning.CodeWeekKcalAboveBand, Severity: planning.SeveritySoft,
		Params: map[string]any{"pct": pct, "band_low_pct": 95.0, "band_high_pct": 105.0},
	}
}

// A figure the change takes out of its range, or back into it, is always
// told, whatever the step and outside the cap of the block (lab D6: 105 % to
// 107 % put the week over its range and the reply said nothing).
func TestWeekFacts_CrossingIsAlwaysTold(t *testing.T) {
	t.Parallel()
	lines := func(before, after planning.Evaluation) (*factSink, []string) {
		in := reportInput{facts: &factSink{}, before: before, after: after}
		weekFacts(in, planning.State{}, planning.State{})
		return in.facts, enLines(in.facts)
	}
	sink, out := lines(weekEv(104.6, 100), weekEv(106.9, 100, weekKcalHigh(106.9)))
	assert.Equal(t, []string{"For the week: average energy is 107% of the target (was 105%); the week's range is 95–105%."}, out)
	require.Len(t, sink.items, 1)
	assert.True(t, sink.items[0].Must, "never cut")
	assert.Equal(t, classWorse, sink.items[0].Class)
	assert.Equal(t, []string{"Für die Woche: durchschnittliche Energie 107 % des Ziels (vorher 105 %); der Bereich der Woche liegt bei 95–105 %."}, deLines(sink))

	_, out = lines(weekEv(96, 100), weekEv(94, 100, weekKcalLow(94)))
	assert.Equal(t, []string{"For the week: average energy is 94% of the target (was 96%); the week's range is 95–105%."}, out, "two points, but out of the range")

	// Two figures that would read the same are told with a decimal.
	_, out = lines(weekEv(104.9, 100), weekEv(105.2, 100, weekKcalHigh(105.2)))
	assert.Equal(t, []string{"For the week: average energy is 105.2% of the target (was 104.9%); the week's range is 95–105%."}, out)

	// Kept at 94 % and now further down: no longer what the user chose to keep.
	kept := planning.Accept(weekKcalLow(94))
	in := reportInput{facts: &factSink{}, before: weekEv(94, 100, weekKcalLow(94)), after: weekEv(93, 100, weekKcalLow(93)), acc: planning.Accepted{kept.Key: kept}}
	weekFacts(in, planning.State{}, planning.State{})
	assert.Equal(t, []string{"For the week: average energy is 93% of the target (was 94%); the week's range is 95–105%."}, enLines(in.facts))

	// A figure over the limit never reads as on it.
	_, out = lines(weekEv(103, 100), weekEv(105.4, 100, weekKcalHigh(105.4)))
	assert.Equal(t, []string{"For the week: average energy is 105.4% of the target (was 103%); the week's range is 95–105%."}, out)

	// Back into the range: good news, told as a change and not as worse.
	sink, out = lines(weekEv(106, 100, weekKcalHigh(106)), weekEv(104, 100))
	assert.Equal(t, []string{"For the week: average energy is 104% of the target (was 106%), back inside the week's range of 95–105%."}, out)
	require.Len(t, sink.items, 1)
	assert.True(t, sink.items[0].Must)
	assert.Equal(t, classChanged, sink.items[0].Class)
	assert.Equal(t, statusOK, sink.items[0].Status)
	assert.Equal(t, []string{"Für die Woche: durchschnittliche Energie 104 % des Ziels (vorher 106 %), wieder im Bereich der Woche von 95–105 %."}, deLines(sink))

	// Protein: under its target by two grams is told when it was met before,
	// and so is meeting it again.
	_, out = lines(weekEv(100, 101), weekEv(100, 99, weekProteinLow(99)))
	assert.Equal(t, []string{"For the week: protein averages 99 g a day, just under the 100 g wanted (was 101 g)."}, out)
	sink, out = lines(weekEv(100, 98, weekProteinLow(98)), weekEv(100, 101))
	assert.Equal(t, []string{"For the week: protein averages 101 g a day and now meets the 100 g wanted (was 98 g)."}, out)
	assert.Equal(t, []string{"Für die Woche: Eiweiß liegt im Schnitt bei 101 g pro Tag und erreicht jetzt die gewünschten 100 g (vorher 98 g)."}, deLines(sink))

	// Inside the range before and after: no news, however far it moved.
	_, out = lines(weekEv(104, 100), weekEv(96, 100))
	assert.Empty(t, out)
}

// Near: the week's protein under its target but at 95 % or more reads "just
// under", as on the plan page; further down it reads as off.
func TestWeekFacts_ProteinNearAndOff(t *testing.T) {
	t.Parallel()
	near := weekLines(weekEv(100, 101), weekEv(100, 96, weekProteinLow(96)), nil)
	assert.Equal(t, []string{"For the week: protein averages 96 g a day, just under the 100 g wanted (was 101 g)."}, near)

	off := weekLines(weekEv(100, 101), weekEv(100, 80, weekProteinLow(80)), nil)
	assert.Equal(t, []string{"For the week: protein averages 80 g a day against 100 g wanted (was 101 g)."}, off)

	in := reportInput{facts: &factSink{}, before: weekEv(100, 101), after: weekEv(100, 96, weekProteinLow(96))}
	weekFacts(in, planning.State{}, planning.State{})
	assert.Equal(t, []string{"Für die Woche: Eiweiß liegt im Schnitt bei 96 g pro Tag, knapp unter den gewünschten 100 g (vorher 101 g)."}, deLines(in.facts))
}

// Kept: a week figure the user keeps is not told as worse while it stays
// within what they kept, and is told again once it is worse than that.
func TestWeekFacts_KeptIsNoNews(t *testing.T) {
	t.Parallel()
	kept := planning.Accept(weekKcalLow(91))
	acc := planning.Accepted{kept.Key: kept}
	assert.Empty(t, weekLines(weekEv(94.5, 100, weekKcalLow(94.5)), weekEv(91, 100, weekKcalLow(91)), acc), "as kept")
	assert.Len(t, weekLines(weekEv(94.5, 100, weekKcalLow(94.5)), weekEv(88, 100, weekKcalLow(88)), acc), 1, "worse than kept")
}

// dayReport builds the report of one changed dinner on a day of kcal against
// a range of 1800-2200, with the issues the checker has for the day after.
func dayReport(t *testing.T, kcalBefore, kcalAfter float64, complete bool, acc planning.Accepted, issues ...planning.Issue) changeReport {
	t.Helper()
	date := time.Date(2026, 11, 21, 0, 0, 0, 0, time.UTC)
	one, two, target := 1.0, 2.0, 2000.0
	st := func(portions *float64) planning.State {
		return planning.State{
			Foods: map[int64]planning.FoodFacts{1: {Name: "Chili"}}, SlotNames: map[int64]string{3: "slot.dinner"}, SlotOrder: plate.SlotOrder{3: 1},
			Window: window.Window{Start: date, End: date.AddDate(0, 0, 6)},
			Plates: []planning.Plate{{ID: 1, Date: date, SlotID: 3, Eaters: 1, Components: []planning.Component{{FoodID: 1, Portions: portions}}}},
		}
	}
	ev := func(kcal float64, issues []planning.Issue) planning.Evaluation {
		return planning.Evaluation{
			Issues: issues,
			Plates: []planning.PlateEval{{PlateID: 1, Date: "2026-11-21", SlotID: 3, Kcal: kcal}},
			Days: []planning.DayEval{{
				Date: "2026-11-21", Kcal: kcal, TargetKcal: &target, BandLow: 1800, BandHigh: 2200, FloorKcal: 1500, Complete: complete,
			}},
		}
	}
	return buildReport(reportInput{
		beforeSt: st(&two), afterSt: st(&one), before: ev(kcalBefore, nil), after: ev(kcalAfter, issues), dayKcal: true, acc: acc,
	})
}

func dayKcalLow(kcal float64) planning.Issue {
	return planning.Issue{
		Rule: "S2", Code: planning.CodeKcalBelowBand, Severity: planning.SeveritySoft, Date: "2026-11-21",
		Params: map[string]any{"kcal": kcal, "band_low_kcal": 1800.0, "band_high_kcal": 2200.0},
	}
}

func dayLine(r changeReport) string {
	for _, f := range r.Facts {
		if f.Kind == kindDay {
			return f.EN
		}
	}
	return ""
}

func TestReport_DayStatusIsTheVerdict(t *testing.T) {
	t.Parallel()
	t.Run("fits", func(t *testing.T) {
		r := dayReport(t, 2100, 1900, true, nil)
		require.Len(t, r.Days, 1)
		assert.Equal(t, "inside its range", r.Days[0].Status)
		assert.Equal(t, "Sat 21 Nov holds 1900 kcal (was 2100), a good amount for the day (1800-2200 kcal).", dayLine(r))
	})
	t.Run("off", func(t *testing.T) {
		r := dayReport(t, 2100, 1700, true, nil, dayKcalLow(1700))
		assert.Equal(t, "under its range", r.Days[0].Status)
		assert.Equal(t, "Sat 21 Nov holds 1700 kcal (was 2100), below a good amount for the day (1800-2200 kcal).", dayLine(r))
	})
	t.Run("off under the minimum", func(t *testing.T) {
		floor := planning.Issue{
			Rule: "H9", Code: planning.CodeKcalBelowFloor, Severity: planning.SeverityViolation, Date: "2026-11-21",
			Params: map[string]any{"kcal": 1400.0, "floor_kcal": 1500.0},
		}
		r := dayReport(t, 2100, 1400, true, nil, floor)
		assert.Equal(t, "under its range, under the day's minimum", r.Days[0].Status)
		assert.Equal(t, 1500, r.Days[0].MinimumKcal)
	})
	// The checker and the plan page do not judge a day with a meal still
	// open: the report compared the numbers anyway and called it under.
	t.Run("not judged", func(t *testing.T) {
		r := dayReport(t, 2100, 900, false, nil)
		assert.Empty(t, r.Days[0].Status)
		assert.Equal(t, "Sat 21 Nov holds 900 kcal (was 2100).", dayLine(r))
	})
	t.Run("kept", func(t *testing.T) {
		kept := planning.Accept(dayKcalLow(1700))
		r := dayReport(t, 1720, 1700, true, planning.Accepted{kept.Key: kept}, dayKcalLow(1700))
		assert.True(t, r.Days[0].Kept)
		assert.Equal(t, "Sat 21 Nov holds 1700 kcal (was 1720), below a good amount for the day (1800-2200 kcal); you chose to keep it so.", dayLine(r))
		for _, f := range r.Facts {
			assert.NotEqual(t, classWorse, f.Class, "a kept day is not told as worse: %s", f.EN)
		}
	})
}

// A break the user keeps whose plate got a new id is an earlier warning,
// not a new one (the guard and the issue delta already judge it so).
func TestWarnings_KeptBreakWithANewIDIsNotNew(t *testing.T) {
	t.Parallel()
	before, after := []planning.Issue{repeatOf(12, 40)}, []planning.Issue{repeatOf(12, 41)}
	run := func(acc planning.Accepted) (*factSink, int) {
		in := reportInput{facts: &factSink{}, before: planning.Evaluation{Issues: before}, after: planning.Evaluation{Issues: after}, acc: acc}
		return in.facts, warnings(in, planning.State{}, false, nil)
	}
	facts, unaffected := run(nil)
	assert.Len(t, facts.items, 1, "not kept: a new warning")
	assert.Zero(t, unaffected)

	kept := planning.Accept(repeatOf(12, 40))
	facts, unaffected = run(planning.Accepted{kept.Key: kept})
	assert.Empty(t, facts.items)
	assert.Equal(t, 1, unaffected)
}

// A routine is refused for a hard issue it opens or makes worse, never for a
// break the user keeps that it leaves as it is.
func TestBrokenHard_OpensOrWorsensNotKeptUnchanged(t *testing.T) {
	t.Parallel()
	cooks := func(n int) planning.Evaluation {
		return planning.Evaluation{Issues: []planning.Issue{{
			Rule: "H2", Code: planning.CodeTooManyCookOccasions, Severity: planning.SeverityViolation,
			Date: "2030-01-07", Params: map[string]any{"count": n, "max": 1},
		}}}
	}
	two := cooks(2)
	acc := acceptedOf(two.Issues[0])

	assert.Len(t, brokenHard(planning.Evaluation{}, two, nil), 1, "opens it")
	assert.Empty(t, brokenHard(two, two, nil), "open before, left as it is")
	assert.Empty(t, brokenHard(two, two, acc), "kept, left as it is")
	assert.Len(t, brokenHard(two, cooks(3), nil), 1, "makes it worse")
	assert.Len(t, brokenHard(two, cooks(3), acc), 1, "worse than the user keeps it")

	moved := planning.Evaluation{Issues: []planning.Issue{repeatOf(12, 41)}}
	was := planning.Evaluation{Issues: []planning.Issue{repeatOf(12, 40)}}
	assert.Empty(t, brokenHard(was, moved, acceptedOf(repeatOf(12, 40))), "a kept break whose batch got a new id")
}

// The plan state counts what is open and names what is kept.
func TestVerdictLine(t *testing.T) {
	t.Parallel()
	open, kept := openIssues([]planning.Issue{dayKcalLow(1700), repeatOf(12, 40)}, planning.Accepted{planning.AcceptKey(dayKcalLow(1700)): planning.Accept(dayKcalLow(1700))})
	require.Len(t, open, 1)
	assert.Equal(t, planning.CodeVarietyRepeat, open[0].Code)
	assert.Equal(t, 1, kept)

	assert.Empty(t, verdictLine(nil, 0))
	// The line names its scope: a week whose calories and macros fit can have
	// an open problem of another rule beside it.
	assert.Equal(t, "The week's calories and macros, as the plan page judges them: off.\n", verdictLine(&planning.WeekVerdict{Verdict: planning.Verdict{State: planning.VerdictOff}}, 0))
	assert.Equal(t, "The week's calories and macros, as the plan page judges them: fits.\n", verdictLine(&planning.WeekVerdict{Verdict: planning.Verdict{State: planning.VerdictFits}}, 0))
	// A week that only "fits" because the user keeps what is off is never
	// called fitting.
	keptLine := verdictLine(&planning.WeekVerdict{Verdict: planning.Verdict{State: planning.VerdictFits}, Kept: 2}, 2)
	assert.Equal(t, "The week's calories and macros, as the plan page judges them: kept. Kept by the user: 2 (a deviation they chose to keep: it is not fine, never say it fits; do not fix it unless asked, never make it worse).\n", keptLine)
	// A kept break of another rule (two cooking times) leaves a fitting week fitting.
	assert.Contains(t, verdictLine(&planning.WeekVerdict{Verdict: planning.Verdict{State: planning.VerdictFits}}, 1), "judges them: fits. Kept by the user: 1 (")
}

// The model never reads "fits" for a day or week that is only acceptable
// because the user keeps what is off; a day under its minimum stays so.
func TestVerdictOf_KeptIsNotFits(t *testing.T) {
	t.Parallel()
	day := time.Date(2026, 11, 21, 0, 0, 0, 0, time.UTC)
	fig := func(state string, hard, kept bool) planning.Figure {
		return planning.Figure{Quantity: planning.QuantityKcal, State: state, Value: 1400, Unit: planning.UnitKcal, Hard: hard, Kept: kept}
	}
	plan := func(week string, weekKept int, dayState string, f planning.Figure) *planview.Plan {
		return &planview.Plan{
			Verdict: &planning.WeekVerdict{Verdict: planning.Verdict{State: week}, Kept: weekKept},
			Days:    []planview.Day{{Date: day, Verdict: &planning.Verdict{State: dayState, Figures: []planning.Figure{f}}}},
		}
	}
	v := verdictOf(plan(planning.VerdictFits, 1, planning.VerdictFits, fig(planning.FigureLow, true, true)))
	assert.Equal(t, "kept", v.State)
	require.Len(t, v.Days, 1)
	assert.Equal(t, "kept", v.Days[0].State)
	require.Len(t, v.Days[0].Figures, 1)
	assert.True(t, v.Days[0].Figures[0].UnderMinimum, "kept or not, the day is under its minimum")
	assert.True(t, v.Days[0].Figures[0].Kept)

	v = verdictOf(plan(planning.VerdictFits, 0, planning.VerdictFits, fig(planning.FigureOK, false, false)))
	assert.Equal(t, "fits", v.State)
	assert.Equal(t, "fits", v.Days[0].State)

	// Something else is open: off stays off, the kept day is still not "fits".
	v = verdictOf(plan(planning.VerdictOff, 1, planning.VerdictFits, fig(planning.FigureLow, false, true)))
	assert.Equal(t, "off", v.State)
	assert.Equal(t, "kept", v.Days[0].State)
}

// A week that comes back into its range between its minimum and its goal
// meets the minimum, not the goal: the fact names both (the zero profile's
// minimum is 95 % of the 100 g goal).
func TestWeekFacts_ProteinBackInRangeUnderTheGoalNamesTheMinimum(t *testing.T) {
	t.Parallel()
	in := reportInput{facts: &factSink{}, before: weekEv(100, 93, weekProteinLow(93)), after: weekEv(100, 97)}
	weekFacts(in, planning.State{}, planning.State{})
	assert.Equal(t, []string{"For the week: protein averages 97 g a day and now meets the week's minimum of 95 g (goal 100 g, was 93 g)."}, enLines(in.facts))
	assert.Equal(t, []string{"Für die Woche: Eiweiß liegt im Schnitt bei 97 g pro Tag und erreicht jetzt das Wochenminimum von 95 g (Ziel 100 g, vorher 93 g)."}, deLines(in.facts))

	// At the goal or above it, the goal is what it meets.
	got := weekLines(weekEv(100, 93, weekProteinLow(93)), weekEv(100, 100), nil)
	assert.Equal(t, []string{"For the week: protein averages 100 g a day and now meets the 100 g wanted (was 93 g)."}, got)
}

// find_week_ways: levers that take the week's protein from under its minimum
// (142.5 g) to 145 g of a 150 g goal reach the minimum. The line must not say
// "the goal is 150 g: reached".
func TestWeekReach_ProteinBetweenMinimumAndGoalNamesTheMinimum(t *testing.T) {
	t.Parallel()
	week := func(state string, value float64) planning.WeekVerdict {
		return planning.WeekVerdict{Verdict: planning.Verdict{Figures: []planning.Figure{{
			Quantity: planning.QuantityProtein, Unit: planning.UnitG, State: state, Value: value, Target: 150, Low: 142.5,
		}}}}
	}
	got := weekReach(week(planning.FigureLow, 140), week(planning.FigureOK, 145), nil, 1, 0)
	assert.Equal(t, []string{"with the levers the week's protein averages 145 g a day; it needs at least 142.5 g (goal 150 g): reached"}, got)
	assert.NotContains(t, got[0], "the goal is")

	// At the goal the goal is reached.
	got = weekReach(week(planning.FigureLow, 140), week(planning.FigureOK, 151), nil, 1, 0)
	assert.Equal(t, []string{"with the levers the week's protein averages 151 g a day; the goal is 150 g: reached"}, got)
	// Off: under the minimum and the goal, the goal is what it misses.
	assert.Equal(t, "the week's protein averages 140 g a day; the goal is 150 g",
		weekFigureNow(planning.Figure{Quantity: planning.QuantityProtein, State: planning.FigureLow, Value: 140, Target: 150, Low: 142.5}))
}
