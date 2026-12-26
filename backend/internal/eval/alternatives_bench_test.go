package eval

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/domain/airun"
	"github.com/jaltszeimer/plantry/backend/internal/domain/planning"
	"github.com/jaltszeimer/plantry/backend/internal/domain/plate"
)

// BenchmarkAlternatives measures POST /api/plan/alternatives' work (the
// service call: the state build and every candidate evaluated) for "something
// else" on each lunch and dinner of a generated week: family_daily (a cook a
// day) and single_batch_cooker (one cooking time a day, most candidates break
// it). "clean" is the list an agent gets, "blocked" the board's, which also
// names the dishes a rule keeps out.
//
//	go test ./internal/eval -run '^$' -bench Alternatives -benchtime 20x
func BenchmarkAlternatives(b *testing.B) {
	ctx := context.Background()
	lib, err := LoadLibrary()
	require.NoError(b, err)
	for _, name := range []string{"family_daily", "single_batch_cooker"} {
		scs, err := LoadScenarios(name)
		require.NoError(b, err)
		sc := scs[0]
		d, err := newDBs("")
		require.NoError(b, err)
		b.Cleanup(func() { _ = d.close() })
		conn, err := d.open("altbench")
		require.NoError(b, err)
		b.Cleanup(func() { _ = conn.Close() })
		e := newEnv(conn, Config{Chooser: airun.ChooserHeuristic})
		require.NoError(b, e.seed(ctx, sc, lib))
		_, err = e.step(ctx, sc, sc.Steps[0], airun.ChooserHeuristic)
		require.NoError(b, err)
		st, err := e.builder.Build(ctx, e.window, sc.Today.Time, e.window.Start, e.window.End)
		require.NoError(b, err)
		var ids []int64
		for _, p := range st.Plates {
			for _, c := range p.Components {
				if c.Position == plate.PositionMain && e.mealSlot(p.SlotID) && st.Foods[c.FoodID].Composed() && !p.Date.Before(sc.Today.Time) {
					ids = append(ids, p.ID)
				}
			}
		}
		require.NotEmpty(b, ids)
		for _, blocked := range []bool{false, true} {
			mode := "clean"
			if blocked {
				mode = "blocked"
			}
			b.Run(name+"/"+mode, func(b *testing.B) {
				clean, listed, none := 0, 0, 0
				for range b.N {
					clean, listed, none = 0, 0, 0
					for _, id := range ids {
						res, err := e.svc.Alternatives(ctx, e.window.Start, sc.Today.Time, planning.AltRequest{PlateID: id, What: planning.AltMeal, Limit: 10, Pinned: true, Blocked: blocked})
						require.NoError(b, err)
						clean += len(res.Alternatives)
						listed += len(res.Blocked)
						if len(res.Alternatives) == 0 {
							none++
						}
					}
				}
				b.ReportMetric(float64(b.Elapsed().Microseconds())/float64(b.N)/float64(len(ids))/1000, "ms/call")
				b.Logf("%d meals: %d clean dishes, %d blocked dishes listed, %d meals without a clean dish", len(ids), clean, listed, none)
			})
		}
	}
}
