package planning

import (
	"context"
	"log/slog"
	"time"

	"github.com/jaltszeimer/plantry/backend/internal/domain/airun"
	"github.com/jaltszeimer/plantry/backend/internal/domain/availability"
	"github.com/jaltszeimer/plantry/backend/internal/domain/flavor"
	"github.com/jaltszeimer/plantry/backend/internal/domain/food"
	"github.com/jaltszeimer/plantry/backend/internal/domain/plate"
	"github.com/jaltszeimer/plantry/backend/internal/domain/preset"
	"github.com/jaltszeimer/plantry/backend/internal/domain/profile"
	"github.com/jaltszeimer/plantry/backend/internal/domain/settings"
	"github.com/jaltszeimer/plantry/backend/internal/domain/slot"
)

// Chooser proposes the plates and sessions of a target (spec §6.1 step 3):
// the LLM or the heuristic.
type Chooser interface {
	// On error the Proposal holds the last proposal made before it, if any.
	Choose(ctx context.Context, in ChooseInput) (Proposal, error)
}

// ChooseInput is what a chooser plans from. State is the plan without the
// target's draft rows and with the routine cells applied (D8): the chooser
// fills the target's empty plan cells.
type ChooseInput struct {
	State  State
	Target Target
	// EatersByDate (YYYY-MM-DD → eaters) overrides the household portions
	// of a day's plates (D16).
	EatersByDate map[string]float64
	// ExploreQuota is how many explore recipes the plan should include
	// (D17); 0 forces none.
	ExploreQuota int
	// Avoid are the recipes of the rows the target replaces: a regenerate
	// should not bring them back.
	Avoid []int64
	// AvoidBatches are recipes whose existing batches the target's plates
	// must not eat (a replaced leftover plate leaves its batch); the
	// heuristic honours it, the LLM sees the recipe in Avoid.
	AvoidBatches []int64
	// Exclude are foods the target's cells must not hold at all, fresh or
	// leftover: a replaced plate's composed foods (scope plate), so the
	// replacement is a different dish. The LLM already drops them with
	// Avoid; the heuristic never picks or eats them.
	Exclude []int64
	// Side is set for the side scope: swap one side, keep everything else.
	Side        *SideSwap
	Instruction string
	// MaxCookDays is the number of days the user allows anything to be cooked
	// on (0: no limit stated), read from the wish by the constraint extractor.
	// The heuristic keeps to it while every cell can still be filled and says
	// so when it needed another day.
	MaxCookDays int
	// Locale is the profile's locale for the chooser's reasons and notes.
	Locale string
	// Stage reports a chooser's progress (the LLM's repair turns); nil
	// ignores it.
	Stage func(Stage)
	// Logger is the service logger for the chooser's attempt lines; nil uses
	// the default.
	Logger *slog.Logger
	// coldBan and coldStrict are set for the heuristic's later walks: on those
	// meals, or on any, a recipe made without heat never repeats a dish
	// (cookCold).
	coldBan    map[cellID]bool
	coldStrict bool
	// noRepeat are the meals that take no dish that comes again too soon
	// (planner.cook): those that did in the plan with food rules before.
	noRepeat map[cellID]bool
	// wishRead says a model read the wish into rules: its words are not guessed
	// at any more (fishAsked).
	wishRead bool
	// wishLight are the light requests of the wish: the line of what was read
	// names them already.
	wishLight []LightIntent
	// spread is how a walk under the day's dish limit (S12) is run
	// (spreadDishes): 0 without it, n for the breakfasts and snacks and the
	// lunches and dinners of the window's first n-1 days.
	spread int
	// before are the cooks a walk makes on the day before the meal that wants the
	// dish (cookDayBefore).
	before []dayBefore
	// noAhead leaves them out.
	noAhead bool
}

