//go:build spectest

package spectest

import (
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/domain/availability"
	"github.com/jaltszeimer/plantry/backend/internal/domain/planning"
	"github.com/jaltszeimer/plantry/backend/internal/domain/slot"
)

// s8Counts is S8 (v1.18) over a state: per dish the lunches and dinners of the
// window that have it as their main, less, per slot with same_dish_days N, the
// longest run of the dish: two or more of the slot's meals in a row, up to the
// first N.
func s8Counts(s planning.State) map[string]int {
	mains := map[int64]map[string]string{} // per slot: day to dish, "" for an empty meal
	for _, c := range s.Cells {
		if c.Mode == availability.ModePlan && s.SlotKind[c.SlotID] != slot.KindLight {
			if mains[c.SlotID] == nil {
				mains[c.SlotID] = map[string]string{}
			}
			mains[c.SlotID][c.Date.Format(time.DateOnly)] = ""
		}
	}
	out := map[string]int{}
	for _, p := range s.Plates {
		if s.SlotKind[p.SlotID] == slot.KindLight {
			continue
		}
		if mains[p.SlotID] == nil {
			mains[p.SlotID] = map[string]string{}
		}
		for _, c := range p.Components {
			if f := s.Foods[c.FoodID]; f.Composed() && f.Role == "main" {
				mains[p.SlotID][p.Date.Format(time.DateOnly)] = f.Name
				if s.Window.Contains(p.Date) {
					out[f.Name]++
				}
			}
		}
	}
	for id, n := range s.SameDish {
		free, dish, run, inside := map[string]int{}, "", 0, 0
		for _, d := range slices.Sorted(maps.Keys(mains[id])) {
			if mains[id][d] != dish {
				dish, run, inside = mains[id][d], 0, 0
			}
			run++
			in := d >= s.Window.Start.Format(time.DateOnly) && d <= s.Window.End.Format(time.DateOnly)
			if in && run <= n {
				inside++
			}
			if run > 1 {
				free[dish] = max(free[dish], inside)
			}
		}
		for dish, k := range free {
			if dish != "" {
				out[dish] -= k
			}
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
