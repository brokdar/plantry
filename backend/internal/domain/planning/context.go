package planning

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/jaltszeimer/plantry/backend/internal/domain"
	"github.com/jaltszeimer/plantry/backend/internal/domain/availability"
	"github.com/jaltszeimer/plantry/backend/internal/domain/feedback"
	"github.com/jaltszeimer/plantry/backend/internal/domain/flavor"
	"github.com/jaltszeimer/plantry/backend/internal/domain/food"
	"github.com/jaltszeimer/plantry/backend/internal/domain/foodrule"
	"github.com/jaltszeimer/plantry/backend/internal/domain/plate"
	"github.com/jaltszeimer/plantry/backend/internal/domain/preset"
	"github.com/jaltszeimer/plantry/backend/internal/domain/profile"
	"github.com/jaltszeimer/plantry/backend/internal/domain/settings"
	"github.com/jaltszeimer/plantry/backend/internal/domain/shopping"
	"github.com/jaltszeimer/plantry/backend/internal/domain/slot"
	"github.com/jaltszeimer/plantry/backend/internal/domain/taste"
	"github.com/jaltszeimer/plantry/backend/internal/domain/theme"
	"github.com/jaltszeimer/plantry/backend/internal/domain/window"
)

// Context builder (D18): everything a generation reads, with a bounded
// number of queries however large the library or the plan.

// historyWeeks is how far back the history and the 8-week eating counts
// reach.
const (
	historyDays  = 4 * 7
	timesEatenIn = 8 * 7
)

// maxFoods caps the candidate listing.
const maxFoods = 10000

// BuilderDeps are the context builder's read ports.
type BuilderDeps struct {
	// Tx gives a build one snapshot of the data: a build is many queries.
	Tx        domain.Transactor
	Foods     Foods
	FoodRows  FoodRows
	Nutrition Nutrition
	Cells     Cells
	Plates    PlateRows
	Sessions  SessionRows
	Presets   Presets
	Slots     Slots
	Settings  SettingsReader
	Profile   ProfileReader
	// Corrections reads the user's recipe swaps (one bounded query).
	Corrections Corrections
	// Light reads the stored light requests of the window.
	Light LightStore
	// Attributes reads the stored recipe attributes (one bounded query);
	// the facts carry them merged with the derived ones.
	Attributes Attributes
	// Taste reads the household's taste profile (taste.Service.Profile);
	// nil: every food's taste score is 0.
	Taste TasteReader
	// Themes reads the window's week themes (theme.Service.Themes); nil:
	// none.
	Themes func(ctx context.Context, start time.Time) ([]theme.Theme, error)
	// Never lists the foods the household never eats (the kitchen's never
	// items); nil: none.
	Never func(ctx context.Context) (map[int64]bool, error)
	// FoodRules lists the household's standing food rules; nil: none.
	FoodRules func(ctx context.Context) ([]foodrule.Rule, error)
	// Version, when set, lets Build reuse the State it built last for the
	// same arguments while the data has not changed (see Versioner).
	Version Versioner
}

// TasteReader reads the taste profile at now for the window starting at
// window.
type TasteReader interface {
	Profile(ctx context.Context, now, window time.Time) (taste.Profile, error)
	// Staples are the recipes that count as staples at now (THEME-1).
	Staples(ctx context.Context, now time.Time) (map[int64]bool, error)
}

// Versioner reports a token that changes whenever the rows a State is built
// from may have changed: sqlite's per-connection change count and the
// file's data version. ok is false when it cannot tell; Build then builds
// afresh.
type Versioner interface {
	DataVersion(ctx context.Context) (token string, ok bool)
}

// Builder reads the State of a window.
type Builder struct {
	d    BuilderDeps
	mu   sync.Mutex
	memo []builtState // the last few States built, newest last
}

// builtState is a State Build returned, with the arguments and data version
// it was built for.
type builtState struct {
	key string
	s   State
}

// memoSize bounds the States kept: a chat tool call reads the state of one
// window about ten times, the planner the same window and its neighbours.
const memoSize = 4

// NewBuilder returns a context builder.
func NewBuilder(d BuilderDeps) *Builder { return &Builder{d: d} }

