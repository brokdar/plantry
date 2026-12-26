package agent_test

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/adapters/sqlite"
	"github.com/jaltszeimer/plantry/backend/internal/domain/agent"
	"github.com/jaltszeimer/plantry/backend/internal/domain/planning"
	"github.com/jaltszeimer/plantry/backend/internal/domain/planview"
	"github.com/jaltszeimer/plantry/backend/internal/domain/plate"
	"github.com/jaltszeimer/plantry/backend/internal/domain/preset"
	"github.com/jaltszeimer/plantry/backend/internal/testhelper/testsvc"
)

// The assistant reads the verdict the plan page shows, sees which breaks the
// user keeps, and applies a routine under the guard of apply_changes.

// board is the plan as GET /api/plan reads it for the fixture week.
func (e *planToolEnv) board() *planview.Plan {
	e.t.Helper()
	p, err := testsvc.PlanView(e.db).Plan(context.Background(), &planStart, planToday)
	require.NoError(e.t, err)
	return p
}

// keep accepts the open issues of codes on date, as Keep on the plan page
// does, and returns how many there were.
func (e *planToolEnv) keep(date string, codes ...string) int {
	e.t.Helper()
	p, n := e.board(), 0
	for _, is := range append(p.Issues, p.Soft...) {
		if slices.Contains(codes, is.Code) && is.Date == date {
			require.NoError(e.t, testsvc.PlanAccept(e.db).Accept(context.Background(), planStart, is, planToday))
			n++
		}
	}
	require.NotZero(e.t, n, "no open %v on %s", codes, date)
	return n
}

// dayEnergy are the codes of a day's energy issues.
var dayEnergy = []string{planning.CodeKcalBelowFloor, planning.CodeKcalBelowBand, planning.CodeKcalAboveBand}

// labelsOf are the plain labels the model reads for codes: a tool result
// names an issue by its label, never by its code.
func labelsOf(codes ...string) []string {
	out := make([]string, len(codes))
	for i, c := range codes {
		out[i] = agent.PlainWords(planning.PlainText(c).Label)
	}
	return out
}

// asJSON is v as the generic values a tool result decodes to.
func asJSON(t *testing.T, v any) any {
	t.Helper()
	raw, err := json.Marshal(v)
	require.NoError(t, err)
	var out any
	require.NoError(t, json.Unmarshal(raw, &out))
	return out
}

// get_plan's verdict is the plan page's: the same state and counts for the
// week, the same state for every judged day, and every figure that is not ok
// with the same numbers.
func TestToolGetPlan_VerdictIsThePlanPages(t *testing.T) {
	t.Parallel()
	e := newPlanToolEnv(t)
	e.withMacros()
	res := e.mustExec("get_plan", `{}`)
	got, ok := res["verdict"].(map[string]any)
	require.True(t, ok, "get_plan carries the verdict: %v", res["verdict"])

	p := e.board()
	require.NotNil(t, p.Verdict)
	require.Equal(t, planning.VerdictOff, p.Verdict.State, "the fixture week is off, so the test has figures to compare")
	assert.Equal(t, p.Verdict.State, got["state"])
	assert.EqualValues(t, p.Verdict.KcalDaysOff, num0(got["kcal_days_off"]))
	assert.EqualValues(t, p.Verdict.ProteinDaysLow, num0(got["protein_days_low"]))

	// The page's figures that are not ok, in the tool's shape.
	want := func(figs []planning.Figure) []any {
		out := []any{}
		for _, f := range figs {
			if f.State == planning.FigureOK {
				continue
			}
			m := asJSON(t, f).(map[string]any)
			delete(m, "code") // a rule code never reaches the model
			if m["hard"] == true {
				m["under_minimum"] = true
			}
			delete(m, "hard")
			out = append(out, m)
		}
		return out
	}
	list := func(v any) []any {
		l, _ := v.([]any)
		if l == nil {
			return []any{}
		}
		return l
	}
	assert.Equal(t, want(p.Verdict.Figures), list(got["figures"]))

	days := list(got["days"])
	judged := 0
	for _, d := range p.Days {
		if d.Verdict == nil {
			continue
		}
		require.Less(t, judged, len(days))
		day := days[judged].(map[string]any)
		judged++
		assert.Equal(t, d.Date.Format(time.DateOnly), day["date"])
		assert.Equal(t, d.Verdict.State, day["state"], day["date"])
		assert.Equal(t, want(d.Verdict.Figures), list(day["figures"]), day["date"])
	}
	assert.Len(t, days, judged, "one entry per day the page judges")
	require.NotZero(t, judged)
}

