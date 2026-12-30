package planning

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"reflect"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/jaltszeimer/plantry/backend/internal/domain"
	"github.com/jaltszeimer/plantry/backend/internal/domain/actor"
	"github.com/jaltszeimer/plantry/backend/internal/domain/airun"
	"github.com/jaltszeimer/plantry/backend/internal/domain/availability"
	"github.com/jaltszeimer/plantry/backend/internal/domain/food"
	"github.com/jaltszeimer/plantry/backend/internal/domain/plainwords"
	"github.com/jaltszeimer/plantry/backend/internal/domain/plate"
	"github.com/jaltszeimer/plantry/backend/internal/domain/settings"
	"github.com/jaltszeimer/plantry/backend/internal/domain/setup"
	"github.com/jaltszeimer/plantry/backend/internal/domain/window"
)

// HeuristicVersion is the run log's prompt_version of heuristic runs: bump
// it when the heuristic changes what it picks.
const HeuristicVersion = "h74" // h74: a dish wanted on a day whose cooking times other wants take is cooked the day before, where that costs the plan nothing (cookDayBefore); a plan that misses no want of a day, or has no such day, is as before; h73: what a meal or day asks for goes before a dish wanted once a week, whoever says it, in the choice of a dish (missed) and in every later pass (State.wantsMet), also when an earlier meal takes the last cooking time before it (wantRank, starvedBy), and the dish waits for a later day that asks for it too and can cook it (planner.waits); without a food rule it picks as before; h72: a food rule for a kind of food ("pasta", "nuts") means its members too (diet.NamesFood); without a rule it picks as before; h71: the household's standing food rules (State.WithStandingRules) hold in every run beside a wish's, a dish one of them wants comes again within the variety weeks when no other matches, so does one on a meal they leave no fresh dish, the last dishes a ruled meal can eat are left for it, the day's last cooking time goes to a dish its later meals may eat, and a batch carried to the next week keeps to them; without one it picks as before; h70: the food rules of a wish (State.WithFoodRules): no meal holds what a never keeps off it, a want goes first in the choice of a dish after the limits, a meal the rules leave without a dish gets a cold plate, and the words of a wish a model read are not searched for "no fish" any more; without a wish it picks as before; h69: a household that cooks on set days of the week (Profile.CookDays) leaves a lunch or dinner empty only when no batch that keeps can feed it: the cooking days cook the dishes the days after them and the next week's first days need (planner.unfed, the best of the forced reruns), the week's dish limit gives way before a meal stays empty, also for the next week's meals (carryAhead), a side that keeps shorter ends no batch, frozen portions feed too, what spoils first is eaten first, no later pass swaps the dish the next week needs, the last resort keeps the meat days, and a breakfast or snack of a day without cooking is made without heat before it eats the batch; every other household picks as before, only no dish that cannot be frozen is eaten from the freezer; h68: a lunch or dinner slot may ask for the same dish for 2 to 5 days in a row (State.SameDish): one batch, cooked at the dinner before the run or at its first meal, feeds the run as long as the dish keeps, dishes that keep for it come before taste, its meals do not count for the weekly dish limit, and it goes on into the next week where portions are cooked ahead; a week the wish leaves with a broken hard rule, a day under its minimum energy or an empty meal is planned once more without it and the better one kept; without the setting, the default, it picks as before; h67: a slot may take no batch of a lunch or dinner dish (State.NoBatch): its lunch or dinner is cooked in its own cell or made without heat, its breakfast or snack holds no lunch or dinner dish; batches, the next week's portions, the cooking days of the week and the minutes of a batch cooking day count only the meals a batch may feed, and a meal that may eat a batch leaves the day's last cooking time to one that may not (planner.yields); with every slot taking batches, the default, it picks as before, only the portions a household with cooking days cooks for the next week can go to another batch, above all with two cooking times a day: they are added to the finished plan (carryAhead; before: during the walk), and only for meals that no portion already cooked feeds; h66: with plan.max_dish_meals_per_day under 3 a dish is on at most that many meals of a day where nothing ranked higher pays for it (spreadDishes: the walk again with a batch's portions on different days and a breakfast recipe instead of a day's dish at breakfast or snack, kept only without another cooking time, hard issue, main repeated over the variety weeks, kitchen minute or meal over the week's dish limit, and the finished plan only where it also has no meat, fish or legume hint more and no day or week further from its energy, protein, carbs and fat goals than the plan without the limit); at 3, the default, it picks as before; h65: the kitchen may give each day its own minutes (Profile.MinutesByDay): every cook of the day, a batch too, is weighed against them; without them it picks as before. The week may cook on a set number of days (plan.max_cook_days_per_week): of the open days that can cook the ones that feed the whole week, then those with the most minutes, then the most evenly spread may cook, the others have no cooking time like a day the household does not cook on (planner.closeDays), a meal on a day too short for every recipe (Chef on) eats a batch that can grow before it stays empty, and a wish's cooking days count the window's days only (before: a batch of last week took one); at 7 it picks as before; h64: a recipe is at least what its known ingredients make it (meat beside an ingredient of unknown class is meat, cheese beside one is no vegan dish), so one that breaks the diet that way is never placed, and one with meat counts a meat day and no longer ranks behind the recipes of known class; a library without such a recipe plans as before; h63: an existing batch the household must not eat any more (State.barred: a listed allergen, a never item, the diet type, no meat days) feeds no meal, and the note says why; without such a batch it picks as before; h62: a day the household does not cook on (the kitchen's cooking days, Profile.CookDays) has no cooking time: its meals eat batches of a cooking day, which grow within their keep days, or dishes made without heat, else stay empty with a note that names the setting and what is missing; default households pick as before; h61: a recipe holding an allergen the restriction chips list (by any stored name of its ingredients, gates.IngredientAllergens) is never placed, like one holding a never item, cold fills (cookCold) included, and a never item is found among every ingredient, to-taste lines included (food.Detailed.Ingredients; before: the weighed leaves only); h60: a recipe made without heat (NoHeat: the user's "needs no cooking", else a cooking time of 0) takes no cooking time of its day: without batch cooking a breakfast or snack that would take one from lunch and dinner, and any meal on a day that may not cook again and that no batch feeds, are made from such a recipe (cookCold) instead of staying empty, and nothing else is picked differently (while a plan is generated any other cook made without heat still takes the cooking time, State.coldCounts); its preparation still counts in the kitchen minutes; h59: the week's protein is an issue only under its minimum (Policy.WeekProteinMin: 95 % of the target, never under the reference value; before: under 100 %), so a pass that may open no new issue can now keep a change that leaves the week between the two; the top-ups, the week fit and the meat guard still work towards the whole target; h58: the kitchen minutes count a recipe's preparation time (its whole time when none is recorded) unless the kitchen counts preparation and cooking together, for the soft preference of a main and for GATE-2 alike (before: always both), and the day is planned within its minutes: a main, its side, a light meal cooked ahead, an added side or recipe and a variety swap count what the day already cooks, and a day left over is walked again with its later cooks reserved (before: each cook alone); h57: a breakfast or snack never takes a cooking time the day's lunch and dinner need (with batch cooking it cooks a main whose batch feeds them, else it waits for what they leave), and a week without leftovers says why meals stay empty; h56: the variety rule counts the weeks already planned before the window (State.EarlierMeals: before, only the last keep days were read, so next week cooked this week's first dishes again) a main eaten or planned longest ago comes first when all are recent, and a library too small for the variety weeks keeps its mains apart for the days it has mains for (keptDays), the meat and fish guard adds no variety repeat and of equal swaps takes the dish eaten or planned longest ago; h55: the week fit makes room for a protein food (a quarter portion or a side off, the day's verified protein add on), judges a refused change again only when no other is left, takes the largest gain once no kind has a fair share to give and never grows a light meal; h54: a window generate fits the finished week to the calorie and macro goals as a whole (fitWeek); h53: a protein goal given as a share of calories closes day gaps like a g per kg goal; h52: more lunches and dinners inside their slot band (PL7) and days inside theirs (PL3): the portions are fitted once more after the last pass (refitBands), a day is lifted inside the meals' bands first, a side or filler goes to a meal with room, a main too light to fill its meals ranks after the others (mainReach); h51: a cell no recipe can be cooked on (every one over its slot allowance) stays empty and is named, also a breakfast, instead of refusing the plan as too few recipes; h50: a vegetable side too big for its plate comes as half a portion beside a main at its floor portion (a day that passes its band by it loses the side of one plate, dropSidesOverBand); h49: a light slot takes a standalone recipe before a main (oats cooked ahead beside the dinner before, a batch of one feeds no lunch or dinner, a main's batch leaves breakfasts to it) and the variety rule relaxes a standalone repeat on its own; h48: a fresh side keeps the plate within its share of the day (a smaller portion of it before none) and a guard swap that takes the cook plate of a batch moves the batch's cook to its earliest remaining plate; h47: one taste store (the taste score ranks mains and sides, the tag-hit like score is gone); h46: a quarter portion is taken back from a lifted dish when the round-up carried a day past its band top, a cell eats a batch the plan cooks anyway before a cook would repeat a dish (H8; planner-10/-22/-13 of the R6 chat check); h45: a side pick counts only the minutes cooked in its cell (a leftover main costs none), a quick side never lowers the kcal of a day under its floor; h44: a wish's maximum minutes and the Chef's weekday allowance count the whole plate (main and every cooked side, also those added by plate fit, add-ons or swaps), a quick or no-cook side is chosen when the main leaves little time (R5 chat regression); h43: fish meals count placed plates (a batch feeds several), a fish batch stops growing at the fish limit, the meat guard never takes fish past it (family trial week); h42: fillers prorate the meat limit and count against fish limits; h41: a fish or meat filler counts against the week fish and meat limits and a cold-cured one (smoked salmon, ham) joins only a cold dish (final trial); h40: a guard swap or alternative never cooks over the slot time allowance with the Chef on (GATE-2), a fish main past two fish meals a week ranks last (R5 fixes); h39: the week guard keeps the new dish, a left-out one is named in the note (Chef R3 fixes); h38: a trial recipe cooks in one session per window (Chef C4); h37: week themes lean 40-60 % of the cook sessions (Chef D3); h36: H8 counts GATE-2-blocked mains only for weekend cooks, the variety repair keeps GATE-2 (CP2); h35: Chef on blocks a recipe over the slot time allowance (GATE-2); h34: staples first, never items excluded (Chef D2); h33: taste score and monotony soft caps (Chef D1)

// runTimeout bounds one generation (D9). Saving has its own budget, so a
// proposal ready late in the run is still written.
const (
	runTimeout  = 3 * time.Minute
	saveTimeout = 30 * time.Second
)

// keyTimeout is the error key of a run that ran out of time.
const keyTimeout = "error.plan.timeout"

