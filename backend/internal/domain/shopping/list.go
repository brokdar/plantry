// Package shopping derives the shopping list of a date range from cook
// sessions and leaf plate components (spec §7.7, Phase 2 B6) and sorts it
// into store sections (D18).
package shopping

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/jaltszeimer/plantry/backend/internal/domain"
	"github.com/jaltszeimer/plantry/backend/internal/domain/food"
	"github.com/jaltszeimer/plantry/backend/internal/domain/plate"
	"github.com/jaltszeimer/plantry/backend/internal/domain/settings"
	"github.com/jaltszeimer/plantry/backend/internal/domain/slot"
	"github.com/jaltszeimer/plantry/backend/internal/domain/units"
	"github.com/jaltszeimer/plantry/backend/internal/domain/window"
)

// maxDepth guards the tree walk against pathological recursion.
const maxDepth = 16

// LeafUse is a leaf component on a plate: its per-eater quantity and the
// plate's cell, eaters and state.
type LeafUse struct {
	FoodID int64
	Date   time.Time
	SlotID int64
	Eaters float64
	Amount float64
	Unit   string
	Grams  float64
	Draft  bool
}

// Source loads what a range buys for.
type Source interface {
	// SessionsCooking returns the sessions with cook_date in [from, to],
	// draft and confirmed.
	SessionsCooking(ctx context.Context, from, to time.Time) ([]plate.CookSession, error)
	// LeafUses returns the leaf components on plates dated in [from, to],
	// draft and confirmed.
	LeafUses(ctx context.Context, from, to time.Time) ([]LeafUse, error)
}

// List is a shopping list: the non-empty sections in walk order and the
// number of items. HasDrafts reports whether the range has draft sessions or
// draft leaf plates, included or not.
type List struct {
	Sections  []Section
	Count     int
	HasDrafts bool
}

// Section is one store section's items, sorted by name.
type Section struct {
	Section food.ShopSection
	Items   []Item
}

// Item is one leaf to buy. Display is in the contributions' unit when they
// all share one, otherwise in grams; Buy is set for count units only.
type Item struct {
	FoodID     int64
	Name       string
	TotalGrams float64
	Display    units.Quantity
	Buy        *units.Quantity
	UsedIn     []Use
	// ToTaste: only "to taste" lines need it (MATCH-6); listed without an
	// amount (Display is zero).
	ToTaste bool
}

// Use is what an item is bought for: a session (its recipe and cook cell)
// or, with SessionID nil, a leaf component (the leaf and its plate's cell).
type Use struct {
	SessionID *int64
	FoodID    int64
	FoodName  string
	Date      time.Time
	SlotID    int64
	// Draft is set when the session or the leaf's plate is a draft.
	Draft bool
}

// Slots lists time slots (their sort order gives the cell order, D12).
type Slots interface {
	List(ctx context.Context, activeOnly bool) ([]slot.TimeSlot, error)
}

// Deps are the service's dependencies.
type Deps struct {
	Source   Source
	Foods    food.TreeReader
	Settings plate.SettingsReader
	Slots    Slots
}

// Service builds shopping lists.
type Service struct{ d Deps }

// NewService creates a shopping list service.
func NewService(d Deps) *Service { return &Service{d: d} }

// Range is a shopping range and the plan window it belongs to.
type Range struct {
	From, To time.Time
	Window   window.Window
}

// Range resolves the range to shop for as of today. With r nil it is the
// default, ShoppingDefault: the window holding today, the next one on its
// last day (plan.anchor is not read). Otherwise it is r's dates in the window
// containing r.From.
func (s *Service) Range(ctx context.Context, r *Range, today time.Time) (Range, error) {
	sd, err := plate.IntSetting(ctx, s.d.Settings, settings.KeyPlanShoppingDay)
	if err != nil {
		return Range{}, err
	}
	if r != nil {
		return Range{From: r.From, To: r.To, Window: window.Containing(r.From, sd)}, nil
	}
	w, from, to := window.ShoppingDefault(today, sd)
	return Range{From: from, To: to, Window: w}, nil
}

// acc accumulates one leaf's contributions.
type acc struct {
	leaf     *food.Food
	started  bool
	amount   float64
	unit     string
	mixed    bool
	grams    float64
	toTaste  bool
	uses     []Use
	sessions map[int64]bool
}

// add sums a contribution. Metric mass and volume add up in their base unit
// (g, ml), so 500 ml and 1 l share a unit; any other unit difference makes
// the item mixed (shown in grams).
func (a *acc) add(amount float64, unit string, grams float64, toTaste bool) {
	if toTaste {
		a.toTaste = true
		return
	}
	amount, u := units.ToBase(amount, unit)
	if !a.started {
		a.started = true
		a.unit = u
	} else if u != a.unit {
		a.mixed = true
	}
	a.amount += amount
	a.grams += grams
}

