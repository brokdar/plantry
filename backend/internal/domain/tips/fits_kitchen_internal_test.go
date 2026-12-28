package tips

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/jaltszeimer/plantry/backend/internal/domain/food"
	"github.com/jaltszeimer/plantry/backend/internal/domain/planning"
	"github.com/jaltszeimer/plantry/backend/internal/domain/profile"
)

// A side that takes less time in all than the one it replaces may still take
// more of the minutes the kitchen counts: it is judged by those.
func TestFitsKitchen_ComparesTheMinutesTheKitchenCounts(t *testing.T) {
	recipe := func(prep, cook int) planning.FoodFacts {
		return planning.FoodFacts{Kind: food.KindComposed, PrepMinutes: prep, PrepKnown: true, Minutes: prep + cook}
	}
	st := planning.State{Foods: map[int64]planning.FoodFacts{
		1: recipe(20, 10), // the main
		2: recipe(5, 40),  // the side on the plate: 45 minutes, 5 of them busy
		3: recipe(20, 0),  // the new side: 20 minutes, all of them busy
	}}
	st.Profile.MinutesWeekday, st.Profile.MinutesWeekend = 30, 60
	tuesday := time.Date(2026, 11, 3, 0, 0, 0, 0, time.UTC)
	pp := planPlate{p: planning.Plate{Date: tuesday, Components: []planning.Component{{FoodID: 1}, {FoodID: 2}}}}
	fits := func(count profile.MinutesCount) bool {
		st.Profile.MinutesCount = count
		y := &run{st: st}
		return y.fitsKitchen(pp, pp.p.Components[1], st.Foods[3])
	}

	assert.False(t, fits(profile.CountPreparation), "40 minutes of preparation on a 30 minute day")
	assert.True(t, fits(profile.CountTotal), "quicker in all than the side it replaces")

	st.Profile.MinutesByDay = []int{15, 40, 15, 15, 15, 15, 15}
	assert.True(t, fits(profile.CountPreparation), "Tuesday's own 40 minutes hold them")
}