// keyHardRuleOpen is the error key of a plan that was saved with a hard rule
// still broken (the repairs ran out): the run stays partial, the board shows
// the issue, and the key and notes name the open rule.
const keyHardRuleOpen = "error.plan.hard_rule_open"

// keyDayRepeat is the error key of a day replan that can only end with the same
// main at both meals (v1 OQ6: it saves nothing and says so).
const keyDayRepeat = "error.plan.day_same_dish"

// keyDayMealEmpty is the error key of a day replan that would leave a meal of
// the day empty or the day under its minimum because no KR7 fallback fits (a
// cold plate, the day's dish twice): it saves nothing and says so.
const keyDayMealEmpty = "error.plan.day_meal_empty"

// errShuttingDown refuses a generation once Shutdown began.
var errShuttingDown = errors.New("plan generation is shutting down")

// ScopeKind is what a generation may replace (D6).
type ScopeKind string

// Scopes. The window scope is generate (D7).
const (
	ScopeWindow     ScopeKind = "window"
	ScopeDay        ScopeKind = "day"
	ScopePlate      ScopeKind = "plate"
	ScopeSide       ScopeKind = "side"
	ScopeEmptyCells ScopeKind = "empty_cells"
)

// Scope names a regenerate's target: Date for day, PlateID for plate,
// ComponentID for side. From and To, when set, bound empty_cells to the
// cells dated in [From, To] (the mid-week re-plan, B8).
type Scope struct {
	Kind        ScopeKind
	Date        time.Time
	PlateID     int64
	ComponentID int64
	From, To    time.Time
}

// MaxInstructionRunes caps Request.Instruction (the plan wizard's note).
const MaxInstructionRunes = 500

func checkInstruction(s string) error {
	if n := utf8.RuneCountInString(s); n > MaxInstructionRunes {
		return fmt.Errorf("%w: %d characters, at most %d", domain.ErrInstructionTooLong, n, MaxInstructionRunes)
	}
	return nil
}

// Request starts a generation of the window that starts on Start.
type Request struct {
	Start       time.Time
	Today       time.Time
	Scope       Scope
	Chooser     airun.Chooser
	Instruction string
	// EatersByDate (YYYY-MM-DD → eaters, dates in the window) is generate's
	// guests option (D16).
	EatersByDate map[string]float64
	// ExploreQuota is the number of explore recipes to include; nil follows
	// chef.new_dishes_per_week and the window's themes (D17, THEME-6).
	ExploreQuota *int
	// Light are the run's light requests (see LightIntent); the heuristic
	// honours them and the LLM chooser is told them.
	Light []LightIntent
}

// Deps are the generation service's dependencies. Go runs a generation; nil
// runs it in a goroutine (tests pass a synchronous one).
type Deps struct {
	Builder   *Builder
	Plates    PlateService
	PlateRows PlateRows
	Cells     Cells
	Sessions  SessionRows
	FoodRows  FoodRows
	Settings  SettingsReader
	RunLog    RunLog
	Runs      Runs
	Overrides Overrides
	// Light stores the light requests a successful run was given.
	Light LightStore
	// Accepted reads the breaks of a rule the user accepted in the window
	// starting on start (AcceptStore.List); nil: none is accepted.
	Accepted func(ctx context.Context, start time.Time) (Accepted, error)
	// Settle runs after a run saved its plan and drops the acceptances whose
	// break the run closed (planaccept.Service.Prune); nil: nothing.
	Settle func(ctx context.Context, today time.Time) error
	Tx     domain.Transactor
	// Finds places ready finds on a window generation; nil places none.
	Finds ReadyFinds
	// ThemeDishes is how many new dishes the window's themes add (THEME-3);
	// nil adds none.
	ThemeDishes func(ctx context.Context, start time.Time) (int, error)
	Progress    *Progress
	Choosers    map[airun.Chooser]Chooser
	// Extractor reads a run's free-text wish into constraints (PL2). With it,
	// the "llm" chooser is this extraction followed by the heuristic: a model
	// never places a meal. Without it the LLM chooser plans as before.
	Extractor  Extractor
	Go         func(func())
	Logger     *slog.Logger
	RunTimeout time.Duration
}

// Service runs generations (spec §6.1): it validates a request and starts
// the run synchronously, then resolves, chooses, checks and persists in the
// background (D9). One code path for every chooser. Runs outlive their
// request but not the service: Shutdown cancels them.
type Service struct {
	d      Deps
	wg     sync.WaitGroup
	mu     sync.Mutex
	closed bool
	base   context.Context
	cancel context.CancelFunc
}

// NewService returns a generation service.
func NewService(d Deps) *Service {
	if d.Go == nil {
		d.Go = func(f func()) { go f() }
	}
	if d.Logger == nil {
		d.Logger = slog.Default()
	}
	if d.RunTimeout == 0 {
		d.RunTimeout = runTimeout
	}
	base, cancel := context.WithCancel(context.Background())
	return &Service{d: d, base: base, cancel: cancel}
}

// Wait blocks until every started generation finished.
func (s *Service) Wait() { s.wg.Wait() }

// Shutdown refuses new generations, cancels the running ones and waits until
// they finished their runs or ctx ends. A cancelled run ends as an error
// (error.server, like a run a restart interrupted).
func (s *Service) Shutdown(ctx context.Context) error {
	s.mu.Lock()
	s.closed = true
	s.mu.Unlock()
	s.cancel()
	done := make(chan struct{})
	go func() {
		s.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// track counts a generation about to start, unless Shutdown began.
func (s *Service) track() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return false
	}
	s.wg.Add(1)
	return true
}

// Generate starts a window generation (D7: on a window with drafts it
// replaces them all) and returns its run id.
func (s *Service) Generate(ctx context.Context, req Request) (int64, error) {
	req.Scope = Scope{Kind: ScopeWindow}
	return s.start(ctx, airun.KindGenerate, req, false)
}

// Regenerate starts a day, plate, side or empty_cells generation and
// returns its run id. It keeps each day's eaters as the plates it replaces
// (or, for empty cells, the day's other plates) have them, and asks for no
// new recipe.
func (s *Service) Regenerate(ctx context.Context, req Request) (int64, error) {
	return s.regenerate(ctx, req, false)
}

// regenerate is Regenerate; held says the caller already reserved the
// window (the re-plan), and the reservation is released only when no run
// starts.
func (s *Service) regenerate(ctx context.Context, req Request, held bool) (int64, error) {
	switch req.Scope.Kind {
	case ScopeDay, ScopePlate, ScopeSide, ScopeEmptyCells:
	default:
		return 0, fmt.Errorf("%w: kind %q", domain.ErrInvalidScope, req.Scope.Kind)
	}
	none := 0
	req.EatersByDate, req.ExploreQuota = nil, &none
	return s.start(ctx, airun.KindRegenerate, req, held)
}

// job is a started generation's input.
type job struct {
	kind         airun.Kind
	w            window.Window
	today        time.Time
	chooser      Chooser
	name         airun.Chooser
	scope        Scope
	target       Target
	rows         plate.RowSet
	cooked       []int64 // batches cooked before today whose only meal is replaced: the save keeps them
	side         *SideSwap
	avoid        []int64
	avoidBatches []int64
	exclude      []int64
	from, to     time.Time
	eaters       map[string]float64
	exploreQuota int
	// findNotes say why ready finds were left for a later week (stage).
	findNotes   []string
	instruction string
	// light are the request's light intents, then (after choosing) the
	// chooser's too.
	light []LightIntent
	kept  int
	// replacesBatch: a plate scope on a batch's cook plate replaces the batch.
	replacesBatch bool
	// wish: the run reads its instruction into constraints before the
	// heuristic plans (the "llm" chooser with an Extractor).
	wish bool
}

func (s *Service) start(ctx context.Context, kind airun.Kind, req Request, held bool) (int64, error) {
	ctx = plate.WithToday(ctx, req.Today) // the run's plate writes use the request's today
	started := false
	if held {
		defer func() {
			if !started {
				s.d.Progress.release(dateOnly(req.Start))
			}
		}()
	}
	if !s.track() {
		return 0, errShuttingDown
	}
	defer func() {
		if !started {
			s.wg.Done()
		}
	}()
	if err := checkInstruction(req.Instruction); err != nil {
		return 0, err
	}
	sd, err := plate.IntSetting(ctx, s.d.Settings, settings.KeyPlanShoppingDay)
	if err != nil {
		return 0, err
	}
	start := dateOnly(req.Start)
	if !window.IsStart(start, sd) {
		return 0, fmt.Errorf("%w: %s", domain.ErrInvalidPlanStart, start.Format(time.DateOnly))
	}
	w := window.Containing(start, sd)
	if err := validateEaters(req.EatersByDate, w); err != nil {
		return 0, err
	}
	n, err := s.d.FoodRows.CountComposedFoods(ctx)
	if err != nil {
		return 0, fmt.Errorf("count recipes: %w", err)
	}
	if n < setup.RecipeTarget {
		return 0, fmt.Errorf("%w: %d recipes", domain.ErrNotEnoughRecipes, n)
	}
	name, chooser, err := s.chooser(ctx, req.Chooser)
	if err != nil {
		return 0, err
	}
	quota, err := s.exploreQuota(ctx, req.ExploreQuota, start)
	if err != nil {
		return 0, err
	}
	if s.d.Finds != nil {
		if err := s.d.Finds.Touch(ctx); err != nil {
			s.d.Logger.WarnContext(ctx, "plan.session touch failed", "error", err)
		}
	}

	if !held {
		if err := s.d.Progress.reserve(w.Start); err != nil {
			return 0, err
		}
		defer func() {
			if !started {
				s.d.Progress.release(w.Start)
			}
		}()
	}
	j, err := s.resolve(ctx, w, dateOnly(req.Today), req.Scope)
	if err != nil {
		return 0, err
	}
	j.kind, j.chooser, j.name = kind, chooser, name
	j.wish = s.d.Extractor != nil && name == airun.ChooserLLM
	if kind == airun.KindGenerate {
		j.eaters = req.EatersByDate
	}
	j.exploreQuota, j.instruction = quota, req.Instruction
	if j.light, err = ValidateLight(req.Light); err != nil {
		return 0, fmt.Errorf("%w: %w", domain.ErrInvalidInput, err)
	}
	scopeJSON, err := json.Marshal(j.record())
	if err != nil {
		return 0, err
	}
	version := HeuristicVersion
	if p, ok := chooser.(interface{ PromptVersion() string }); ok {
		version = p.PromptVersion()
	}
	if j.wish {
		version = WishVersion + "+" + version
	}
	runCtx, run, err := s.d.RunLog.Start(ctx, RunStart{
		Kind: kind, PromptVersion: version, WindowStart: w.Start, WindowEnd: w.End,
		Instruction: req.Instruction, Chooser: name, ScopeJSON: string(scopeJSON),
	})
	if err != nil {
		return 0, fmt.Errorf("start run: %w", err)
	}
	s.d.Progress.begin(w.Start, run.ID())
	started = true
	// The run keeps the request's values but not its cancellation (it
	// outlives the client), and ends when the service shuts down.
	bg, stop := context.WithCancel(context.WithoutCancel(runCtx))
	unhook := context.AfterFunc(s.base, stop)
	s.d.Go(func() {
		defer s.wg.Done()
		defer unhook()
		defer stop()
		s.execute(bg, run, j)
	})
	return run.ID(), nil
}

