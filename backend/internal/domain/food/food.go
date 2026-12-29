// Package food is the unified aggregate root for what used to be ingredients +
// components: a single recursive "Food" that can be a LEAF (direct per-100g
// nutrition — apple, chicken breast, rice) or COMPOSED (built from child Foods
// with optional instructions + tags — schnitzel with potato salad, homemade
// pesto). Plates and templates reference a Food by ID regardless of kind.
package food

import (
	"time"

	"github.com/jaltszeimer/plantry/backend/internal/domain/diet"
)

// Kind discriminates between leaf foods (own direct nutrition) and composed
// foods (nutrition aggregated from child foods).
type Kind string

const (
	KindLeaf     Kind = "leaf"
	KindComposed Kind = "composed"
)

// Source indicates how a leaf food was created.
type Source = string

const (
	SourceManual Source = "manual"
	SourceOFF    Source = "off"
	SourceFDC    Source = "fdc"
)

// Role categorises a composed food for meal planning.
type Role string

const (
	RoleMain        Role = "main"
	RoleSideStarch  Role = "side_starch"
	RoleSideVeg     Role = "side_veg"
	RoleSideProtein Role = "side_protein"
	RoleSauce       Role = "sauce"
	RoleDrink       Role = "drink"
	RoleDessert     Role = "dessert"
	RoleStandalone  Role = "standalone"
)

var validRoles = map[Role]bool{
	RoleMain:        true,
	RoleSideStarch:  true,
	RoleSideVeg:     true,
	RoleSideProtein: true,
	RoleSauce:       true,
	RoleDrink:       true,
	RoleDessert:     true,
	RoleStandalone:  true,
}

// validLeafRoles are the roles a leaf may carry as an override: main and
// standalone name whole meals and stay recipe-only.
var validLeafRoles = map[Role]bool{
	RoleSideStarch:  true,
	RoleSideVeg:     true,
	RoleSideProtein: true,
	RoleSauce:       true,
	RoleDrink:       true,
	RoleDessert:     true,
}

// ValidRole reports whether r is a known food role.
func ValidRole(r Role) bool { return validRoles[r] }

// Food is the unified aggregate root.
type Food struct {
	ID   int64
	Kind Kind
	Name string

	// Names are a leaf's stored names per language (nil for composed). On a
	// write, a nil map or a missing key keeps what is stored.
	Names Names

	// LEAF provenance (required for leaf, nil for composed).
	Source  *Source
	Barcode *string
	OffID   *string
	FdcID   *string

	// LEAF direct per-100g nutrition (nil for composed).
	Kcal100g         *float64
	Protein100g      *float64
	Fat100g          *float64
	Carbs100g        *float64
	Fiber100g        *float64
	Sodium100g       *float64
	SaturatedFat100g *float64
	TransFat100g     *float64
	Cholesterol100g  *float64 // mg
	Sugar100g        *float64
	Potassium100g    *float64 // mg
	Calcium100g      *float64 // mg
	Iron100g         *float64 // mg
	Magnesium100g    *float64 // mg
	Phosphorus100g   *float64 // mg
	Zinc100g         *float64 // mg
	VitaminA100g     *float64 // µg RAE
	VitaminC100g     *float64 // mg
	VitaminD100g     *float64 // µg
	VitaminB12100g   *float64 // µg
	VitaminB6100g    *float64 // mg
	Folate100g       *float64 // µg DFE

	// COMPOSED metadata (nil for leaf).
	Role              *Role
	VariantGroupID    *int64
	ReferencePortions *float64
	PrepMinutes       *int
	CookMinutes       *int
	Notes             *string
	// KeepDays is how many days after cooking leftovers stay good; nil means
	// the plan.default_keep_days setting applies.
	KeepDays *int
	// Freezable is nil when unknown; false forbids freezer portions (D14).
	Freezable *bool

	// LEAF store section override (D18); nil means the section is
	// classified from the name (shopping.Classify).
	ShopSection *ShopSection

	// DietOverride is the user's diet class (D28), for both kinds; nil means
	// the class is derived.
	DietOverride *diet.Class

	// NoCookOverride is the user's "needs no cooking" flag, for both kinds;
	// nil means planning.NoCook derives it.
	NoCookOverride *bool

	// ServingG is the grams of one serving of an eat-as-is leaf; nil means
	// none stored (planning.TypicalLeafGrams applies).
	ServingG *float64

	// AllergenWords is the user's word on a leaf's allergen groups
	// (gates.AllergenCodes): true, it holds the group, false, it does not; a
	// group without a key is detected from the names (AllergenGroups). Create
	// stores them, Update keeps the stored ones: only SetAllergens changes them.
	AllergenWords map[string]bool

	// Shared.
	SourceURL   *string // where the food was imported from
	Description *string
	ImagePath   *string
	Favorite    bool
	// Archived hides a recipe from planning and lists (LIB-4); it stays
	// readable by id.
	Archived bool
	// Trial: the assistant added the recipe and it has not been cooked
	// without a dislike yet (NEW-1); see OnTrial. TrialSeen: the recipe was
	// opened, so its To try badge is gone (NEW-3).
	Trial, TrialSeen bool

	// Derived, never stored: set only by Service.Derive.
	// History is the composed food's eating history (D16), UsedInCount the
	// number of recipes using a leaf.
	History     History
	UsedInCount int
	// HiddenBaseID is the recipe this food is a hidden substitution variant of
	// (0: it is not one). Only LookupByIDs sets it.
	HiddenBaseID int64
	// DietClass is the effective diet class and DietClassSource where it
	// comes from; set by Service.Derive, Service.DeriveDiet or
	// SetDietClasses.
	DietClass       diet.Class
	DietClassSource DietSource
	// DietAtLeast is what a recipe of unknown class is at least: the least
	// restrictive known class among its ingredients (diet.AtLeast). The class
	// itself when that is known.
	DietAtLeast diet.Class

	// Composed children and associated data. Nil/empty for leaf.
	Children     []FoodComponent
	Instructions []Instruction
	Tags         []string

	// Leaf-only unit→grams overrides. Nil/empty for composed.
	Portions []Portion

	CreatedAt time.Time
	UpdatedAt time.Time
}

