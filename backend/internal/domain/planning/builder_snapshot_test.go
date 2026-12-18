package planning_test

import (
	"context"
	"database/sql"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/domain/food"
	"github.com/jaltszeimer/plantry/backend/internal/domain/planning"
	"github.com/jaltszeimer/plantry/backend/internal/domain/window"
	"github.com/jaltszeimer/plantry/backend/internal/testhelper"
	"github.com/jaltszeimer/plantry/backend/internal/testhelper/testsvc"
)

// afterRecipes calls then once, right after the recipes are listed.
type afterRecipes struct {
	planning.Foods
	then func()
}

func (f *afterRecipes) List(ctx context.Context, q food.ListQuery) (*food.ListResult, error) {
	res, err := f.Foods.List(ctx, q)
	if then := f.then; then != nil && q.Kind == food.KindComposed {
		f.then = nil
		then()
	}
	return res, err
}

// A recipe deleted while the plan is read must not fail the read: the
// assistant refused a swap with "food 52 not found during nutrition resolve"
// because another request deleted a recipe between two queries.
func TestBuild_ReadsOneSnapshotWhileARecipeIsDeleted(t *testing.T) {
	e := newSvcEnv(t)
	var path string
	require.NoError(t, e.db.QueryRow(`SELECT file FROM pragma_database_list WHERE name = 'main'`).Scan(&path))
	other, err := sql.Open("sqlite", testhelper.DSN(path))
	require.NoError(t, err)
	defer func() { _ = other.Close() }()

	var id int64
	require.NoError(t, e.db.QueryRow(`INSERT INTO foods (name, kind, role, reference_portions) VALUES ('Gone soon', 'composed', 'main', 1) RETURNING id`).Scan(&id))
	_, avail := testsvc.Plan(e.db)
	deps := testsvc.BuilderDeps(e.db, avail)
	deps.Foods = &afterRecipes{Foods: deps.Foods, then: func() {
		_, err := other.Exec(`DELETE FROM foods WHERE id = ?`, id)
		require.NoError(t, err)
	}}
	b := planning.NewBuilder(deps)
	w := window.Window{Start: day(sat), End: day(fri)}
	build := func() (planning.State, error) {
		return b.Build(context.Background(), w, day(svcToday), w.Start, w.End)
	}

	st, err := build()
	require.NoError(t, err)
	assert.Contains(t, st.Foods, id, "the state is the plan as it was when the read began")

	st, err = build()
	require.NoError(t, err)
	assert.NotContains(t, st.Foods, id, "the next read sees the delete")
}