// chooser resolves the requested chooser (D11). PL2: without a name it is the
// heuristic; a model never places meals by default. With an Extractor "llm"
// means the wish extraction followed by the heuristic, and is the default when
// its provider resolves. Without one an explicit "llm" runs the registered LLM
// chooser, whose plan is replaced by the heuristic's when it leaves a hard
// issue open (PL1b).
func (s *Service) chooser(ctx context.Context, name airun.Chooser) (airun.Chooser, Chooser, error) {
	if s.d.Extractor != nil {
		return s.wishChooser(ctx, name)
	}
	if name == "" {
		name = airun.ChooserHeuristic
	}
	switch name {
	case airun.ChooserLLM, airun.ChooserHeuristic:
	default:
		return "", nil, fmt.Errorf("%w: chooser %q", domain.ErrInvalidInput, name)
	}
	c, ok := s.d.Choosers[name]
	if !ok {
		return "", nil, fmt.Errorf("%w: no %s chooser", domain.ErrAIProviderMissing, name)
	}
	if err := ready(ctx, c); err != nil {
		return "", nil, err
	}
	return name, c, nil
}

// wishChooser is chooser with an Extractor (PL2): "llm" means the extraction
// of the wish, planned by the heuristic. Without a name it is "llm" when the
// provider resolves, else the heuristic; an explicit "llm" without one fails.
func (s *Service) wishChooser(ctx context.Context, name airun.Chooser) (airun.Chooser, Chooser, error) {
	if name == "" {
		name = airun.ChooserHeuristic
		switch err := s.d.Extractor.Ready(ctx); {
		case err == nil:
			name = airun.ChooserLLM
		case errors.Is(err, domain.ErrAIProviderMissing):
		default:
			s.d.Logger.WarnContext(ctx, "plan.chooser provider not ready", "error", err)
			return "", nil, err
		}
	}
	switch name {
	case airun.ChooserLLM:
		if err := s.d.Extractor.Ready(ctx); err != nil {
			return "", nil, err
		}
	case airun.ChooserHeuristic:
	default:
		return "", nil, fmt.Errorf("%w: chooser %q", domain.ErrInvalidInput, name)
	}
	var c Chooser = Heuristic{}
	if h, ok := s.d.Choosers[airun.ChooserHeuristic]; ok {
		c = h
	}
	return name, c, nil
}

// readWish extracts the constraints of a run's wish. A wish that cannot be
// read does not fail the run: the heuristic plans without it, the note says so
// in the profile's language and the run ends partial (never a silent success).
// Of a wish read in part the note names what was not used.
func (s *Service) readWish(ctx context.Context, base State, instruction string) (c Constraints, note string, failed bool) {
	lang := noteLang(base.Profile.Locale)
	c, err := s.d.Extractor.Extract(ctx, base, instruction)
	if err != nil {
		s.d.Logger.WarnContext(ctx, "plan.wish failed", "error", err)
		return Constraints{}, wishTexts[lang], true
	}
	if slices.Equal(c.Ignored, []string{wishRuleWords[lang].unread}) {
		return c, wishTexts[lang], true
	}
	if len(c.Ignored) > 0 {
		s.d.Logger.InfoContext(ctx, "plan.wish partly unused", "ignored", c.Ignored)
		return c, fmt.Sprintf(wishRuleWords[lang].unused, wishRuleWords[lang].list(c.Ignored)), false
	}
	return c, "", false
}

// wishTexts are the note of a wish that was not read.
var wishTexts = map[string]string{
	"en": "Your wish could not be read, so the plan follows your settings only.",
	"de": "Dein Wunsch konnte nicht gelesen werden, deshalb folgt der Plan nur deinen Einstellungen.",
}

// isHeuristic reports whether c is the heuristic chooser, whose plans get the
// heuristic's own finishing steps.
func isHeuristic(c Chooser) bool {
	_, ok := c.(Heuristic)
	return ok
}

// ruleWalks is how many times at most a plan with food rules is made again for a dish
// that comes again too soon.
const ruleWalks = 4

// repeatCells are the meals whose dish comes again too soon (H8).
func repeatCells(s State, t Target) (out []plate.CellKey) {
	for _, is := range openHard(s, t) {
		if day, err := time.Parse(time.DateOnly, is.Date); is.Rule == "H8" && err == nil && is.SlotID != nil {
			out = append(out, plate.CellKey{Date: day, SlotID: *is.SlotID})
		}
	}
	return out
}

// openHard are the hard issues a plan still holds, empty cells included.
// hardKey identifies a hard issue across two evaluations of one plan.
func hardKey(is Issue) string {
	slot := int64(0)
	if is.SlotID != nil {
		slot = *is.SlotID
	}
	return fmt.Sprintf("%s|%s|%s|%d", is.Rule, is.Code, is.Date, slot)
}

func openHard(merged State, t Target) []Issue {
	return violationsOf(savedIssues(Check(merged, t)))
}

// movedCookH2 are the H2 issues (too many cooking times) on the days a
// removal's cook moves (AlsoCookMoved) landed on, other than the day they left,
// that the same plan with those cooks back on their old cells does not have.
//
// Too many cooking days are not among them: the days beyond the limit are the
// week's latest, not the days a cook moved to (movedOpenings). A meal that eats
// from a batch it may not (CodeNoBatchMeal) is no cooking time.
func movedCookH2(merged State, moved []plate.AlsoChanged) []Issue {
	back, dates := cooksBack(merged, moved)
	if len(dates) == 0 {
		return nil
	}
	var t Target
	for _, c := range merged.Cells {
		if dates[c.Date.Format(time.DateOnly)] {
			t.Cells = append(t.Cells, c.Key())
		}
	}
	h2 := func(s State) []Issue {
		return slices.DeleteFunc(Check(s, t), func(is Issue) bool {
			return is.Rule != "H2" || is.Code == CodeTooManyCookDays || is.Code == CodeNoBatchMeal
		})
	}
	before := map[string]bool{}
	for _, is := range h2(back) {
		before[is.Date] = true
	}
	return slices.DeleteFunc(h2(merged), func(is Issue) bool { return before[is.Date] })
}

// movedOpenings are the days that cook only because a removal's cook moved
// there, in a week with no cooking day left (plan.max_cook_days_per_week): the
// replanned day could then not cook at all.
func movedOpenings(merged State, moved []plate.AlsoChanged) []string {
	x := newIndex(merged, Target{})
	if limit, limited := merged.weekCookLimit(); !limited || len(x.cookDays()) < limit {
		return nil
	}
	back, dates := cooksBack(merged, moved)
	xb := newIndex(back, Target{})
	var out []string
	for _, d := range x.cookDays() {
		if day := d.Format(time.DateOnly); dates[day] && len(xb.occasions[dayOf(d)]) == 0 {
			out = append(out, day)
		}
	}
	return out
}

// cooksBack is merged with the cooks a removal moved to another day back on
// their old cells, and the days they moved to.
func cooksBack(merged State, moved []plate.AlsoChanged) (back State, dates map[string]bool) {
	back = merged
	back.Sessions = slices.Clone(merged.Sessions)
	dates = map[string]bool{}
	for _, m := range moved {
		if m.What != plate.AlsoCookMoved || m.Date == m.FromDate {
			continue
		}
		dates[m.Date] = true
		from, err := time.Parse(time.DateOnly, m.FromDate)
		if err != nil {
			continue
		}
		for i := range back.Sessions {
			if back.Sessions[i].ID == m.SessionID {
				back.Sessions[i].CookDate, back.Sessions[i].CookSlotID = from, m.FromSlotID
			}
		}
	}
	return back, dates
}

// ready reports whether a chooser can run now: one with a Ready method (the
// LLM's provider must resolve) says so, any other always can.
func ready(ctx context.Context, c Chooser) error {
	if r, ok := c.(interface{ Ready(context.Context) error }); ok {
		return r.Ready(ctx)
	}
	return nil
}

// maxNewDishes caps New dishes per week, a theme's raise included (THEME-3).
const maxNewDishes = 3

// exploreQuota is the asked quota, else New dishes per week (D17, THEME-6)
// raised by the window's themes up to maxNewDishes.
func (s *Service) exploreQuota(ctx context.Context, asked *int, start time.Time) (int, error) {
	if asked != nil {
		return *asked, nil
	}
	n, err := settings.NewDishesPerWeek(ctx, s.d.Settings)
	if err != nil || s.d.ThemeDishes == nil {
		return n, err
	}
	extra, err := s.d.ThemeDishes(ctx, start)
	if err != nil {
		return 0, err
	}
	return min(maxNewDishes, max(n, extra)), nil
}

// WizardQuota maps the plan wizard's "include a new recipe" toggle to a
// quota: on is the setting raised by the window's themes (as exploreQuota),
// at least 1; off is 0 (D17, THEME-3).
func (s *Service) WizardQuota(ctx context.Context, on bool, start time.Time) (int, error) {
	if !on {
		return 0, nil
	}
	n, err := s.exploreQuota(ctx, nil, start)
	return max(n, 1), err
}

func validateEaters(m map[string]float64, w window.Window) error {
	for d, n := range m {
		date, err := time.Parse(time.DateOnly, d)
		if err != nil || !w.Contains(date) {
			return fmt.Errorf("%w: eaters_by_date %q is not a date of the window", domain.ErrInvalidInput, d)
		}
		if !(n > 0) || n > plate.MaxEaters {
			return fmt.Errorf("%w: eaters_by_date %q", domain.ErrInvalidInput, d)
		}
	}
	return nil
}

