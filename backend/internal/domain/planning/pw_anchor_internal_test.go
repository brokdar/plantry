package planning

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// A batch whose cook plate a guard swap replaced must not stay cooked on a
// cell where nothing eats it fresh: the plan would show its leftovers
// ("Rest 1 von 1") with no cooking day. The week's meat guard swapped Sunday's
// chicken dinner while Monday still ate the batch.
func TestFinish_SwappedCookPlateMovesTheBatchCook(t *testing.T) {
	for _, lib := range [][]pwRecipe{pwLibrary, pwWithout(pwSalad)} {
		in := pwInput(lib, pwCell(0, pwBreakfast), pwCell(0, pwLunch), pwCell(2, pwLunch))
		prop, err := Heuristic{}.Choose(context.Background(), in)
		require.NoError(t, err)
		prop, _ = finishProposal(in, prop)
		for _, ss := range prop.Sessions {
			if strings.HasPrefix(ss.Key, "swap-") { // cooked ahead beside another dish on purpose
				continue
			}
			fresh := slices.ContainsFunc(prop.Plates, func(p ProposedPlate) bool {
				return p.Date.Equal(ss.CookDate) && p.SlotID == ss.CookSlotID &&
					slices.ContainsFunc(p.Components, func(c ProposedComponent) bool { return c.SessionKey == ss.Key })
			})
			require.True(t, fresh, "%s cooks on %s slot %d where no plate eats it", in.State.Foods[ss.FoodID].Name, ss.CookDate.Format("Mon 02"), ss.CookSlotID)
		}
	}
}
