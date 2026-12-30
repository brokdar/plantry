// Package planning is the plan generator's core: the state a chooser sees,
// the proposal it returns, the hard-rule checker (spec §6.4) and the quality
// score (spec §6.5). Everything in state.go, proposal.go, check.go and
// score.go is pure.
package planning

import (
	"time"

	"github.com/jaltszeimer/plantry/backend/internal/domain/availability"
	"github.com/jaltszeimer/plantry/backend/internal/domain/diet"
	"github.com/jaltszeimer/plantry/backend/internal/domain/flavor"
	"github.com/jaltszeimer/plantry/backend/internal/domain/food"
	"github.com/jaltszeimer/plantry/backend/internal/domain/nutrition"
	"github.com/jaltszeimer/plantry/backend/internal/domain/plate"
	"github.com/jaltszeimer/plantry/backend/internal/domain/profile"
	"github.com/jaltszeimer/plantry/backend/internal/domain/slot"
	"github.com/jaltszeimer/plantry/backend/internal/domain/theme"
	"github.com/jaltszeimer/plantry/backend/internal/domain/window"
)

// State is everything the chooser, the checker and the score read about one
// plan window. The caller (the context builder, or a read model) fills it
// with bounded queries; nothing here does I/O.
type State struct {
	// MaxMinutes is a wish's time limit by cell (planner runs only, V72): a
	// main cooked in such a cell takes at most that many minutes (prep +
	// cook); unknown minutes do not meet it. A leftover eaten there costs no
	// time and is free.
	MaxMinutes map[cellID]int
	// foodRules are what the household's standing rules say about the food of
	// some meals (WithStandingRules), and behind them, in a planner run, what the
	// wish says (WithFoodRules).
	foodRules []planFoodRule
	// Avoid are foods the user removed earlier in the conversation: no way,
	// option or alternative adds them again (set by the chat tools).
	Avoid map[int64]bool
	// Named are the foods the user's message names (set by the chat tools from
	// the request text, never from a model argument): a variety repeat of one
	// is the warning variety_repeat_named, not a violation (SF3).
	Named map[int64]bool
	// PairAddOns turns on the add-on pairing rules (addOnFits) for the chat
	// tools; the planner's own top-ups keep their candidates.
	PairAddOns bool
	// CookPile: an away call re-anchors the cooks of a day under CookTogether,
	// so a move may bring any number of dishes onto one cooking time.
	CookPile bool

	Window window.Window
	Today  time.Time
	// Themes are the window's week themes (THEME-3): the heuristic leans
	// 40-60 % of the cook sessions to recipes that fit them.
	Themes []theme.Theme
	// Cells are the window's resolved cells in (date, slot order) order.
	Cells []Cell
	// Ahead are the plan cells of the days after the window before the
	// household's next cooking day, on a household that cooks on some days
	// only (Profile.CookDays) and while the next week holds no plate, and the
	// cells of that cooking day itself when its meals that take no batch need
	// all of its cooking times (fedAhead): the window's latest batches may cook
	// for them too (carryAhead). Nil otherwise.
	Ahead []plate.CellKey
	// AheadRun are the later meals of the next week in the slots with a run
	// (SameDish), behind Ahead and nil without it: a batch feeds one only where
	// it goes on with the run of the meal before.
	AheadRun []plate.CellKey
	// SlotOrder maps slot ids to their sort_order (D12).
	SlotOrder plate.SlotOrder
	// SlotNames maps slot ids to their name key (the LLM prompt's labels).
	SlotNames map[int64]string
	// SlotKind maps slot ids to their kind (light or meal); a slot without
	// an entry is a full meal.
	SlotKind map[int64]slot.Kind
	// NoBatch are the slots no batch of a lunch or dinner dish may feed
	// (slot.TimeSlot.TakesBatch, H2 no_batch_meal); nil when every slot takes
	// batches.
	NoBatch map[int64]bool
	// SameDish holds, per slot that asks for it, for how many days in a row its
	// lunch or dinner eats one dish from one batch (slot.TimeSlot.SameDishDays);
	// nil when the planner decides everywhere. Read it with runDays.
	SameDish map[int64]int
	// Around are the plates of those slots beyond the window where Plates holds
	// the window's only (the board): only slotMeals reads them, for a run that
	// reaches over the week's end.
	Around []Plate
	// SlotShare is each active slot's expected share of the day (SB2: the band
	// midpoint over the sum of midpoints); empty means an even split.
	SlotShare map[int64]float64
	// SlotBand is each active slot's effective energy band (SB1).
	SlotBand map[int64]slot.Band
	// Plates are the plates in and around the window: the window's own plus
	// the ones eating from sessions the window's plates eat from. A plate
	// with a negative ID is proposed (see Merge).
	Plates []Plate
	// Sessions are the sessions the plates eat from, plus fixed sessions
	// with remaining capacity from before the window.
	Sessions []Session
	// Foods holds the facts of every food the state references and every
	// candidate recipe, by id.
	Foods map[int64]FoodFacts
	// NoCook lists the ids (in Foods) of the no-cook foods the evaluation
	// may offer to close a day's gap (Evaluate options); empty where the
	// builder does not load them.
	NoCook []int64
	// Garnish lists the ids (in Foods) of fresh herb leaves that are not
	// no-cook foods: garnish candidates for tips only, never offered by the
	// planner.
	Garnish  []int64
	Settings Settings
	Profile  Profile
	// History holds the confirmed plates of the 4 weeks before the window.
	History []HistoryPlate
	// EarlierMeals holds the plates, pinned or not, dated within the variety
	// weeks before the window and before the range of Plates (which reaches
	// back only the keep days): the weeks planned before this one, which the
	// variety rule counts like eaten ones (H8) and no other rule reads.
	EarlierMeals []HistoryPlate
	// keepApart is set for a heuristic generation: a library too small for
	// the variety weeks still keeps its mains apart for the days it has
	// mains for (h8, keptDays). Chat edits and a model's plan leave it off.
	keepApart bool
	// WishCookDays is the cooking days the run's wish allows (0: none stated).
	// More of them than the setting stand for it in that run (weekCookLimit).
	WishCookDays int
	// coldCounts is set while a plan is generated: a proposed cook made
	// without heat then takes its day's cooking time as any other cook does,
	// unless the planner made it to fill a meal nothing else
	// could feed (ProposedSession.coldFill). So the generator does not use a
	// cooking time it would not have used before, and only fills what stayed
	// empty. The saved plan is checked without it: there H2 counts no cook
	// made without heat.
	coldCounts bool
	// closed are the days (dayOf) the planner may not cook on in this run: the
	// week has no cooking day left for them (planner.closeDays). Only the
	// planner's own copy of the state holds any; the rules read the limit.
	closed map[int]bool
	// Corrections are the user's recipe swaps of the 4 weeks before the
	// window (D21): what the generator proposed and the user replaced.
	Corrections []Replacement
	// RatherNot holds the foods the household would rather not get as a
	// side or add-on (RatherNotSides); nil where the builder does not load
	// feedback.
	RatherNot map[int64]bool
	// Light are the light requests of this run (see LightIntent); nil
	// without any.
	Light []LightIntent
}

