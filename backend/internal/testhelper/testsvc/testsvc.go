// Package testsvc wires the real plan services over a test database, the way
// cmd/plantry/main.go does, so tests outside the sqlite adapter can drive the
// plate write path without repeating its dependency list.
package testsvc

import (
	"context"
	"database/sql"
	"time"

	"github.com/jaltszeimer/plantry/backend/internal/adapters/crypto"
	"github.com/jaltszeimer/plantry/backend/internal/adapters/sqlite"
	"github.com/jaltszeimer/plantry/backend/internal/domain/agent"
	"github.com/jaltszeimer/plantry/backend/internal/domain/airun"
	"github.com/jaltszeimer/plantry/backend/internal/domain/availability"
	"github.com/jaltszeimer/plantry/backend/internal/domain/feedback"
	"github.com/jaltszeimer/plantry/backend/internal/domain/food"
	"github.com/jaltszeimer/plantry/backend/internal/domain/foodrule"
	"github.com/jaltszeimer/plantry/backend/internal/domain/kitchen"
	"github.com/jaltszeimer/plantry/backend/internal/domain/planaccept"
	"github.com/jaltszeimer/plantry/backend/internal/domain/planning"
	"github.com/jaltszeimer/plantry/backend/internal/domain/planview"
	"github.com/jaltszeimer/plantry/backend/internal/domain/plate"
	"github.com/jaltszeimer/plantry/backend/internal/domain/profile"
	"github.com/jaltszeimer/plantry/backend/internal/domain/settings"
	"github.com/jaltszeimer/plantry/backend/internal/domain/shopping"
	"github.com/jaltszeimer/plantry/backend/internal/domain/slot"
	"github.com/jaltszeimer/plantry/backend/internal/domain/window"
)

// Plan returns the plate and availability services over db, wired to each
// other and to one unit of work.
func Plan(db *sql.DB) (*plate.Service, *availability.Service) {
	return PlanWithEvents(db, sqlite.NewPlateEventRepo(db))
}

// PlanWithEvents is Plan with the plate service writing its audit trail to
// events.
func PlanWithEvents(db *sql.DB, events plate.EventLog) (*plate.Service, *availability.Service) {
	return PlanAt(db, events, nil)
}

// PlanAt is PlanWithEvents with the plate service's clock (nil: time.Now),
// for tests whose plates lie before the real today (the R1 re-anchor never
// moves a cook into the past).
func PlanAt(db *sql.DB, events plate.EventLog, now func() time.Time) (*plate.Service, *availability.Service) {
	if events == nil {
		events = sqlite.NewPlateEventRepo(db)
	}
	tx := sqlite.NewTxRunner(db)
	avail := availability.NewService(sqlite.NewAvailabilityRepo(db), tx, sqlite.NewPresetRepo(db))
	plates := plate.NewService(plate.Deps{
		Plates:        sqlite.NewPlateRepo(db),
		Sessions:      sqlite.NewCookSessionRepo(db),
		Slots:         sqlite.NewSlotRepo(db),
		Foods:         sqlite.NewFoodRepo(db),
		Cells:         avail,
		EffectiveRole: shopping.RoleOf,
		Profile:       profile.NewService(sqlite.NewProfileRepo(db)),
		Settings:      Settings(db),
		Events:        events,
		Tx:            tx,
		Now:           now,
	})
	avail.WithPlates(plates)
	return plates, avail
}

// Changes returns the agent's change undo service over plates and avail
// (Plan's), wired like main.go.
func Changes(db *sql.DB, plates *plate.Service, avail *availability.Service) *agent.Changes {
	return agent.NewChanges(sqlite.NewAIChangeRepo(db), plates, avail, sqlite.NewPlanLightRepo(db), sqlite.NewTxRunner(db), time.Now).WithCellNames(sqlite.NewFoodRepo(db), slot.NewService(sqlite.NewSlotRepo(db)))
}

// Plates returns the plate service of Plan.
func Plates(db *sql.DB) *plate.Service {
	p, _ := Plan(db)
	return p
}

// PlanView returns the read-model service over db, wired like main.go.
func PlanView(db *sql.DB) *planview.Service {
	_, avail := Plan(db)
	foods := sqlite.NewFoodRepo(db)
	return planview.NewService(planview.Deps{
		Plates:       sqlite.NewPlateRepo(db),
		Sessions:     sqlite.NewCookSessionRepo(db),
		Foods:        foods,
		Nutrition:    food.NewNutritionResolver(foods),
		Availability: avail,
		Slots:        sqlite.NewSlotRepo(db),
		Settings:     Settings(db),
		Profile:      profile.NewService(sqlite.NewProfileRepo(db)),
		Recipes:      foods,
		Diets:        food.NewService(foods),
		Light:        sqlite.NewPlanLightRepo(db),
		Accepted:     sqlite.NewPlanAcceptRepo(db),
		Notes:        sqlite.NewAIRunRepo(db),
		Never:        NeverFoods(db),
		FoodRules:    FoodRules(db).List,
		Tx:           sqlite.NewTxRunner(db),
	})
}

