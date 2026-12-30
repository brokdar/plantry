package planning_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/domain"
	"github.com/jaltszeimer/plantry/backend/internal/domain/actor"
	"github.com/jaltszeimer/plantry/backend/internal/domain/airun"
	"github.com/jaltszeimer/plantry/backend/internal/domain/planning"
	"github.com/jaltszeimer/plantry/backend/internal/domain/plate"
	"github.com/jaltszeimer/plantry/backend/internal/testhelper"
)

// lastMeal is a draft batch of main 6, cooked at dinner on cook with portions
// (frozen of them), whose only planned meal is the dinner of the day after.
func lastMeal(t *testing.T, e *svcEnv, cook string, portions, frozen float64) (left plate.Plate, batch *plate.SessionView) {
	t.Helper()
	res, err := e.plates.Apply(actor.With(e.ctx, actor.Generator, 0), plate.PlanSnapshot{
		Sessions: []plate.SnapshotSession{{Ref: "s1", FoodID: e.mains[5], CookDate: cook, CookSlotID: e.dinner, Portions: portions, FrozenPortions: frozen}},
		Plates: []plate.SnapshotPlate{{Date: day(cook).AddDate(0, 0, 1).Format(time.DateOnly), SlotID: e.dinner, Eaters: 1, Components: []plate.SnapshotComponent{
			{FoodID: e.mains[5], Portions: f64(1), Session: &plate.SessionLink{Ref: "s1"}},
		}}},
	}, plate.ApplyOptions{OnConflict: plate.ConflictFail})
	require.NoError(t, err)
	p, err := e.plates.Get(e.ctx, res.PlateIDs[0])
	require.NoError(t, err)
	require.Equal(t, plate.StateDraft, p.State)
	batch, err = e.plates.Session(e.ctx, *p.Components[0].CookSessionID)
	require.NoError(t, err)
	return *p, batch
}

// Replacing the only meal left on a batch cooked elsewhere gives a different
// dish: the planner does not see the batch. One that is not cooked yet goes
// with the meal; one cooked before today is in the fridge and stays.
func TestService_RegenerateTheLastMealOfABatch(t *testing.T) {
	testhelper.Slow(t, "builds eight weeks and replans a meal of each; one goroutine, nothing for -race to find")
	for name, tc := range map[string]struct {
		today, cook      string
		portions, frozen float64
		busy             bool // the meal's day has its one cooking time at lunch
		stays            bool
	}{
		"not cooked yet":                    {today: svcToday, cook: sat, portions: 1},
		"not cooked yet, no cooking time":   {today: svcToday, cook: sat, portions: 1, busy: true},
		"not cooked yet, frozen portions":   {today: svcToday, cook: sat, portions: 3, frozen: 1, busy: true},
		"cooks in the week before":          {today: svcToday, cook: svcToday, portions: 1, busy: true},
		"cooks today":                       {today: sat, cook: sat, portions: 1, busy: true},
		"cooked yesterday":                  {today: sun, cook: sat, portions: 1, stays: true},
		"cooked yesterday, no cooking time": {today: sun, cook: sat, portions: 1, busy: true, stays: true},
		"cooked yesterday, frozen portions": {today: sun, cook: sat, portions: 3, frozen: 1, busy: true, stays: true},
	} {
		t.Run(name, func(t *testing.T) {
			e := newSvcEnv(t)
			left, batch := lastMeal(t, e, tc.cook, tc.portions, tc.frozen)
			if tc.busy {
				e.userPlate(left.DateString(), e.lunch, e.mains[6])
			}
			before := e.window()

			req := e.req()
			req.Today, req.Scope = day(tc.today), planning.Scope{Kind: planning.ScopePlate, PlateID: left.ID}
			id, err := e.svc.Regenerate(e.ctx, req)
			require.NoError(t, err)

			end := finished(t, e, id)
			k := key(left.DateString(), e.dinner)
			after := e.window()
			assert.Equal(t, []string{k}, regenerated(before, after))
			require.NotEmpty(t, after[k].Components, "the meal is filled")
			assert.NotEqual(t, e.mains[5], after[k].Components[0].FoodID, "a different dish")
			got, err := e.plates.Session(e.ctx, batch.ID)
			if tc.stays {
				require.NoError(t, err, "a cooked batch is never deleted")
				assert.Equal(t, batch.CookSession, got.CookSession)
			} else {
				assert.ErrorIs(t, err, domain.ErrNotFound)
			}

			_, undo := endScope(t, end)
			require.NotNil(t, undo)
			_, err = e.plates.RevertRange(plate.WithToday(e.ctx, req.Today), undo.FirstEventID, undo.LastEventID)
			require.NoError(t, err)
			back := e.window()[k]
			assert.Equal(t, left.ID, back.ID, "Undo brings the meal back")
			require.Len(t, back.Components, 1)
			assert.Equal(t, batch.ID, *back.Components[0].CookSessionID)
			got, err = e.plates.Session(e.ctx, batch.ID)
			require.NoError(t, err, "and its batch")
			want := batch.CookSession
			if !tc.stays { // a deleted batch is made again, with a new time stamp
				want.CreatedAt, want.UpdatedAt = got.CreatedAt, got.UpdatedAt
			}
			assert.Equal(t, want, got.CookSession)
			assert.Equal(t, 1, got.Meals)
		})
	}
}