func num0(v any) float64 {
	f, _ := v.(float64)
	return f
}

// A break the user keeps is marked kept where the model reads it: on the
// board's issue, on the evaluation's issue, on the day's figure and in the
// week's count, as the plan page marks it accepted.
func TestToolGetPlan_KeptBreakIsMarked(t *testing.T) {
	t.Parallel()
	e := newPlanToolEnv(t)
	e.withMacros()
	var date string
	for _, d := range e.board().Days {
		if d.Verdict != nil && d.Verdict.Figures[0].State != planning.FigureOK {
			date = d.Date.Format(time.DateOnly)
			break
		}
	}
	require.NotEmpty(t, date, "the fixture has a day outside its range")
	// issues: how many of the day's energy issues the evaluation marks kept.
	dayState := ""
	keptOf := func(res map[string]any) (issues int, figure bool, week float64) {
		for _, x := range res["evaluation"].(map[string]any)["issues"].([]any) {
			is := x.(map[string]any)
			label, _ := is["label"].(string)
			if is["date"] == date && slices.Contains(labelsOf(dayEnergy...), label) && is["kept"] == true {
				issues++
			}
		}
		v := res["verdict"].(map[string]any)
		for _, x := range v["days"].([]any) {
			if d := x.(map[string]any); d["date"] == date {
				f := d["figures"].([]any)[0].(map[string]any)
				assert.Equal(t, "kcal", f["quantity"])
				figure = f["kept"] == true
				dayState, _ = d["state"].(string)
			}
		}
		return issues, figure, num0(v["kept"])
	}
	issues, figure, week := keptOf(e.mustExec("get_plan", `{}`))
	assert.Zero(t, issues, "nothing is kept yet")
	assert.False(t, figure)
	assert.Zero(t, week)

	n := e.keep(date, dayEnergy...)

	issues, figure, week = keptOf(e.mustExec("get_plan", `{}`))
	assert.Equal(t, n, issues, "the evaluation's issues are marked kept")
	assert.True(t, figure, "the day's figure is marked kept")
	assert.Equal(t, "kept", dayState, "the plan page shows the kept day calm; the model never reads that it fits")
	assert.EqualValues(t, e.board().Verdict.Kept, week)
	assert.NotZero(t, week)
}

// The board's hard issues carry the mark too.
func TestToolGetPlan_KeptHardBreakIsMarked(t *testing.T) {
	t.Parallel()
	e := newPlanToolEnv(t)
	date := e.secondCookDay()
	e.keep(date, planning.CodeTooManyCookOccasions)
	found := false
	for _, x := range e.mustExec("get_plan", `{}`)["issues"].([]any) {
		is := x.(map[string]any)
		if is["label"] == labelsOf(planning.CodeTooManyCookOccasions)[0] && is["date"] == date {
			found = true
			assert.Equal(t, true, is["kept"])
		} else {
			assert.NotContains(t, is, "kept", "only the kept break is marked")
		}
	}
	assert.True(t, found)
}

// cookDay is a day of the week with exactly one cooking time and a meal that
// does not cook, with that meal's slot.
func (e *planToolEnv) cookDay() (date string, slotID int64) {
	e.t.Helper()
	cooks := map[string]map[int64]bool{}
	for _, p := range e.week() {
		d := p.DateString()
		if cooks[d] == nil {
			cooks[d] = map[int64]bool{}
		}
		for _, c := range p.Components {
			if c.CookSessionID == nil {
				continue
			}
			if v := e.session(*c.CookSessionID); v.CookDate.Equal(p.Date) && v.CookSlotID == p.SlotID {
				cooks[d][p.SlotID] = true
			}
		}
	}
	for _, p := range e.week() {
		if d := p.DateString(); len(cooks[d]) == 1 && !cooks[d][p.SlotID] && p.State == plate.StateDraft {
			return d, p.SlotID
		}
	}
	e.t.Fatal("no day with one cooking time and a meal that does not cook")
	return "", 0
}