// resolve turns a scope into the job's target (D6): the cells it fills and
// the draft rows it replaces, expanded to their batch closures. Cells
// before today are never filled.
func (s *Service) resolve(ctx context.Context, w window.Window, today time.Time, sc Scope) (job, error) {
	j := job{w: w, today: today, scope: sc, from: w.Start, to: w.End}
	err := s.d.Tx.InTx(ctx, func(ctx context.Context) error {
		cells, err := s.d.Cells.Resolve(ctx, w.Start, w.End)
		if err != nil {
			return err
		}
		plates, err := s.d.PlateRows.ListByDateRange(ctx, w.Start, w.End)
		if err != nil {
			return err
		}
		occupied := map[cellID]plate.Plate{}
		for _, p := range plates {
			occupied[idOf(p.Cell())] = p
		}
		var closure []plate.Plate
		var hidden []int64 // batches the chooser does not see (Target), beside those the save removes
		var cellsOf func(availability.Cell) bool
		switch sc.Kind {
		case ScopeWindow:
			j.rows, closure, err = s.d.Plates.DraftClosure(ctx, maxDate(w.Start, today), w.End)
			cellsOf = func(availability.Cell) bool { return true }
		case ScopeDay:
			// The day stays inside the day: only its own drafts go, through
			// RemoveMeals at save, so other days keep their dishes (R1).
			date, derr := dayInWindow(w, today, sc.Date)
			if derr != nil {
				return derr
			}
			closure = dayDrafts(plates, date)
			for _, p := range closure {
				j.rows.PlateIDs = append(j.rows.PlateIDs, p.ID)
			}
			cellsOf = func(c availability.Cell) bool { return c.Date.Equal(date) }
		case ScopePlate:
			p, err := s.scopePlate(ctx, w, today, sc.PlateID)
			if err != nil {
				return err
			}
			batches, lerr := s.leftoverBatches(ctx, p)
			if lerr != nil {
				return lerr
			}
			// "Replace plate" means a different dish: the plate's own
			// foods may not come back on its cell, fresh or leftover.
			for _, c := range p.Components {
				if c.IsComposed() {
					j.exclude = append(j.exclude, c.FoodID)
				}
			}
			if len(batches) > 0 {
				// A leftover plate goes alone; the batch it ate from shrinks
				// by D11 when the plate is removed (D6, F6). A batch without
				// another meal is hidden, so the chooser does not feed the new
				// plate from it: the save deletes it with its last meal, unless
				// it was cooked before today or got another meal meanwhile.
				j.rows, closure = plate.RowSet{PlateIDs: []int64{p.ID}}, []plate.Plate{*p}
				for _, v := range batches {
					if slices.ContainsFunc(v.Links, func(l plate.Link) bool { return l.PlateID != p.ID }) {
						continue
					}
					hidden = append(hidden, v.ID)
					if v.CookDate.Before(today) {
						j.cooked = append(j.cooked, v.ID)
					}
				}
				if len(hidden) > 0 {
					// Its cook no longer counts for the variety rule, so the
					// variants of the dish are kept out by name.
					if err := s.excludeVariants(ctx, &j); err != nil {
						return err
					}
				}
				for _, c := range p.Components {
					if c.IsComposed() {
						j.avoidBatches = append(j.avoidBatches, c.FoodID)
					}
				}
			} else {
				j.rows, closure, err = s.d.Plates.PlateClosure(ctx, p.ID)
				if err != nil {
					return err
				}
				j.replacesBatch = len(closure) > 1
			}
		case ScopeSide:
			return s.resolveSide(ctx, w, today, sc.ComponentID, &j)
		case ScopeEmptyCells:
			cellsOf = func(c availability.Cell) bool {
				_, taken := occupied[idOf(plate.CellKey{Date: c.Date, SlotID: c.SlotID})]
				inRange := (sc.From.IsZero() || !c.Date.Before(dateOnly(sc.From))) && (sc.To.IsZero() || !c.Date.After(dateOnly(sc.To)))
				return !taken && inRange && c.Mode != availability.ModeNone
			}
		default:
			return fmt.Errorf("%w: kind %q", domain.ErrInvalidScope, sc.Kind)
		}
		if err != nil {
			return err
		}
		seen := map[cellID]bool{}
		add := func(c plate.CellKey) {
			if c.Date.Before(today) || seen[idOf(c)] {
				return
			}
			seen[idOf(c)] = true
			j.target.Cells = append(j.target.Cells, c)
			j.from, j.to = minDate(j.from, c.Date), maxDate(j.to, c.Date)
		}
		for _, c := range cells {
			if cellsOf != nil && cellsOf(c) {
				add(plate.CellKey{Date: c.Date, SlotID: c.SlotID})
			}
		}
		for _, p := range closure {
			add(p.Cell())
			for _, c := range p.Components {
				// D3: only a plate or day regenerate asks for something different; a
				// window run excludes nothing and the variety rules handle repeats.
				if (sc.Kind == ScopePlate || sc.Kind == ScopeDay) && c.IsComposed() && !slices.Contains(j.avoid, c.FoodID) {
					j.avoid = append(j.avoid, c.FoodID)
				}
			}
		}
		// A regenerate keeps each day's eaters (D16): the replaced plates'
		// or, for empty cells, the day's other plates'.
		if sc.Kind != ScopeWindow {
			eatersFrom := closure
			if sc.Kind == ScopeEmptyCells {
				eatersFrom = plates
			}
			j.eaters = dayEaters(eatersFrom, j.target.Cells)
		}
		j.target.PlateIDs, j.target.SessionIDs = j.rows.PlateIDs, slices.Concat(j.rows.SessionIDs, hidden)
		for _, c := range j.target.Cells {
			if p, ok := occupied[idOf(c)]; ok && p.State == plate.StateConfirmed {
				j.kept++
			}
		}
		return nil
	})
	return j, err
}

// errDryRun ends a unit of work that only looks: what it wrote is undone.
var errDryRun = errors.New("dry run")

// dryRun runs fn in a unit of work that is always rolled back. It must not
// run inside another unit of work: a nested InTx joins the outer one, which
// would keep fn's writes.
func (s *Service) dryRun(ctx context.Context, fn func(ctx context.Context) error) error {
	err := s.d.Tx.InTx(ctx, func(ctx context.Context) error {
		if err := fn(ctx); err != nil {
			return err
		}
		return errDryRun
	})
	if errors.Is(err, errDryRun) {
		return nil
	}
	return err
}

// removeDay removes a day scope's draft plates through RemoveMeals, so the
// batches they leave re-anchor (R1) and shrink (D11). A plate that is gone
// or no longer a draft means the plan changed since the scope resolved. A
// re-anchored cook that would make its new day cook more often than allowed
// goes back to its cell on the replanned day (keepCooks, B-3).
func (s *Service) removeDay(ctx context.Context, ids []int64, w window.Window, today time.Time) (plate.MealResult, error) {
	if len(ids) == 0 {
		return plate.MealResult{}, nil
	}
	for _, id := range ids {
		p, err := s.d.Plates.Get(ctx, id)
		if errors.Is(err, domain.ErrNotFound) {
			return plate.MealResult{}, fmt.Errorf("%w: plate %d is gone", domain.ErrStateMismatch, id)
		}
		if err != nil {
			return plate.MealResult{}, err
		}
		if p.State != plate.StateDraft {
			return plate.MealResult{}, fmt.Errorf("%w: plate %d is confirmed", domain.ErrStateMismatch, id)
		}
	}
	res, err := s.d.Plates.RemoveMeals(ctx, ids)
	if err != nil {
		return res, err
	}
	return s.keepCooks(ctx, res, w, today)
}

// keepCooks moves back to its old cell every cook the removal re-anchored
// (R1) onto a day that then has more cooking times than allowed (H2, B-3:
// a replanned day adds no hard issue) or that takes the week's last cooking
// day from the replanned one (movedOpenings): the batch is cooked where it was, on
// the replanned day, for the later meals that eat it. Such a move is dropped
// from res.AlsoChanged. A cook that cannot go back stays moved (the save's
// gate refuses the run then).
func (s *Service) keepCooks(ctx context.Context, res plate.MealResult, w window.Window, today time.Time) (plate.MealResult, error) {
	if !slices.ContainsFunc(res.AlsoChanged, func(m plate.AlsoChanged) bool { return m.What == plate.AlsoCookMoved }) {
		return res, nil
	}
	weeks := []window.Window{w}
	if last := w.End.Format(time.DateOnly); slices.ContainsFunc(res.AlsoChanged, func(m plate.AlsoChanged) bool { return m.What == plate.AlsoCookMoved && m.Date > last }) {
		// The batch feeds the week after too (carryAhead): its days are judged like the window's.
		weeks = append(weeks, window.Window{Start: w.Start.AddDate(0, 0, window.Length), End: w.End.AddDate(0, 0, window.Length)})
	}
	full := map[string]bool{}
	for _, wk := range weeks {
		st, err := s.d.Builder.Build(ctx, wk, today, wk.Start, wk.End)
		if err != nil {
			return res, err
		}
		for _, is := range movedCookH2(st, res.AlsoChanged) {
			full[is.Date] = true
		}
		for _, day := range movedOpenings(st, res.AlsoChanged) {
			full[day] = true
		}
	}
	if len(full) == 0 {
		return res, nil
	}
	kept := res.AlsoChanged[:0:0]
	for _, m := range res.AlsoChanged {
		if m.What == plate.AlsoCookMoved && full[m.Date] {
			from, err := time.Parse(time.DateOnly, m.FromDate)
			if err == nil {
				if _, err := s.d.Plates.PutCookBack(ctx, m.SessionID, plate.CellKey{Date: from, SlotID: m.FromSlotID}); err == nil {
					continue
				}
			}
		}
		kept = append(kept, m)
	}
	res.AlsoChanged = kept
	return res, nil
}

// movedNotes is a run note per batch the save moved, in plain words
// ("Lasagne now cooked Thursday lunch"), from the state the chooser saw.
func movedNotes(st State, moved []plate.AlsoChanged) string {
	lang := noteLang(st.Profile.Locale)
	notes := make([]string, 0, len(moved))
	for _, m := range moved {
		name := fmt.Sprintf("#%d", m.SessionID)
		if i := slices.IndexFunc(st.Sessions, func(ss Session) bool { return ss.ID == m.SessionID }); i >= 0 {
			if f, ok := st.Foods[st.Sessions[i].FoodID]; ok {
				name = f.Name
			}
		}
		d, err := time.Parse(time.DateOnly, m.Date)
		if err != nil {
			continue
		}
		notes = append(notes, fmt.Sprintf(texts[lang][textCookMoved], name, weekdays[lang][d.Weekday()], slotWord(st, m.SlotID, lang)))
	}
	return joinNotes(notes...)
}

// dayInWindow is a day scope's date: in w and not before today.
func dayInWindow(w window.Window, today, d time.Time) (time.Time, error) {
	date := dateOnly(d)
	if !w.Contains(date) || date.Before(today) {
		return time.Time{}, fmt.Errorf("%w: day %s", domain.ErrInvalidScope, date.Format(time.DateOnly))
	}
	return date, nil
}

// dayDrafts are the draft plates of plates dated date.
func dayDrafts(plates []plate.Plate, date time.Time) []plate.Plate {
	var out []plate.Plate
	for _, p := range plates {
		if p.Date.Equal(date) && p.State == plate.StateDraft {
			out = append(out, p)
		}
	}
	return out
}

// dayEaters maps each date of cells to the most eaters a plate of that date
// has; nil without such plates.
func dayEaters(plates []plate.Plate, cells []plate.CellKey) map[string]float64 {
	var out map[string]float64
	for _, p := range plates {
		if !slices.ContainsFunc(cells, func(c plate.CellKey) bool { return c.Date.Equal(p.Date) }) {
			continue
		}
		if out == nil {
			out = map[string]float64{}
		}
		d := p.DateString()
		out[d] = max(out[d], p.Eaters)
	}
	return out
}