// List builds the list for [from, to]: every confirmed session cooking in
// the range, scaled by portions / reference_portions through its recipe tree,
// and every leaf component on a confirmed plate in the range, × eaters (spec
// §7.7). includeDrafts adds the draft sessions and draft plates. Sessions
// cooking before the range were bought for already, so their leftovers add
// nothing. The food trees load level by level (food.LoadTrees), never per
// session.
func (s *Service) List(ctx context.Context, from, to time.Time, includeDrafts bool) (*List, error) {
	sessions, err := s.d.Source.SessionsCooking(ctx, from, to)
	if err != nil {
		return nil, err
	}
	leaves, err := s.d.Source.LeafUses(ctx, from, to)
	if err != nil {
		return nil, err
	}
	hasDrafts := false
	sessions = slices.DeleteFunc(sessions, func(cs plate.CookSession) bool {
		draft := cs.State == plate.StateDraft
		hasDrafts = hasDrafts || draft
		return draft && !includeDrafts
	})
	leaves = slices.DeleteFunc(leaves, func(lu LeafUse) bool {
		hasDrafts = hasDrafts || lu.Draft
		return lu.Draft && !includeDrafts
	})
	ids := make([]int64, 0, len(sessions)+len(leaves))
	for _, cs := range sessions {
		ids = append(ids, cs.FoodID)
	}
	for _, lu := range leaves {
		ids = append(ids, lu.FoodID)
	}
	nodes, err := food.LoadTrees(ctx, s.d.Foods, ids)
	if err != nil {
		return nil, err
	}

	accs := map[int64]*acc{}
	get := func(leaf *food.Food) *acc {
		a, ok := accs[leaf.ID]
		if !ok {
			a = &acc{leaf: leaf, sessions: map[int64]bool{}}
			accs[leaf.ID] = a
		}
		return a
	}

	for _, cs := range sessions {
		recipe := nodes[cs.FoodID]
		ref := 1.0
		if recipe.ReferencePortions != nil && *recipe.ReferencePortions > 0 {
			ref = *recipe.ReferencePortions
		}
		use := Use{SessionID: &cs.ID, FoodID: recipe.ID, FoodName: recipe.Name, Date: cs.CookDate, SlotID: cs.CookSlotID, Draft: cs.State == plate.StateDraft}
		err := expand(nodes, recipe, cs.Portions/ref, 0, func(leaf *food.Food, amount float64, unit string, grams float64, toTaste bool) {
			a := get(leaf)
			a.add(amount, unit, grams, toTaste)
			if !a.sessions[cs.ID] {
				a.sessions[cs.ID] = true
				a.uses = append(a.uses, use)
			}
		})
		if err != nil {
			return nil, err
		}
	}
	for _, lu := range leaves {
		leaf := nodes[lu.FoodID]
		a := get(leaf)
		a.add(lu.Amount*lu.Eaters, lu.Unit, lu.Grams*lu.Eaters, false)
		a.uses = append(a.uses, Use{FoodID: leaf.ID, FoodName: leaf.Name, Date: lu.Date, SlotID: lu.SlotID, Draft: lu.Draft})
	}

	slots, err := s.d.Slots.List(ctx, false)
	if err != nil {
		return nil, fmt.Errorf("list slots: %w", err)
	}
	order := make(plate.SlotOrder, len(slots))
	for _, sl := range slots {
		order[sl.ID] = sl.SortOrder
	}
	for id, a := range accs {
		if tapWater(a.leaf.Name) {
			delete(accs, id)
		}
	}
	l := group(accs, order)
	l.HasDrafts = hasDrafts
	return l, nil
}

// expand walks composed food f at factor and emits each leaf line. A leaf
// child keeps its own unit, scaled by factor. A composed child contributes
// the share of its batch the parent uses: factor × link grams / the child's
// total child grams.
func expand(nodes map[int64]*food.Food, f *food.Food, factor float64, depth int,
	emit func(leaf *food.Food, amount float64, unit string, grams float64, toTaste bool),
) error {
	if depth > maxDepth {
		return fmt.Errorf("%w: food tree deeper than %d", domain.ErrInvalidInput, maxDepth)
	}
	for _, ch := range f.Children {
		child := nodes[ch.ChildID]
		if child.Kind == food.KindLeaf {
			emit(child, ch.Amount*factor, ch.Unit, ch.Grams*factor, ch.ToTaste)
			continue
		}
		total := 0.0
		for _, gc := range child.Children {
			if !gc.ToTaste {
				total += gc.Grams
			}
		}
		if total <= 0 {
			continue
		}
		if err := expand(nodes, child, factor*ch.Grams/total, depth+1, emit); err != nil {
			return err
		}
	}
	return nil
}