// Cell is one resolved (date, slot) cell of the window.
type Cell struct {
	Date     time.Time
	SlotID   int64
	Mode     availability.Mode
	PresetID *int64
}

// Key returns the cell's (date, slot) key.
func (c Cell) Key() plate.CellKey { return plate.CellKey{Date: c.Date, SlotID: c.SlotID} }

// Plate is a plate as the planner sees it. Persisted plates have their ID;
// proposed plates (Merge) have a negative one.
type Plate struct {
	ID         int64
	Date       time.Time
	SlotID     int64
	Eaters     float64
	Confirmed  bool
	Components []Component
}

// Cell returns the plate's (date, slot) key.
func (p Plate) Cell() plate.CellKey { return plate.CellKey{Date: p.Date, SlotID: p.SlotID} }

// Proposed reports whether the plate comes from a proposal.
func (p Plate) Proposed() bool { return p.ID < 0 }

// Component is one food on a plate, per eater. A composed component has
// Portions and names its session by SessionID (a persisted session) or
// SessionKey (a proposed one); with neither it gets a fresh session of its
// own when applied. A leaf component has Grams.
type Component struct {
	// ID is the persisted component's id; 0 for a proposed one.
	ID         int64
	FoodID     int64
	Portions   *float64
	Grams      *float64
	SessionID  int64
	SessionKey string
	// Position is the stored place on the plate (main, side, extra);
	// empty on a proposed component.
	Position plate.Position
	// Proposed marks a component Merge added from a proposal.
	Proposed bool
}