// scopePlate loads a plate a scope names: it must be a draft dated in the
// window from today on.
func (s *Service) scopePlate(ctx context.Context, w window.Window, today time.Time, id int64) (*plate.Plate, error) {
	p, err := s.d.Plates.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if p.State == plate.StateConfirmed {
		return nil, fmt.Errorf("%w: plate %d", domain.ErrScopeConfirmed, id)
	}
	if !w.Contains(p.Date) || p.Date.Before(today) {
		return nil, fmt.Errorf("%w: plate %d is outside the window or past", domain.ErrInvalidScope, id)
	}
	return p, nil
}

// excludeVariants adds the other recipes of the variant groups of j.exclude to
// it: a recipe and its variants are one dish (VAR-3).
func (s *Service) excludeVariants(ctx context.Context, j *job) error {
	foods, err := s.d.FoodRows.LookupByIDs(ctx, j.exclude)
	if err != nil {
		return err
	}
	for _, id := range slices.Clone(j.exclude) {
		g := groupOf(foods[id])
		if g == 0 {
			continue
		}
		variants, err := s.d.FoodRows.Siblings(ctx, g, id)
		if err != nil {
			return err
		}
		for _, v := range variants {
			j.exclude = append(j.exclude, v.ID)
		}
	}
	return nil
}

// leftoverBatches returns the batches p eats when all of them cook elsewhere;
// none when p has no composed component or one of its batches cooks at p's cell.
func (s *Service) leftoverBatches(ctx context.Context, p *plate.Plate) ([]*plate.SessionView, error) {
	var out []*plate.SessionView
	for _, c := range p.Components {
		if c.CookSessionID == nil {
			continue
		}
		v, err := s.d.Plates.Session(ctx, *c.CookSessionID)
		if err != nil {
			return nil, err
		}
		if v.CookCell().Equal(p.Cell()) {
			return nil, nil
		}
		out = append(out, v)
	}
	return out, nil
}

// resolveSide targets a side component's session and every plate eating it;
// the plates stay (D6 "different side").
func (s *Service) resolveSide(ctx context.Context, w window.Window, today time.Time, componentID int64, j *job) error {
	row, err := s.d.Plates.GetComponent(ctx, componentID)
	if err != nil {
		return err
	}
	p, err := s.scopePlate(ctx, w, today, row.PlateID)
	if err != nil {
		return err
	}
	// The plate's components carry the food's role.
	i := slices.IndexFunc(p.Components, func(c plate.PlateComponent) bool { return c.ID == componentID })
	if i < 0 {
		return fmt.Errorf("%w: component %d", domain.ErrNotFound, componentID)
	}
	pc := p.Components[i]
	if pc.CookSessionID == nil || pc.FoodRole == nil || !sideRole(food.Role(*pc.FoodRole)) {
		return fmt.Errorf("%w: component %d is not a side", domain.ErrInvalidScope, componentID)
	}
	v, err := s.d.Plates.Session(ctx, *pc.CookSessionID)
	if err != nil {
		return err
	}
	sw := &SideSwap{FoodID: v.FoodID, Role: food.Role(*pc.FoodRole), CookDate: v.CookDate, CookSlotID: v.CookSlotID, Portions: v.Portions, FrozenPortions: v.FrozenPortions}
	// The new side cooks on the old one's cell, so that cell is in the
	// target (H6) even when no plate eats there.
	cells := []plate.CellKey{v.CookCell()}
	for _, l := range v.Links {
		sw.Plates = append(sw.Plates, SidePlate{PlateID: l.PlateID, Date: l.Cell.Date, SlotID: l.Cell.SlotID, Eaters: l.Eaters, PerEater: l.PerEater})
		if !l.Cell.Equal(v.CookCell()) {
			cells = append(cells, l.Cell)
		}
	}
	for _, c := range cells {
		j.target.Cells = append(j.target.Cells, c)
		j.from, j.to = minDate(j.from, c.Date), maxDate(j.to, c.Date)
	}
	j.side = sw
	j.rows = plate.RowSet{SessionIDs: []int64{v.ID}}
	j.target.SessionIDs = j.rows.SessionIDs
	j.avoid = []int64{v.FoodID}
	return nil
}

// scopeRecord is a run's scope_json: the request's scope, its closure
// expansion and the confirmed plates on its cells (D6).
type scopeRecord struct {
	Kind          ScopeKind          `json:"kind"`
	Date          string             `json:"date,omitempty"`
	PlateID       int64              `json:"plate_id,omitempty"`
	ComponentID   int64              `json:"component_id,omitempty"`
	From          string             `json:"from,omitempty"`
	To            string             `json:"to,omitempty"`
	PlateIDs      []int64            `json:"plate_ids"`
	SessionIDs    []int64            `json:"session_ids"`
	KeptConfirmed int                `json:"kept_confirmed"`
	EatersByDate  map[string]float64 `json:"eaters_by_date,omitempty"`
	ExploreQuota  int                `json:"explore_quota,omitempty"`
	// Light are the light requests the run was started with.
	Light []LightIntent `json:"light,omitempty"`
	// AlsoChanged are the batches outside a day scope its removal moved
	// (R1), and Undo the save's revert token; both are set when the run
	// saved.
	AlsoChanged []plate.AlsoChanged `json:"also_changed,omitempty"`
	Undo        *plate.Undo         `json:"undo,omitempty"`
	// WishLines is how many lines at the top of the notes are about the wish.
	WishLines int `json:"wish_lines,omitempty"`
}

func (j job) record() scopeRecord {
	r := scopeRecord{
		Kind: j.scope.Kind, PlateID: j.scope.PlateID, ComponentID: j.scope.ComponentID,
		PlateIDs: nonNil(j.rows.PlateIDs), SessionIDs: nonNil(j.rows.SessionIDs), KeptConfirmed: j.kept,
		EatersByDate: j.eaters, ExploreQuota: j.exploreQuota, Light: j.light,
	}
	if j.scope.Kind == ScopeDay {
		r.Date = j.scope.Date.Format(time.DateOnly)
	}
	if !j.scope.From.IsZero() {
		r.From = j.scope.From.Format(time.DateOnly)
	}
	if !j.scope.To.IsZero() {
		r.To = j.scope.To.Format(time.DateOnly)
	}
	return r
}

func nonNil(ids []int64) []int64 {
	if ids == nil {
		return []int64{}
	}
	return ids
}

// execute runs a started generation to its end and finishes its run. A
// panic ends the run as an error instead of the process. The window stays
// reserved until the run row is finished, and is freed even if that fails.
func (s *Service) execute(ctx context.Context, run Run, j job) {
	defer s.d.Progress.finish(run.ID())
	tctx, cancel := context.WithTimeout(ctx, s.d.RunTimeout)
	defer cancel()
	end := func() (end RunEnd) {
		defer func() {
			if r := recover(); r != nil {
				s.d.Logger.ErrorContext(ctx, "plan.generate panic", "run_id", run.ID(), "panic", r, "stack", string(debug.Stack()))
				end = RunEnd{Status: airun.StatusError, ErrorKey: "error.server"}
			}
		}()
		var staged []int64
		staged, j.findNotes = s.stage(tctx, j)
		defer s.settle(ctx, j, staged) // also after a panic in generate
		return s.generate(tctx, run.ID(), j)
	}()
	if end.Status == airun.StatusError && s.base.Err() != nil {
		end.ErrorKey = "error.server" // interrupted by Shutdown
	}
	run.Finish(ctx, end)
}

// stage adds ready finds for a window generation's new dishes (FIND-3) and
// returns the notes on the ready ones it left for later. A failure plans
// without them.
func (s *Service) stage(ctx context.Context, j job) ([]int64, []string) {
	if s.d.Finds == nil || j.kind != airun.KindGenerate || j.exploreQuota <= 0 {
		return nil, nil
	}
	ids, notes, err := s.d.Finds.Stage(ctx, j.exploreQuota, j.w.Start)
	if err != nil {
		s.d.Logger.WarnContext(ctx, "plan.finds stage failed", "error", err)
	}
	return ids, notes
}

// settle returns the staged finds the window's plates do not eat.
func (s *Service) settle(ctx context.Context, j job, staged []int64) {
	if len(staged) == 0 {
		return
	}
	eaten := map[int64]bool{}
	plates, err := s.d.PlateRows.ListByDateRange(ctx, j.w.Start, j.w.End)
	if err != nil {
		s.d.Logger.WarnContext(ctx, "plan.finds settle read failed", "error", err)
	}
	for _, p := range plates {
		for _, c := range p.Components {
			eaten[c.FoodID] = true
		}
	}
	if err := s.d.Finds.Settle(ctx, j.w.Start, staged, func(id int64) bool { return eaten[id] }); err != nil {
		s.d.Logger.WarnContext(ctx, "plan.finds settle failed", "error", err)
	}
}

