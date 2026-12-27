package planning_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/domain/availability"
	"github.com/jaltszeimer/plantry/backend/internal/domain/food"
	"github.com/jaltszeimer/plantry/backend/internal/domain/nutrition"
	"github.com/jaltszeimer/plantry/backend/internal/domain/planning"
)

// verdictDay is what one eater eats on a day of verdictState.
type verdictDay struct{ kcal, protein float64 }

// A day inside every range of verdictState's profile.
var fitDay = verdictDay{1800, 75}

// verdictState is a week for one eater with a 1800 kcal target and 70 kg
// (70 g protein a day): every day eats its own dish at breakfast, lunch and
// dinner, a third of the day each, with 30 % fat and the rest carbs.
func verdictState(days ...verdictDay) planning.State {
	s := baseState()
	s.Profile.KcalTarget, s.Profile.WeightKg = f64(1800), f64(70)
	s.Settings.MaxCookOccasionsPerDay = 3
	dates := s.Window.Days()
	for i := range s.Cells {
		if n := int(s.Cells[i].Date.Sub(dates[0]).Hours() / 24); n >= len(days) {
			s.Cells[i].Mode = availability.ModeNone
		}
	}
	id := int64(0)
	for i, d := range days {
		fid := int64(100 + i)
		fat := d.kcal * 0.3 / 9
		s.Foods[fid] = planning.FoodFacts{
			ID: fid, Name: "Dish", Kind: food.KindComposed, Role: food.RoleMain, DietClass: "vegan", NutritionComplete: true, ReferencePortions: 4,
			Macros: nutrition.Macros{Kcal: d.kcal / 3, Protein: d.protein / 3, Fat: fat / 3, Carbs: (d.kcal - d.protein*4 - fat*9) / 4 / 3},
		}
		date := dates[i].Format("2006-01-02")
		for _, slot := range []int64{breakfast, lunch, dinner} {
			id++
			s.Sessions = append(s.Sessions, persistedSession(id, fid, date, slot, 1, false))
			s.Plates = append(s.Plates, persisted(id, date, slot, false, fid, id))
		}
	}
	return s
}

func week7(change map[int]verdictDay) []verdictDay {
	out := make([]verdictDay, 7)
	for i := range out {
		out[i] = fitDay
		if d, ok := change[i]; ok {
			out[i] = d
		}
	}
	return out
}

func verdicts(s planning.State, acc planning.Accepted) (planning.Evaluation, planning.WeekVerdict, map[string]planning.Verdict) {
	ev := planning.Evaluate(s, windowTarget(s))
	week, days := planning.Verdicts(ev, planning.PolicyOf(s.Profile), acc)
	return ev, week, days
}

func figure(t *testing.T, v planning.Verdict, quantity string) planning.Figure {
	t.Helper()
	for _, f := range v.Figures {
		if f.Quantity == quantity {
			return f
		}
	}
	require.Failf(t, "no figure", "%s in %+v", quantity, v.Figures)
	return planning.Figure{}
}

// figureCodes are the checker's codes behind each figure of a day or week.
var figureCodes = map[string][]string{
	"day/kcal":     {planning.CodeKcalBelowFloor, planning.CodeKcalBelowBand, planning.CodeKcalAboveBand},
	"day/protein":  {planning.CodeProteinLow},
	"week/kcal":    {planning.CodeWeekKcalBelowBand, planning.CodeWeekKcalAboveBand},
	"week/protein": {planning.CodeWeekProteinLow},
	"week/carbs":   {planning.CodeWeekCarbsRange},
	"week/fat":     {planning.CodeWeekFatRange},
}

// requireVerdictIsIssues is the contract: a figure is off exactly when the
// checker has an issue for it on that day (or on the week), and every such
// issue of a judged day has its figure.
func requireVerdictIsIssues(t *testing.T, ev planning.Evaluation, week planning.WeekVerdict, days map[string]planning.Verdict) {
	t.Helper()
	has := func(date string, codes []string) bool {
		for _, is := range ev.Issues {
			for _, c := range codes {
				if is.Code == c && is.Date == date && is.SlotID == nil {
					return true
				}
			}
		}
		return false
	}
	check := func(scope, date string, v planning.Verdict) {
		for _, f := range v.Figures {
			codes, ok := figureCodes[scope+"/"+f.Quantity]
			require.True(t, ok, "unknown figure %s/%s", scope, f.Quantity)
			assert.Equal(t, has(date, codes), f.State != planning.FigureOK, "%s %s %s: state %s", scope, date, f.Quantity, f.State)
			if f.State != planning.FigureOK {
				assert.Contains(t, codes, f.Code)
			}
		}
	}
	check("week", "", week.Verdict)
	for date, v := range days {
		check("day", date, v)
	}
	// No issue of these codes is left without a verdict to carry it.
	for _, is := range ev.Issues {
		for scope, codes := range figureCodes {
			for _, c := range codes {
				if is.Code != c {
					continue
				}
				if is.Date == "" {
					assert.NotEmpty(t, week.Figures, "%s has no week figure", is.Code)
				} else {
					assert.Contains(t, days, is.Date, "%s on %s has no day verdict (%s)", is.Code, is.Date, scope)
				}
			}
		}
	}
}