// Build reads the state of window w as of today. Its cells span the window
// widened to [from, to] (closure plates outside it), its plates and sessions
// that range plus the keep-days lookback on both sides, its foods every
// recipe plus every food a plate references, its history the confirmed
// plates of the 4 weeks before the window, and its earlier meals every plate
// of the variety weeks before the plate range. Reads: settings, profile, slots,
// availability, one plate range, one session range, the recipe list with
// its history, one header lookup and one nutrition batch.
//
// With a Versioner it returns a copy of the State it built for the same
// arguments when no row changed since: a chat tool call read the full state
// about ten times (12 000 builds for 1 230 tool calls in the agent tests, a
// third of their CPU).
func (b *Builder) Build(ctx context.Context, w window.Window, today, from, to time.Time) (State, error) {
	if b.d.Version == nil {
		return b.build(ctx, w, today, from, to)
	}
	v, ok := b.d.Version.DataVersion(ctx)
	if !ok {
		return b.build(ctx, w, today, from, to)
	}
	// Round(0) drops the monotonic reading, which time.Now() values carry and
	// which would make every key unique.
	key := fmt.Sprintf("%s|%s|%s|%s|%s|%s", v, w.Start.Round(0), w.End.Round(0), today.Round(0), from.Round(0), to.Round(0))
	b.mu.Lock()
	for _, m := range b.memo {
		if m.key == key {
			s := deepCopy(m.s)
			b.mu.Unlock()
			return s, nil
		}
	}
	b.mu.Unlock()
	s, err := b.build(ctx, w, today, from, to)
	if err != nil {
		return State{}, err
	}
	b.mu.Lock()
	b.memo = append(b.memo, builtState{key: key, s: deepCopy(s)})
	if len(b.memo) > memoSize {
		b.memo = b.memo[1:]
	}
	b.mu.Unlock()
	return s, nil
}

// build reads the State in one transaction. Between two separate queries a
// recipe it has listed could be deleted, and the read failed with "food not
// found": the assistant then refused a change that was fine.
func (b *Builder) build(ctx context.Context, w window.Window, today, from, to time.Time) (State, error) {
	var s State
	err := b.d.Tx.InTx(ctx, func(ctx context.Context) (err error) {
		s, err = b.read(ctx, w, today, from, to)
		return err
	})
	return s, err
}

