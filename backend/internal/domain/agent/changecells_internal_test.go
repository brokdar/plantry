package agent

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/domain/food"
	"github.com/jaltszeimer/plantry/backend/internal/domain/llm"
	"github.com/jaltszeimer/plantry/backend/internal/domain/plate"
)

func TestCellSide(t *testing.T) {
	t.Parallel()
	foods := map[int64]*food.Food{
		1: {ID: 1, Name: "Chili", Kind: food.KindComposed},
		2: {ID: 2, Name: "Green salad", Kind: food.KindComposed, Role: ptrRole(food.RoleSideVeg)},
	}
	const k = "2026-11-24|3"
	cases := []struct {
		name      string
		plan      cellPlan
		wantKind  string
		wantFoods []llm.ChangeCellFood
	}{
		{
			name:      "a snapshot without positions derives them",
			plan:      cellPlan{afterPlate: map[string]*plate.SnapshotPlate{k: {Components: []plate.SnapshotComponent{{FoodID: 1}, {FoodID: 2}}}}},
			wantKind:  llm.CellKindPlate,
			wantFoods: []llm.ChangeCellFood{{Name: "Chili", Role: "main"}, {Name: "Green salad", Role: "side"}},
		},
		{
			name:      "a stored position wins",
			plan:      cellPlan{afterPlate: map[string]*plate.SnapshotPlate{k: {Components: []plate.SnapshotComponent{{FoodID: 2, Position: plate.PositionExtra}}}}},
			wantKind:  llm.CellKindPlate,
			wantFoods: []llm.ChangeCellFood{{Name: "Green salad", Role: "extra"}},
		},
		{
			name:      "a cook-only cell shows the batch",
			plan:      cellPlan{afterSession: map[string]*plate.SnapshotSession{k: {FoodID: 1, Portions: 1}}},
			wantKind:  llm.CellKindEmpty,
			wantFoods: []llm.ChangeCellFood{{Name: "Chili", Role: "batch"}},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := tc.plan.side(k, false, foods)
			assert.Equal(t, tc.wantKind, got.Kind)
			assert.Equal(t, tc.wantFoods, got.Foods)
			if tc.wantKind == llm.CellKindEmpty {
				require.NotNil(t, got.Portions)
			}
		})
	}
}

func ptrRole(r food.Role) *food.Role { return &r }
