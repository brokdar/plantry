package plate_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/jaltszeimer/plantry/backend/internal/domain/plate"
)

func TestBuildView(t *testing.T) {
	s := sunDinner(8, 0)
	v := plate.BuildView(s, "Chili", nil, 3, []plate.Link{
		link(2, cell("2026-11-02", lunch), 1, 2),
		link(1, cell("2026-11-01", dinner), 1, 2),
	}, plate.BatchSettings{DefaultKeepDays: 3, FreezerKeepDays: 90}, order)
	assert.Equal(t, "Chili", v.FoodName)
	assert.Equal(t, day("2026-11-04"), v.UseBy)
	assert.Equal(t, 2, v.Meals)
	assert.InDelta(t, 4.0, v.Consumed, 1e-9)
	assert.InDelta(t, 4.0, v.Surplus, 1e-9)
	assert.Equal(t, int64(1), v.Links[0].PlateID)
	assert.Empty(t, v.Warnings)
}

// Freezing extends the keep days only of a dish marked as one that can be frozen.
func TestBuildView_OnlyADishThatCanBeFrozenKeepsInTheFreezer(t *testing.T) {
	yes, no := true, false
	for name, c := range map[string]struct {
		freezable *bool
		want      []string
	}{
		"yes": {&yes, nil}, "no": {&no, []string{plate.WarnPastKeepDays}}, "unknown": {nil, []string{plate.WarnPastKeepDays}},
	} {
		t.Run(name, func(t *testing.T) {
			v := plate.BuildView(sunDinner(4, 2), "Chili", c.freezable, 3, []plate.Link{
				link(1, cell("2026-11-01", dinner), 1, 2),
				link(2, cell("2026-11-06", dinner), 1, 2),
			}, plate.BatchSettings{DefaultKeepDays: 3, FreezingEnabled: true, FreezerKeepDays: 90}, order)
			var got []string
			for _, w := range v.Warnings {
				got = append(got, w.Code)
			}
			assert.Equal(t, c.want, got)
		})
	}
}