func (b *Builder) read(ctx context.Context, w window.Window, today, from, to time.Time) (State, error) {
	s := State{Window: w, Today: today}
	var err error
	if s.Settings, err = ReadSettings(ctx, b.d.Settings); err != nil {
		return State{}, err
	}
	prof, err := b.d.Profile.Get(ctx)
	if err != nil {
		return State{}, fmt.Errorf("read profile: %w", err)
	}
	s.Profile = StateProfile(prof)
	slots, err := b.d.Slots.List(ctx, false)
	if err != nil {
		return State{}, fmt.Errorf("list slots: %w", err)
	}
	s.SlotOrder = make(plate.SlotOrder, len(slots))
	s.SlotNames = make(map[int64]string, len(slots))
	s.SlotKind = make(map[int64]slot.Kind, len(slots))
	s.NoBatch, s.SameDish = NoBatchSlots(slots), SameDishSlots(slots)
	var bands []slot.Band
	s.SlotBand = make(map[int64]slot.Band, len(slots))
	for _, sl := range slots {
		s.SlotKind[sl.ID] = sl.Kind
		s.SlotOrder[sl.ID] = sl.SortOrder
		s.SlotNames[sl.ID] = food.Data(sl.NameKey)
		if sl.Active {
			b := sl.Effective()
			bands = append(bands, b)
			s.SlotBand[sl.ID] = b
		}
	}
	s.SlotShare = slot.Shares(bands)
	if s.Light, err = b.d.Light.List(ctx, w.Start, w.End); err != nil {
		return State{}, fmt.Errorf("read light requests: %w", err)
	}
	if b.d.Themes != nil {
		if s.Themes, err = b.d.Themes(ctx, w.Start); err != nil {
			return State{}, fmt.Errorf("read week themes: %w", err)
		}
	}

	recipes, err := b.d.Foods.List(ctx, food.ListQuery{Kind: food.KindComposed, Limit: maxFoods, Today: today})
	if err != nil {
		return State{}, fmt.Errorf("list recipes: %w", err)
	}
	foods := make(map[int64]*food.Food, len(recipes.Items))
	ptrs := make([]*food.Food, len(recipes.Items))
	lookback := s.Settings.DefaultKeepDays
	for i := range recipes.Items {
		f := &recipes.Items[i]
		foods[f.ID], ptrs[i] = f, f
		if f.KeepDays != nil {
			lookback = max(lookback, *f.KeepDays)
		}
	}
	if s.Settings.FreezingEnabled {
		lookback = max(lookback, s.Settings.FreezerKeepDays)
	}
	if len(s.SameDish) > 0 {
		lookback = max(lookback, slot.MaxSameDishDays) // a run of the week before (slotMeals)
	}
	if err := b.d.Foods.Derive(ctx, today, ptrs...); err != nil {
		return State{}, fmt.Errorf("food history: %w", err)
	}

	from, to = minDate(from, w.Start), maxDate(to, w.End)
	cells, err := b.d.Cells.Resolve(ctx, from, to)
	if err != nil {
		return State{}, fmt.Errorf("resolve availability: %w", err)
	}
	s.Cells = make([]Cell, len(cells))
	for i, c := range cells {
		s.Cells[i] = StateCell(c)
	}
	// The days after the window up to the next cooking day (State.Ahead),
	// while the next week holds no plate: a planned week is not cooked for.
	aheadTo := w.End
	for s.someDays() && !s.Profile.CookDays.Cooks(aheadTo.AddDate(0, 0, 1).Weekday()) {
		aheadTo = aheadTo.AddDate(0, 0, 1)
	}
	// Where some meals take no batch, that cooking day's lunches and dinners
	// that do may need one too (fedAhead).
	cookDay := aheadTo
	if len(s.NoBatch) > 0 {
		aheadTo = aheadTo.AddDate(0, 0, 1)
	}
	var ahead, aheadRun []availability.Cell
	if aheadTo.After(w.End) {
		next, err := b.d.Plates.ListByDateRange(ctx, w.End.AddDate(0, 0, 1), w.End.AddDate(0, 0, 7))
		if err != nil {
			return State{}, fmt.Errorf("list plates: %w", err)
		}
		if len(next) == 0 {
			if ahead, err = b.d.Cells.Resolve(ctx, w.End.AddDate(0, 0, 1), aheadTo); err != nil {
				return State{}, fmt.Errorf("resolve availability: %w", err)
			}
			ahead = s.fedAhead(ahead, cookDay)
			if aheadRun, err = b.runAhead(ctx, s, ahead); err != nil {
				return State{}, err
			}
		}
	}

	lo, hi := from.AddDate(0, 0, -lookback), to.AddDate(0, 0, lookback)
	histFrom := minDate(w.Start, today).AddDate(0, 0, -timesEatenIn)
	plates, err := b.d.Plates.ListByDateRange(ctx, minDate(lo, histFrom), hi)
	if err != nil {
		return State{}, fmt.Errorf("list plates: %w", err)
	}
	sessions, _, err := b.d.Sessions.ListInRange(ctx, lo, hi)
	if err != nil {
		return State{}, fmt.Errorf("list sessions: %w", err)
	}
	referenced := map[int64]bool{}
	timesEaten := map[int64]int{}
	var rated []plate.Plate // the rated plates of the feedback span (RatherNotSides)
	eatenSince := today.AddDate(0, 0, -timesEatenIn)
	// The plate range reaches back timesEatenIn days, the longest
	// plan.variety_weeks: no further read.
	varietyFrom := VarietySince(w.Start, s.Settings.VarietyWeeks)
	for _, p := range plates {
		confirmed := p.State == plate.StateConfirmed
		if confirmed && p.Date.Before(w.Start) && !p.Date.Before(w.Start.AddDate(0, 0, -historyDays)) {
			s.History = append(s.History, historyPlate(p))
		}
		if confirmed && p.Date.Before(today) && !p.Date.Before(eatenSince) {
			for _, id := range distinctFoods(p) {
				timesEaten[id]++
				referenced[id] = true // so a hidden variant's base is resolved and folded below
			}
		}
		if p.Feedback != nil && p.Date.Before(today) && !p.Date.Before(eatenSince) {
			rated = append(rated, p)
		}
		if p.Date.Before(lo) {
			if !p.Date.Before(varietyFrom) {
				s.EarlierMeals = append(s.EarlierMeals, historyPlate(p))
			}
			continue
		}
		s.Plates = append(s.Plates, StatePlate(p))
		for _, c := range p.Components {
			referenced[c.FoodID] = true
		}
	}
	for _, c := range ahead {
		if c.Mode == availability.ModePlan {
			s.Ahead = append(s.Ahead, plate.CellKey{Date: c.Date, SlotID: c.SlotID})
		}
	}
	for _, c := range aheadRun {
		s.AheadRun = append(s.AheadRun, plate.CellKey{Date: c.Date, SlotID: c.SlotID})
	}
	if s.Settings.PlateFit { // behind the plate-fit kill switch (PLATE-9): off is the planner without it
		s.RatherNot = RatherNotSides(rated)
	}
	if s.Corrections, err = b.d.Corrections.UserReplacements(ctx, w.Start.AddDate(0, 0, -historyDays), w.Start); err != nil {
		return State{}, fmt.Errorf("read corrections: %w", err)
	}
	s.Sessions = make([]Session, len(sessions))
	for i, ss := range sessions {
		s.Sessions[i] = StateSession(ss)
		referenced[ss.FoodID] = true
	}
	// The no-cook candidates: raw-eaten leaves and no-cook recipes, so an
	// evaluation can offer them to close a gap.
	noCook := map[int64]bool{}
	for id, f := range foods {
		if NoCook(f) {
			noCook[id] = true
		}
	}
	leaves, err := b.d.Foods.List(ctx, food.ListQuery{Kind: food.KindLeaf, Limit: maxFoods, Today: today})
	if err != nil {
		return State{}, fmt.Errorf("list leaves: %w", err)
	}
	garnish := map[int64]bool{}
	for i := range leaves.Items {
		f := &leaves.Items[i]
		switch {
		case NoCook(f):
			foods[f.ID], noCook[f.ID] = f, true
			ptrs = append(ptrs, f)
		case freshHerbLeaf(f.Name):
			foods[f.ID], garnish[f.ID] = f, true
			ptrs = append(ptrs, f)
		}
	}
	if err := b.d.Foods.DeriveDiet(ctx, ptrs[len(recipes.Items):]...); err != nil {
		return State{}, fmt.Errorf("no-cook diet: %w", err)
	}
	s.Foods = map[int64]FoodFacts{}
	if err := b.addFoods(ctx, &s, foods, referenced, timesEaten, prof); err != nil {
		return State{}, err
	}
	for id := range noCook {
		if f := s.Foods[id]; f.NutritionComplete && f.Macros.Kcal > 0 {
			s.NoCook = append(s.NoCook, id)
		}
	}
	slices.Sort(s.NoCook)
	for id := range garnish {
		if f := s.Foods[id]; f.NutritionComplete && f.Macros.Kcal > 0 && !slices.Contains(s.NoCook, id) {
			s.Garnish = append(s.Garnish, id)
		}
	}
	slices.Sort(s.Garnish)
	if b.d.FoodRules != nil {
		rules, err := b.d.FoodRules(ctx)
		if err != nil {
			return State{}, fmt.Errorf("food rules: %w", err)
		}
		s = s.WithStandingRules(rules)
	}
	return s, nil
}