// Multiplier is the per-eater factor on the food's macros: portions for a
// composed food (macros per portion), grams/100 for a leaf (macros per 100 g).
func (c Component) Multiplier() float64 {
	switch {
	case c.Portions != nil:
		return *c.Portions
	case c.Grams != nil:
		return *c.Grams / 100
	}
	return 0
}

// Session is a cook session: persisted (ID set) or proposed (Key set).
type Session struct {
	plate.CookSession
	Key       string
	Confirmed bool
	// coldFill: see ProposedSession.
	coldFill bool
}

// Proposed reports whether the session comes from a proposal.
func (s Session) Proposed() bool { return s.Key != "" }

// FoodFacts are the facts about one food the planner uses. Macros are per
// portion for a composed food and per 100 g for a leaf.
type FoodFacts struct {
	ID        int64
	Name      string
	Kind      food.Kind
	Role      food.Role
	DietClass diet.Class
	// DietAtLeast: food.Food.DietAtLeast; see BreaksDiet.
	DietAtLeast       diet.Class
	Macros            nutrition.Macros
	NutritionComplete bool
	// FiberMissing: a leaf of the food has no fibre value (counted as 0).
	FiberMissing bool
	// Minutes is a recipe's preparation and cooking time together (0:
	// unknown). PrepMinutes is the preparation time alone when PrepKnown (the
	// recipe has one recorded); see State.KitchenMinutes.
	Minutes           int
	PrepMinutes       int
	PrepKnown         bool
	ReferencePortions float64
	KeepDays          *int
	Freezable         bool
	Favorite          bool
	// Archived: hidden from planning (LIB-4). The food stays in State.Foods
	// when a plate holds it, but is never a candidate.
	Archived bool
	// Trial: an assistant-added recipe on trial (food.OnTrial, NEW-1): no
	// auto-placing path cooks it in more than one session per window.
	Trial bool
	// VariantGroup is the recipe's variant group id (0: none). A group is one
	// dish for H8 (see State.dish, ShareGroupHistory).
	VariantGroup int64
	// BaseFood is the recipe a hidden substitution variant was made from (0:
	// not one). It counts as that recipe for S8 and the 8-week count.
	BaseFood int64
	// LastEaten is the date of the newest confirmed past plate with the
	// food; nil when never eaten. With a variant group: the newest of the
	// group.
	LastEaten        *time.Time
	TimesEaten8Weeks int
	// ExploreTag is set for a recipe tagged explore by discovery.
	ExploreTag bool
	// NoCook: the food needs no cooking (see NoCook): a leaf eaten raw, or
	// a recipe whose cook minutes are explicitly 0 and that is not a main.
	NoCook bool
	// NoHeat: a recipe that is made without heat (see NoHeat): its cook is no
	// cooking time of the day (H2), its preparation still counts in the
	// kitchen minutes.
	NoHeat bool
	// ServingG is a leaf's stored serving size in grams (0: none, see
	// ServingGrams).
	ServingG float64
	// Leaves is a recipe's leaf grams per portion by leaf food id (S9's
	// duplicate-of-the-main check).
	Leaves map[int64]float64
	// Ingredients are the names of a recipe's ingredients, in every language
	// stored (food rules).
	Ingredients []string
	// Named are the ingredients (a leaf: itself) with their stored names and the
	// user's word on their allergens, as the household's rules read them. Set
	// by WithHousehold.
	Named []food.LeafName
	// Groups are the DGE food groups in a portion (leaf: 100 g), see FoodGroups.
	Groups FoodGroups
	// Sweet: a leaf that is mostly sugar (see IsSweet); never a kcal filler.
	Sweet bool
	// Tags are the food's tags (Alternatives' search and tag filter).
	Tags []string
	// LeafRole is a leaf's effective role (shopping.EffectiveRole); Role
	// stays recipe-only. Alternatives reads it for side and add candidates.
	LeafRole food.Role
	// Attrs are the food's recipe attributes (flavor.Resolve: user, then
	// assistant, then derived values); set by the Builder only. Plate fit
	// reads them (platefit.go).
	Attrs flavor.Attributes
	// Protein is a recipe's first meat, fish or legume hero (monotony,
	// TASTE-9); "" without one. Set by the Builder.
	Protein string
	// Taste is the recipe's taste score from the household's taste items
	// (taste.Profile.Recipe, -1..1; 0 without items). Set by the Builder.
	Taste float64
	// Never: the food is or holds a food the household never eats (the
	// kitchen's never items, NeverItem) or an allergen its restriction
	// chips list (Profile.Allergens): no auto-placing path picks it, and
	// placing it breaks H5 (CodeNeverFood, CodeAllergen). Set by
	// WithHousehold.
	Never bool
	// NeverItem is the name of the never item the food is or holds; "" for
	// none.
	NeverItem string
	// Allergens maps each allergen code (gates.AllergenCodes) the food's
	// ingredients hold (food.AllergensIn) to the first ingredient holding it.
	Allergens map[string]string
	// Staple: a recipe the household has made its own (THEME-1): learned
	// from its cook sessions and signals, or pinned by the favourite star.
	// It ranks first among equals and no soft rule holds it back. Set by
	// the Builder.
	Staple bool
	// Theme: the recipe fits one of the window's week themes (THEME-3). Set
	// by the Builder.
	Theme bool
	// Fresh and Starch are plate fit's inputs derived from the name and
	// ingredients (freshStarch); nil is unknown.
	Fresh, Starch *bool
}

