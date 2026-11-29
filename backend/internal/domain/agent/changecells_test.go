package agent_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/domain"
	"github.com/jaltszeimer/plantry/backend/internal/domain/agent"
	"github.com/jaltszeimer/plantry/backend/internal/domain/llm"
	"github.com/jaltszeimer/plantry/backend/internal/domain/plate"
)

// Assistant traceability (PR C1): the cells a change touched, their undo
// groups and the per-group undo.

// applyOps runs one apply_changes call and returns its change.
func (e *planToolEnv) applyOps(ctx context.Context, ops string) *agent.Change {
	e.t.Helper()
	return e.change(ctx, "apply_changes", `{"ops":`+ops+`}`)
}

func cellByKey(t *testing.T, cells []llm.ChangeCell, key string) llm.ChangeCell {
	t.Helper()
	for _, c := range cells {
		if c.Key == key {
			return c
		}
	}
	t.Fatalf("no cell %s in %+v", key, cells)
	return llm.ChangeCell{}
}

// plateCells keeps the cells that held a plate before or after: the others
// are cook cells of a batch whose portions changed.
func plateCells(cells []llm.ChangeCell) []llm.ChangeCell {
	var out []llm.ChangeCell
	for _, c := range cells {
		if c.Before.Kind == llm.CellKindPlate || c.After.Kind == llm.CellKindPlate {
			out = append(out, c)
		}
	}
	return out
}

func names(s llm.ChangeCellState) []string {
	out := make([]string, len(s.Foods))
	for i, f := range s.Foods {
		out[i] = f.Name
	}
	return out
}

func key(p plate.Plate) string { return fmt.Sprintf("%s|%d", p.DateString(), p.SlotID) }

// listed returns the conversation's changes as the conversation GET shows them.
func (e *planToolEnv) listed(conv int64) []agent.Change {
	e.t.Helper()
	list, err := e.changes.List(context.Background(), conv)
	require.NoError(e.t, err)
	return list
}

func TestChangeCells_SwapIsOneGroup(t *testing.T) {
	t.Parallel()
	e := newPlanToolEnv(t)
	ctx, conv := e.chat()
	a, b := e.twoDinners()

	ch := e.applyOps(ctx, fmt.Sprintf(`[{"op":"move","plate_id":%d,"to":%s,"occupant":"swap"}]`, a.ID, cellJSON(b.DateString(), b.SlotID)))
	require.Len(t, plateCells(ch.CellViews), 2)
	ca, cb := cellByKey(t, ch.CellViews, key(a)), cellByKey(t, ch.CellViews, key(b))
	assert.Equal(t, ca.Group, cb.Group, "a swap is one undo group")
	assert.Equal(t, llm.CellKindPlate, ca.Before.Kind)
	assert.Equal(t, names(ca.Before), names(cb.After), "b's meal now sits on a's cell")
	assert.Equal(t, names(cb.Before), names(ca.After))
	assert.Equal(t, key(b), ca.After.From)
	assert.Equal(t, key(a), cb.After.From)
	assert.Equal(t, "dinner", ca.SlotKey)
	assert.Equal(t, llm.CellStateApplied, ca.State)
	assert.Equal(t, ca, cellByKey(t, ch.Payload().Cells, key(a)))

	got := e.listed(conv)
	require.Len(t, got, 1)
	assert.Equal(t, ch.CellViews, got[0].CellViews, "the conversation read derives what the stream sent")
}

func TestChangeCells_MoveOntoEmpty(t *testing.T) {
	t.Parallel()
	e := newPlanToolEnv(t)
	ctx, _ := e.chat()
	p, _ := e.twoDinners()
	lunch := e.slotID("lunch")
	if q := e.plateAtCell(p.DateString(), lunch); q != nil {
		_, err := e.plates.Delete(context.Background(), q.ID)
		require.NoError(t, err)
	}
	ch := e.applyOps(ctx, fmt.Sprintf(`[{"op":"move","plate_id":%d,"to":%s}]`, p.ID, cellJSON(p.DateString(), lunch)))
	require.Len(t, plateCells(ch.CellViews), 2)
	target := cellByKey(t, ch.CellViews, fmt.Sprintf("%s|%d", p.DateString(), lunch))
	source := cellByKey(t, ch.CellViews, key(p))
	assert.Equal(t, llm.CellKindEmpty, target.Before.Kind)
	assert.Equal(t, llm.CellKindPlate, target.After.Kind)
	assert.Equal(t, key(p), target.After.From)
	assert.Equal(t, llm.CellKindPlate, source.Before.Kind)
	assert.Equal(t, llm.CellKindEmpty, source.After.Kind)
	assert.Equal(t, target.Group, source.Group)
}

func TestChangeCells_AddSide(t *testing.T) {
	t.Parallel()
	e := newPlanToolEnv(t)
	ctx, _ := e.chat()
	p, _ := e.twoDinners()
	ch := e.applyOps(ctx, fmt.Sprintf(`[{"op":"add","plate_id":%d,"food_id":%d,"portions":1,"position":"side"}]`, p.ID, e.sides[0]))
	require.Len(t, plateCells(ch.CellViews), 1)
	c := plateCells(ch.CellViews)[0]
	assert.Len(t, c.After.Foods, len(c.Before.Foods)+1)
	assert.Equal(t, "side", c.After.Foods[len(c.After.Foods)-1].Role)
	assert.NotNil(t, c.After.Eaters)
}

