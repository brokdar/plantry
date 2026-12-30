package food

import "context"

// QueryTranslator rewrites a (possibly non-English) query into an English
// FDC search term. Returns the original query unchanged if no translation is possible.
type QueryTranslator interface {
	Translate(ctx context.Context, query string, trace *LookupTrace) string
}

// CandidatePicker selects the best-matching candidate for a query.
// Returns 0 (first result) if no confident pick can be made.
type CandidatePicker interface {
	Pick(ctx context.Context, query string, candidates []Candidate, trace *LookupTrace) int
}

// Candidate represents an external lookup result (OFF, FDC) that can be
// promoted into a leaf food. Only leaf foods have provenance and direct
// per-100g nutrition, so composed foods never come from a Candidate.
type Candidate struct {
	Name       string `json:"name"`
	SourceName string `json:"source_name,omitempty"`
	Brand      string `json:"brand,omitempty"`
	Source     Source `json:"source"`
	Barcode    string `json:"barcode,omitempty"`
	FdcID      int    `json:"fdc_id,omitempty"`
	ImageURL   string `json:"image_url,omitempty"`
	// ImageFullURL is the largest version of ImageURL, when the source has one.
	ImageFullURL string `json:"image_full_url,omitempty"`
	ExistingID   *int64 `json:"existing_id,omitempty"`
	// Exact marks a local candidate whose normalized name equals the
	// normalized query; only these are safe to link without asking.
	Exact bool `json:"exact,omitempty"`
	// Names are the names an external food gets when it becomes a leaf;
	// Name is one of them, or the text of the search that found it.
	Names Names `json:"names,omitempty"`
	// Stored is what the catalogue leaf of a picked candidate holds
	// (Food.GateAllergens), also of an external one EnsureLeaf would reuse a
	// leaf for; nil for a food new to the catalogue.
	Stored map[string]bool `json:"-"`
	// LeafID is that leaf, 0 for a food new to the catalogue.
	LeafID int64 `json:"-"`
	// leafNames are all names of a local candidate, for matching.
	leafNames []leafName

	// ServingQuantityG is grams per serving as reported by the upstream source
	// (currently OFF). Used to seed a "serving" portion on leaf food create.
	ServingQuantityG *float64 `json:"serving_quantity_g,omitempty"`

	Kcal100g    *float64 `json:"kcal_100g"`
	Protein100g *float64 `json:"protein_100g"`
	Fat100g     *float64 `json:"fat_100g"`
	Carbs100g   *float64 `json:"carbs_100g"`
	Fiber100g   *float64 `json:"fiber_100g,omitempty"`
	Sodium100g  *float64 `json:"sodium_100g,omitempty"`

	SaturatedFat100g *float64 `json:"saturated_fat_100g,omitempty"`
	TransFat100g     *float64 `json:"trans_fat_100g,omitempty"`
	Cholesterol100g  *float64 `json:"cholesterol_100g,omitempty"`
	Sugar100g        *float64 `json:"sugar_100g,omitempty"`
	Potassium100g    *float64 `json:"potassium_100g,omitempty"`
	Calcium100g      *float64 `json:"calcium_100g,omitempty"`
	Iron100g         *float64 `json:"iron_100g,omitempty"`
	Magnesium100g    *float64 `json:"magnesium_100g,omitempty"`
	Phosphorus100g   *float64 `json:"phosphorus_100g,omitempty"`
	Zinc100g         *float64 `json:"zinc_100g,omitempty"`
	VitaminA100g     *float64 `json:"vitamin_a_100g,omitempty"`
	VitaminC100g     *float64 `json:"vitamin_c_100g,omitempty"`
	VitaminD100g     *float64 `json:"vitamin_d_100g,omitempty"`
	VitaminB12100g   *float64 `json:"vitamin_b12_100g,omitempty"`
	VitaminB6100g    *float64 `json:"vitamin_b6_100g,omitempty"`
	Folate100g       *float64 `json:"folate_100g,omitempty"`
}

// FoodProvider searches external food databases by name.
type FoodProvider interface {
	SearchByName(ctx context.Context, query string, limit int) ([]Candidate, error)
}

// FoodByIDProvider fetches a single food by its upstream FDC ID.
type FoodByIDProvider interface {
	GetByID(ctx context.Context, fdcID int) (Candidate, error)
}

// BarcodeProvider extends FoodProvider with barcode lookup.
type BarcodeProvider interface {
	FoodProvider
	LookupBarcode(ctx context.Context, barcode string) ([]Candidate, error)
}

// PortionInfo is the provider-neutral shape of a per-unit gram weight from an
// external source (e.g., FDC's foodPortions).
type PortionInfo struct {
	RawUnit    string
	Modifier   string
	GramWeight float64
}

// PortionProvider supplies per-food unit → grams conversions used to seed
// food_portions. FDC implements this; OFF surfaces only a generic serving
// handled directly on import.
type PortionProvider interface {
	GetFoodPortions(ctx context.Context, fdcID int) ([]PortionInfo, error)
}
