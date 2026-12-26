package eval

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/domain/airun"
	"github.com/jaltszeimer/plantry/backend/internal/domain/plate"
	"github.com/jaltszeimer/plantry/backend/internal/testhelper/testsvc"
)

// BenchmarkHandEditCheck measures what the check of a hand edit adds to one
// edit on a realistic week: the heuristic's family_daily week (a database
// file on disk, the 30-recipe library). "edit" is a portion change through
// the plate service, "edit+check" the same with the board's issues read
// before and after it, as handlers.EditCheck does.
//
//	go test ./internal/eval -run '^$' -bench HandEditCheck -benchtime 200x
func BenchmarkHandEditCheck(b *testing.B) {
	ctx := context.Background()
	lib, err := LoadLibrary()
	require.NoError(b, err)
	scs, err := LoadScenarios("family_daily")
	require.NoError(b, err)
	sc := scs[0]
	d, err := newDBs("")
	require.NoError(b, err)
	b.Cleanup(func() { _ = d.close() })
	conn, err := d.open("editcheck")
	require.NoError(b, err)
	b.Cleanup(func() { _ = conn.Close() })
	e := newEnv(conn, Config{Chooser: airun.ChooserHeuristic})
	require.NoError(b, e.seed(ctx, sc, lib))
	for _, st := range sc.Steps {
		_, err := e.step(ctx, sc, st, airun.ChooserHeuristic)
		require.NoError(b, err)
	}
	view := testsvc.PlanView(conn)

	plates, err := e.plateRow.ListByDateRange(ctx, e.window.Start, e.window.End)
	require.NoError(b, err)
	var comp plate.PlateComponent
	var date time.Time
	for _, p := range plates {
		for _, c := range p.Components {
			if c.Portions != nil && comp.ID == 0 {
				comp, date = c, p.Date
			}
		}
	}
	require.NotZero(b, comp.ID, "the week has a recipe on a plate")
	b.Logf("week: %d plates", len(plates))

	edit := func(i int) {
		portions := *comp.Portions + 0.25*float64(i%2)
		_, err := e.plates.UpdateComponentQuantity(ctx, comp.ID, plate.PlateComponent{Portions: &portions})
		require.NoError(b, err)
	}
	check := func() {
		_, err := view.WindowIssues(ctx, []time.Time{date}, sc.Today.Time)
		require.NoError(b, err)
	}
	b.Run("edit", func(b *testing.B) {
		for i := range b.N {
			edit(i)
		}
	})
	b.Run("edit+check", func(b *testing.B) {
		for i := range b.N {
			check()
			edit(i)
			check()
		}
	})
}