func TestChangeCells_BatchPortions(t *testing.T) {
	t.Parallel()
	e := newPlanToolEnv(t)
	ctx, _ := e.chat()
	sid := e.sessionNamed("Chili")
	before := e.session(sid)
	ch := e.changeOp(ctx, "set_session_portions", fmt.Sprintf(`{"session_id":%d,"portions":6,"frozen_portions":2}`, sid))
	require.NotEmpty(t, ch.CellViews)
	cook := cellByKey(t, ch.CellViews, fmt.Sprintf("%s|%d", before.CookDate.Format("2006-01-02"), before.CookSlotID))
	require.NotNil(t, cook.After.Portions)
	assert.InDelta(t, 6, *cook.After.Portions, 1e-9)
	assert.InDelta(t, 2, *cook.After.Frozen, 1e-9)
	require.NotNil(t, cook.Before.Portions)
	assert.InDelta(t, before.Portions, *cook.Before.Portions, 1e-9)
	groups := map[int]bool{}
	for _, c := range ch.CellViews {
		groups[c.Group] = true
	}
	assert.Len(t, groups, 1, "the cook cell and the leftovers it feeds are written together")
}

func TestChangeCells_AvailabilityNoPlate(t *testing.T) {
	t.Parallel()
	e := newPlanToolEnv(t)
	ctx, _ := e.chat()
	p, _ := e.mainSession()
	ch := e.changeOp(ctx, "set_availability", fmt.Sprintf(`{"date":%q,"slot_id":%d,"mode":"none"}`, p.DateString(), p.SlotID))
	c := cellByKey(t, ch.CellViews, fmt.Sprintf("%s|%d", p.DateString(), p.SlotID))
	assert.Equal(t, llm.CellKindPlate, c.Before.Kind, "the removed draft plate")
	assert.Equal(t, llm.CellKindNoPlate, c.After.Kind)
}

func TestChangeCells_LightOnlyHasNone(t *testing.T) {
	t.Parallel()
	e := newPlanToolEnv(t)
	ctx, conv := e.chat()
	p, _ := e.freshMain()
	ch := e.change(ctx, "apply_changes", fmt.Sprintf(`{"light":[{"date":%q,"scope":"day"}],"ops":[]}`, p.DateString()))
	require.NotNil(t, ch.Light)
	assert.Empty(t, ch.CellViews)
	assert.Equal(t, []llm.ChangeCell{}, ch.Payload().Cells, "[] on the wire")
	assert.Empty(t, e.listed(conv)[0].CellViews)
}

// twoGroups runs one change that sets the eaters of two dinners: two cells,
// two groups.
func (e *planToolEnv) twoGroups() (ctx context.Context, conv int64, ch *agent.Change, a, b plate.Plate) {
	e.t.Helper()
	ctx, conv = e.chat()
	a, b = e.twoDinners()
	ch = e.applyOps(ctx, fmt.Sprintf(`[{"op":"set_eaters","plate_id":%d,"eaters":%v},{"op":"set_eaters","plate_id":%d,"eaters":%v}]`, a.ID, a.Eaters+1, b.ID, b.Eaters+1))
	cells := plateCells(ch.CellViews)
	require.Len(e.t, cells, 2)
	require.NotEqual(e.t, cells[0].Group, cells[1].Group)
	return ctx, conv, ch, a, b
}

func (e *planToolEnv) eaters(id int64) float64 {
	e.t.Helper()
	p, err := e.plates.Get(context.Background(), id)
	require.NoError(e.t, err)
	return p.Eaters
}

func stateOf(t *testing.T, cells []llm.ChangeCell, k string) string {
	t.Helper()
	return cellByKey(t, cells, k).State
}

func TestUndoGroups_OneGroupLeavesTheOther(t *testing.T) {
	t.Parallel()
	e := newPlanToolEnv(t)
	_, conv, ch, a, b := e.twoGroups()

	rows, keys, err := e.changes.UndoGroups(context.Background(), ch.ID, []string{key(a)})
	require.NoError(t, err)
	assert.Contains(t, keys, key(a))
	assert.Equal(t, []int64{a.ID}, rows.PlateIDs)
	assert.InDelta(t, a.Eaters, e.eaters(a.ID), 1e-9)
	assert.InDelta(t, b.Eaters+1, e.eaters(b.ID), 1e-9, "b stays")

	got := e.listed(conv)[0]
	assert.Nil(t, got.UndoneAt, "one group is left")
	assert.Equal(t, llm.CellStateUndone, stateOf(t, got.CellViews, key(a)))
	assert.Equal(t, llm.CellStateApplied, stateOf(t, got.CellViews, key(b)))

	_, _, err = e.changes.UndoGroups(context.Background(), ch.ID, []string{key(a)})
	require.ErrorIs(t, err, domain.ErrAIChangeUndone, "a group twice")
	_, _, err = e.changes.UndoGroups(context.Background(), ch.ID, []string{"2026-01-01|9"})
	require.ErrorIs(t, err, domain.ErrAIChangeCell)

	// The last group marks the change undone.
	_, _, err = e.changes.UndoGroups(context.Background(), ch.ID, []string{key(b)})
	require.NoError(t, err)
	got = e.listed(conv)[0]
	assert.NotNil(t, got.UndoneAt)
	assert.Equal(t, llm.CellStateUndone, stateOf(t, got.CellViews, key(b)))
	_, err = e.changes.Undo(context.Background(), ch.ID)
	require.ErrorIs(t, err, domain.ErrAIChangeUndone)
}