// SideSwap is the side a side scope replaces: its session's occasion and
// size, and the plates eating it.
type SideSwap struct {
	FoodID         int64
	Role           food.Role // the replaced side's role; the new one keeps it when it can
	CookDate       time.Time
	CookSlotID     int64
	Portions       float64
	FrozenPortions float64
	Plates         []SidePlate
}

// SidePlate is a plate that eats the replaced side, PerEater portions each.
type SidePlate struct {
	PlateID  int64
	Date     time.Time
	SlotID   int64
	Eaters   float64
	PerEater float64
}

// Foods reads the food library (food.Service).
type Foods interface {
	List(ctx context.Context, q food.ListQuery) (*food.ListResult, error)
	Derive(ctx context.Context, today time.Time, foods ...*food.Food) error
	DeriveDiet(ctx context.Context, foods ...*food.Food) error
}

// FoodRows reads food rows (the food repository).
type FoodRows interface {
	LookupByIDs(ctx context.Context, ids []int64) (map[int64]*food.Food, error)
	CountComposedFoods(ctx context.Context) (int64, error)
	Siblings(ctx context.Context, variantGroupID int64, excludeID int64) ([]food.Food, error)
}

// Nutrition resolves per-portion (composed) and per-100 g (leaf) macros.
type Nutrition interface {
	PerPortionDetailedMany(ctx context.Context, ids []int64) (map[int64]food.Detailed, error)
}

// Cells resolves cell availability.
type Cells interface {
	Resolve(ctx context.Context, from, to time.Time) ([]availability.Cell, error)
}

// PlateRows reads persisted plates (the plate repository).
// ReadyFinds lets a generation place the Chef's ready finds (FIND-3, C3):
// Stage adds up to n of them to the library as untried recipes before the
// run and says why each ready one it left out cannot be used this week;
// Settle returns the ones the run did not place. Touch opens the
// planning session a generation is (P11).
type ReadyFinds interface {
	Touch(ctx context.Context) error
	Stage(ctx context.Context, n int, windowStart time.Time) (staged []int64, notes []string, err error)
	Settle(ctx context.Context, windowStart time.Time, staged []int64, placed func(foodID int64) bool) error
}

type PlateRows interface {
	ListByDateRange(ctx context.Context, from, to time.Time) ([]plate.Plate, error)
}

// Replacement is a plate the user changed from some recipes to others.
type Replacement struct {
	Date    time.Time
	SlotID  int64
	Removed []int64
	Added   []int64
}

// Corrections reads the user's recipe swaps on plates dated in [from, to)
// from the audit trail (bounded, oldest first).
type Corrections interface {
	UserReplacements(ctx context.Context, from, to time.Time) ([]Replacement, error)
}

// Attributes reads the stored recipe attributes of foods (flavor.Store);
// a food without a record has none.
type Attributes interface {
	Many(ctx context.Context, foodIDs []int64) (map[int64]flavor.Record, error)
}

// LightStore keeps the user's light requests per date (see LightIntent).
type LightStore interface {
	// List returns the intents dated in [from, to].
	List(ctx context.Context, from, to time.Time) ([]LightIntent, error)
	// Replace sets the intents of each of dates to those of intents dated
	// then (none: cleared) and prunes the dates before today. It joins the
	// unit of work in ctx.
	Replace(ctx context.Context, today time.Time, dates []string, intents []LightIntent) error
}

// SessionRows reads persisted cook sessions (the session repository).
type SessionRows interface {
	ListInRange(ctx context.Context, from, to time.Time) ([]plate.CookSession, map[int64][]plate.Link, error)
}

