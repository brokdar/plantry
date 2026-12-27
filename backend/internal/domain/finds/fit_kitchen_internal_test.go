package finds

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/jaltszeimer/plantry/backend/internal/domain/importer"
	"github.com/jaltszeimer/plantry/backend/internal/domain/profile"
)

// A find is too long for the week by the minutes the kitchen counts: its
// preparation time, or all of it when the kitchen counts both or the find
// states no preparation time.
func TestCellUnfit_FollowsTheKitchensCount(t *testing.T) {
	prep, cook := 20, 90
	braise := &importer.Draft{Name: "Braise", Role: "main", PrepMinutes: &prep, CookMinutes: &cook}
	onlyCook := &importer.Draft{Name: "Roast", Role: "main", CookMinutes: &cook}
	k := profile.Kitchen{MinutesWeekday: 30, MinutesWeekend: 60}

	assert.Empty(t, cellUnfit(braise, k), "20 minutes of preparation fit")
	assert.Equal(t, unfitTooLong, cellUnfit(onlyCook, k), "no preparation time stated: its 90 minutes count")
	k.MinutesCount = profile.CountTotal
	assert.Equal(t, unfitTooLong, cellUnfit(braise, k), "110 minutes in all do not")
}