func TestUndoGroups_StaleGroupOnly(t *testing.T) {
	t.Parallel()
	e := newPlanToolEnv(t)
	_, conv, ch, a, b := e.twoGroups()
	eaters := b.Eaters + 3
	_, err := e.plates.Update(context.Background(), b.ID, plate.PlatePatch{Eaters: &eaters})
	require.NoError(t, err)

	got := e.listed(conv)[0]
	assert.Equal(t, llm.CellStateStale, stateOf(t, got.CellViews, key(b)))
	assert.Equal(t, llm.CellStateApplied, stateOf(t, got.CellViews, key(a)))
	_, _, err = e.changes.UndoGroups(context.Background(), ch.ID, []string{key(b)})
	require.ErrorIs(t, err, domain.ErrAIChangeStale)
	assert.InDelta(t, eaters, e.eaters(b.ID), 1e-9, "nothing written")
	_, _, err = e.changes.UndoGroups(context.Background(), ch.ID, []string{key(a)})
	require.NoError(t, err, "the other group is still undoable")
}

func TestUndoGroups_ConfirmedGroup(t *testing.T) {
	t.Parallel()
	e := newPlanToolEnv(t)
	_, conv, ch, a, b := e.twoGroups()
	_, err := e.plates.Confirm(context.Background(), plate.RowSet{PlateIDs: []int64{b.ID}})
	require.NoError(t, err)

	got := e.listed(conv)[0]
	assert.Equal(t, llm.CellStateConfirmed, stateOf(t, got.CellViews, key(b)))
	require.NotNil(t, got.UndoBlocked, "a confirmed row blocks the whole-change undo")
	_, _, err = e.changes.UndoGroups(context.Background(), ch.ID, []string{key(b)})
	require.ErrorIs(t, err, domain.ErrAIChangeConfirmed)
	_, _, err = e.changes.UndoGroups(context.Background(), ch.ID, []string{key(a)})
	require.NoError(t, err)
	got = e.listed(conv)[0]
	require.NotNil(t, got.UndoBlocked, "what is left is confirmed")
}

func TestUndoGroups_WholeAfterPartialRevertsTheRest(t *testing.T) {
	t.Parallel()
	e := newPlanToolEnv(t)
	_, conv, ch, a, b := e.twoGroups()
	_, _, err := e.changes.UndoGroups(context.Background(), ch.ID, []string{key(a)})
	require.NoError(t, err)
	// The user edits a again: the whole undo must not touch it.
	eaters := a.Eaters + 5
	_, err = e.plates.Update(context.Background(), a.ID, plate.PlatePatch{Eaters: &eaters})
	require.NoError(t, err)

	rows, keys, err := e.changes.UndoGroups(context.Background(), ch.ID, nil)
	require.NoError(t, err)
	assert.Contains(t, keys, key(b))
	assert.NotContains(t, keys, key(a))
	assert.Equal(t, []int64{b.ID}, rows.PlateIDs)
	assert.InDelta(t, b.Eaters, e.eaters(b.ID), 1e-9)
	assert.InDelta(t, eaters, e.eaters(a.ID), 1e-9)
	assert.NotNil(t, e.listed(conv)[0].UndoneAt)
}

func TestUndoGroups_ChainToleratesUndoneGroupOfNewerChange(t *testing.T) {
	t.Parallel()
	e := newPlanToolEnv(t)
	ctx, _, first, a, b := e.twoGroups()
	second := e.applyOps(ctx, fmt.Sprintf(`[{"op":"set_eaters","plate_id":%d,"eaters":%v},{"op":"set_eaters","plate_id":%d,"eaters":%v}]`, a.ID, a.Eaters+2, b.ID, b.Eaters+2))
	require.Len(t, plateCells(second.CellViews), 2)

	_, _, err := e.changes.UndoGroups(context.Background(), second.ID, []string{key(a)})
	require.NoError(t, err)
	_, _, err = e.changes.UndoGroups(context.Background(), first.ID, []string{key(b)})
	require.ErrorIs(t, err, domain.ErrAIChangeStale, "the newer change still holds b")
	_, _, err = e.changes.UndoGroups(context.Background(), first.ID, []string{key(a)})
	require.NoError(t, err, "the newer change's a was undone")
	assert.InDelta(t, a.Eaters, e.eaters(a.ID), 1e-9)
}
