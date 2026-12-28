//go:build spectest

package spectest

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/domain/planning"
	"github.com/jaltszeimer/plantry/backend/internal/domain/slot"
)

// s8Counts is S8 (v1.18) over a state: per dish the lunches and dinners of the
// window that have it as their main, less, per batch that feeds two or more meals
// of a slot with same_dish_days N, up to N of those the window holds.
func s8Counts(s planning.State) map[string]int {
	type run struct {
		food, slot int64
		batch      string
	}
	out, all, in := map[string]int{}, map[run]int{}, map[run]int{}
	for _, p := range s.Plates {
		if s.SlotKind[p.SlotID] == slot.KindLight {
			continue
		}
		for _, c := range p.Components {
			f := s.Foods[c.FoodID]
			if !f.Composed() || f.Role != "main" {
				continue
			}
			inside := s.Window.Contains(p.Date)
			if inside {
				out[f.Name]++
			}
			if s.SameDish[p.SlotID] > 0 && (c.SessionID != 0 || c.SessionKey != "") {
				k := run{f.ID, p.SlotID, fmt.Sprintf("%d%s", c.SessionID, c.SessionKey)}
				all[k]++
				if inside {
					in[k]++
				}
			}
		}
	}
	for k, n := range in {
		if all[k] > 1 {
			out[s.Foods[k.food].Name] -= min(n, s.SameDish[k.slot])
		}
	}
	return out
}

func mealSlots(s planning.State) (lunch, dinner int64) {
	for id, k := range s.SlotKind {
		if k == slot.KindLight {
			continue
		}
		if lunch == 0 || s.SlotOrder[id] < s.SlotOrder[lunch] {
			lunch = id
		}
		if dinner == 0 || s.SlotOrder[id] > s.SlotOrder[dinner] {
			dinner = id
		}
	}
	return lunch, dinner
}

// S8 (v1.18): the meals of a run do not count, every other meal of the dish does.
func TestS8_TheMealsOfARunDoNotCount(t *testing.T) {
	s := newEnv(t, "chat-dev", chatWeek).st()
	s.Settings.MaxDishMealsPerWeek = 1
	lunch, dinner := mealSlots(s)
	seen := map[int]bool{}
	for _, days := range []int{0, 2, 5} {
		for _, id := range []int64{lunch, dinner} {
			s.SameDish = nil
			if days > 0 {
				s.SameDish = map[int64]int{id: days}
			}
			want := map[string]int{}
			for name, n := range s8Counts(s) {
				if n > 1 {
					want[name] = n
				}
			}
			got := map[string]int{}
			for _, is := range planning.Evaluate(s, planning.WindowTarget(s)).Issues {
				if is.Code == planning.CodeDishRepeats {
					got[is.Params["name"].(string)] = is.Params["meals"].(int)
				}
			}
			assert.Equal(t, want, got, "slot %d, %d days", id, days)
			seen[len(want)] = true
		}
	}
	assert.Greater(t, len(seen), 1, "the setting changes the hints of this week")
}

// PL (v1.18): a lunch that asks for N days in a row eats at most N of its meals
// from one batch, more often from the batch of the lunch before than without the
// setting, and the setting costs no meal and no hard rule.
func TestPL_TheRunOfOneDish(t *testing.T) {
	e := newEnv(t, "chat-dev", chatWeek)
	plan := func(days int) (hard, empty, links, longest int) {
		s := e.st()
		lunch, dinner := mealSlots(s)
		s.NoBatch = map[int64]bool{dinner: true}
		if days > 0 {
			s.SameDish = map[int64]int{lunch: days}
		}
		s.Plates, s.Sessions = nil, nil
		target := planning.WindowTarget(s)
		prop, err := planning.Heuristic{}.Choose(t.Context(), planning.ChooseInput{State: s, Target: target})
		require.NoError(t, err)
		merged := planning.Merge(s, target, prop)
		for _, is := range planning.Check(merged, target) {
			if is.Code == planning.CodeMissingPlate {
				empty++
			} else if is.Severity == planning.SeverityViolation {
				hard++
			}
		}
		fed := map[string]int{}
		for _, p := range merged.Plates {
			for _, c := range p.Components {
				if f := s.Foods[c.FoodID]; p.SlotID == lunch && f.Composed() && f.Role == "main" && c.SessionKey != "" {
					fed[c.SessionKey]++
				}
			}
		}
		for _, n := range fed {
			links, longest = links+n-1, max(longest, n)
		}
		return hard, empty, links, longest
	}
	hard0, empty0, links0, _ := plan(0)
	for _, days := range []int{2, 4} {
		hard, empty, links, longest := plan(days)
		assert.LessOrEqual(t, hard, hard0)
		assert.LessOrEqual(t, empty, empty0)
		assert.LessOrEqual(t, longest, days)
		assert.Greater(t, links, links0, "%d days", days)
	}
}
