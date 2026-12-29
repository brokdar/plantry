//go:build spectest

package spectest

import (
	"context"
	"fmt"
	"math/rand"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/domain/airun"
	"github.com/jaltszeimer/plantry/backend/internal/domain/diet"
	"github.com/jaltszeimer/plantry/backend/internal/domain/planning"
)

// ruleReader stands for the model that reads a wish.
type ruleReader struct{ rules []planning.FoodRule }

func (ruleReader) Ready(context.Context) error { return nil }
func (r ruleReader) Extract(context.Context, planning.State, string) (planning.Constraints, error) {
	return planning.Constraints{Rules: r.rules}, nil
}

// holdsNamed is a never's food by its own reading of the facts.
func holdsNamed(f planning.FoodFacts, name string) bool {
	switch name {
	case "meat":
		return f.Groups.MeatG > 0 || f.DietClass == diet.Omnivore
	case "fish":
		return f.Groups.FishG > 0 || f.DietClass == diet.Pescetarian
	}
	return strings.Contains(strings.ToLower(f.Name), name)
}

// PL (v1.23): no meal a run plans holds a food its wish keeps off that meal,
// whatever the rules, the household and the week; the run still saves its plan.
func TestPL_NoPlannedMealBreaksANever(t *testing.T) {
	days := []string{"mon", "tue", "wed", "thu", "fri", "sat", "sun"}
	for hi, h := range households {
		for wi, start := range plannerWks {
			t.Run(fmt.Sprintf("%s/%s", h, start.Format("01-02")), func(t *testing.T) {
				t.Parallel()
				e := newEnv(t, "gen-"+h, start)
				r := rand.New(rand.NewSource(int64(10*hi + wi)))
				var rules []planning.FoodRule
				for range 1 + r.Intn(3) {
					rule := planning.FoodRule{Want: r.Intn(2) == 0, Slot: []string{"", "lunch", "dinner"}[r.Intn(3)]}
					rule.Food = []string{"meat", "fish", "tomat", "reis"}[r.Intn(4)]
					if rule.Want {
						rule.Food = []string{"meat", "fish", "vegetarian", "vegan"}[r.Intn(4)]
					}
					for range r.Intn(4) {
						rule.Weekdays = append(rule.Weekdays, days[r.Intn(7)])
					}
					rules = append(rules, rule)
				}
				e.deps.Extractor = ruleReader{rules}
				svc := planning.NewService(e.deps)
				id, err := svc.Generate(e.ctx, planning.Request{Start: start, Today: today, Chooser: airun.ChooserLLM, Instruction: "food rules"})
				require.NoError(t, err)
				run, err := e.deps.Runs.PlanRun(e.ctx, id)
				require.NoError(t, err)
				t.Logf("%+v\n%s %s\n%s", rules, run.Status, run.ErrorKey, run.Notes)
				require.NotEqual(t, airun.StatusError, run.Status, run.Notes)
				s := e.st()
				for _, p := range s.Plates {
					if p.Confirmed || !s.Window.Contains(p.Date) {
						continue
					}
					for _, rule := range rules {
						if rule.Want || (rule.Slot != "" && rule.Slot != slotWord(s, p.SlotID)) ||
							(len(rule.Weekdays) > 0 && !slices.Contains(rule.Weekdays, strings.ToLower(p.Date.Weekday().String()[:3]))) {
							continue
						}
						for _, c := range p.Components {
							assert.False(t, holdsNamed(s.Foods[c.FoodID], rule.Food), "%s %s: %s on a meal without %s", p.Date.Format("Mon"), slotWord(s, p.SlotID), s.Foods[c.FoodID].Name, rule.Food)
						}
					}
				}
			})
		}
	}
}
