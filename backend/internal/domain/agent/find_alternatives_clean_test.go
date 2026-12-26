package agent_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/domain/planning"
	"github.com/jaltszeimer/plantry/backend/internal/domain/plate"
	"github.com/jaltszeimer/plantry/backend/internal/domain/window"
	"github.com/jaltszeimer/plantry/backend/internal/testhelper/testsvc"
)

// The board's list also names the dishes a hard rule keeps out
// (AltRequest.Blocked). The assistant is never offered one: find_alternatives
// lists the clean dishes only, on a meal where the board has blocked ones.
func TestFindAlternatives_OffersNoRuleBreakingDish(t *testing.T) {
	t.Parallel()
	e := newPlanToolEnv(t)
	e.setCookLimit(1)
	ctx := context.Background()
	w := window.Window{Start: planStart, End: planStart.AddDate(0, 0, 6)}
	st, err := testsvc.PlanState(e.db)(ctx, w, planToday)
	require.NoError(t, err)

	var board planning.AltResult
	var plateID int64
	for _, p := range e.week() {
		if p.State != plate.StateDraft {
			continue
		}
		res, err := planning.Alternatives(st, planning.WindowTarget(st), planning.AltRequest{PlateID: p.ID, What: planning.AltMain, Limit: 10, Blocked: true})
		if err == nil && len(res.Blocked) > 0 && len(res.Alternatives) > 0 {
			board, plateID = res, p.ID
			break
		}
	}
	require.NotZero(t, plateID, "a draft meal with clean and blocked dishes")

	blocked := map[float64]bool{}
	for _, a := range board.Blocked {
		require.NotEmpty(t, a.Breaks)
		blocked[float64(a.FoodID)] = true
	}
	res := e.mustExec("find_alternatives", fmt.Sprintf(`{"plate_id":%d,"what":"main","limit":10}`, plateID))
	assert.NotContains(t, res, "blocked")
	alts := res["alternatives"].([]any)
	require.Len(t, alts, len(board.Alternatives), "the same clean dishes as the board's list")
	for i, a := range alts {
		m := a.(map[string]any)
		assert.EqualValues(t, board.Alternatives[i].FoodID, m["food_id"])
		assert.False(t, blocked[m["food_id"].(float64)], "%v breaks a rule", m["name"])
		assert.NotContains(t, m, "breaks")
	}
}
