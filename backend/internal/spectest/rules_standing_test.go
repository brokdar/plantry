//go:build spectest

package spectest

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/domain/airun"
	"github.com/jaltszeimer/plantry/backend/internal/domain/food"
	"github.com/jaltszeimer/plantry/backend/internal/domain/foodrule"
	"github.com/jaltszeimer/plantry/backend/internal/domain/planning"
	"github.com/jaltszeimer/plantry/backend/internal/testhelper/testsvc"
)

// againstRules is the predicate of H5 food_rule (v1.25) over a state: the foods
// on the window's plates that a never of the household names for that meal.
func againstRules(s planning.State, rules []foodrule.Rule) []string {
	out := []string{}
	for _, p := range s.Plates {
		if !s.Window.Contains(p.Date) {
			continue
		}
		for _, r := range rules {
			if r.Want || (r.SlotID != 0 && r.SlotID != p.SlotID) ||
				(len(r.Weekdays) > 0 && !slices.Contains(r.Weekdays, strings.ToLower(p.Date.Weekday().String()[:3]))) {
				continue
			}
			seen := map[int64]bool{}
			for _, c := range p.Components {
				if !seen[c.FoodID] && holdsNamed(s.Foods[c.FoodID], r.Food) {
					seen[c.FoodID] = true
					out = append(out, fmt.Sprintf("%d %s %d", p.ID, r.Food, c.FoodID))
				}
			}
		}
	}
	return out
}

// H5 (v1.25): every meal that eats what a standing rule keeps off it is a break,
// whoever put it there, and no other meal is; a run then plans none.
func TestH5_StandingRules(t *testing.T) {
	total := 0
	for _, h := range households {
		t.Run(h, func(t *testing.T) {
			e := newEnv(t, "chat-"+h, chatWeek)
			var dinner int64
			s := e.st()
			for id := range s.SlotKind {
				if slotWord(s, id) == "dinner" {
					dinner = id
				}
			}
			for _, rules := range [][]foodrule.Rule{
				{{Food: "meat", Weekdays: []string{"mon", "wed", "fri", "sat"}}},
				{{Food: "fish"}, {Food: "meat", SlotID: dinner}, {Want: true, Food: "vegetarian", Weekdays: []string{"tue"}}},
			} {
				require.NoError(t, testsvc.FoodRules(e.db).Replace(e.ctx, rules))
				s := e.st()
				got := []string{}
				for _, is := range planning.Check(s, planning.WindowTarget(s)) {
					if is.Code == planning.CodeFoodRule {
						assert.Equal(t, planning.SeverityViolation, is.Severity)
						food := "meat"
						if strings.Contains(is.Params["food_rule"].(string), "fish") {
							food = "fish"
						}
						got = append(got, fmt.Sprintf("%d %s %v", *is.PlateID, food, is.Params["food_id"]))
					}
				}
				want := againstRules(s, rules)
				total += len(want)
				assert.ElementsMatch(t, want, got)
			}

			g := newEnv(t, "gen-"+h, plannerWks[0])
			rules := []foodrule.Rule{{Food: "meat", Weekdays: []string{"mon", "wed", "fri", "sat"}}}
			require.NoError(t, testsvc.FoodRules(g.db).Replace(g.ctx, rules))
			svc := planning.NewService(g.deps)
			id, err := svc.Generate(g.ctx, planning.Request{Start: plannerWks[0], Today: today, Chooser: airun.ChooserHeuristic})
			require.NoError(t, err)
			run, err := g.deps.Runs.PlanRun(g.ctx, id)
			require.NoError(t, err)
			require.NotEqual(t, airun.StatusError, run.Status, run.Notes)
			after := g.st()
			after.Plates = slices.DeleteFunc(after.Plates, func(p planning.Plate) bool { return p.Confirmed })
			assert.Empty(t, againstRules(after, rules))
		})
	}
	assert.Positive(t, total, "the weeks have such meals")
}

