package planning_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/jaltszeimer/plantry/backend/internal/domain/planning"
)

func TestDiffIssues(t *testing.T) {
	slot, plateA, plateB := int64(2), int64(10), int64(11)
	h2 := func(date string, count int) planning.Issue {
		return planning.Issue{
			Rule: "H2", Code: planning.CodeTooManyCookOccasions, Severity: planning.SeverityViolation, Date: date,
			Params: map[string]any{"count": count, "max": 1},
		}
	}
	kcal := func(kcal float64) planning.Issue {
		return planning.Issue{
			Rule: "S2", Code: planning.CodeKcalBelowBand, Severity: planning.SeveritySoft, Date: "2030-01-07",
			Params: map[string]any{"kcal": kcal, "band_low_kcal": 1800.0},
		}
	}
	light := func(plate int64) planning.Issue {
		return planning.Issue{
			Rule: "S6", Code: planning.CodeMealNotLight, Severity: planning.SeveritySoft, Date: "2030-01-07",
			SlotID: &slot, PlateID: &plate, Params: map[string]any{"kcal": 700.0, "max_kcal": 500.0},
		}
	}

	t.Run("an issue only after the change is new, hard or soft", func(t *testing.T) {
		d := planning.DiffIssues([]planning.Issue{h2("2030-01-07", 2)}, []planning.Issue{h2("2030-01-07", 2), h2("2030-01-08", 2), kcal(1500)})
		assert.Equal(t, []planning.Issue{h2("2030-01-08", 2), kcal(1500)}, d.New)
		assert.Empty(t, d.Worsened)
	})

	t.Run("an open issue is worsened only by a real step", func(t *testing.T) {
		d := planning.DiffIssues(
			[]planning.Issue{h2("2030-01-07", 2), kcal(1500)},
			[]planning.Issue{h2("2030-01-07", 3), kcal(1470)},
		)
		assert.Empty(t, d.New)
		assert.Equal(t, []planning.IssueChange{{Before: h2("2030-01-07", 2), After: h2("2030-01-07", 3)}}, d.Worsened,
			"one more cooking time is worse; 30 kcal further under the range is the same warning")
	})

	t.Run("an issue that stayed or got better is not reported", func(t *testing.T) {
		d := planning.DiffIssues([]planning.Issue{h2("2030-01-07", 3), kcal(1500)}, []planning.Issue{h2("2030-01-07", 2), kcal(1500)})
		assert.Empty(t, d.New)
		assert.Empty(t, d.Worsened)
	})

	t.Run("a light meal's warning follows its cell, not the plate's id", func(t *testing.T) {
		d := planning.DiffIssues([]planning.Issue{light(plateA)}, []planning.Issue{light(plateB)})
		assert.Empty(t, d.New, "an undo or a move gives the plate a new id")
	})
}
