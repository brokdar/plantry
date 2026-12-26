package agent_test

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/domain/agent"
	"github.com/jaltszeimer/plantry/backend/internal/domain/planning"
	"github.com/jaltszeimer/plantry/backend/internal/domain/plate"
	"github.com/jaltszeimer/plantry/backend/internal/domain/window"
)

// apply_changes never makes a hard break worse, kept by the user or not; a
// change that makes it better is saved also when the break stays open, and
// what an away does is still the user's own request.

// notCooking is the meal of date that cooks nothing: it eats from a batch
// cooked at another meal.
func (e *planToolEnv) notCooking(date string) plate.Plate {
	e.t.Helper()
	for _, p := range e.week() {
		if p.DateString() != date {
			continue
		}
		cooks := false
		for _, c := range p.Components {
			if c.CookSessionID != nil {
				v := e.session(*c.CookSessionID)
				cooks = cooks || (v.CookDate.Equal(p.Date) && v.CookSlotID == p.SlotID)
			}
		}
		if !cooks {
			return p
		}
	}
	e.t.Fatalf("every meal of %s cooks", date)
	return plate.Plate{}
}

// cookTimes is how many cooking times the plan page counts on date in its
// broken rule, 0 when the day breaks none.
func (e *planToolEnv) cookTimes(date string) float64 {
	e.t.Helper()
	for _, is := range e.board().Issues {
		if is.Code == planning.CodeTooManyCookOccasions && is.Date == date {
			n, _ := planning.Badness(is)
			return n + 1 // the limit is one cooking time
		}
	}
	return 0
}

func TestApplyChanges_RefusedWhenItWorsensAHardBreak(t *testing.T) {
	t.Parallel()
	for _, kept := range []bool{false, true} {
		name := "open"
		if kept {
			name = "kept"
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := newPlanToolEnv(t)
			date := e.secondCookDay()
			require.EqualValues(t, 2, e.cookTimes(date), "the day has two cooking times, one is allowed")
			if kept {
				e.keep(date, planning.CodeTooManyCookOccasions)
			}
			third := e.notCooking(date)
			ctx, _ := e.chat()
			before, dump := e.dbCounts(), e.planDump()

			out, _, ch, err := e.ts.Execute(ctx, "apply_changes", json.RawMessage(fmt.Sprintf(
				`{"ops":[{"op":"replace","plate_id":%d,"position":"main","food_id":%d}]}`, third.ID, e.unusedFood("main"))))
			require.NoError(t, err)
			var res map[string]any
			require.NoError(t, json.Unmarshal(out, &res))

			day := mustDay(t, date).Format("Mon 2 Jan")
			assert.Equal(t, false, res["saved"], "a third cooking time is worse than the two the day has: %v", res["status"])
			assert.Equal(t, "Nothing changed: refused, the plan is unchanged.", res["status"])
			assert.Empty(t, res["applied"])
			why, _ := res["refused"].(string)
			assert.Contains(t, why, "it would create a problem on "+day+": cooking times per day (3 cooking times, at most 1")
			skipped, _ := res["skipped"].([]any)
			require.Len(t, skipped, 1)
			part := skipped[0].(map[string]any)
			assert.Equal(t, why, part["why"])
			assert.Contains(t, part["why_de"], "mehr getrennte Kochzeiten an einem Tag als erlaubt (3 Kochzeiten, höchstens 1")
			assert.Contains(t, part["en"], "Left out: replacing ")
			assert.Contains(t, part["en"], "(it would create a problem on "+day)
			assert.Contains(t, part["de"], "Weggelassen: ")
			assert.Contains(t, res["next"], "nothing was saved")

			assert.Nil(t, ch, "a refused change is no change")
			assert.Equal(t, before, e.dbCounts())
			assert.Equal(t, dump, e.planDump(), "the plan is as it was")
		})
	}
}

// A change that takes one of three cooking times away is saved: the day still
// breaks the rule of one, but less than before.
func TestApplyChanges_SavedWhenItImprovesAHardBreakWithoutClosingIt(t *testing.T) {
	t.Parallel()
	e := newPlanToolEnv(t)
	date, slotID := e.cookDay()
	require.Len(t, e.mustExec("apply_preset", applyPresetJSON(e.routine("Second cook", slotID, e.unusedFood("main"), 0), date))["created_plate_ids"], 1)
	third := e.notCooking(date)
	require.Len(t, e.mustExec("apply_preset", applyPresetJSON(e.routine("Third cook", third.SlotID, e.unusedFood("main"), 0), date))["created_plate_ids"], 1)
	e.setCookLimit(1)
	require.EqualValues(t, 3, e.cookTimes(date))
	var beans int64
	require.NoError(t, e.db.QueryRow(`SELECT id FROM foods WHERE name = 'Kichererbsen'`).Scan(&beans))

	res := e.mustExec("apply_changes", fmt.Sprintf(
		`{"ops":[{"op":"replace","plate_id":%d,"position":"main","food_id":%d,"amount":150,"unit":"g"}]}`, e.plateAtCell(date, third.SlotID).ID, beans))

	assert.Equal(t, true, res["saved"], "%v %v", res["status"], res["refused"])
	assert.NotContains(t, res, "skipped")
	assert.EqualValues(t, 2, e.cookTimes(date), "still over the limit of one, and better than it was")
}

