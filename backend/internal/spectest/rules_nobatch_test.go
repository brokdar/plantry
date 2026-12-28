//go:build spectest

package spectest

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/domain/food"
	"github.com/jaltszeimer/plantry/backend/internal/domain/planning"
	"github.com/jaltszeimer/plantry/backend/internal/domain/plate"
	"github.com/jaltszeimer/plantry/backend/internal/domain/slot"
)

// noBatchMeals is the predicate of KR1, H2 no_batch_meal (v1.17) over a state:
// the plates in a slot set to no with a main linked to a session of another
// cell, or, in a breakfast or snack slot, with any main.
func noBatchMeals(s planning.State) map[string]bool {
	cell := func(c plate.CellKey) string { return fmt.Sprintf("%s|%d", c.Date.Format("2006-01-02"), c.SlotID) }
	cooks := map[string]string{}
	for _, ss := range s.Sessions {
		cooks[fmt.Sprintf("%d|%s", ss.ID, ss.Key)] = cell(ss.CookCell())
	}
	out := map[string]bool{}
	for _, p := range s.Plates {
		if !s.NoBatch[p.SlotID] || !s.Window.Contains(p.Date) {
			continue
		}
		for _, c := range p.Components {
			f := s.Foods[c.FoodID]
			if !f.Composed() || (f.Role != food.RoleMain && f.Role != "") {
				continue
			}
			linked := c.SessionID != 0 || c.SessionKey != ""
			if s.SlotKind[p.SlotID] == slot.KindLight || (linked && cooks[fmt.Sprintf("%d|%s", c.SessionID, c.SessionKey)] != cell(p.Cell())) {
				out[cell(p.Cell())] = true
			}
		}
	}
	return out
}

func reportedNoBatch(t *testing.T, s planning.State) map[string]bool {
	t.Helper()
	out := map[string]bool{}
	for _, is := range planning.Check(s, planning.WindowTarget(s)) {
		if is.Code != planning.CodeNoBatchMeal {
			continue
		}
		require.NotNil(t, is.SlotID)
		at := fmt.Sprintf("%s|%d", is.Date, *is.SlotID)
		assert.False(t, out[at], "one break per meal: %s", at)
		assert.Equal(t, "H2", is.Rule)
		assert.Equal(t, planning.SeverityViolation, is.Severity)
		out[at] = true
	}
	return out
}

// KR1, H2 (v1.17): a meal of a slot set to no that a batch feeds is a break,
// and no other meal is; with every slot at yes there is none.
func TestKR1_NoBatchMeal(t *testing.T) {
	s := newEnv(t, "chat-dev", chatWeek).st()
	require.Empty(t, reportedNoBatch(t, s))
	total := 0
	for id := range s.SlotKind {
		st := s
		st.NoBatch = map[int64]bool{id: true}
		want := noBatchMeals(st)
		total += len(want)
		assert.Equal(t, want, reportedNoBatch(t, st), "slot %d", id)
	}
	assert.Positive(t, total, "the week has leftovers")
}

// PL (v1.17): a week planned with a slot set to no feeds none of its meals from
// a batch, whichever slots are.
func TestKR1_TheRunFeedsNoMealAgainstItsSlot(t *testing.T) {
	e := newEnv(t, "chat-dev", chatWeek)
	for _, times := range []int{1, 2} {
		for _, light := range []bool{true, false} {
			s := e.st()
			s.Settings.MaxCookOccasionsPerDay = times
			s.NoBatch = map[int64]bool{}
			last := int64(0)
			for id, k := range s.SlotKind {
				if k == slot.KindLight && light {
					s.NoBatch[id] = true
				}
				if k != slot.KindLight && (last == 0 || s.SlotOrder[id] > s.SlotOrder[last]) {
					last = id
				}
			}
			s.NoBatch[last] = true // the dinner
			s.Plates, s.Sessions = nil, nil
			target := planning.WindowTarget(s)
			prop, err := planning.Heuristic{}.Choose(t.Context(), planning.ChooseInput{State: s, Target: target})
			require.NoError(t, err)
			merged := planning.Merge(s, target, prop)
			assert.NotEmpty(t, prop.Sessions)
			assert.Empty(t, noBatchMeals(merged))
			assert.Empty(t, reportedNoBatch(t, merged))
		}
	}
}