// Explore reports whether the food is an explore candidate: tagged explore
// and never eaten (D17).
func (f FoodFacts) Explore() bool { return f.ExploreTag && f.LastEaten == nil }

// Composed reports whether the food is a recipe.
func (f FoodFacts) Composed() bool { return f.Kind == food.KindComposed }

// Settings are the plan settings the rules read.
type Settings struct {
	plate.BatchSettings
	MaxCookOccasionsPerDay int
	// MaxCookDaysPerWeek is the most days of the window that cook (H2
	// too_many_cook_days); 7 and 0 (a hand-built State) are no limit.
	MaxCookDaysPerWeek int
	VarietyWeeks       int
	// BatchCooking false keeps every session to its own cell.
	BatchCooking bool
	// MaxDishMealsPerWeek is plan.max_dish_meals_per_week (S8); 0 reads
	// as DefaultMaxDishMeals.
	MaxDishMealsPerWeek int
	// MaxDishMealsPerDay is plan.max_dish_meals_per_day (S12); NoDayDishLimit
	// and 0 (a hand-built State) are no limit.
	MaxDishMealsPerDay int
	// PlateFit is plan.plate_fit: plate fit judges sides and add-ons
	// (PLATE-4, PLATE-5); false is the planner without it.
	PlateFit bool
	// BatchVariation is chef.batch_variation: the leftover plates of a
	// batch get another side than its cook plate (PLATE-6).
	BatchVariation bool
	// ChefOn is chef.enabled: with it a recipe over a slot's time allowance
	// is ineligible for that slot (GATE-2).
	ChefOn bool
}

