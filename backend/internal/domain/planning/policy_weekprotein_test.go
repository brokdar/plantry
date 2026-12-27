package planning_test

import (
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/jaltszeimer/plantry/backend/internal/domain/planning"
	"github.com/jaltszeimer/plantry/backend/internal/domain/profile"
)

// The weekly protein average must reach 95 % of the target and never less
// than the reference value (0.8 g per kg, 1.0 from age 65).
func TestPolicy_WeekProteinMin(t *testing.T) {
	senior := intp(time.Now().Year() - 70)
	for _, tc := range []struct {
		name string
		p    planning.Profile
		want float64
	}{
		{"a target that is the reference value needs all of it", planning.Profile{WeightKg: f64(70), ProteinGPerKg: f64(0.8)}, 1},
		{"just above the reference value: the reference value", planning.Profile{WeightKg: f64(70), ProteinGPerKg: f64(0.82)}, 0.8 / 0.82},
		{"maintain 1.0 g per kg", planning.Profile{WeightKg: f64(70)}, 0.95},
		{"1.6 g per kg", planning.Profile{WeightKg: f64(70), Goal: profile.GoalLose}, 0.95},
		{"the upper bound 2.2 g per kg", planning.Profile{WeightKg: f64(70), ProteinGPerKg: f64(2.2)}, 0.95},
		{"from 65 the reference value is 1.0", planning.Profile{WeightKg: f64(70), BirthYear: senior}, 1},
		{"from 65 just above it", planning.Profile{WeightKg: f64(70), BirthYear: senior, ProteinGPerKg: f64(1.04)}, 1 / 1.04},
		{"from 65 at 1.6 g per kg", planning.Profile{WeightKg: f64(70), BirthYear: senior, Goal: profile.GoalGain}, 0.95},
		{"no weight: a share of the energy", planning.Profile{KcalTarget: f64(2000), ProteinPct: f64(25)}, 0.95},
		{"no protein target at all", planning.Profile{}, 0.95},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assert.InDelta(t, tc.want, planning.PolicyOf(tc.p).WeekProteinMin(), 1e-9)
		})
	}
	t.Run("a target under the reference value cannot be built, and is no more than all of it", func(t *testing.T) {
		assert.InDelta(t, 1, planning.Policy{WeightKg: 70, ProteinGPerKg: 0.5, ProteinRefGPerKg: 0.8}.WeekProteinMin(), 1e-9)
		assert.InDelta(t, 0.95, planning.Policy{WeightKg: 70, ProteinGPerKg: 1.6}.WeekProteinMin(), 1e-9)
		assert.False(t, planning.Policy{}.WeekProteinLow(nil))
		assert.False(t, planning.Policy{}.WeekProteinLow(&planning.WeekEval{}))
	})
}

// The checker's issue and the verdict's figure read the one minimum: at 94,
// 96 and 100 % of the target they say the same. The week fit is the planner's
// aim, not a judgement: it still counts the distance to the whole target.
func TestWeekProtein_IssueAndVerdictAgree(t *testing.T) {
	for _, tc := range []struct {
		name          string
		weight, perKg float64
		pct           float64
		low, near     bool
		wantLow, miss float64
	}{
		{"1.6 g per kg at 94 %", 70, 1.6, 94, true, false, 106.4, 6},
		{"1.6 g per kg at 96 %", 70, 1.6, 96, false, false, 106.4, 4},
		{"1.6 g per kg at 100 %", 70, 1.6, 100, false, false, 106.4, 0},
		{"the reference value at 94 %", 140, 0.8, 94, true, false, 112, 6},
		{"the reference value at 96 %", 140, 0.8, 96, true, true, 112, 4},
		{"the reference value at 100 %", 140, 0.8, 100, false, false, 112, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			days := make([]verdictDay, 7)
			for i := range days {
				days[i] = verdictDay{1800, 112 * tc.pct / 100}
			}
			s := verdictState(days...)
			s.Profile.WeightKg, s.Profile.ProteinGPerKg = f64(tc.weight), f64(tc.perKg)
			ev, week, byDay := verdicts(s, nil)
			requireVerdictIsIssues(t, ev, week, byDay)

			assert.Equal(t, tc.low, slices.Contains(issueCodes(ev.Issues), planning.CodeWeekProteinLow), "the issue")
			f := figure(t, week.Verdict, planning.QuantityProtein)
			assert.Equal(t, tc.low, f.State == planning.FigureLow, "the verdict's figure: %s", f.State)
			assert.Equal(t, tc.near, f.Near)
			assert.InDelta(t, 112, f.Target, 1e-9)
			assert.InDelta(t, tc.wantLow, f.Low, 1e-9, "the figure's low end is the minimum in grams")
			assert.InDelta(t, tc.miss, planning.WeekProteinMiss(s, ev), 1e-6, "the week fit aims at the target")
			if !tc.low {
				assert.Equal(t, planning.VerdictFits, week.State)
				assert.GreaterOrEqual(t, f.Value, tc.weight*0.8, "never under the reference value")
			}
		})
	}
}

// The prompt states the minimum the week is judged by.
func TestPolicy_DescribeStatesTheWeekProteinMinimum(t *testing.T) {
	d := planning.PolicyOf(planning.Profile{WeightKg: f64(70), Goal: profile.GoalLose}).Describe()
	assert.Contains(t, d, "A day under 90% of it is soft issue S3, a weekly average under 95% too")
	d = planning.PolicyOf(planning.Profile{WeightKg: f64(70), ProteinGPerKg: f64(0.8)}).DescribePlain()
	assert.Contains(t, d, "A day under 90% of it is day protein, a weekly average under 100% too")
}
