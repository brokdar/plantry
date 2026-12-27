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
	"github.com/jaltszeimer/plantry/backend/internal/domain/profile"
)

// KR1, H2 (v1.14): on a day the household does not cook on, no meal cooks.
// PRED: with cooking days set, a no_cooking_day opens for every cook cell of
// such a day (routine cells apart) that holds a recipe made with heat, once
// per cell, and nowhere else; leftovers and recipes made without heat open
// none. With every day a cooking day there is none.
func TestKR1_NoCookingOnADayWithoutCooking(t *testing.T) {
	e := newEnv(t, "chat-dev", chatWeek)
	s := e.st()

	routine := map[string]bool{}
	cellOf := func(d time.Time, slot int64) string { return d.Format("2006-01-02") + "/" + string(rune('0'+slot)) }
	for _, c := range s.Cells {
		if c.Mode == availability.ModeRoutine {
			routine[cellOf(c.Date, c.SlotID)] = true
		}
	}
	// heated are the cells that cook with heat, by date.
	heated := map[string]map[string]bool{}
	add := func(d time.Time, slot, foodID int64) {
		if routine[cellOf(d, slot)] || s.Foods[foodID].NoHeat {
			return
		}
		date := d.Format("2006-01-02")
		if heated[date] == nil {
			heated[date] = map[string]bool{}
		}
		heated[date][cellOf(d, slot)] = true
	}
	for _, ss := range s.Sessions {
		add(ss.CookDate, ss.CookSlotID, ss.FoodID)
	}
	for _, p := range s.Plates {
		for _, c := range p.Components {
			if c.SessionID == 0 && c.SessionKey == "" && c.Portions != nil {
				add(p.Date, p.SlotID, c.FoodID)
			}
		}
	}
	require.NotEmpty(t, heated, "the week cooks")

	broken := func(st planning.State) map[string]int {
		out := map[string]int{}
		for _, is := range planning.Check(st, planning.WindowTarget(st)) {
			if is.Code == planning.CodeNoCookingDay {
				assert.Equal(t, "H2", is.Rule)
				assert.Equal(t, planning.SeverityViolation, is.Severity)
				out[is.Date]++
			}
		}
		return out
	}
	assert.Empty(t, broken(s), "every day is a cooking day by default")

	// The first day of the window that cooks becomes a day without cooking.
	var first string
	for _, date := range slices.Sorted(maps.Keys(heated)) {
		if date >= s.Window.Start.Format("2006-01-02") && first == "" {
			first = date
		}
	}
	require.NotEmpty(t, first, "the window cooks")
	d, err := time.Parse("2006-01-02", first)
	require.NoError(t, err)
	off := (int(d.Weekday()) + 6) % 7
	var days []int
	for i := range 7 {
		if i != off {
			days = append(days, i)
		}
	}
	without := s
	without.Profile.CookDays = profile.CookDaysOf(days)
	got := broken(without)
	target := map[string]bool{}
	for _, c := range planning.WindowTarget(s).Cells {
		target[c.Date.Format("2006-01-02")] = true
	}
	want := map[string]int{}
	for date, cells := range heated {
		dd, err := time.Parse("2006-01-02", date)
		require.NoError(t, err)
		if target[date] && dd.Weekday() == d.Weekday() {
			want[date] = len(cells)
		}
	}
	require.NotEmpty(t, want, "the day without cooking had cooks")
	assert.Equal(t, want, got, "one break per heated cook cell on the day without cooking, none elsewhere")
}
