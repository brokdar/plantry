package planning_test

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/domain/airun"
	"github.com/jaltszeimer/plantry/backend/internal/domain/planning"
	"github.com/jaltszeimer/plantry/backend/internal/testhelper/testsvc"
)

type dayLimitRun struct {
	Dropped bool `json:"day_limit_dropped"`
	Repeats []struct {
		Date   string   `json:"date"`
		SlotID int64    `json:"slot_id"`
		FoodID int64    `json:"food_id"`
		Why    []string `json:"why"`
	} `json:"day_repeats"`
}

// dayLimitWeek generates the week of a household with kcal a day under the
// day's dish limit: the closing step's log and the saved plan.
func dayLimitWeek(t *testing.T, kcal int, limit string) (string, dayLimitRun, planning.Evaluation) {
	t.Helper()
	e := newLLMEnv(t)
	require.NoError(t, testsvc.Settings(e.db).Set(e.ctx, "plan.max_dish_meals_per_day", limit))
	e.exec(`UPDATE user_profile SET kcal_target = ?, weight_kg = 75 WHERE id = 1`, kcal)
	req := e.req()
	req.Chooser = airun.ChooserHeuristic
	id := e.generate(req)
	require.Equal(t, "ok", e.run(id).Status)
	steps := e.toolSteps(id)
	args := steps[len(steps)-1].Args
	var run dayLimitRun
	require.NoError(t, json.Unmarshal([]byte(args), &run))
	_, ev := closing(t, steps)
	return args, run, ev
}

// The finished week under the limit repeats dishes on fewer meals and misses no
// more energy or protein goal and cooks no more often than the week without
// it; where it would, the week without it is saved. The run log names why for
// every meal the saved plan still repeats.
func TestService_DayLimitCostsNoGoal(t *testing.T) {
	for kcal, dropped := range map[int]bool{1600: true, 1800: false} {
		t.Run(fmt.Sprintf("%d kcal", kcal), func(t *testing.T) {
			args, _, free := dayLimitWeek(t, kcal, "3")
			assert.NotContains(t, args, "day_repeats", "nothing to say without a limit")
			_, run, got := dayLimitWeek(t, kcal, "1")
			count := func(ev planning.Evaluation) (goals, cooks int, repeats map[string]bool) {
				repeats = map[string]bool{}
				for _, is := range ev.Issues {
					switch is.Rule {
					case "S2", "S3", "S4", "S5":
						goals++
					case "S12":
						repeats[fmt.Sprintf("%s|%d", is.Date, *is.SlotID)] = true
					}
				}
				for _, d := range ev.Days {
					cooks += d.CookOccasions
				}
				return goals, cooks, repeats
			}
			freeGoals, freeCooks, _ := count(free)
			goals, cooks, repeats := count(got)
			assert.Equal(t, dropped, run.Dropped)
			assert.LessOrEqual(t, goals, freeGoals)
			assert.LessOrEqual(t, cooks, freeCooks)
			logged := map[string]bool{}
			for _, r := range run.Repeats {
				logged[fmt.Sprintf("%s|%d", r.Date, r.SlotID)] = true
				if dropped {
					assert.Equal(t, []string{"nutrition_goals"}, r.Why)
				}
				assert.NotEmpty(t, r.Why)
			}
			assert.Equal(t, repeats, logged)
		})
	}
}
