//go:build spectest && backlog_pl7

// Backlog: #284. The planner does not meet this rule yet, so it builds only
// with -tags spectest,backlog_pl7 (scripts/check-spec-backlog.sh): remove the tag
// and this line in the PR that makes it pass.

package spectest

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// PL7 (v1.2): at least 80 % of the planned lunches and dinners lie inside their
// shifted slot band (SB5: a routine meal counts with its real kcal and the others
// absorb its gap). A day is left out only when a shifted expected kcal is beyond
// the library's reach.
func TestPL7_PlannerMealsInsideSlotBands(t *testing.T) {
	for _, c := range allPlans(t) {
		t.Run(c.HH+"/"+c.Start, func(t *testing.T) {
			if c.FeasMeals == 0 {
				t.Skipf("no feasible day (%d infeasible days)", c.InfeasDays)
			}
			assert.GreaterOrEqual(t, float64(c.FeasMeals-c.FeasOutBand)/float64(c.FeasMeals), 0.8,
				"%d of %d lunches and dinners on feasible days outside their band (%d infeasible days)", c.FeasOutBand, c.FeasMeals, c.InfeasDays)
		})
	}
}
