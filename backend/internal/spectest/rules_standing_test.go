//go:build spectest

package spectest

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/domain/airun"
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