// addFoods sets the facts of foods plus the foods of ids not among them.
func (b *Builder) addFoods(ctx context.Context, s *State, foods map[int64]*food.Food, ids map[int64]bool, timesEaten map[int64]int, prof *profile.Profile) error {
	var missing []int64
	for id := range ids {
		if _, ok := foods[id]; !ok {
			missing = append(missing, id)
		}
	}
	if len(missing) > 0 {
		slices.Sort(missing)
		found, err := b.d.FoodRows.LookupByIDs(ctx, missing)
		if err != nil {
			return fmt.Errorf("lookup foods: %w", err)
		}
		ptrs := make([]*food.Food, 0, len(found))
		for id, f := range found {
			foods[id] = f
			ptrs = append(ptrs, f)
		}
		if err := b.d.Foods.DeriveDiet(ctx, ptrs...); err != nil {
			return fmt.Errorf("food diet: %w", err)
		}
	}
	all := make([]int64, 0, len(foods))
	for id := range foods {
		all = append(all, id)
	}
	slices.Sort(all)
	macros, err := b.d.Nutrition.PerPortionDetailedMany(ctx, all)
	if err != nil {
		return fmt.Errorf("nutrition: %w", err)
	}
	attrs, err := b.d.Attributes.Many(ctx, all)
	if err != nil {
		return fmt.Errorf("attributes: %w", err)
	}
	for id, f := range foods { // a hidden variant's plates are eaten plates of its recipe
		if f.HiddenBaseID != 0 {
			timesEaten[f.HiddenBaseID] += timesEaten[id]
		}
	}
	var tp taste.Profile
	var staples, never map[int64]bool
	if b.d.Taste != nil {
		if tp, err = b.d.Taste.Profile(ctx, s.Today, s.Window.Start); err != nil {
			return fmt.Errorf("taste: %w", err)
		}
		if staples, err = b.d.Taste.Staples(ctx, s.Today); err != nil {
			return fmt.Errorf("staples: %w", err)
		}
	}
	if b.d.Never != nil {
		if never, err = b.d.Never(ctx); err != nil {
			return fmt.Errorf("never items: %w", err)
		}
	}
	for _, id := range all {
		ff := facts(foods[id], macros[id], timesEaten[id])
		ff.Attrs = flavor.Resolve(flavor.InputOf(foods[id], macros[id]), attrs[id]).Values
		if ff.Composed() {
			ff.Protein = proteinOf(ff.Attrs)
			ff.Taste = tp.Recipe(ff.Attrs)
			ff.Staple = staples[id] || (foods[id].HiddenBaseID != 0 && staples[foods[id].HiddenBaseID])
			ff.Theme = slices.ContainsFunc(s.Themes, func(t theme.Theme) bool { return t.Matches(ff.Attrs, ff.Tags) })
		}
		s.Foods[id] = WithHousehold(ff, macros[id], never, s.Profile)
	}
	ShareGroupHistory(s.Foods)
	return nil
}

