package planning_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/domain/planning"
	"github.com/jaltszeimer/plantry/backend/internal/testhelper/testsvc"
)

// A dish cooked the day before never costs the household's limit of a dish a day: the
// saved week has no more meals over it than the week that misses the second dish.
func TestService_CookedTheDayBeforeKeepsTheDayLimit(t *testing.T) {
	for d, was := range map[string]int{"tue": 5, "wed": 5, "thu": 5} { // meals over the limit without the earlier cook
		t.Run(d, func(t *testing.T) {
			e := newSvcEnv(t)
			require.NoError(t, testsvc.Settings(e.db).Set(e.ctx, "plan.max_dish_meals_per_day", "1"))
			e.foodRules(want("Main 04", e.lunch, d), want("Main 05", e.dinner, d))
			e.ok(e.generate(e.req()))
			s := e.weekState(0)
			assert.LessOrEqual(t, len(only(planning.Evaluate(s, planning.WindowTarget(s)).Issues, "S12")), was)
		})
	}
}
