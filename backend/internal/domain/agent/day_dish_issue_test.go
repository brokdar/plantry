package agent

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/jaltszeimer/plantry/backend/internal/domain/planning"
)

// A meal that repeats a dish of its day (S12) is named with the day's count and
// the limit, in both languages, and counts as over the limit.
func TestDayDishIssue_Renders(t *testing.T) {
	t.Parallel()
	slot := int64(3)
	is := planning.Issue{
		Rule: "S12", Code: planning.CodeDishDayRepeats, Severity: planning.SeveritySoft, Date: "2026-11-07", SlotID: &slot,
		Params: map[string]any{"food_id": int64(51), "name": "Chili", "meals": 3, "max": 1},
	}
	en, de := issueSentence(is, planning.State{SlotNames: map[int64]string{3: "slot.dinner"}})
	assert.Equal(t, `Sat 7 Nov dinner: "Chili" is on 3 meals of that day; the limit is 1.`, en)
	assert.Equal(t, "Samstag, 7. Nov. Abendessen: „Chili“ steht an dem Tag bei 3 Mahlzeiten auf dem Plan; die Grenze ist 1.", de)
	assert.Equal(t, statusOver, statusOfIssue(is.Code))
}