// ratherNotMin is how many disliked or not-eaten plates within the feedback
// span make a side a "rather not" side.
const ratherNotMin = 2

// RatherNotSides returns the foods served as a side or add-on on at least
// ratherNotMin plates rated disliked and on no loved plate
// among the given rated plates (the builder passes those of the last
// timesEatenIn days): a side the household refuses, which the heuristic's
// side choice never picks (pickSide, batch variation) or ranks after every
// other side (addSide). Nil without one.
func RatherNotSides(rated []plate.Plate) map[int64]bool {
	refused, loved := map[int64]int{}, map[int64]bool{}
	for _, p := range rated {
		if p.Feedback == nil {
			continue
		}
		for _, c := range p.Components {
			if c.Position != plate.PositionSide && c.Position != plate.PositionExtra {
				continue
			}
			switch feedback.Status(p.Feedback.Status) {
			case feedback.StatusLoved:
				loved[c.FoodID] = true
			case feedback.StatusDisliked:
				refused[c.FoodID]++
			}
		}
	}
	var out map[int64]bool
	for id, n := range refused {
		if n >= ratherNotMin && !loved[id] {
			if out == nil {
				out = map[int64]bool{}
			}
			out[id] = true
		}
	}
	return out
}

// ExploreTag is the tag discovery puts on a recipe the user has not tried.
const ExploreTag = "explore"

// WithNutrition sets the facts' macros, completeness, fibre flag and DGE
// groups from the food's resolved nutrition (the board and the builder share
// it).
func WithNutrition(ff FoodFacts, d food.Detailed) FoodFacts {
	ff.Macros, ff.NutritionComplete, ff.FiberMissing = d.Macros, d.Complete, d.FiberMissing
	ff.Groups = GroupsOf(d.Leaves)
	ff.Fresh, ff.Starch = freshStarch(ff, d.Leaves)
	ff.Leaves = nil
	if len(d.Leaves) > 0 {
		ff.Leaves = map[int64]float64{}
		for _, l := range d.Leaves {
			ff.Leaves[l.ID] += l.Grams
		}
	}
	return ff
}

// facts maps a food to what the planner reads about it.
func facts(f *food.Food, d food.Detailed, timesEaten int) FoodFacts {
	ff := WithNutrition(BaseFacts(f), d)
	ff.TimesEaten8Weeks = timesEaten
	for _, t := range f.Tags {
		if t == ExploreTag {
			ff.ExploreTag = true
		}
	}
	return ff
}

// The row mappers below turn loaded rows into the planner's types. The
// context builder and the plan read model (planview) both use them, so the
// board's issues and the generator's check see the same state.