// routine stores a preset of one plate on slotID: food as a recipe portion,
// or, with grams, as a leaf eaten as it is.
func (e *planToolEnv) routine(name string, slotID, food int64, grams float64) int64 {
	e.t.Helper()
	c := preset.Component{FoodID: food}
	if grams > 0 {
		unit, source := "g", "direct"
		c.Amount, c.Unit, c.Grams, c.GramsSource = &grams, &unit, &grams, &source
	} else {
		one := 1.0
		c.Portions = &one
	}
	p := &preset.Preset{Name: name, Plates: []preset.Plate{{SlotID: slotID, Components: []preset.Component{c}}}}
	require.NoError(e.t, sqlite.NewPresetRepo(e.db).Create(context.Background(), p))
	return p.ID
}

func applyPresetJSON(id int64, date string) string {
	return fmt.Sprintf(`{"preset_id":%d,"target_date":%q,"on_conflict":"overwrite"}`, id, date)
}

// secondCookDay gives a day a second cooking time by hand (a routine over a
// meal that did not cook), then lowers the household's limit to one cooking
// time a day: the day's break is open. It returns the day.
func (e *planToolEnv) secondCookDay() string {
	e.t.Helper()
	date, slotID := e.cookDay()
	res := e.mustExec("apply_preset", applyPresetJSON(e.routine("Second cook", slotID, e.unusedFood("main"), 0), date))
	require.Len(e.t, res["created_plate_ids"], 1)
	e.setCookLimit(1)
	return date
}

// A routine whose only meal lands on a taken cell changes nothing: the call
// records no change, so the chat shows no change line and the reply says the
// routine was not applied (lab C2: "The routine is applied." with nothing created).
func TestApplyPreset_AllSkippedIsNoChange(t *testing.T) {
	t.Parallel()
	e := newPlanToolEnv(t)
	date, slotID := e.cookDay()
	id := e.routine("Fresh lunch", slotID, e.unusedFood("main"), 0)
	ctx, _ := e.chat()
	before, dump := e.dbCounts(), e.planDump()

	out, _, ch, err := e.ts.Execute(ctx, "apply_preset", json.RawMessage(fmt.Sprintf(`{"preset_id":%d,"target_date":%q}`, id, date)))
	require.NoError(t, err)
	var res map[string]any
	require.NoError(t, json.Unmarshal(out, &res))

	assert.Empty(t, res["created_plate_ids"])
	assert.Empty(t, res["replaced"])
	assert.Len(t, res["skipped_occupied"], 1)
	assert.Nil(t, ch, "nothing created or replaced is no change")
	assert.Equal(t, before, e.dbCounts())
	assert.Equal(t, dump, e.planDump(), "the plan is as it was")
}