func TestVerdicts_AWeekInsideEveryRangeFits(t *testing.T) {
	s := verdictState(week7(nil)...)
	ev, week, days := verdicts(s, nil)
	requireVerdictIsIssues(t, ev, week, days)

	assert.Equal(t, planning.VerdictFits, week.State)
	assert.Equal(t, 7, week.Days)
	assert.Zero(t, week.KcalDaysOff+week.ProteinDaysLow+week.Kept)
	require.Len(t, days, 7)
	for _, v := range days {
		assert.Equal(t, planning.VerdictFits, v.State)
	}
	kcal := figure(t, week.Verdict, planning.QuantityKcal)
	assert.Equal(t, planning.Figure{
		Quantity: "kcal", State: "ok", Value: 1800, Target: 1800, Low: 1710, High: 1890, Unit: "kcal",
	}, kcal, "the week's range is the policy's 95-105 %")
	day := figure(t, days[sat], planning.QuantityKcal)
	assert.Equal(t, [2]float64{1620, 1980}, [2]float64{day.Low, day.High}, "a day's range is the policy's 90-110 %")
	protein := figure(t, days[sat], planning.QuantityProtein)
	assert.Equal(t, [3]float64{75, 70, 63}, [3]float64{protein.Value, protein.Target, protein.Low})
	assert.Equal(t, "pct", figure(t, week.Verdict, planning.QuantityFat).Unit)
}

func TestVerdicts_ADayOutsideItsRange(t *testing.T) {
	for _, tc := range []struct {
		name  string
		day   verdictDay
		state string
		code  string
	}{
		{"low", verdictDay{1500, 75}, planning.FigureLow, planning.CodeKcalBelowBand},
		{"high", verdictDay{2100, 75}, planning.FigureHigh, planning.CodeKcalAboveBand},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := verdictState(week7(map[int]verdictDay{0: tc.day})...)
			ev, week, days := verdicts(s, nil)
			requireVerdictIsIssues(t, ev, week, days)

			f := figure(t, days[sat], planning.QuantityKcal)
			assert.Equal(t, tc.state, f.State)
			assert.Equal(t, tc.code, f.Code)
			assert.False(t, f.Hard || f.Kept || f.Near)
			assert.Equal(t, tc.day.kcal, f.Value)
			assert.Equal(t, planning.VerdictOff, days[sat].State)
			// The week's average stays inside its own range; the day makes it off.
			assert.Equal(t, planning.FigureOK, figure(t, week.Verdict, planning.QuantityKcal).State)
			assert.Equal(t, planning.VerdictOff, week.State)
			assert.Equal(t, 1, week.KcalDaysOff)
		})
	}
}

func TestVerdicts_AKeptIssueDoesNotCount(t *testing.T) {
	s := verdictState(week7(map[int]verdictDay{0: {1500, 75}})...)
	ev := planning.Evaluate(s, windowTarget(s))
	s2 := softOf(ev, "S2")
	require.Len(t, s2, 1)
	acc := planning.Accepted{}
	a := planning.Accept(s2[0])
	acc[a.Key] = a

	ev, week, days := verdicts(s, acc)
	requireVerdictIsIssues(t, ev, week, days)
	f := figure(t, days[sat], planning.QuantityKcal)
	assert.Equal(t, planning.FigureLow, f.State, "a kept figure still says what is off")
	assert.True(t, f.Kept)
	assert.Equal(t, planning.VerdictFits, days[sat].State)
	assert.Equal(t, planning.VerdictFits, week.State)
	assert.Equal(t, 0, week.KcalDaysOff)
	assert.Equal(t, 1, week.Kept)

	// The day got worse by a real step since: it asks again.
	worse := verdictState(week7(map[int]verdictDay{0: {1400, 75}})...)
	_, week, days = verdicts(worse, acc)
	assert.False(t, figure(t, days[sat], planning.QuantityKcal).Kept)
	assert.Equal(t, planning.VerdictOff, week.State)
}