// BaseFacts are a food's facts from its header row and derived fields: id,
// name, kind, role, diet class, keep days, freezable, favorite, its times
// and reference portions and f.History.LastEaten. Macros, the 8-week count
// and the like score need further reads (the context builder's facts).
func BaseFacts(f *food.Food) FoodFacts {
	ff := FoodFacts{
		ID: f.ID, Name: food.Data(f.Name), Kind: f.Kind, KeepDays: f.KeepDays, Freezable: f.Freezable != nil && *f.Freezable,
		Favorite: f.Favorite, Archived: f.Archived, Trial: f.OnTrial(), VariantGroup: groupOf(f), BaseFood: f.HiddenBaseID, LastEaten: f.History.LastEaten, ReferencePortions: 1, DietClass: f.DietClass, DietAtLeast: f.DietAtLeast,
		NoCook: NoCook(f), NoHeat: NoHeat(f), Sweet: IsSweet(f), Tags: food.Labels(f.Tags),
	}
	if f.ServingG != nil {
		ff.ServingG = *f.ServingG
	}
	if f.ReferencePortions != nil && *f.ReferencePortions > 0 {
		ff.ReferencePortions = *f.ReferencePortions
	}
	if f.PrepMinutes != nil {
		ff.PrepMinutes, ff.PrepKnown = *f.PrepMinutes, true
		ff.Minutes += *f.PrepMinutes
	}
	if f.CookMinutes != nil {
		ff.Minutes += *f.CookMinutes
	}
	if f.Kind == food.KindLeaf {
		if r, _ := shopping.EffectiveRole(f); r != nil {
			ff.LeafRole = *r
		}
	}
	// Only composed foods carry a planner role; a leaf's stored role is a
	// user override for plate position and must not enter candidate lists.
	if f.Role != nil && f.Kind == food.KindComposed {
		ff.Role = *f.Role
	}
	return ff
}

// StateProfile maps the user profile.
func StateProfile(p *profile.Profile) Profile {
	out := Profile{
		KcalTarget: p.KcalTarget, ProteinPct: p.ProteinPct, FatPct: p.FatPct, CarbsPct: p.CarbsPct,
		DietType: p.DietType, MeatDaysPerWeekMax: p.MeatDaysPerWeekMax, HouseholdPortions: p.HouseholdPortions,
		Locale: p.Locale, Restrictions: p.DietaryRestrictions, Allergens: listedAllergens(p.DietaryRestrictions),
		Goal: p.Goal, Sex: p.Sex, WeightKg: p.WeightKg, BirthYear: p.BirthYear, ProteinGPerKg: p.ProteinGPerKg,
		MinutesWeekday: p.Kitchen.MinutesWeekday, MinutesWeekend: p.Kitchen.MinutesWeekend, MinutesCount: p.Kitchen.MinutesCount,
		MinutesByDay: p.Kitchen.MinutesByDay, CookDays: profile.CookDaysOf(p.Kitchen.CookDays),
	}
	if p.SystemPrompt != nil {
		out.Notes = *p.SystemPrompt
	}
	return out
}

// StateCell maps a resolved availability cell.
func StateCell(c availability.Cell) Cell {
	return Cell{Date: c.Date, SlotID: c.SlotID, Mode: c.Mode, PresetID: c.PresetID}
}

// StateSession maps a persisted cook session.
func StateSession(cs plate.CookSession) Session {
	return Session{CookSession: cs, Confirmed: cs.State == plate.StateConfirmed}
}

// StatePlate maps a persisted plate.
func StatePlate(p plate.Plate) Plate {
	out := Plate{
		ID: p.ID, Date: p.Date, SlotID: p.SlotID, Eaters: p.Eaters, Confirmed: p.State == plate.StateConfirmed,
		Components: make([]Component, len(p.Components)),
	}
	for i, c := range p.Components {
		out.Components[i] = Component{ID: c.ID, FoodID: c.FoodID, Portions: c.Portions, Grams: c.Grams, Position: c.Position}
		if c.CookSessionID != nil {
			out.Components[i].SessionID = *c.CookSessionID
		}
	}
	return out
}

func historyPlate(p plate.Plate) HistoryPlate {
	return HistoryPlate{Date: p.Date, SlotID: p.SlotID, FoodIDs: distinctFoods(p)}
}

func distinctFoods(p plate.Plate) []int64 {
	var out []int64
	for _, c := range p.Components {
		if !slices.Contains(out, c.FoodID) {
			out = append(out, c.FoodID)
		}
	}
	return out
}