// PL (day before week, v1.29): what a day asks for is met before a dish one meal of
// the week is enough for, also when only a wish asks for the day, and a dish wanted
// once a week and for a day is cooked for the day.
func TestPL_ADayGoesBeforeADishOfTheWeek(t *testing.T) {
	for _, h := range households {
		s := newEnv(t, "gen-"+h, plannerWks[0]).st()
		var dishes []string
		for _, f := range s.Foods {
			if holdsNamed(f, "meat") && f.Role == food.RoleMain {
				dishes = append(dishes, f.Name)
			}
		}
		slices.Sort(dishes)
		for _, dish := range dishes[:min(3, len(dishes))] {
			week := foodrule.Rule{Want: true, Food: dish}
			for name, c := range map[string]struct {
				day   time.Weekday
				rules []foodrule.Rule
				wish  []planning.FoodRule
				met   func(eaten []planning.FoodFacts) bool
			}{
				"the same dish": {
					day:   time.Wednesday,
					rules: []foodrule.Rule{week, {Want: true, Food: dish, Weekdays: []string{"wed"}}},
					met: func(eaten []planning.FoodFacts) bool {
						return slices.ContainsFunc(eaten, func(f planning.FoodFacts) bool { return f.Name == dish })
					},
				},
				"a wish for the day": {
					day:   time.Saturday, // the first day of the week, where the dish would go
					rules: []foodrule.Rule{week},
					wish:  []planning.FoodRule{{Want: true, Food: "vegetarian", Weekdays: []string{"sat"}}},
					met: func(eaten []planning.FoodFacts) bool {
						return !slices.ContainsFunc(eaten, func(f planning.FoodFacts) bool { return holdsNamed(f, "meat") || holdsNamed(f, "fish") })
					},
				},
			} {
				t.Run(h+"/"+dish+"/"+name, func(t *testing.T) {
					e := newEnv(t, "gen-"+h, plannerWks[0])
					require.NoError(t, testsvc.FoodRules(e.db).Replace(e.ctx, c.rules))
					req := planning.Request{Start: plannerWks[0], Today: today, Chooser: airun.ChooserHeuristic}
					if c.wish != nil {
						e.deps.Extractor = ruleReader{c.wish}
						req.Chooser, req.Instruction = airun.ChooserLLM, "food rules"
					}
					id, err := planning.NewService(e.deps).Generate(e.ctx, req)
					require.NoError(t, err)
					run, err := e.deps.Runs.PlanRun(e.ctx, id)
					require.NoError(t, err)
					require.NotEqual(t, airun.StatusError, run.Status, run.Notes)
					after, eaten := e.st(), []planning.FoodFacts{}
					for _, p := range after.Plates {
						if after.Window.Contains(p.Date) && p.Date.Weekday() == c.day && (slotWord(after, p.SlotID) == "lunch" || slotWord(after, p.SlotID) == "dinner") {
							for _, pc := range p.Components {
								eaten = append(eaten, after.Foods[pc.FoodID])
							}
						}
					}
					require.NotEmpty(t, eaten)
					assert.True(t, c.met(eaten), run.Notes)
				})
			}
		}
	}
}

// PL (cooked ahead for the day, v1.31): of two dishes wanted at the two meals of a day
// that cooks once, one is cooked the day before, and both days cook no more often.
func TestPL_TwoDishesOfADayThatCooksOnce(t *testing.T) {
	both := 0
	for _, h := range households {
		s := newEnv(t, "gen-"+h, plannerWks[0]).st()
		var dish string // a dish of meat, the first by name
		for _, f := range s.Foods {
			if holdsNamed(f, "meat") && f.Role == food.RoleMain && (dish == "" || f.Name < dish) {
				dish = f.Name
			}
		}
		if dish == "" || !s.Settings.BatchCooking || s.Settings.MaxCookOccasionsPerDay != 1 {
			continue
		}
		slotOf := map[string]int64{}
		for id := range s.SlotKind {
			slotOf[slotWord(s, id)] = id
		}
		t.Run(h, func(t *testing.T) {
			e := newEnv(t, "gen-"+h, plannerWks[0])
			require.NoError(t, testsvc.FoodRules(e.db).Replace(e.ctx, []foodrule.Rule{
				{Want: true, Food: "vegetarian", SlotID: slotOf["lunch"], Weekdays: []string{"wed"}},
				{Want: true, Food: dish, SlotID: slotOf["dinner"], Weekdays: []string{"wed"}},
			}))
			id, err := planning.NewService(e.deps).Generate(e.ctx, planning.Request{Start: plannerWks[0], Today: today, Chooser: airun.ChooserHeuristic})
			require.NoError(t, err)
			run, err := e.deps.Runs.PlanRun(e.ctx, id)
			require.NoError(t, err)
			require.NotEqual(t, airun.StatusError, run.Status, run.Notes)
			after := e.st()
			ev := planning.Evaluate(after, planning.WindowTarget(after))
			for _, d := range ev.Days {
				assert.LessOrEqual(t, d.CookOccasions, 1, d.Date)
			}
			for _, is := range ev.Issues {
				assert.NotEqual(t, "S13", is.Rule, "%v: %s", is.Params, run.Notes)
			}
			both++
		})
	}
	assert.Positive(t, both, "a household cooks once a day")
}