// FoodComponent links a child food into a composed parent with a quantity.
// ChildName + ChildKind are populated on read for UI display; not persisted
// back on write. GramsSource is computed by the grams resolver and not
// persisted.
type FoodComponent struct {
	ID          int64
	ParentID    int64
	ChildID     int64
	ChildName   string
	ChildKind   Kind
	Amount      float64
	Unit        string
	Grams       float64
	GramsSource string
	SortOrder   int
	// ToTaste marks a "to taste" seasoning line (MATCH-6): Amount and Grams
	// stay nominal and every nutrition sum skips the row.
	ToTaste bool
}

// Grams-resolution sources surfaced by the service for UI confidence badges.
// Not persisted.
const (
	GramsSourceDirect   = "direct"   // unit is a mass (g/kg/mg/oz/lb), exact
	GramsSourcePortion  = "portion"  // matched a food-specific portion
	GramsSourceDefault  = "default"  // universal mass default (e.g., "oz")
	GramsSourceFallback = "fallback" // universal volume default (water-density)
	GramsSourceManual   = "manual"   // user-supplied grams; unit unresolved
)

// Instruction is a numbered cooking step on a composed food.
type Instruction struct {
	ID         int64
	FoodID     int64
	StepNumber int
	Text       string
}

// Portion is a unit→grams override on a leaf food (e.g., "1 cup rice = 158 g").
type Portion struct {
	FoodID int64
	Unit   string
	Grams  float64
}

// ArchiveScope says which foods by archive state a listing keeps. The zero
// value keeps the active ones, so a reader is safe by default.
type ArchiveScope int

// Archive scopes.
const (
	ArchiveActive ArchiveScope = iota
	ArchiveOnly
	ArchiveAll
)

// ListQuery filters, paginates, and sorts a food listing.
type ListQuery struct {
	// Archive picks active (default), archived or all foods.
	Archive      ArchiveScope
	Kind         Kind // "" means both kinds
	Search       string
	Role         string
	Tag          string
	FavoriteOnly bool
	// MaxMinutes keeps recipes whose prep + cook minutes are at most this;
	// recipes without any time, or with a total of 0 (unknown), are
	// excluded. 0 means no filter.
	MaxMinutes int
	// NotEatenWeeks keeps recipes not eaten in the last 7×N days. 0 means
	// no filter.
	NotEatenWeeks int
	// CreatedWithinDays keeps foods created in the last N days. 0 means no
	// filter.
	CreatedWithinDays int
	// Diet keeps foods whose effective diet class is at most this one
	// (diet.Compatible); unknown foods are excluded. "" means no filter.
	Diet diet.Class
	// Today anchors the history fields, NotEatenWeeks, CreatedWithinDays and
	// the last_eaten sort (D25).
	Today    time.Time
	Limit    int
	Offset   int
	SortBy   string
	SortDesc bool
}

// ListResult wraps a page of foods with the total count.
type ListResult struct {
	Items []Food
	Total int
}

// OnTrial reports whether the recipe's trial is running: started, not
// archived and not ended by a good first cooking (History.TrialDone, NEW-2).
// History must be derived.
func (f *Food) OnTrial() bool { return f.Trial && !f.Archived && !f.History.TrialDone }

// ToTry reports whether the recipe shows the To try badge (NEW-3).
func (f *Food) ToTry() bool { return f.OnTrial() && !f.TrialSeen }