// ReadSettings reads the plan settings the rules and the heuristic use.
func ReadSettings(ctx context.Context, r SettingsReader) (Settings, error) {
	batch, err := plate.ReadBatchSettings(ctx, r)
	if err != nil {
		return Settings{}, err
	}
	maxCook, err := plate.IntSetting(ctx, r, settings.KeyPlanMaxCookOccasionsPerDay)
	if err != nil {
		return Settings{}, err
	}
	maxCookDays, err := plate.IntSetting(ctx, r, settings.KeyPlanMaxCookDaysPerWeek)
	if err != nil {
		return Settings{}, err
	}
	variety, err := plate.IntSetting(ctx, r, settings.KeyPlanVarietyWeeks)
	if err != nil {
		return Settings{}, err
	}
	v, err := r.Get(ctx, settings.KeyPlanBatchCooking)
	if err != nil {
		return Settings{}, fmt.Errorf("read %s: %w", settings.KeyPlanBatchCooking, err)
	}
	batchCooking, err := strconv.ParseBool(v.Raw)
	if err != nil {
		return Settings{}, fmt.Errorf("parse %s: %w", settings.KeyPlanBatchCooking, err)
	}
	maxDish, err := plate.IntSetting(ctx, r, settings.KeyPlanMaxDishMealsPerWeek)
	if err != nil {
		return Settings{}, err
	}
	maxDishDay, err := plate.IntSetting(ctx, r, settings.KeyPlanMaxDishMealsPerDay)
	if err != nil {
		return Settings{}, err
	}
	v, err = r.Get(ctx, settings.KeyPlanPlateFit)
	if err != nil {
		return Settings{}, fmt.Errorf("read %s: %w", settings.KeyPlanPlateFit, err)
	}
	plateFit, err := strconv.ParseBool(v.Raw)
	if err != nil {
		return Settings{}, fmt.Errorf("parse %s: %w", settings.KeyPlanPlateFit, err)
	}
	v, err = r.Get(ctx, settings.KeyChefBatchVariation)
	if err != nil {
		return Settings{}, fmt.Errorf("read %s: %w", settings.KeyChefBatchVariation, err)
	}
	batchVariation, err := strconv.ParseBool(v.Raw)
	if err != nil {
		return Settings{}, fmt.Errorf("parse %s: %w", settings.KeyChefBatchVariation, err)
	}
	v, err = r.Get(ctx, settings.KeyChefEnabled)
	if err != nil {
		return Settings{}, fmt.Errorf("read %s: %w", settings.KeyChefEnabled, err)
	}
	chefOn, err := strconv.ParseBool(v.Raw)
	if err != nil {
		return Settings{}, fmt.Errorf("parse %s: %w", settings.KeyChefEnabled, err)
	}
	return Settings{ChefOn: chefOn, BatchSettings: batch, MaxCookOccasionsPerDay: maxCook, MaxCookDaysPerWeek: maxCookDays, VarietyWeeks: variety, BatchCooking: batchCooking, MaxDishMealsPerWeek: maxDish, MaxDishMealsPerDay: maxDishDay, PlateFit: plateFit, BatchVariation: batchVariation}, nil
}

// routineBase is the id of the first routine plate in a state (D8): they
// are negative like proposed plates but far below a proposal's.
const routineBase = -1_000_000

