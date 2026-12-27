//go:build spectest

package spectest

import (
	"maps"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/domain/availability"
	"github.com/jaltszeimer/plantry/backend/internal/domain/planning"
)

// KR1, H2 (v1.11): a recipe made without heat is no cooking time. PRED: a
// day's cooking times are its cook cells (routine cells apart) that hold at
// least one recipe made with heat. A meal of such a recipe on a day at its
// limit opens no H2; the same meal without its recorded cooking time of 0
// does.
func TestKR1_MadeWithoutHeatIsNoCookingTime(t *testing.T) {
	e := newEnv(t, "chat-dev", chatWeek)
	s := e.st()
	limit := s.Settings.MaxCookOccasionsPerDay
	require.Positive(t, limit, "the household limits its cooking times")

	routine := map[string]bool{}
	cellOf := func(date string, slot int64) string { return date + "/" + string(rune('0'+slot)) }
	for _, c := range s.Cells {
		if c.Mode == availability.ModeRoutine {
			routine[cellOf(c.Date.Format("2006-01-02"), c.SlotID)] = true
		}
	}
	heated := func(st planning.State) map[string]map[int64]bool {
		out := map[string]map[int64]bool{}
		add := func(date string, slot, foodID int64) {
			if routine[cellOf(date, slot)] || st.Foods[foodID].NoHeat {
				return
			}
			if out[date] == nil {
				out[date] = map[int64]bool{}
			}
			out[date][slot] = true
		}
		for _, ss := range st.Sessions {
			add(ss.CookDate.Format("2006-01-02"), ss.CookSlotID, ss.FoodID)
		}
		for _, p := range st.Plates {
			for _, c := range p.Components {
				if c.SessionID == 0 && c.SessionKey == "" && c.Portions != nil {
					add(p.Date.Format("2006-01-02"), p.SlotID, c.FoodID)
				}
			}
		}
		return out
	}
	evaluate := func(st planning.State) (map[string]int, map[string]bool) {
		ev := planning.Evaluate(st, planning.WindowTarget(st))
		cooks, h2 := map[string]int{}, map[string]bool{}
		for _, d := range ev.Days {
			cooks[d.Date] = d.CookOccasions
		}
		for _, is := range ev.Issues {
			if is.Code == planning.CodeTooManyCookOccasions {
				h2[is.Date] = true
			}
		}
		return cooks, h2
	}

	cooks, h2 := evaluate(s)
	want := heated(s)
	var full string // a day at its limit
	for _, date := range slices.Sorted(maps.Keys(cooks)) {
		assert.Equal(t, len(want[date]), cooks[date], "cooking times on %s", date)
		if cooks[date] == limit && !h2[date] && full == "" {
			full = date
		}
	}
	require.NotEmpty(t, full, "a day at its cooking limit")

	var cold planning.FoodFacts
	for _, id := range slices.Sorted(maps.Keys(s.Foods)) {
		if f := s.Foods[id]; f.Composed() && f.NoHeat && cold.ID == 0 {
			cold = f
		}
	}
	require.NotZero(t, cold.ID, "the library has a recipe made without heat")
	var free int64 // a meal of the day that does not cook
	for _, slot := range slices.Sorted(maps.Keys(s.SlotOrder)) {
		if !want[full][slot] && !routine[cellOf(full, slot)] && free == 0 {
			free = slot
		}
	}
	require.NotZero(t, free)
	date, one := s.Window.Start, 1.0
	for !date.After(s.Window.End) && date.Format("2006-01-02") != full {
		date = date.AddDate(0, 0, 1)
	}
	with := s
	with.Plates = append(slices.Clone(s.Plates), planning.Plate{
		ID: 1 << 40, Date: date, SlotID: free, Eaters: 1,
		Components: []planning.Component{{FoodID: cold.ID, Portions: &one}},
	})
	cooks, h2 = evaluate(with)
	assert.Equal(t, limit, cooks[full], "%s is made without heat: no cooking time on %s", cold.Name, full)
	assert.False(t, h2[full], "and no rule breaks")

	cooked := with
	cooked.Foods = maps.Clone(with.Foods)
	cold.NoHeat = false
	cooked.Foods[cold.ID] = cold
	cooks, h2 = evaluate(cooked)
	assert.Equal(t, limit+1, cooks[full], "a recipe that is cooked takes one")
	assert.True(t, h2[full])
}