// A routine that would open a hard break is refused in the shape of a refused
// apply_changes call, and nothing of it is saved.
func TestApplyPreset_RefusedWhenItOpensTooManyCookingTimes(t *testing.T) {
	t.Parallel()
	e := newPlanToolEnv(t)
	e.setCookLimit(1)
	date, slotID := e.cookDay()
	id := e.routine("Fresh curry", slotID, e.unusedFood("main"), 0)
	ctx, _ := e.chat()
	before, dump := e.dbCounts(), e.planDump()

	out, _, ch, err := e.ts.Execute(ctx, "apply_preset", json.RawMessage(applyPresetJSON(id, date)))
	require.NoError(t, err)
	var res map[string]any
	require.NoError(t, json.Unmarshal(out, &res))

	assert.Equal(t, false, res["saved"])
	assert.Equal(t, "Nothing changed: refused, the plan is unchanged.", res["status"])
	assert.Empty(t, res["applied"])
	why, _ := res["refused"].(string)
	assert.Contains(t, why, "it would create a problem on "+mustDay(t, date).Format("Mon 2 Jan")+": cooking times per day (2 cooking times, at most 1")
	skipped := res["skipped"].([]any)
	require.Len(t, skipped, 1)
	part := skipped[0].(map[string]any)
	day := mustDay(t, date).Format("Mon 2 Jan")
	assert.Equal(t, `applying the routine "Fresh curry" on `+day, part["what"])
	assert.Equal(t, why, part["why"])
	assert.Contains(t, part["en"], `Left out: applying the routine "Fresh curry" on `+day+" (it would create a problem on "+day)
	assert.Contains(t, part["de"], "Weggelassen: die Routine „Fresh curry“ am ")
	assert.Contains(t, part["de"], "mehr getrennte Kochzeiten an einem Tag als erlaubt (2 Kochzeiten, höchstens 1")
	assert.Contains(t, res["next"], "nothing was saved")
	assert.NotContains(t, res, "offers", "a routine is one change: there is no checked alternative to offer")
	assert.NotContains(t, res, "created_plate_ids")

	assert.Nil(t, ch, "a refused routine is no change")
	assert.Equal(t, before, e.dbCounts())
	assert.Equal(t, dump, e.planDump(), "the plan is as it was")
}

func mustDay(t *testing.T, s string) time.Time {
	t.Helper()
	d, err := time.Parse(time.DateOnly, s)
	require.NoError(t, err)
	return d
}

// The same routine is applied as before where the household allows the
// second cooking time.
func TestApplyPreset_AppliedWhenItBreaksNothing(t *testing.T) {
	t.Parallel()
	e := newPlanToolEnv(t)
	date, slotID := e.cookDay()
	food := e.unusedFood("main")
	id := e.routine("Fresh curry", slotID, food, 0)
	ctx, _ := e.chat()

	out, _, ch, err := e.ts.Execute(ctx, "apply_preset", json.RawMessage(applyPresetJSON(id, date)))
	require.NoError(t, err)
	var res map[string]any
	require.NoError(t, json.Unmarshal(out, &res))

	assert.NotContains(t, res, "saved", "the result of an applied routine is as it was")
	assert.NotContains(t, res, "refused")
	assert.Len(t, res["created_plate_ids"], 1)
	assert.Contains(t, res, "after")
	require.NotNil(t, ch, "an applied routine is a change the user can undo")
	got := e.plateAtCell(date, slotID)
	require.NotNil(t, got)
	assert.Equal(t, food, got.Components[0].FoodID)
}

// A break the user keeps does not block the assistant: a routine that leaves
// the day's two cooking times as they are is applied. One that adds a third
// is worse than what the user kept, and refused.
func TestApplyPreset_KeptBreakLeftAsItIsDoesNotBlock(t *testing.T) {
	t.Parallel()
	e := newPlanToolEnv(t)
	date := e.secondCookDay()
	e.keep(date, planning.CodeTooManyCookOccasions)
	var third int64
	for _, p := range e.week() {
		cooksHere := false
		for _, c := range p.Components {
			if c.CookSessionID != nil {
				v := e.session(*c.CookSessionID)
				cooksHere = cooksHere || (v.CookDate.Equal(p.Date) && v.CookSlotID == p.SlotID)
			}
		}
		if p.DateString() == date && !cooksHere {
			third = p.SlotID
		}
	}
	require.NotZero(t, third, "the day has a meal that does not cook")
	var beans int64
	require.NoError(t, e.db.QueryRow(`SELECT id FROM foods WHERE name = 'Kichererbsen'`).Scan(&beans))

	res := e.mustExec("apply_preset", applyPresetJSON(e.routine("Beans", third, beans, 150), date))
	assert.NotContains(t, res, "refused", "the kept break is as it was: %v", res["refused"])
	assert.Len(t, res["created_plate_ids"], 1)

	before := e.dbCounts()
	res = e.mustExec("apply_preset", applyPresetJSON(e.routine("Third cook", third, e.unusedFood("main"), 0), date))
	assert.Equal(t, false, res["saved"])
	assert.Contains(t, res["refused"], "3 cooking times, at most 1")
	assert.Equal(t, before, e.dbCounts())
}