// PlanAccept returns the service that accepts breaks of a rule over db,
// wired like main.go.
func PlanAccept(db *sql.DB) *planaccept.Service {
	return planaccept.NewService(sqlite.NewPlanAcceptRepo(db), PlanView(db), sqlite.NewTxRunner(db))
}

// Feedback returns the plate-feedback service over db, wired like main.go.
func Feedback(db *sql.DB) *feedback.Service {
	return feedback.NewService(sqlite.NewTxRunner(db), sqlite.NewFeedbackRepo(db),
		sqlite.NewPlateRepo(db))
}

// Settings returns a settings service over db without env overrides.
func Settings(db *sql.DB) *settings.Service {
	return settings.NewService(sqlite.NewAppSettingsRepo(db), settings.NewEnvSnapshot(nil), crypto.NilCipher{})
}

// PlanningDeps returns the generation service's dependencies over db, wired
// like main.go with the heuristic chooser. The caller adds RunLog, Runs and,
// for synchronous runs, Go.
func PlanningDeps(db *sql.DB) planning.Deps {
	plates, avail := Plan(db)
	foods := sqlite.NewFoodRepo(db)
	set := Settings(db)
	return planning.Deps{
		Builder: planning.NewBuilder(BuilderDeps(db, avail)),
		Light:   sqlite.NewPlanLightRepo(db), Accepted: sqlite.NewPlanAcceptRepo(db).List, Settle: PlanAccept(db).Prune,
		Plates: plates, PlateRows: sqlite.NewPlateRepo(db), Sessions: sqlite.NewCookSessionRepo(db), Cells: avail, Overrides: avail, FoodRows: foods, Settings: set,
		Tx: sqlite.NewTxRunner(db), Progress: planning.NewProgress(),
		Choosers: map[airun.Chooser]planning.Chooser{airun.ChooserHeuristic: planning.Heuristic{}},
	}
}

// BuilderDeps returns the planning state builder's dependencies over db and
// avail (Plan's), wired like main.go except the taste profile (nil: no
// taste scores; tests that need one set Taste).
func BuilderDeps(db *sql.DB, avail *availability.Service) planning.BuilderDeps {
	foods := sqlite.NewFoodRepo(db)
	return planning.BuilderDeps{
		Tx:    sqlite.NewTxRunner(db),
		Foods: food.NewService(foods), FoodRows: foods, Nutrition: food.NewNutritionResolver(foods),
		Cells: avail, Plates: sqlite.NewPlateRepo(db), Sessions: sqlite.NewCookSessionRepo(db),
		Presets: sqlite.NewPresetRepo(db), Slots: sqlite.NewSlotRepo(db), Settings: Settings(db),
		Profile: profile.NewService(sqlite.NewProfileRepo(db)), Corrections: sqlite.NewPlateEventRepo(db),
		Light: sqlite.NewPlanLightRepo(db), Attributes: sqlite.NewFoodAttributeRepo(db), Version: sqlite.NewDataVersion(db), Never: NeverFoods(db),
		FoodRules: FoodRules(db).List,
	}
}

// FoodRules returns the food rule service over db, wired like main.go.
func FoodRules(db *sql.DB) *foodrule.Service {
	return foodrule.NewService(sqlite.NewFoodRuleRepo(db), sqlite.NewSlotRepo(db), sqlite.NewTxRunner(db))
}

// NeverFoods reads the ids of the household's never items, like main.go.
func NeverFoods(db *sql.DB) func(ctx context.Context) (map[int64]bool, error) {
	svc := kitchen.NewService(sqlite.NewKitchenRepo(db))
	return func(ctx context.Context) (map[int64]bool, error) {
		items, err := svc.NeverItems(ctx)
		if err != nil {
			return nil, err
		}
		out := make(map[int64]bool, len(items))
		for _, f := range items {
			out[f.ID] = true
		}
		return out, nil
	}
}

// PlanState reads the planning state of a window like the agent's
// Services.State in main.go.
func PlanState(db *sql.DB) func(ctx context.Context, w window.Window, today time.Time) (planning.State, error) {
	b := PlanningDeps(db).Builder
	return func(ctx context.Context, w window.Window, today time.Time) (planning.State, error) {
		return b.Build(ctx, w, today, w.Start, w.End)
	}
}