// ApplyRoutines fills every empty routine cell of the target with its
// preset's plate for that slot (the first one when the preset has none for
// it), at the date's eaters (D8, D16). It adds the plates to s and returns
// the snapshot plates that write them; a preset that is gone leaves its
// cell empty (H1 reports it). One preset read per distinct preset.
func (b *Builder) ApplyRoutines(ctx context.Context, s *State, t Target, eaters func(time.Time) float64) ([]plate.SnapshotPlate, error) {
	x := newIndex(*s, t)
	presets := map[int64]*preset.Preset{}
	var out []plate.SnapshotPlate
	var newFoods []int64
	for _, c := range s.Cells {
		if c.Mode != availability.ModeRoutine || c.PresetID == nil || !x.inTarget(c.Key()) || len(x.byCell[idOf(c.Key())]) > 0 {
			continue
		}
		p, ok := presets[*c.PresetID]
		if !ok {
			got, err := b.d.Presets.Get(ctx, *c.PresetID)
			if err != nil && !errors.Is(err, domain.ErrNotFound) {
				return nil, fmt.Errorf("read preset %d: %w", *c.PresetID, err)
			}
			p, presets[*c.PresetID] = got, got
		}
		pp := presetPlate(p, c.SlotID)
		if pp == nil {
			continue
		}
		n := eaters(c.Date)
		sp := plate.SnapshotPlate{Date: c.Date.Format(time.DateOnly), SlotID: c.SlotID, Eaters: n, Components: make([]plate.SnapshotComponent, len(pp.Components))}
		st := Plate{ID: routineBase - int64(len(out)), Date: c.Date, SlotID: c.SlotID, Eaters: n, Components: make([]Component, len(pp.Components))}
		for i, pc := range pp.Components {
			sp.Components[i] = plate.SnapshotComponent{FoodID: pc.FoodID, Portions: pc.Portions, Amount: pc.Amount, Unit: pc.Unit, Grams: pc.Grams, SortOrder: i}
			st.Components[i] = Component{FoodID: pc.FoodID, Portions: pc.Portions, Grams: pc.Grams}
			if _, known := s.Foods[pc.FoodID]; !known && !slices.Contains(newFoods, pc.FoodID) {
				newFoods = append(newFoods, pc.FoodID)
			}
		}
		out = append(out, sp)
		s.Plates = append(s.Plates, st)
	}
	if len(newFoods) > 0 {
		prof, err := b.d.Profile.Get(ctx)
		if err != nil {
			return nil, fmt.Errorf("read profile: %w", err)
		}
		ids := make(map[int64]bool, len(newFoods))
		for _, id := range newFoods {
			ids[id] = true
		}
		if err := b.addFoods(ctx, s, map[int64]*food.Food{}, ids, nil, prof); err != nil {
			return nil, err
		}
		*s = s.WithFoodRules(nil) // the rules name the new foods too
	}
	return out, nil
}

// presetPlate is the preset's plate for slotID, else its first plate; nil
// for a missing or empty preset.
func presetPlate(p *preset.Preset, slotID int64) *preset.Plate {
	if p == nil || len(p.Plates) == 0 {
		return nil
	}
	first := &p.Plates[0]
	for i := range p.Plates {
		pp := &p.Plates[i]
		if pp.SlotID == slotID {
			return pp
		}
		if pp.SortOrder < first.SortOrder {
			first = pp
		}
	}
	return first
}

func minDate(a, b time.Time) time.Time {
	if b.Before(a) {
		return b
	}
	return a
}

func maxDate(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}

// freshHerbRe names the fresh herb leaves a garnish tip may offer; dried or
// ground forms are not garnish.
var freshHerbRe = regexp.MustCompile(`(?i)petersilie|parsley|schnittlauch|chive|dill|koriander|coriander|cilantro|basilikum|basil|minze|mint|frühlingszwiebel|spring onion|scallion`)

var driedRe = regexp.MustCompile(`(?i)getrocknet|dried|gemahlen|ground|pulver|powder|paste|pesto`)

func freshHerbLeaf(name string) bool {
	return freshHerbRe.MatchString(name) && !driedRe.MatchString(name)
}

// ThemeLibrary counts the library recipes that fit t (theme.Deps.Library):
// the composed foods of t's window state at today.
func (b *Builder) ThemeLibrary(ctx context.Context, t theme.Theme, today time.Time) (int, error) {
	w := window.Window{Start: t.WindowStart, End: t.WindowStart.AddDate(0, 0, window.Length-1)}
	s, err := b.Build(ctx, w, today, w.Start, w.End)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, f := range s.Foods {
		if f.Composed() && !f.Never && t.Matches(f.Attrs, f.Tags) {
			n++
		}
	}
	return n, nil
}

// RuleDishes counts, per rule, the library's recipes it means: those a never keeps
// off its meals, a side too, or the dishes that meet a want at one of its meals.
func (b *Builder) RuleDishes(ctx context.Context, rules []foodrule.Rule, today time.Time) ([]int, error) {
	w := window.Window{Start: dateOnly(today), End: dateOnly(today).AddDate(0, 0, window.Length-1)}
	s, err := b.Build(ctx, w, today, w.Start, w.End)
	if err != nil {
		return nil, err
	}
	out := make([]int, len(rules))
	x := index{s: s}
	for i, r := range rules {
		kind := x.mealOf(r.SlotID) // without a slot: the lunches and dinners
		for id := range s.foodsNamed(FoodRule{Want: r.Want, Food: r.Food}) {
			if f := s.Foods[id]; f.Composed() && !f.Archived && (!r.Want || (f.isDish() && isMain(f.Role, kind))) {
				out[i]++
			}
		}
	}
	return out, nil
}
