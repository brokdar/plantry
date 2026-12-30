//go:build spectest

package spectest

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/domain/planning"
	"github.com/jaltszeimer/plantry/backend/internal/domain/plate"
	"github.com/jaltszeimer/plantry/backend/internal/testhelper/testsvc"
)

// saveWay saves the ops of w through the plate service, as the plan page does.
func saveWay(t *testing.T, e *env, w planning.WeekWay) {
	t.Helper()
	plates, _ := testsvc.PlanAt(e.db, nil, func() time.Time { return today })
	for _, op := range w.Ops {
		q := plate.PlateComponent{FoodID: op.FoodID, Portions: op.Portions, Amount: op.Amount, CookSessionID: op.SessionID}
		if op.Unit != "" {
			q.Unit = &op.Unit
		}
		var at *plate.CellKey
		if op.CookAt != nil {
			d, err := time.Parse(time.DateOnly, op.CookAt.Date)
			require.NoError(t, err)
			at = &plate.CellKey{Date: d, SlotID: op.CookAt.SlotID}
		}
		var err error
		switch op.Op {
		case "set_quantity":
			_, err = plates.UpdateComponentQuantity(e.ctx, *op.PlateComponentID, q)
		case "add":
			_, err = plates.AddComponentAt(e.ctx, w.PlateID, q, at)
		default:
			src := plate.Source{CookAt: at}
			if op.SessionID != nil {
				src.SessionID = *op.SessionID
			}
			_, err = plates.ReplaceComponent(e.ctx, w.PlateID, plate.Selector{ComponentID: *op.PlateComponentID}, op.FoodID, src, &q)
		}
		require.NoError(t, err, "%+v", op)
	}
}

// WW (help for the week): each way of a week that does not fit brings its day
// into range when it is saved, and opens nothing.
func TestWW_WaysOfTheWeekHold(t *testing.T) {
	ways := 0
	for _, h := range households {
		t.Run(h, func(t *testing.T) {
			e := newEnv(t, "chat-"+h, chatWeek)
			before := e.st()
			help, err := e.planner.WeekHelp(e.ctx, e.win.Start, today)
			require.NoError(t, err)
			assert.Equal(t, before, e.st(), "asking writes nothing")
			assert.LessOrEqual(t, len(help.Ways), 3)
			evBefore := planning.Evaluate(before, planning.WindowTarget(before))
			seen := map[string]bool{}
			for _, w := range help.Ways {
				ways++
				assert.False(t, seen[w.Date], "one way a day")
				seen[w.Date] = true
				e := newEnv(t, "chat-"+h, chatWeek)
				saveWay(t, e, w)
				after := e.st()
				ev := planning.Evaluate(after, planning.WindowTarget(after))
				week, days := planning.Verdicts(ev, planning.PolicyOf(after.Profile), nil)
				assert.Equal(t, planning.VerdictFits, days[w.Date].State, "%+v: %+v", w, days[w.Date])
				assert.Equal(t, w.WeekStateAfter, week.State)
				diff := planning.DiffIssues(evBefore.Issues, ev.Issues)
				assert.Empty(t, diff.New, "%+v", w)
				assert.Empty(t, diff.Worsened, "%+v", w)
			}
		})
	}
	assert.Positive(t, ways, "no household had a way to try")
}