// generate is the pipeline of spec §6.1 after the run started: resolve
// cells and apply routines, build the context, choose, check, persist
// atomically (D10) and score.
func (s *Service) generate(ctx context.Context, runID int64, j job) RunEnd {
	// Every run that got as far as the base plan ends with one closing
	// plan.evaluation: `after` once saved, else the last proposal (or the
	// unchanged plan) as `final_proposal` with the run's status, also when
	// the run panics.
	var base State
	var haveBase, closed bool
	var last Proposal // the chooser's last proposal, partial on its error
	closeStatus, closeStage := "panic", ""
	defer func() {
		if haveBase && !closed {
			RecordFinalProposal(ctx, closeStatus, closeStage, func() Evaluation {
				return Evaluate(Merge(base, j.target, last), j.target)
			})
		}
	}()
	fail := func(stage string, err error) RunEnd {
		key, _ := domain.MessageKey(err, "plan")
		closeStatus, closeStage = "error", stage
		// database/sql rolls a transaction back when the context ends, so a
		// later statement on it fails with "statement is closed", not the
		// context error: the run's own deadline decides. Saving runs on its
		// own budget (saveCtx), so the run's deadline says nothing about it.
		if errors.Is(err, context.DeadlineExceeded) || (stage != "saving" && errors.Is(ctx.Err(), context.DeadlineExceeded)) {
			key, closeStatus = keyTimeout, "timeout"
		}
		s.d.Logger.WarnContext(ctx, "plan.generate failed", "run_id", runID, "stage", stage, "error", err)
		return RunEnd{Status: airun.StatusError, ErrorKey: key}
	}
	started := time.Now()
	stage := func(st Stage, extra ...any) {
		s.d.Progress.setStage(runID, st)
		s.logStage(ctx, runID, started, st, extra...)
	}
	s.logStage(ctx, runID, started, StageResolving)
	var routine []plate.SnapshotPlate
	var stored []LightIntent
	// sideOpen are the hard issues a side swap's plan already had (PL1): only a
	// new one stops the swap.
	sideOpen := map[string]bool{}
	// startH8 counts the dish-variety violations open before the run (S1).
	startH8 := 0
	// startOpen are the hard issues open before the run (SF1 (a): a day
	// replan may leave them as they were).
	var startOpen []Issue
	build := func(ctx context.Context) error {
		st, err := s.d.Builder.Build(ctx, j.w, j.today, j.from, j.to)
		if err != nil {
			return err
		}
		stored = st.Light
		st.Light = MergeLight(stored, j.light)
		startH8 = startVarietyRepeats(st, j.target)
		startOpen = openHard(st, j.target)
		if j.side != nil {
			for _, is := range openHard(st, j.target) {
				sideOpen[hardKey(is)] = true
			}
		}
		base = Merge(st, j.target, Proposal{})
		base.keepApart = isHeuristic(j.chooser)
		base.coldCounts = true
		routine, err = s.d.Builder.ApplyRoutines(ctx, &base, j.target, func(d time.Time) float64 {
			if n := j.eaters[d.Format(time.DateOnly)]; n > 0 {
				return n
			}
			return base.Profile.HouseholdPortions
		})
		return err
	}
	var err error
	var dryRemoval plate.MealResult
	if j.scope.Kind == ScopeDay {
		// The chooser plans on the plan as it will be once the day's drafts
		// are gone: batches re-anchored, shrunk or deleted. The removal is
		// rolled back; the save repeats it, so a failed run changes nothing.
		err = s.dryRun(ctx, func(ctx context.Context) error {
			res, err := s.removeDay(ctx, j.rows.PlateIDs, j.w, j.today)
			if err != nil {
				return changedDuringRun(err)
			}
			dryRemoval = res
			return build(ctx)
		})
	} else {
		err = s.d.Tx.InTx(ctx, build)
	}
	if err != nil {
		return fail("resolving", err)
	}
	haveBase = true

	// Without an empty plan cell (a side swap aside) there is nothing to
	// choose, so no chooser runs: an LLM call would plan nothing at a cost.
	cin := ChooseInput{
		State: base, Target: j.target, EatersByDate: j.eaters, ExploreQuota: j.exploreQuota,
		Avoid: j.avoid, AvoidBatches: j.avoidBatches, Exclude: j.exclude, Side: j.side, Instruction: j.instruction, Locale: base.Profile.Locale,
		Stage: func(st Stage) { stage(st) }, Logger: s.d.Logger,
	}
	if n, limited := base.weekCookLimit(); limited {
		cin.MaxCookDays = n
	}
	lang := noteLang(base.Profile.Locale)
	var wishRead, wishNote string
	var wishFailed bool
	if j.wish && strings.TrimSpace(j.instruction) != "" && j.side == nil {
		var c Constraints
		c, wishNote, wishFailed = s.readWish(ctx, base, j.instruction)
		wishRead = readNote(c, lang)
		base.Light = MergeLight(base.Light, c.Light)
		j.light = MergeLight(j.light, c.Light)
		for d, n := range c.Eaters {
			if j.eaters == nil {
				j.eaters = map[string]float64{}
			}
			j.eaters[d] = n
		}
		if c.Quick != nil {
			base.MaxMinutes = quickCells(base, *c.Quick)
		}
		base = base.WithFoodRules(c.Rules)
		if c.MaxCookDays > 0 {
			// The wish's cooking days stand for the setting's in this run: more
			// of them lift the hard limit, fewer aim under it.
			cin.MaxCookDays, base.WishCookDays = c.MaxCookDays, c.MaxCookDays
		}
		cin.State, cin.EatersByDate, cin.wishRead, cin.wishLight = base, j.eaters, !wishFailed, c.Light
	} else if strings.TrimSpace(j.instruction) != "" && j.side == nil && isHeuristic(j.chooser) {
		wishNote = wishTexts[lang] // no model read it
	}
	if j.side != nil || hasOpenCell(base, j.target) {
		stage(StageChoosing)
		last, err = j.chooser.Choose(ctx, cin)
		if err != nil {
			return fail("choosing", err)
		}
	}

	// finishPlan finishes a chooser's proposal: the portion cap, the week's meat
	// budget and fish meal, and for a model's plan the quantities in Go.
	finishPlan := func(ch Chooser, last Proposal) (prop Proposal, runLog map[string]any) {
		prop, capNotes := capPortions(base, last)
		chooserNotes, orig := prop.Notes, prop
		own := orig.Own
		if !orig.OwnSet {
			own = orig.Notes
		}
		// The model's own sentence goes through the reply rewriter the chat uses.
		own = plainwords.Reply(own)
		if j.side != nil && !isHeuristic(ch) {
			// The chooser's own lines are for the model: the note says them in the household's words.
			prop.Notes = joinNotes(slices.Concat([]string{own}, capNotes, newRepairer(cin, prop).openNotes(lang))...)
			return prop, map[string]any{"chooser_notes": chooserNotes}
		}
		// The week's meat stays within its budget and holds a fish meal whenever a
		// verified swap exists, whatever the chooser left. A model's plan also gets
		// its quantities finished in Go (portions, a side, add-ons), the way the
		// heuristic sets its own: the same steps evaluate_plan showed the model.
		if j.side == nil {
			var finishNotes []string
			if isHeuristic(ch) {
				// KR7: a meal the cooking cap left empty takes a cold plate or the day's dish.
				prop, finishNotes = fillEmptyMeals(cin, prop, startOpen)
				dayProp, dayNotes := guardDayMains(base, j.target, prop, idSet(j.exclude))
				prop, finishNotes = dayProp, append(finishNotes, dayNotes...)
				if len(dayNotes) > 0 {
					// A dish changed under the heuristic's quantities: set them again.
					var balNotes []string
					prop, balNotes = balancePlan(cin, prop)
					finishNotes = append(finishNotes, balNotes...)
				}
				var weekNotes []string
				prop, weekNotes = guardWeek(base, j.target, prop, idSet(j.exclude), cin.wantsFish(), sidePickerFor(cin, prop))
				finishNotes = append(finishNotes, weekNotes...)
				// A wish's time limit outlives the week guard's swaps (V72).
				var quickNotes []string
				prop, quickNotes = fixQuickBalanced(cin, prop)
				finishNotes = append(finishNotes, quickNotes...)
				// The finishing steps may leave a repeat the variety weeks forbid
				// (H8); the repair keeps a wish's limit (h2-planner-00).
				var varietyNotes []string
				prop, varietyNotes = fixVariety(cin, prop)
				finishNotes = append(finishNotes, varietyNotes...)
				// A swapped main does not keep a filler picked for the old one;
				// the day is lifted again with fillers that fit the new main.
				if kept := dropMisfitAdds(base, j.target, prop); !slices.EqualFunc(kept.Plates, prop.Plates, func(a, b ProposedPlate) bool { return len(a.Components) == len(b.Components) }) {
					var balNotes []string
					prop, balNotes = balancePlan(cin, kept)
					finishNotes = append(finishNotes, balNotes...)
				}
				prop = refitBands(cin, prop)
				if j.scope.Kind == ScopeWindow {
					// Every pass so far worked on a cell or a day: the week as a
					// whole is fitted to the calorie and macro goals last.
					var fitNotes []string
					prop, fitNotes = fitWeek(cin, prop)
					finishNotes = append(finishNotes, fitNotes...)
				}
				prop = carryAhead(base, j.target, prop)
			} else {
				prop, finishNotes = finishProposal(cin, prop)
			}
			// The saved note says what the plan is, computed from it; the lines
			// of the passes stay in the run log.
			prop.Notes = joinNotes(append([]string{own}, savedPlanNotes(cin, orig, prop)...)...)
			runLog = map[string]any{"chooser_notes": chooserNotes, "changes": append(slices.Clone(capNotes), finishNotes...)}
			// A plan that still breaks a hard rule says what the model left open and
			// the finishing did not change (a cold plate it added has its own line).
			if !isHeuristic(ch) && len(openHard(Merge(base, j.target, prop), j.target)) > 0 {
				left := newRepairer(cin, orig).openNotes(lang)
				prop.Notes = joinNotes(append([]string{prop.Notes}, slices.DeleteFunc(newRepairer(cin, prop).openNotes(lang), func(l string) bool { return !slices.Contains(left, l) })...)...)
			}
		} else if len(capNotes) > 0 {
			prop.Notes = joinNotes(append([]string{prop.Notes}, capNotes...)...)
		}
		return prop, runLog
	}
	// underDayLimit gives the finished plan of a heuristic run way to the one made
	// without the day's dish limit.
	underDayLimit := func(prop Proposal, runLog map[string]any, last Proposal) (Proposal, map[string]any, Proposal) {
		if _, limited := base.Settings.dayDishLimit(); !limited || !isHeuristic(j.chooser) || j.side != nil {
			return prop, runLog, last
		}
		// S12 ranks last and the finishing steps ran under it too: the finished
		// plan gives way to the one made without the day's limit where it loses
		// anything against that.
		lost, dropped := last.dayLost, false
		limitedBase, limitedIn := base, cin
		cin.noAhead = true // the limit goes before a want only an earlier cook meets
		base.Settings.MaxDishMealsPerDay, cin.State.Settings.MaxDishMealsPerDay = NoDayDishLimit, NoDayDishLimit
		if plast, perr := j.chooser.Choose(ctx, cin); perr == nil {
			pprop, plog := finishPlan(j.chooser, plast)
			got, free := dayCostOf(limitedIn, prop, false), dayCostOf(limitedIn, pprop, false)
			if more := got.lost(free); len(more) > 0 || got.repeats > free.repeats {
				prop, runLog, last, dropped = pprop, plog, plast, true
				if got.repeats < free.repeats {
					lost = more
				}
			}
		}
		base, cin = limitedBase, limitedIn
		// Of two heuristic.choices steps the second is the plan without the limit.
		runLog["day_limit_dropped"] = dropped
		runLog["day_repeats"] = dayRepeats(Merge(base, j.target, prop), j.target, lost, dropped)
		return prop, runLog, last
	}
	// settled finishes a chooser's proposal. One that cooks a dish the day before gives
	// way to the plan without that cook, finished as it would be alone, unless it still
	// holds against it.
	settled := func(ch Chooser, last Proposal) (Proposal, map[string]any, Proposal) {
		prop, runLog := finishPlan(ch, last)
		if last.plain == nil {
			return underDayLimit(prop, runLog, last)
		}
		pprop, plog := finishPlan(ch, *last.plain)
		pprop, plog, plast := underDayLimit(pprop, plog, *last.plain)
		if !cin.aheadHolds(prop, pprop) {
			return pprop, plog, plast
		}
		if _, limited := plog["day_repeats"]; limited {
			runLog["day_limit_dropped"] = false
			runLog["day_repeats"] = dayRepeats(Merge(base, j.target, prop), j.target, last.dayLost, false)
		}
		return prop, runLog, last
	}
	// withinWish gives a finished heuristic plan way to the one made without the
	// wish for the same dish on several days (State.SameDish) where that one breaks
	// fewer hard rules, leaves fewer days under the energy floor or fewer meals
	// empty. A clean plan is never made twice.
	withinWish := func(ch Chooser, prop Proposal, runLog map[string]any, last Proposal) (Proposal, map[string]any, Proposal) {
		if !isHeuristic(ch) || j.side != nil || !base.wishesRun(j.target) {
			return prop, runLog, last
		}
		with := wishCost(Merge(base, j.target, prop), j.target)
		if with == [3]int{} {
			return prop, runLog, last
		}
		wishBase, wishIn, dropped := base, cin, false
		base.SameDish, base.AheadRun = nil, nil
		cin.State = base
		if plast, perr := ch.Choose(ctx, cin); perr == nil {
			pprop, plog, plast := settled(ch, plast)
			without := wishCost(Merge(base, j.target, pprop), j.target)
			if dropped = slices.Compare(without[:], with[:]) < 0; dropped {
				prop, runLog, last = pprop, plog, plast
				prop.Notes = joinNotes(prop.Notes, wishDroppedNote(wishBase, with, without, noteLang(cin.Locale)))
			}
		}
		base, cin = wishBase, wishIn
		runLog["same_dish_dropped"] = dropped
		return prop, runLog, last
	}
	prop, runLog, last := settled(j.chooser, last)
	prop, runLog, last = withinWish(j.chooser, prop, runLog, last)
	// One dish that comes again too soon (H8) and the run saves nothing. Food rules
	// can leave a meal no other: the walk runs again and those meals take no such
	// dish, then no lunch and dinner, on the last walk no meal at all.
	for n := 1; len(base.foodRules) > 0 && isHeuristic(j.chooser) && j.side == nil && n <= ruleWalks; n++ {
		cells := repeatCells(Merge(base, j.target, prop), j.target)
		if len(cells) <= startH8 {
			break
		}
		if x := newIndex(base, j.target); n >= ruleWalks-1 {
			for _, c := range j.target.Cells {
				if n == ruleWalks || x.mealOf(c.SlotID) == mealFull {
					cells = append(cells, c)
				}
			}
		}
		if cin.noRepeat == nil {
			cin.noRepeat = map[cellID]bool{}
		}
		for _, c := range cells {
			cin.noRepeat[idOf(c)] = true
		}
		plast, perr := j.chooser.Choose(ctx, cin)
		if perr != nil {
			break
		}
		prop, runLog, last = settled(j.chooser, plast)
		prop, runLog, last = withinWish(j.chooser, prop, runLog, last)
	}
	// fillsRan says KR7's fallbacks (fillEmptyMeals) ran on the plan kept.
	fillsRan := isHeuristic(j.chooser)
	// PL1b: a plan with a hard rule still open is never the result of a run:
	// the heuristic plans it again and the notes say so.
	if open := openHard(Merge(base, j.target, prop), j.target); !isHeuristic(j.chooser) && len(open) > 0 && j.side == nil {
		hc := s.d.Choosers[airun.ChooserHeuristic]
		if hc == nil {
			hc = Heuristic{}
		}
		stage(StageChoosing)
		if hlast, herr := hc.Choose(ctx, cin); herr == nil {
			hprop, hlog, hlast := settled(hc, hlast)
			hprop, hlog, hlast = withinWish(hc, hprop, hlog, hlast)
			if hopen := openHard(Merge(base, j.target, hprop), j.target); len(hopen) < len(open) {
				w := noteTexts[lang]
				what := w.modelEmpty
				if rules := openRulesIn(open, lang); rules != "" {
					what = fmt.Sprintf(w.modelBroke, rules)
				}
				hprop.Notes = joinNotes(hprop.Notes, fmt.Sprintf(w.modelPlan, what))
				prop, runLog, last, fillsRan = hprop, hlog, hlast, true
			}
		}
	}
	// KR7 (v1 OQ6, v1.2): a day replan that can only end with the same main at
	// both meals, where H8 is triggered by it (not relaxed, not outside the
	// variety window), saves nothing and says so.
	if j.scope.Kind == ScopeDay && j.side == nil {
		x := newIndex(Merge(base, j.target, prop), j.target)
		h8 := openHard(Merge(base, j.target, prop), j.target)
		for _, d := range x.days {
			if !d.Equal(j.scope.Date) {
				continue
			}
			if _, _, other, ok := x.sameMainPair(d); ok && slices.ContainsFunc(h8, func(is Issue) bool {
				return is.Rule == "H8" && is.Params["food_id"] == other
			}) {
				closeStatus, closeStage = "error", "checking"
				return RunEnd{
					Status: airun.StatusError, ErrorKey: keyDayRepeat,
					Notes: joinNotes(prop.Notes, fmt.Sprintf(noteTexts[lang].notSaved, fmt.Sprintf(noteTexts[lang].dayRepeat, wishRuleWords[lang].say(base.Foods[other].Name)))),
				}
			}
		}
	}
	// KR7 (tune-v2c g2-replan-01): a day replan never leaves a meal of the day
	// empty or the day under its minimum; when no fallback filled it
	// (fillEmptyMeals), nothing is saved and the notes say what stays open.
	if j.scope.Kind == ScopeDay && j.side == nil {
		if why := emptyDayMeals(Merge(base, j.target, prop), j.target, j.scope.Date, startOpen, fillsRan); why != "" {
			closeStatus, closeStage = "error", "checking"
			return RunEnd{Status: airun.StatusError, ErrorKey: keyDayMealEmpty, Notes: fmt.Sprintf(noteTexts[lang].notSaved, why)}
		}
	}
	// B-3: removing the day's plates re-anchors the batches they cooked for
	// later meals (R1). A cook that lands on a day which then cooks more often
	// than allowed is an H2 the target's Check never sees (it judges the
	// replanned day only): the run saves nothing and says so.
	if j.scope.Kind == ScopeDay && j.side == nil {
		if moved := movedCookH2(Merge(base, j.target, prop), dryRemoval.AlsoChanged); len(moved) > 0 {
			closeStatus, closeStage = "error", "checking"
			return RunEnd{
				Status: airun.StatusError, ErrorKey: keyHardRuleOpen,
				Notes: fmt.Sprintf(noteTexts[lang].notSavedRule, openRulesIn(moved, lang)),
			}
		}
	}
	// PL1b/CC14: when the plan is final and a hard rule is still open the run
	// does not save it, whichever chooser planned it: it ends in error naming
	// the rule, and the drafts stay as they are. An empty cell nothing can fill
	// is not a rule broken (that plan is partial), nor is the heuristic's H9
	// floor no recipe reaches (partial, the notes say so).
	// S1 (V73): dish variety alone never stops a replan that fits the energy
	// rules: the best week is saved when it leaves no more variety repeats open
	// than the plan had, and the notes name each one.
	still := slices.DeleteFunc(openHard(Merge(base, j.target, prop), j.target), func(is Issue) bool {
		return is.Code == CodeMissingPlate || (is.Code == CodeKcalBelowFloor && isHeuristic(j.chooser))
	})
	// A break the user accepted, on rows the run keeps, never stops it.
	still = s.withoutAccepted(ctx, j.w.Start, startOpen, still)
	// An allergen, a never item, a dish outside the diet, meat over the week's
	// limit, a cook on a day without cooking or too many cooking days on a routine or kept meal is the
	// user's choice there, not the run's: it stays open, and the notes name it.
	// told are the open rules a line of the note names, by hardKey.
	told := map[string]bool{}
	for _, is := range still {
		told[hardKey(is)] = is.SlotID != nil || is.Code == CodeMeatDaysExceeded // a pinned batch with no meal is not named
	}
	still, keptNote := unplannedHouseholdBreaks(Merge(base, j.target, prop), prop, still, base.Profile.Locale)
	if keptNote != "" {
		prop.Notes = joinNotes(prop.Notes, keptNote)
	}
	if j.side == nil && varietyOnlyKept(still, startH8) {
		prop.Notes = joinNotes(prop.Notes, varietyKeptNote(Merge(base, j.target, prop), still))
		still = nil
	}
	if len(still) > 0 && (j.side == nil || slices.ContainsFunc(still, func(is Issue) bool { return !sideOpen[hardKey(is)] })) {
		closeStatus, closeStage = "error", "checking"
		return RunEnd{
			Status: airun.StatusError, ErrorKey: keyHardRuleOpen,
			Notes: fmt.Sprintf(noteTexts[lang].notSavedRule, openRulesIn(still, lang)),
		}
	}
	for _, is := range still {
		told[hardKey(is)] = false
	}
	merged := Merge(base, j.target, prop)
	prop.Notes = joinNotes(append([]string{prop.Notes}, standingRuleNotes(merged, j.target, lang)...)...)
	// The wish comes first: how it was read, what of it was not met, what not used.
	wishLines := append([]string{wishRead}, foodRuleNotes(merged, j.target, lang)...)
	if cin.wishRead {
		wishLines = append(wishLines, mealNote(merged, j.target, lang))
	}
	wishLines = append(append(wishLines, weekWishLine(merged, lang)), prop.wishNotes...)
	wish := joinNotes(append(wishLines, wishNote)...)
	prop.Notes = joinNotes(append([]string{wish, prop.Notes}, j.findNotes...)...)
	issues := savedIssues(Check(merged, j.target))
	stage(StageChecking, issueAttrs(issues)...)

	snap := ToSnapshot(prop, base)
	// proposal_sessions are the chooser's; the run API's counts.sessions are the
	// persisted ones, routine plates' sessions included.
	stage(StageSaving, "plates", len(snap.Plates)+len(routine), "routine_plates", len(routine), "proposal_sessions", len(snap.Sessions))
	snap.Plates = append(routine, snap.Plates...)
	// Saving has its own budget: a proposal ready at the run's deadline is
	// still written.
	saveCtx, cancelSave := context.WithTimeout(context.WithoutCancel(ctx), saveTimeout)
	defer cancelSave()
	gen := actor.With(saveCtx, actor.Generator, runID)
	var moved []plate.AlsoChanged
	undo, err := s.d.Plates.Recorded(gen, func(ctx context.Context) error {
		switch {
		case j.scope.Kind == ScopeDay:
			res, err := s.removeDay(ctx, j.rows.PlateIDs, j.w, j.today)
			if err != nil {
				return err
			}
			// The chooser planned on the dry run's plan. A removal that
			// shrinks other batches or moves other cooks differently means a
			// plate of an affected batch changed since.
			if !reflect.DeepEqual(res.Removed, dryRemoval.Removed) || !reflect.DeepEqual(res.AlsoChanged, dryRemoval.AlsoChanged) {
				return fmt.Errorf("%w: the day's batches changed", domain.ErrPlanChanged)
			}
			moved = res.AlsoChanged
		case !j.rows.Empty():
			if _, err := s.d.Plates.RemoveDrafts(ctx, j.rows, j.cooked...); err != nil {
				return err
			}
		}
		if _, err := s.d.Plates.Apply(ctx, snap, plate.ApplyOptions{OnConflict: plate.ConflictFail}); err != nil {
			return err
		}
		// The light requests the plan now stands under are kept for the
		// board, the chat and later runs.
		return s.d.Light.Replace(ctx, j.today, LightDates(UnionLight(stored, merged.Light)), merged.Light)
	})
	if err != nil {
		return fail("saving", changedDuringRun(err))
	}

	if s.d.Settle != nil {
		if err := s.d.Settle(saveCtx, j.today); err != nil {
			s.d.Logger.WarnContext(ctx, "plan.run.settle failed", "error", err)
		}
	}
	// The closing evaluation reads the saved plan back, as the board will.
	closed = true
	s.recordAfter(ctx, j, runLog)
	score := ComputeScore(merged, j.target, issues, j.exploreQuota)
	violations := violationsOf(issues)
	end := RunEnd{Status: airun.StatusOK, Notes: joinNotes(prop.Notes, movedNotes(base, moved)), RepairAttempts: prop.RepairAttempts}
	if len(violations) > 0 {
		end.Status = airun.StatusPartial
		if openRulesIn(violations, lang) != "" {
			end.ErrorKey = keyHardRuleOpen
		}
		// The day minimum (floorNote) and the breaks of kept meals have a line.
		untold := slices.DeleteFunc(slices.Clone(violations), func(is Issue) bool {
			return told[hardKey(is)] || (is.Code == CodeKcalBelowFloor && j.side == nil)
		})
		if open := openRulesIn(untold, lang); open != "" {
			end.Notes = joinNotes(end.Notes, fmt.Sprintf(noteTexts[lang].stillOpen, open))
		}
	}
	if wishFailed && end.Status == airun.StatusOK {
		end.Status = airun.StatusPartial // the wish was not read: not a silent success
	}
	// The run's scope now also says what moved outside it and how to take
	// the save back (day and plate scopes, and the fill of a re-plan).
	rec := j.record()
	rec.AlsoChanged = moved
	if wish != "" {
		rec.WishLines = strings.Count(wish, "\n") + 1
	}
	if (j.scope.Kind == ScopeDay || j.scope.Kind == ScopePlate || j.scope.Kind == ScopeEmptyCells) && undo.FirstEventID > 0 {
		rec.Undo = &undo
	}
	rj, err := json.Marshal(rec)
	if err != nil {
		return fail("scoring", err)
	}
	end.ScopeJSON = string(rj)
	vj, err := json.Marshal(violations)
	if err != nil {
		return fail("scoring", err)
	}
	sj, err := json.Marshal(score)
	if err != nil {
		return fail("scoring", err)
	}
	end.ViolationsJSON, end.ScoreJSON = string(vj), string(sj)
	s.d.Logger.InfoContext(ctx, "plan.run.stage", append(runAttrs(ctx, runID),
		"stage", "done", "elapsed_ms", time.Since(started).Milliseconds(),
		"status", end.Status, "repair_attempts", end.RepairAttempts,
		"violations", len(violations), "score", end.ScoreJSON)...)
	return end
}