// Only the batch without another meal goes with a replaced plate; a side's
// batch that feeds another meal shrinks (D11).
func TestService_RegenerateTheLastMealKeepsASharedSideBatch(t *testing.T) {
	e := newSvcEnv(t)
	main := plate.SnapshotComponent{FoodID: e.mains[5], Portions: f64(1), Session: &plate.SessionLink{Ref: "main"}}
	side := plate.SnapshotComponent{FoodID: e.sides[0], Portions: f64(1), Session: &plate.SessionLink{Ref: "side"}, SortOrder: 1}
	res, err := e.plates.Apply(actor.With(e.ctx, actor.Generator, 0), plate.PlanSnapshot{
		Sessions: []plate.SnapshotSession{
			{Ref: "main", FoodID: e.mains[5], CookDate: sat, CookSlotID: e.dinner, Portions: 1},
			{Ref: "side", FoodID: e.sides[0], CookDate: sat, CookSlotID: e.dinner, Portions: 2},
		},
		Plates: []plate.SnapshotPlate{
			{Date: sun, SlotID: e.dinner, Eaters: 1, Components: []plate.SnapshotComponent{main, side}},
			{Date: mon, SlotID: e.dinner, Eaters: 1, Components: []plate.SnapshotComponent{side}},
		},
	}, plate.ApplyOptions{OnConflict: plate.ConflictFail})
	require.NoError(t, err)
	e.userPlate(sun, e.lunch, e.mains[6])
	before := e.window()
	left := before[key(sun, e.dinner)]
	require.Equal(t, res.PlateIDs[0], left.ID)

	finished(t, e, e.regenerate(planning.Scope{Kind: planning.ScopePlate, PlateID: left.ID}))

	assert.Equal(t, []string{key(sun, e.dinner)}, regenerated(before, e.window()))
	_, err = e.plates.Session(e.ctx, *left.Components[0].CookSessionID)
	assert.ErrorIs(t, err, domain.ErrNotFound)
	shared, err := e.plates.Session(e.ctx, *left.Components[1].CookSessionID)
	require.NoError(t, err)
	assert.InDelta(t, 1, shared.Portions, 1e-9)
}

// leftoverChooser adds a leftover of batch on Monday dinner while the run
// chooses, as the assistant does.
type leftoverChooser struct {
	e     *svcEnv
	batch int64
}

func (c leftoverChooser) Choose(ctx context.Context, in planning.ChooseInput) (planning.Proposal, error) {
	_, err := c.e.plates.AddLeftovers(actor.With(c.e.ctx, actor.Agent, 0), c.batch, []plate.CellKey{{Date: day(mon), SlotID: c.e.dinner}})
	require.NoError(c.e.t, err)
	return planning.Heuristic{}.Choose(ctx, in)
}

// A meal the batch gets while the run chooses is not deleted with the old one.
func TestService_RegenerateTheLastMealKeepsAMealAddedMeanwhile(t *testing.T) {
	for name, today := range map[string]string{"not cooked yet": svcToday, "cooked yesterday": sun} {
		t.Run(name, func(t *testing.T) {
			e := newSvcEnv(t)
			left, batch := lastMeal(t, e, sat, 1, 0)
			e.deps.Choosers = map[airun.Chooser]planning.Chooser{airun.ChooserHeuristic: leftoverChooser{e: e, batch: batch.ID}}
			e.svc = planning.NewService(e.deps)

			req := e.req()
			req.Today, req.Scope = day(today), planning.Scope{Kind: planning.ScopePlate, PlateID: left.ID}
			id, err := e.svc.Regenerate(e.ctx, req)
			require.NoError(t, err)

			finished(t, e, id)
			added, ok := e.window()[key(mon, e.dinner)]
			require.True(t, ok, "the new meal survives")
			got, err := e.plates.Session(e.ctx, batch.ID)
			require.NoError(t, err, "and its batch")
			require.Len(t, got.Links, 1)
			assert.Equal(t, added.ID, got.Links[0].PlateID)
		})
	}
}

// A recipe and its variants are one dish: the replaced meal does not come
// back as its own variant.
func TestService_RegenerateTheLastMealIsNoVariantOfIt(t *testing.T) {
	e := newSvcEnv(t)
	group := e.insert(`INSERT INTO variant_groups (name) VALUES ('Main 06')`)
	variants := e.mains[3:9]
	for _, id := range variants {
		e.exec(`UPDATE foods SET variant_group_id = ? WHERE id = ?`, group, id)
	}
	left, _ := lastMeal(t, e, sat, 1, 0)

	finished(t, e, e.regenerate(planning.Scope{Kind: planning.ScopePlate, PlateID: left.ID}))

	after := e.window()[key(sun, e.dinner)]
	require.NotEmpty(t, after.Components)
	assert.NotContains(t, variants, after.Components[0].FoodID)
}