func TestVerdicts_ADayUnderTheFloorIsHard(t *testing.T) {
	s := verdictState(week7(map[int]verdictDay{0: {1200, 75}})...)
	ev, week, days := verdicts(s, nil)
	requireVerdictIsIssues(t, ev, week, days)
	f := figure(t, days[sat], planning.QuantityKcal)
	assert.Equal(t, planning.FigureLow, f.State)
	assert.True(t, f.Hard)
	assert.Equal(t, planning.CodeKcalBelowFloor, f.Code)

	// Keeping only the soft hint of the day leaves the hard rule open.
	acc := planning.Accepted{}
	for _, is := range softOf(ev, "S2") {
		a := planning.Accept(is)
		acc[a.Key] = a
	}
	_, week, days = verdicts(s, acc)
	assert.False(t, figure(t, days[sat], planning.QuantityKcal).Kept)
	assert.Equal(t, planning.VerdictOff, week.State)
}

func TestVerdicts_WeekProteinJustUnderIsANearMiss(t *testing.T) {
	// A target that is the reference value (0.8 g per kg x 87.5 kg = 70 g)
	// needs all of it: 69.5 g of 70 g is reported.
	atReference := func(s planning.State) planning.State {
		s.Profile.WeightKg, s.Profile.ProteinGPerKg = f64(87.5), f64(0.8)
		return s
	}
	near := make([]verdictDay, 7)
	for i := range near {
		near[i] = verdictDay{1800, 69.5}
	}
	s := atReference(verdictState(near...))
	ev, week, days := verdicts(s, nil)
	requireVerdictIsIssues(t, ev, week, days)
	f := figure(t, week.Verdict, planning.QuantityProtein)
	assert.Equal(t, planning.FigureLow, f.State, "a near miss is not hidden")
	assert.Equal(t, planning.CodeWeekProteinLow, f.Code)
	assert.True(t, f.Near)
	assert.Equal(t, [3]float64{69.5, 70, 70}, [3]float64{f.Value, f.Target, f.Low})
	assert.Equal(t, planning.VerdictNear, week.State)
	assert.Zero(t, week.ProteinDaysLow, "each day is above 90 % of its own target")

	// 64 g of 70 g is 91 %: under the near share, plainly too low.
	low := make([]verdictDay, 7)
	for i := range low {
		low[i] = verdictDay{1800, 64}
	}
	ev, week, days = verdicts(atReference(verdictState(low...)), nil)
	requireVerdictIsIssues(t, ev, week, days)
	f = figure(t, week.Verdict, planning.QuantityProtein)
	assert.Equal(t, planning.FigureLow, f.State)
	assert.False(t, f.Near)
	assert.Equal(t, planning.VerdictOff, week.State)

	// A day under 90 % of its protein target counts as a low day.
	ev, week, days = verdicts(verdictState(week7(map[int]verdictDay{2: {1800, 50}})...), nil)
	requireVerdictIsIssues(t, ev, week, days)
	assert.Equal(t, 1, week.ProteinDaysLow)
	assert.Equal(t, planning.VerdictOff, week.State)
}

func TestVerdicts_WeekSharesOutsideTheUsersRange(t *testing.T) {
	s := verdictState(week7(nil)...)
	s.Profile.CarbsPct, s.Profile.FatPct = f64(40), f64(40) // the week eats 53 % and 30 %
	ev, week, days := verdicts(s, nil)
	requireVerdictIsIssues(t, ev, week, days)
	carbs, fat := figure(t, week.Verdict, planning.QuantityCarbs), figure(t, week.Verdict, planning.QuantityFat)
	assert.Equal(t, planning.FigureHigh, carbs.State)
	assert.Equal(t, [2]float64{35, 45}, [2]float64{carbs.Low, carbs.High})
	assert.Equal(t, planning.FigureLow, fat.State)
	assert.Equal(t, 30.0, fat.Value)
	assert.Equal(t, planning.VerdictOff, week.State)
}

func TestVerdicts_OnlyJudgedDaysAndWeeks(t *testing.T) {
	// Two complete days are no week: day verdicts, no week figures.
	s := verdictState(fitDay, verdictDay{1500, 75})
	ev, week, days := verdicts(s, nil)
	requireVerdictIsIssues(t, ev, week, days)
	assert.Empty(t, week.Figures)
	assert.Len(t, days, 2)
	assert.Equal(t, planning.VerdictOff, week.State)

	// A day with a meal still open is not judged by the checker: no verdict.
	s = verdictState(week7(nil)...)
	s.Plates = s.Plates[1:] // Saturday's breakfast
	ev, week, days = verdicts(s, nil)
	requireVerdictIsIssues(t, ev, week, days)
	assert.NotContains(t, days, sat)
	assert.Equal(t, 6, week.Days)

	// Without a kcal target nothing is judged.
	s = verdictState(week7(nil)...)
	s.Profile.KcalTarget = nil
	_, week, days = verdicts(s, nil)
	assert.Empty(t, days)
	assert.Empty(t, week.Figures)
}
