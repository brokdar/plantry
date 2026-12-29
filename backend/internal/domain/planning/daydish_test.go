package planning_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/domain/airun"
	"github.com/jaltszeimer/plantry/backend/internal/domain/planning"
	"github.com/jaltszeimer/plantry/backend/internal/testhelper"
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
func dayLimitWeek(t *testing.T, kcal int, limit string, house func(*llmEnv)) (string, dayLimitRun, planning.Evaluation) {
	t.Helper()
	e := newLLMEnv(t)
	require.NoError(t, testsvc.Settings(e.db).Set(e.ctx, "plan.max_dish_meals_per_day", limit))
	e.exec(`UPDATE user_profile SET kcal_target = ?, weight_kg = 75 WHERE id = 1`, kcal)
	house(e)
	req := e.req()
	req.Chooser = airun.ChooserHeuristic
	id := e.generate(req)
	require.Contains(t, []string{"ok", "partial"}, e.run(id).Status) // partial: a meal stays empty
	steps := e.toolSteps(id)
	args := steps[len(steps)-1].Args
	var run dayLimitRun
	require.NoError(t, json.Unmarshal([]byte(args), &run))
	_, ev := closing(t, steps)
	return args, run, ev
}

// dayLimitLibrary has fish, legumes and more meat, dishes of different sizes
// and preparation times, and foods that together meet the household's protein,
// fat and carbs goals: its weeks miss no goal, so only the rest can get worse.
func dayLimitLibrary(e *llmEnv) {
	for i, leaf := range []string{"Lachs", "Linsen", "Hähnchenbrust", "Tofu", "Rote Bohnen", "Schweinefleisch"} {
		l := e.insert(`INSERT INTO foods (name, kind, source, kcal_100g) VALUES (?, 'leaf', 'manual', ?)`, leaf, 130+20*i)
		id := e.insert(`INSERT INTO foods (name, kind, role, reference_portions) VALUES (?, 'composed', 'main', 4)`, leaf+" Pfanne")
		e.exec(`INSERT INTO food_components (parent_id, child_id, amount, unit, grams) VALUES (?, ?, 600, 'g', 600)`, id, l)
	}
	e.exec(`UPDATE foods SET protein_100g = kcal_100g * 0.0625, fat_100g = kcal_100g * 0.0333, carbs_100g = kcal_100g * 0.1125 WHERE kind = 'leaf'`)
	e.exec(`UPDATE foods SET prep_minutes = 5 + ((id * 7) % 5) * 9, cook_minutes = 15 WHERE kind = 'composed'`)
	e.exec(`UPDATE food_components SET amount = 480 + (parent_id % 5) * 90, grams = 480 + (parent_id % 5) * 90 WHERE amount = 600`)
	e.exec(`UPDATE user_profile SET weight_kg = NULL, protein_pct = 25, fat_pct = 30, carbs_pct = 45 WHERE id = 1`)
	require.NoError(e.t, testsvc.Settings(e.db).Set(e.ctx, "plan.max_dish_meals_per_week", "3"))
}

// dayLimitFigures is everything S12 ranks under in a saved plan, by name.
// light is the breakfast recipe, whose repeats over the weeks do not count.
func dayLimitFigures(ev planning.Evaluation, light int64) map[string]float64 {
	f := map[string]float64{}
	num := func(is planning.Issue, k string) float64 { v, _ := is.Params[k].(float64); return v }
	for _, is := range ev.Issues {
		if is.Severity == planning.SeverityViolation {
			f["hard "+is.Code]++ // an empty meal is missing_plate
		}
		over, _ := planning.Badness(is)
		switch is.Rule {
		case "H8":
			if int64(num(is, "food_id")) != light {
				f["main repeats"]++
			}
		case "S7":
			f[is.Code]++
			f[is.Code+" over"] += over + num(is, "fish_meals")
		case "S8", "S11":
			f[is.Code]++
			f[is.Code+" over"] += over
		case "S2", "S3":
			f[is.Code+" "+is.Date]++
			f["steps "+is.Code+" "+is.Date] = over / planning.WorseStep(is.Code)
		}
	}
	for _, d := range ev.Days {
		f["cooking times"] += float64(d.CookOccasions)
	}
	return f
}

// The saved week under the limit is no worse than the week without it from the
// same state, whatever the finishing steps did to either; where it would be,
// the week without the limit is saved. The run log names why for every meal the
// saved plan still repeats.
func TestService_DayLimitWorsensNothing(t *testing.T) {
	testhelper.Slow(t, "compares 16 saved weeks with and without the limit; the other service tests race the run itself")
	plain := func(*llmEnv) {}
	setting := func(k, v string) func(*llmEnv) {
		return func(e *llmEnv) {
			dayLimitLibrary(e)
			require.NoError(e.t, testsvc.Settings(e.db).Set(e.ctx, k, v))
		}
	}
	kitchen := func(set string) func(*llmEnv) {
		return func(e *llmEnv) {
			dayLimitLibrary(e)
			e.exec(`UPDATE user_profile SET ` + set + ` WHERE id = 1`)
		}
	}
	for _, tc := range []struct {
		name  string
		kcal  int
		house func(*llmEnv)
		lost  []string // why the week under the limit was not saved; nil where it was
	}{
		{"3 cooking days", 1400, setting("plan.max_cook_days_per_week", "3"), []string{"dish_meals_per_week", "meat_fish_legumes"}},
		{"20 minutes", 1400, kitchen(`minutes_weekday = 20, minutes_weekend = 20`), []string{"meat_fish_legumes", "nutrition_goals"}},
		{"minutes per day", 1400, kitchen(`minutes_by_day = '[25,25,90,25,25,60,90]'`), []string{"meat_fish_legumes"}},
		{"2 cookings a day", 1600, setting("plan.max_cook_occasions_per_day", "2"), []string{"meat_fish_legumes"}},
		{"batch cooking off", 1400, setting("plan.batch_cooking", "false"), nil},
		{"more meat", 1300, plain, []string{"meat_fish_legumes", "nutrition_goals"}},
		{"another day short, as many goals missed", 2200, plain, []string{"nutrition_goals"}},
		{"nothing lost", 2400, plain, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var oats int64
			house := func(e *llmEnv) { tc.house(e); oats = e.oats }
			args, _, free := dayLimitWeek(t, tc.kcal, "3", house)
			assert.NotContains(t, args, "day_repeats", "nothing to say without a limit")
			_, run, got := dayLimitWeek(t, tc.kcal, "1", house)
			was := dayLimitFigures(free, oats)
			for k, v := range dayLimitFigures(got, oats) {
				if strings.HasPrefix(k, "steps ") {
					assert.Less(t, v, was[k]+1, k) // under a step it is the same miss
					continue
				}
				assert.LessOrEqual(t, v, was[k], k)
			}
			assert.Equal(t, tc.lost != nil, run.Dropped)
			repeats, logged := map[string]bool{}, map[string]bool{}
			for _, is := range got.Issues {
				if is.Rule == "S12" {
					repeats[fmt.Sprintf("%s|%d", is.Date, *is.SlotID)] = true
				}
			}
			for _, r := range run.Repeats {
				logged[fmt.Sprintf("%s|%d", r.Date, r.SlotID)] = true
				assert.NotEmpty(t, r.Why)
				if tc.lost != nil {
					assert.Equal(t, tc.lost, r.Why)
				}
			}
			assert.Equal(t, repeats, logged)
		})
	}
}
