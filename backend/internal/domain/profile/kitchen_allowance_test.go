package profile_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/jaltszeimer/plantry/backend/internal/domain/profile"
)

// KIT-1: the minutes of a day are its own when the household gave minutes per
// day, for a batch too; else the weekday or weekend ones, and a batch gets
// the weekend's on any day.
func TestKitchen_Allowance(t *testing.T) {
	k := profile.Kitchen{MinutesWeekday: 30, MinutesWeekend: 60}
	assert.Equal(t, 30, k.Allowance(time.Tuesday, false))
	assert.Equal(t, 60, k.Allowance(time.Tuesday, true))
	assert.Equal(t, 60, k.Allowance(time.Saturday, false))
	assert.Equal(t, 60, k.Allowance(time.Sunday, false))
	assert.Equal(t, 60, k.LongestAllowance())

	k.MinutesByDay = []int{10, 15, 90, 20, 25, 50, 40}
	for d, want := range map[time.Weekday]int{
		time.Monday: 10, time.Tuesday: 15, time.Wednesday: 90, time.Thursday: 20, time.Friday: 25, time.Saturday: 50, time.Sunday: 40,
	} {
		assert.Equal(t, want, k.Allowance(d, false), d)
		assert.Equal(t, want, k.Allowance(d, true), "a batch gets no more on %s", d)
	}
	assert.Equal(t, 90, k.LongestAllowance())
	k.CookDays = []int{0, 5}
	assert.Equal(t, 50, k.LongestAllowance(), "Wednesday is no cooking day")
}