// PlateService is the plate write path (plate.Service): the scope reads
// the rows a scope names, and the generator persists through RemoveDrafts
// (RemoveMeals for a day) and Apply in one Recorded unit of work (D10).
type PlateService interface {
	Get(ctx context.Context, id int64) (*plate.Plate, error)
	GetComponent(ctx context.Context, componentID int64) (*plate.PlateComponent, error)
	Session(ctx context.Context, id int64) (*plate.SessionView, error)
	DraftClosure(ctx context.Context, from, to time.Time) (plate.RowSet, []plate.Plate, error)
	PlateClosure(ctx context.Context, plateID int64) (plate.RowSet, []plate.Plate, error)
	RemoveDrafts(ctx context.Context, rows plate.RowSet, keep ...int64) (plate.PlanSnapshot, error)
	RemoveMeals(ctx context.Context, ids []int64) (plate.MealResult, error)
	PutCookBack(ctx context.Context, sessionID int64, to plate.CellKey) (plate.MealResult, error)
	Recorded(ctx context.Context, fn func(ctx context.Context) error) (plate.Undo, error)
	RemovePlates(ctx context.Context, r plate.Removal) (plate.PlanSnapshot, error)
	Apply(ctx context.Context, snap plate.PlanSnapshot, opts plate.ApplyOptions) (*plate.ApplyResult, error)
}

// Overrides writes cell availability overrides: the re-plan marks the
// cells it is asked to as No plate, and reads each one first for its Undo.
type Overrides interface {
	SetOverride(ctx context.Context, in availability.OverrideInput) (availability.Cell, *plate.PlanSnapshot, error)
	Override(ctx context.Context, date time.Time, slotID int64) (*availability.Override, error)
}

// Presets reads the presets bound to routine cells.
type Presets interface {
	Get(ctx context.Context, id int64) (*preset.Preset, error)
}

// Slots lists the time slots (cell order, D12).
type Slots interface {
	List(ctx context.Context, activeOnly bool) ([]slot.TimeSlot, error)
}

// SettingsReader reads app settings.
type SettingsReader interface {
	Get(ctx context.Context, key string) (settings.Value, error)
}

// ProfileReader reads the user profile.
type ProfileReader interface {
	Get(ctx context.Context) (*profile.Profile, error)
}

// RunStart is the ai_runs row a generation starts.
type RunStart struct {
	Kind          airun.Kind
	PromptVersion string
	WindowStart   time.Time
	WindowEnd     time.Time
	Instruction   string
	Chooser       airun.Chooser
	ScopeJSON     string
}

// RunEnd is how a generation run finishes.
type RunEnd struct {
	Status         airun.Status
	ErrorKey       string
	RepairAttempts int
	ViolationsJSON string
	ScoreJSON      string
	Notes          string
	// ScopeJSON, when set, replaces the scope_json the run started with.
	ScopeJSON string
}

// RunLog writes the ai_runs rows of generations (every run is one, D9).
type RunLog interface {
	// Start creates the row and returns a ctx carrying the run, for the
	// metered LLM client.
	Start(ctx context.Context, s RunStart) (context.Context, Run, error)
}

// Run is a started generation run.
type Run interface {
	ID() int64
	Finish(ctx context.Context, end RunEnd)
}

// RunRecord is a generation run as the run log stored it. Empty strings
// stand for NULL.
type RunRecord struct {
	ID             int64
	Kind           airun.Kind
	Status         airun.Status
	Chooser        airun.Chooser
	Notes          string
	ErrorKey       string
	ScopeJSON      string
	ViolationsJSON string
	ScoreJSON      string
	WindowStart    time.Time
	WindowEnd      time.Time
}

// RunCounts are what a run wrote that still exists: its plates and
// sessions and the distinct cook dates of the sessions.
type RunCounts struct {
	Plates   int
	Sessions int
	CookDays int
}

// WeekNote is what the planner noted when it planned a week: the lines of the
// run's notes, the first WishLines of them about the user's wish.
type WeekNote struct {
	RunID     int64
	PlannedAt time.Time
	WishLines int
	Lines     []string
}

// Runs reads generation runs back.
type Runs interface {
	// PlanRun returns a generate or regenerate run, or domain.ErrNotFound.
	PlanRun(ctx context.Context, id int64) (RunRecord, error)
	PlanRunCounts(ctx context.Context, id int64) (RunCounts, error)
}