// startVarietyRepeats counts the dish-variety repeats of the start plan as the
// merged state of the run judges them: the persisted check downgrades a repeat
// inside the plan window, or of a named dish, to a warning, while a merged
// state keeps the violation, so all three codes count (review fix).
func startVarietyRepeats(st State, t Target) int {
	n := 0
	for _, is := range Check(st, t) {
		if is.Rule == "H8" && (is.Code == CodeVarietyRepeat || is.Code == CodeVarietyRepeatWeek || is.Code == CodeVarietyRepeatNamed) {
			n++
		}
	}
	return n
}

// varietyOnlyKept: the open hard issues are dish-variety repeats only, no
// more than the plan had before the run (S1): the week is saved.
func varietyOnlyKept(still []Issue, startH8 int) bool {
	return len(still) > 0 && len(still) <= startH8 && !slices.ContainsFunc(still, func(is Issue) bool { return is.Rule != "H8" })
}

// varietyKeptNote names each dish a saved replan still repeats too soon (S1):
// no more than the plan repeated before the run.
func varietyKeptNote(s State, h8 []Issue) string {
	lang := noteLang(s.Profile.Locale)
	w, rw := noteTexts[lang], wishRuleWords[lang]
	var parts []string
	for _, is := range h8 {
		part := rw.say(foodName(s, int64(anyF(is.Params["food_id"]))))
		if is.Date != "" {
			part = fmt.Sprintf(w.keptRepeatPart, part, dateOf(is.Date).Format(rw.date))
		}
		if !slices.Contains(parts, part) {
			parts = append(parts, part)
		}
	}
	return fmt.Sprintf(w.keptRepeat, strings.Join(parts, ", "))
}