// An away is the user's own request (exemptOps): the cooking it moves onto a
// day that already cooks too often is not held against the other changes of
// the same call.
func TestApplyChanges_AwayThatWorsensABreakDoesNotBlockTheRest(t *testing.T) {
	t.Parallel()
	e := newPlanToolEnv(t)
	// The second day cooks twice and also eats from the first day's batch.
	first, second := planStart.Format(time.DateOnly), planStart.AddDate(0, 0, 1).Format(time.DateOnly)
	lunch, dinner := e.slotID("lunch"), e.slotID("dinner")
	require.Len(t, e.mustExec("apply_preset", applyPresetJSON(e.routine("Second cook", lunch, e.unusedFood("main"), 0), second))["created_plate_ids"], 1)
	batch, _ := e.freshMain()
	require.Equal(t, first, batch.DateString())
	var session, food int64
	for _, c := range batch.Components {
		if c.Position == plate.PositionMain {
			session, food = *c.CookSessionID, c.FoodID
		}
	}
	e.mustExec("apply_changes", fmt.Sprintf(
		`{"ops":[{"op":"replace","plate_id":%d,"position":"main","food_id":%d,"session_id":%d}]}`, e.plateAtCell(second, dinner).ID, food, session))
	e.setCookLimit(1)
	require.EqualValues(t, 2, e.cookTimes(second))
	other := e.plateAtCell(planStart.AddDate(0, 0, 4).Format(time.DateOnly), dinner)
	require.NotNil(t, other)

	res := e.mustExec("apply_changes", fmt.Sprintf(
		`{"ops":[{"op":"away","date":%q},{"op":"set_eaters","plate_id":%d,"eaters":2}]}`, first, other.ID))

	require.EqualValues(t, 3, e.cookTimes(second), "the away moved the first day's cooking onto the second day")
	assert.Equal(t, true, res["saved"])
	assert.Empty(t, res["skipped"], "the change of people has nothing to do with the cooking times")
	assert.InDelta(t, 2, e.eaters(other.ID), 1e-9)
}

// A change dated in the week after the chat window is reported with that
// week's own kept breaks: a day the user keeps there is marked kept, never
// judged by what is kept in the chat window.
func TestApplyChanges_ReportMarksAKeptDayOfTheNextWeek(t *testing.T) {
	t.Parallel()
	e := newPlanToolEnv(t)
	e.withMacros()
	var date string
	for _, d := range e.board().Days {
		if d.Verdict != nil && d.Verdict.Figures[0].State == planning.FigureLow {
			date = d.Date.Format(time.DateOnly)
			break
		}
	}
	require.NotEmpty(t, date, "the fixture has a day under its range")
	e.keep(date, dayEnergy...)
	var beans int64
	require.NoError(t, e.db.QueryRow(`SELECT id FROM foods WHERE name = 'Kichererbsen'`).Scan(&beans))
	// The chat is on the week before the fixture week, which so is the next one.
	chat := window.Window{Start: planStart.AddDate(0, 0, -7), End: planStart.AddDate(0, 0, -1)}
	ctx := agent.WithWindow(e.ctx, chat)

	out, _, _, err := e.ts.Execute(ctx, "apply_changes", json.RawMessage(fmt.Sprintf(
		`{"ops":[{"op":"add","date":%q,"slot_id":%d,"food_id":%d,"amount":10,"unit":"g"}]}`, date, e.slotID("dinner"), beans)))
	require.NoError(t, err)
	var res struct {
		Saved  bool `json:"saved"`
		Report struct {
			Days []struct {
				Day  string `json:"day"`
				Kept bool   `json:"kept"`
			} `json:"days"`
		} `json:"report"`
	}
	require.NoError(t, json.Unmarshal(out, &res))
	require.True(t, res.Saved)
	require.Len(t, res.Report.Days, 1)
	assert.Equal(t, mustDay(t, date).Format("Mon 2 Jan"), res.Report.Days[0].Day)
	assert.True(t, res.Report.Days[0].Kept, "the day is kept in its own week")
}
