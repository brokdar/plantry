//go:build spectest

package spectest

import (
	"fmt"
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/domain/availability"
	"github.com/jaltszeimer/plantry/backend/internal/domain/planning"
)

// KR1, H2 (v1.15): the week cooks on at most plan.max_cook_days_per_week days.
// PRED: a too_many_cook_days opens for every cook cell (routine cells apart)
// that holds a recipe made with heat on the window's cooking days beyond the
// first `limit`, and nowhere else; at seven days there is none.
func TestKR1_TooManyCookDays(t *testing.T) {
	e := newEnv(t, "chat-dev", chatWeek)
	s := e.st()

	cellOf := func(d time.Time, slotID int64) string { return fmt.Sprintf("%s|%d", d.Format("2006-01-02"), slotID) }
	routine := map[string]bool{}
	for _, c := range s.Cells {
		if c.Mode == availability.ModeRoutine {
			routine[cellOf(c.Date, c.SlotID)] = true
		}
	}
	heated := map[string]map[string]bool{} // the window's cells that cook with heat, by date
	add := func(date, cell string, foodID int64) {
		if routine[cell] || s.Foods[foodID].NoHeat || date < s.Window.Start.Format("2006-01-02") || date > s.Window.End.Format("2006-01-02") {
			return
		}
		if heated[date] == nil {
			heated[date] = map[string]bool{}
		}
		heated[date][cell] = true
	}
	for _, ss := range s.Sessions {
		add(ss.CookDate.Format("2006-01-02"), cellOf(ss.CookDate, ss.CookSlotID), ss.FoodID)
	}
	for _, p := range s.Plates {
		for _, c := range p.Components {
			if c.SessionID == 0 && c.SessionKey == "" && c.Portions != nil {
				add(p.Date.Format("2006-01-02"), cellOf(p.Date, p.SlotID), c.FoodID)
			}
		}
	}
	days := slices.Sorted(maps.Keys(heated))
	require.Greater(t, len(days), 2, "the week cooks on several days")

	broken := func(limit int) map[string]int {
		st := s
		st.Settings.MaxCookDaysPerWeek = limit
		out := map[string]int{}
		for _, is := range planning.Check(st, planning.WindowTarget(st)) {
			if is.Code == planning.CodeTooManyCookDays {
				assert.Equal(t, "H2", is.Rule)
				assert.Equal(t, planning.SeverityViolation, is.Severity)
				assert.EqualValues(t, len(days), is.Params["days"])
				assert.EqualValues(t, limit, is.Params["limit"])
				out[is.Date]++
			}
		}
		return out
	}
	assert.Empty(t, broken(7), "seven days are no limit")
	for limit := 1; limit < 7; limit++ {
		want := map[string]int{}
		for i, d := range days {
			if i >= limit {
				want[d] = len(heated[d])
			}
		}
		assert.Equal(t, want, broken(limit), "limit %d", limit)
	}
}

// PRED: a week planned under the limit cooks on no more days than it.
func TestKR1_TheRunCooksOnNoMoreDaysThanTheWeekMay(t *testing.T) {
	e := newEnv(t, "chat-dev", chatWeek)
	for _, limit := range []int{4, 3, 2} {
		s := e.st()
		s.Settings.MaxCookDaysPerWeek = limit
		s.Plates, s.Sessions = nil, nil
		target := planning.WindowTarget(s)
		prop, err := planning.Heuristic{}.Choose(t.Context(), planning.ChooseInput{State: s, Target: target, MaxCookDays: limit})
		require.NoError(t, err)
		merged := planning.Merge(s, target, prop)
		assert.NotEmpty(t, prop.Sessions)
		for _, is := range planning.Check(merged, target) {
			assert.NotEqual(t, planning.CodeTooManyCookDays, is.Code, "limit %d: %s", limit, is.Date)
		}
	}
}