// openRulesIn names the hard rules a plan still breaks in the words of a note,
// each once with the days it breaks it on. An empty cell (missing_plate) is not
// named: it is the plan still being built, or a meal nothing can fill.
func openRulesIn(violations []Issue, lang string) string {
	days := map[string][]string{}
	var order []string
	for _, is := range violations {
		if is.Code == CodeMissingPlate {
			continue
		}
		label := ruleLabel(is.Code, lang)
		if _, ok := days[label]; !ok {
			order = append(order, label)
		}
		if is.Date != "" {
			if day := noteDay(dateOf(is.Date), lang); !slices.Contains(days[label], day) {
				days[label] = append(days[label], day)
			}
		}
		if _, ok := days[label]; !ok {
			days[label] = nil
		}
	}
	parts := make([]string, 0, len(order))
	for _, l := range order {
		if len(days[l]) > 0 {
			l += " (" + strings.Join(days[l], ", ") + ")"
		}
		parts = append(parts, l)
	}
	return strings.Join(parts, "; ")
}

// recordAfter stores the `after` evaluation of the plan as saved: the window
// built again from the database, not the merged proposal.
func (s *Service) recordAfter(ctx context.Context, j job, extra map[string]any) {
	dctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), saveTimeout)
	defer cancel()
	st, err := s.d.Builder.Build(dctx, j.w, j.today, j.from, j.to)
	if err != nil {
		RecordEvaluationError(ctx, PhaseAfter, err)
		return
	}
	RecordEvaluationWith(ctx, PhaseAfter, extra, func() Evaluation { return Evaluate(st, j.target) })
}

// changedDuringRun marks a save that failed because the plan changed while
// the run chose (D10): a replaced draft was confirmed or removed, a target
// cell got a plate or went No plate, or a session the proposal eats from is
// gone. The unit of work rolled back, so the user can simply run it again.
func changedDuringRun(err error) error {
	for _, e := range []error{domain.ErrStateMismatch, domain.ErrCellOccupied, domain.ErrCellUnavailable, domain.ErrSessionNotFound} {
		if errors.Is(err, e) {
			return fmt.Errorf("%w: %w", domain.ErrPlanChanged, err)
		}
	}
	return err
}

// hasOpenCell reports whether a target cell is a plan cell without a plate
// in st: what a chooser fills.
func hasOpenCell(st State, t Target) bool {
	x := newIndex(st, t)
	for _, c := range st.Cells {
		if c.Mode == availability.ModePlan && x.inTarget(c.Key()) && len(x.byCell[idOf(c.Key())]) == 0 {
			return true
		}
	}
	return false
}

// RunView is a generation run as GET /api/plan/runs/{id} shows it: the run
// row, merged with the registry's stage while it runs (D9).
type RunView struct {
	ID       int64
	Kind     airun.Kind
	Status   airun.Status
	Stage    Stage
	Chooser  airun.Chooser
	Notes    string
	ErrorKey string
	Counts   Counts
	Issues   []Issue
	Score    *Score
	Window   window.Window
	// Undo reverts the save of a finished (ok or partial) day or plate
	// regenerate; nil otherwise.
	Undo *plate.Undo
}

// Counts are what a run wrote and the confirmed plates its scope kept.
type Counts struct {
	RunCounts
	KeptConfirmed int
}

// Run returns a generation run, or domain.ErrNotFound.
func (s *Service) Run(ctx context.Context, id int64) (*RunView, error) {
	// The registry first: a run writes its row before it leaves the registry,
	// so a row read afterwards that still says running with the run absent
	// here has lost its finish write, never one that is finishing.
	st, registered := s.d.Progress.Stage(id)
	rec, err := s.d.Runs.PlanRun(ctx, id)
	if err != nil {
		return nil, err
	}
	counts, err := s.d.Runs.PlanRunCounts(ctx, id)
	if err != nil {
		return nil, err
	}
	v := &RunView{
		ID: rec.ID, Kind: rec.Kind, Status: rec.Status, Chooser: rec.Chooser, Notes: rec.Notes, ErrorKey: rec.ErrorKey,
		Counts: Counts{RunCounts: counts}, Issues: []Issue{}, Window: window.Window{Start: rec.WindowStart, End: rec.WindowEnd},
	}
	if v.Status == airun.StatusRunning {
		if !registered {
			// The registry holds every run this process runs: a running row
			// it lacks lost its finish write (or a restart interrupted it).
			v.Status, v.ErrorKey = airun.StatusError, "error.server"
		}
		v.Stage = st
	}
	if rec.ScopeJSON != "" {
		var sc scopeRecord
		if err := json.Unmarshal([]byte(rec.ScopeJSON), &sc); err != nil {
			return nil, fmt.Errorf("run %d scope: %w", id, err)
		}
		v.Counts.KeptConfirmed = sc.KeptConfirmed
		if v.Status == airun.StatusOK || v.Status == airun.StatusPartial {
			v.Undo = sc.Undo
		}
	}
	if rec.ViolationsJSON != "" {
		if err := json.Unmarshal([]byte(rec.ViolationsJSON), &v.Issues); err != nil {
			return nil, fmt.Errorf("run %d violations: %w", id, err)
		}
	}
	if rec.ScoreJSON != "" {
		v.Score = &Score{}
		if err := json.Unmarshal([]byte(rec.ScoreJSON), v.Score); err != nil {
			return nil, fmt.Errorf("run %d score: %w", id, err)
		}
	}
	return v, nil
}

// Await blocks until run id finished, then returns it as Run does. It
// returns ctx's error when ctx ends first; the run goes on (D8).
func (s *Service) Await(ctx context.Context, id int64) (*RunView, error) {
	if done, ok := s.d.Progress.doneCh(id); ok {
		select {
		case <-done:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	return s.Run(ctx, id)
}

// Running implements planview's Progress port.
func (s *Service) Running(start time.Time) (int64, bool) { return s.d.Progress.Running(start) }

func dateOnly(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}