// Profile is the part of the user profile the rules read.
type Profile struct {
	KcalTarget         *float64
	ProteinPct         *float64
	FatPct             *float64
	CarbsPct           *float64
	DietType           profile.DietType
	MeatDaysPerWeekMax *int
	HouseholdPortions  float64
	// Goal, Sex and the body data feed the nutrition policy (PolicyOf).
	Goal          profile.Goal
	Sex           *profile.Sex
	WeightKg      *float64
	BirthYear     *int
	ProteinGPerKg *float64
	// MinutesWeekday and MinutesWeekend are the cooking time allowances (KIT-1);
	// 0 means no allowance (a hand-built State).
	MinutesWeekday int
	MinutesWeekend int
	// MinutesByDay are each day's own minutes, Monday first, in place of the
	// two above; nil when the household gave none (profile.Kitchen).
	MinutesByDay []int
	// MinutesCount is which of a recipe's times they count; "" reads as
	// preparation only (see State.KitchenMinutes).
	MinutesCount profile.MinutesCount
	// CookDays are the days of the week the household cooks on (H2
	// no_cooking_day); 0 (a hand-built State) is every day.
	CookDays profile.CookDays
	// Locale is the language of the chooser's reasons and notes.
	Locale string
	// Restrictions and Notes (the user's notes to the assistant) are free
	// text only the LLM chooser reads (the heuristic plans without them); of
	// Restrictions the allergen groups a chip names are a hard rule too
	// (Allergens).
	Restrictions []string
	Notes        string
	// Allergens maps each allergen code the restriction chips name to the
	// first chip naming it (gates.RestrictionAllergens); nil for none.
	Allergens map[string]string
}

// HistoryPlate is a plate before the window: its cell and its foods.
type HistoryPlate struct {
	Date    time.Time
	SlotID  int64
	FoodIDs []int64
}

// Target is what a generation scope may change (D6): the cells it may fill
// and the draft rows it replaces. The caller expands it to batch closures
// (plate.Closure) before checking.
type Target struct {
	Cells      []plate.CellKey
	PlateIDs   []int64
	SessionIDs []int64
}

// cooksOn reports whether day d may cook: a cooking day of the household
// (Profile.CookDays) the planner keeps no closed day of the week's limit.
func (s *State) cooksOn(d time.Time) bool {
	return s.Profile.CookDays.Cooks(d.Weekday()) && !s.closed[dayOf(d)]
}

// wishLifts reports whether the run's wish allows more cooking days than the
// setting's limit.
func (s *State) wishLifts() bool {
	n := s.Settings.MaxCookDaysPerWeek
	return n > 0 && n < window.Length && s.WishCookDays > n
}

// weekCookLimit is the most days of the window that may cook and whether that
// is a limit: plan.max_cook_days_per_week under 7, or the wish that lifts it.
func (s *State) weekCookLimit() (int, bool) {
	n := s.Settings.MaxCookDaysPerWeek
	if s.wishLifts() {
		n = s.WishCookDays
	}
	return n, n > 0 && n < window.Length
}

// cookLimit is the most cooking times day d may hold and whether a limit
// applies: none on a day that may not cook (cooksOn), else
// max_cook_occasions_per_day (no limit when it is 0).
func (s *State) cookLimit(d time.Time) (int, bool) {
	if !s.cooksOn(d) {
		return 0, true
	}
	n := s.Settings.MaxCookOccasionsPerDay
	return n, n > 0
}

// fewDays reports whether the household cooks on set days of the week only
// (Profile.CookDays): the days between them eat batches or stay empty.
func (s *State) fewDays() bool {
	return s.Profile.CookDays != 0 && s.Profile.CookDays != profile.EveryDay
}

// someDays reports whether the household cooks on some days of the week only
// (fewDays, or the days the planner closed for the week's limit).
func (s *State) someDays() bool {
	return s.fewDays() || len(s.closed) > 0
}

// cookFull reports whether day d holds as many cooking times as it may
// (cookLimit) with n of them.
func (s *State) cookFull(d time.Time, n int) bool {
	limit, ok := s.cookLimit(d)
	return ok && n >= limit
}

// TrialCooked reports whether a cook session of the window cooks food id: a
// trial recipe takes at most one per window (NEW-1).
func (s *State) TrialCooked(id int64) bool {
	if !s.Settings.ChefOn {
		return false
	}
	for _, ss := range s.Sessions {
		if ss.FoodID == id && s.Window.Contains(ss.CookDate) {
			return true
		}
	}
	return false
}