// group turns the accumulators into sections in walk order, items sorted by
// name, uses in cell order (D12; sessions before leaf components in a cell).
func group(accs map[int64]*acc, order plate.SlotOrder) *List {
	bySection := map[food.ShopSection][]Item{}
	for _, a := range accs {
		it := Item{FoodID: a.leaf.ID, Name: a.leaf.Name, TotalGrams: a.grams, UsedIn: a.uses}
		sec := SectionOf(a.leaf)
		switch {
		case !a.started:
			it.ToTaste = true
		case sec == food.SectionSpicesOils && volumeFood(sec, a.leaf.Name) && (a.mixed || a.unit == "g"):
			// A sauce, oil or vinegar a recipe gave in grams is bought by
			// volume: shown in ml at water density, as spoons became ml.
			it.Display = units.Display(a.grams, "ml")
		case a.mixed || (a.unit == "ml" && !volumeFood(sec, a.leaf.Name)):
			it.Display = units.Display(a.grams, "g")
		default:
			it.Display = units.Display(a.amount, a.unit)
			if buy, ok := units.Buy(a.amount, a.unit); ok {
				it.Buy = &buy
			}
		}
		slices.SortStableFunc(it.UsedIn, func(a, b Use) int { return compareUses(a, b, order) })
		bySection[sec] = append(bySection[sec], it)
	}
	out := &List{Sections: []Section{}}
	for _, sec := range food.ShopSections {
		items := bySection[sec]
		if len(items) == 0 {
			continue
		}
		slices.SortFunc(items, func(a, b Item) int {
			if c := strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)); c != 0 {
				return c
			}
			return cmp.Compare(a.FoodID, b.FoodID)
		})
		out.Sections = append(out.Sections, Section{Section: sec, Items: items})
		out.Count += len(items)
	}
	return out
}

// waterModifiers are the words that leave water plain: its temperature and
// salt ("boiling water", "Salzwasser", "kaltes Wasser").
var waterModifiers = []string{
	"kochend", "heiß", "kalt", "lauwarm", "kochendes", "heißes", "heisses", "warmes", "kaltes", "lauwarmes", "gesalzenes", "frisches",
	"boiling", "hot", "warm", "cold", "lukewarm", "salted", "salt", "tap", "ice", "plain", "fresh", "cooking",
	"leitungs", "salz", "eis", "koch", "nudel", "pasta",
}

// tapWater reports whether a food is water from the tap, plain or salted:
// it is not bought, so it stays off the shopping list (it still counts in
// the recipe and its nutrition). Mineral, sparkling or coconut water is
// bought; any word beside "water" and its modifiers keeps it listed.
func tapWater(name string) bool {
	words := strings.FieldsFunc(strings.ToLower(name), func(r rune) bool { return !unicode.IsLetter(r) })
	found := false
	for _, w := range words {
		switch {
		case w == "water" || w == "wasser":
			found = true
		case slices.Contains(waterModifiers, w):
		default:
			// A compound ("Leitungswasser", "Salzwasser"): a modifier, then water.
			rest, ok := strings.CutSuffix(w, "wasser")
			if !ok || !slices.Contains(waterModifiers, rest) {
				return false
			}
			found = true
		}
	}
	return found
}

// liquidWords mark a food in a dry or spice section that is a liquid.
var liquidWords = []string{"öl", "oil", "essig", "vinegar", "sauce", "soße", "sirup", "syrup", "brühe", "broth", "stock", "wein", "wine"}

// solidWords mark the dry or pasty form of a liquid word (stock powder, a
// stock cube, a broth paste): bought by weight.
var solidWords = []string{"pulver", "powder", "würfel", "cube", "paste", "granulat", "granules", "konzentrat", "concentrate"}

// volumeFood reports whether a food is bought by volume. Spoons and cups of
// a recipe are converted to ml assuming water density (the food has no
// density of its own), which is only meaningful for liquids; flour, nuts,
// honey, nut butter and spices show in grams. Dry goods and bakery are solid;
// a spice-section food is solid unless its name says it is a liquid and not
// a powder, cube or paste of one.
func volumeFood(sec food.ShopSection, name string) bool {
	n := strings.ToLower(name)
	switch sec {
	case food.SectionDryGoods, food.SectionBakery:
		return false
	case food.SectionSpicesOils:
		for _, w := range solidWords {
			if strings.Contains(n, w) {
				return false
			}
		}
		for _, w := range liquidWords {
			if strings.HasPrefix(n, w) || strings.HasSuffix(n, w) || strings.Contains(n, " "+w) {
				return true
			}
		}
		return false
	}
	return true
}

func compareUses(a, b Use, order plate.SlotOrder) int {
	ca := plate.CellKey{Date: a.Date, SlotID: a.SlotID}
	if c := plate.Compare(ca, plate.CellKey{Date: b.Date, SlotID: b.SlotID}, order); c != 0 {
		return c
	}
	// Sessions first.
	if (a.SessionID == nil) != (b.SessionID == nil) {
		if a.SessionID != nil {
			return -1
		}
		return 1
	}
	return strings.Compare(a.FoodName, b.FoodName)
}
