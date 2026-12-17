package food

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/jaltszeimer/plantry/backend/internal/domain"
	"github.com/jaltszeimer/plantry/backend/internal/domain/foodevent"
	"github.com/jaltszeimer/plantry/backend/internal/domain/units"
)

var validSources = map[Source]bool{
	SourceManual: true,
	SourceOFF:    true,
	SourceFDC:    true,
}

// ImageDeleter removes stored image files. Used for orphan cleanup on Delete.
type ImageDeleter interface {
	Delete(category string, id int64) error
}

// ImageSaver downloads and stores an image from a URL.
// Returns the relative path of the saved image (e.g., "foods/42.jpg").
type ImageSaver interface {
	SaveFromURL(ctx context.Context, url, category string, id int64) (string, error)
}

// Service holds business logic for foods (both leaf and composed).
type Service struct {
	repo            Repository
	images          ImageDeleter                        // optional; nil-safe
	imgStore        ImageSaver                          // optional; nil-safe
	portionProvider PortionProvider                     // optional; SyncPortionsFromFDC returns ErrLookupFailed when nil
	saved           func(ctx context.Context, id int64) // optional; see WithSaved
	events          Recorder                            // set by WithEvents; Archive needs it
	favourite       FavouriteLearner                    // optional; see WithFavourites
}

// FavouriteLearner learns from a favourite star (taste.Service.Favourite).
type FavouriteLearner interface {
	Favourite(ctx context.Context, foodID int64, on bool) error
}

// WithFavourites sets the learner SetFavorite tells, in its unit of work
// (it needs WithEvents for that).
func (s *Service) WithFavourites(l FavouriteLearner) *Service {
	s.favourite = l
	return s
}

// NewService creates a food service backed by the given repository.
func NewService(repo Repository) *Service {
	return &Service{repo: repo}
}

// WithImageStore wires an image deleter so Delete cleans up orphaned image files.
func (s *Service) WithImageStore(img ImageDeleter) *Service {
	s.images = img
	return s
}

// WithImageSaver wires an image saver so CreateFromLookup can download images.
func (s *Service) WithImageSaver(img ImageSaver) *Service {
	s.imgStore = img
	return s
}

// WithPortionProvider wires an external source for per-unit gram weights
// (typically FDC). When unset, SyncPortionsFromFDC returns ErrLookupFailed.
func (s *Service) WithPortionProvider(p PortionProvider) *Service {
	s.portionProvider = p
	return s
}

// WithSaved sets a hook called after a composed food is created or updated
// (the Chef's attribute labelling, ATTR-2).
func (s *Service) WithSaved(fn func(ctx context.Context, id int64)) *Service {
	s.saved = fn
	return s
}

// notifySaved runs the saved hook for a composed food.
func (s *Service) notifySaved(ctx context.Context, f *Food) {
	if s.saved != nil && f.Kind == KindComposed {
		s.saved(ctx, f.ID)
	}
}

// ErrNoFdcID is returned when portion sync is requested for a food without
// an fdc_id (manual or OFF-sourced).
var ErrNoFdcID = errors.New("food has no fdc_id")

// Create validates and persists a new food (leaf or composed).
func (s *Service) Create(ctx context.Context, f *Food) error {
	if err := s.validate(f); err != nil {
		return err
	}
	if f.Kind == KindComposed {
		if err := s.resolveGrams(ctx, f.Children); err != nil {
			return err
		}
	}
	if err := s.repo.Create(ctx, f); err != nil {
		return err
	}
	s.notifySaved(ctx, f)
	return nil
}

// CreateFromLookup creates a leaf food and runs best-effort post-create
// enrichment: FDC portion sync, a serving-size portion, and image download.
// Returns the hydrated food (with portions loaded).
func (s *Service) CreateFromLookup(ctx context.Context, f *Food, servingQuantityG *float64, imageURL *string) (*Food, error) {
	if err := s.Create(ctx, f); err != nil {
		return nil, err
	}

	// Best-effort FDC portion sync so the user gets honey tbsp=21g etc.
	if f.FdcID != nil && *f.FdcID != "" {
		_, _ = s.SyncPortionsFromFDC(ctx, f.ID)
	}

	// OFF-sourced products carry a per-serving gram weight.
	if servingQuantityG != nil && *servingQuantityG > 0 {
		_ = s.UpsertPortion(ctx, &Portion{
			FoodID: f.ID,
			Unit:   "serving",
			Grams:  *servingQuantityG,
		})
	}

	// Download image if URL provided + image store available.
	if imageURL != nil && *imageURL != "" && s.imgStore != nil {
		imgPath, err := s.imgStore.SaveFromURL(ctx, *imageURL, "foods", f.ID)
		if err == nil {
			f.ImagePath = &imgPath
			_ = s.Update(ctx, f)
		}
	}

	return s.Get(ctx, f.ID)
}

// Get retrieves a food by ID with its children, instructions, tags, and portions.
func (s *Service) Get(ctx context.Context, id int64) (*Food, error) {
	return s.repo.Get(ctx, id)
}

// LeafIDByName returns the ID of the leaf food with this name in any language, so a
// caller hitting ErrDuplicateName can point at the existing food.
func (s *Service) LeafIDByName(ctx context.Context, name string) (int64, error) {
	return s.repo.LeafIDByName(ctx, name)
}

// Update validates and persists changes, replacing all children. Detects
// cycles on composed foods before writing.
func (s *Service) Update(ctx context.Context, f *Food) error {
	if err := s.validate(f); err != nil {
		return err
	}
	if f.Kind == KindComposed {
		if err := s.resolveGrams(ctx, f.Children); err != nil {
			return err
		}
		if err := s.detectCycles(ctx, f); err != nil {
			return err
		}
	}
	if err := s.repo.Update(ctx, f); err != nil {
		return err
	}
	s.notifySaved(ctx, f)
	return nil
}

// Delete removes a food by ID and best-effort deletes its stored image.
func (s *Service) Delete(ctx context.Context, id int64) error {
	if err := s.repo.Delete(ctx, id); err != nil {
		return err
	}
	if s.images != nil {
		_ = s.images.Delete("foods", id)
	}
	return nil
}

// maxListLimit caps a List page.
const maxListLimit = 10000

// List returns a page of foods matching the query. Derived fields are not
// set; callers that need them call Derive.
func (s *Service) List(ctx context.Context, q ListQuery) (*ListResult, error) {
	if q.MaxMinutes < 0 || q.NotEatenWeeks < 0 || q.CreatedWithinDays < 0 {
		return nil, fmt.Errorf("%w: list filters must not be negative", domain.ErrInvalidInput)
	}
	if q.Limit <= 0 {
		q.Limit = 50
	}
	if q.Limit > maxListLimit {
		q.Limit = maxListLimit
	}
	if q.SortBy == "" {
		q.SortBy = "name"
	}
	if q.Diet != "" {
		return s.listByDiet(ctx, q)
	}
	return s.repo.List(ctx, q)
}

// Recorder is the food change log (foodevent.Service).
type Recorder interface {
	Recorded(ctx context.Context, fn func(ctx context.Context) error) (foodevent.Undo, error)
	Record(ctx context.Context, e foodevent.Event) error
}

// WithEvents wires the food change log, which Archive and Restore write to.
func (s *Service) WithEvents(r Recorder) *Service {
	s.events = r
	return s
}

var _ foodevent.Restorer = (*Service)(nil)

// archiveSnapshot is the recipe kind's food event JSON.
type archiveSnapshot struct {
	Archived bool `json:"archived"`
}

// Archive hides recipe id from planning and lists (LIB-4); it stays readable
// by id and can be planned by hand. Archive and Unarchive log a recipe food
// event and return the undo token of the change.
func (s *Service) Archive(ctx context.Context, id int64) (*Food, foodevent.Undo, error) {
	return s.setArchived(ctx, id, true)
}

// Restore sets recipe id's archive state back to before (the recipe kind's
// foodevent.Restorer).
func (s *Service) Restore(ctx context.Context, id int64, before json.RawMessage) error {
	var snap archiveSnapshot
	if err := json.Unmarshal(before, &snap); err != nil {
		return fmt.Errorf("recipe snapshot of food %d: %w", id, err)
	}
	_, err := s.repo.SetArchived(ctx, id, snap.Archived)
	return err
}

// Unarchive puts recipe id back into planning and lists.
func (s *Service) Unarchive(ctx context.Context, id int64) (*Food, foodevent.Undo, error) {
	return s.setArchived(ctx, id, false)
}

func (s *Service) setArchived(ctx context.Context, id int64, archived bool) (*Food, foodevent.Undo, error) {
	var out *Food
	undo, err := s.events.Recorded(ctx, func(ctx context.Context) error {
		old, err := s.repo.Get(ctx, id)
		if err != nil {
			return err
		}
		if old.Kind != KindComposed {
			return fmt.Errorf("%w: only a recipe can be archived", domain.ErrInvalidInput)
		}
		if old.Archived == archived {
			out = old
			return nil
		}
		if out, err = s.repo.SetArchived(ctx, id, archived); err != nil {
			return err
		}
		before, _ := json.Marshal(archiveSnapshot{Archived: old.Archived})
		after, _ := json.Marshal(archiveSnapshot{Archived: archived})
		return s.events.Record(ctx, foodevent.Event{
			Kind: foodevent.KindRecipe, SubjectID: id, Action: foodevent.ActionUpdate, Before: before, After: after,
		})
	})
	if err != nil {
		return nil, foodevent.Undo{}, err
	}
	return out, undo, nil
}

// SetFavorite toggles the favorite flag. Favorites surface first in listings
// and bias the kitchen agent's fill-empty picks.
func (s *Service) SetFavorite(ctx context.Context, id int64, favorite bool) (*Food, error) {
	if s.favourite == nil || s.events == nil {
		return s.repo.SetFavorite(ctx, id, favorite)
	}
	var out *Food
	_, err := s.events.Recorded(ctx, func(ctx context.Context) error {
		f, err := s.repo.SetFavorite(ctx, id, favorite)
		if err != nil {
			return err
		}
		out = f
		return s.favourite.Favourite(ctx, id, favorite)
	})
	return out, err
}

// ── Portions ──────────────────────────────────────────────────────────

// ListPortions returns all unit→grams overrides for a leaf food.
func (s *Service) ListPortions(ctx context.Context, foodID int64) ([]Portion, error) {
	f, err := s.repo.Get(ctx, foodID)
	if err != nil {
		return nil, err
	}
	if f.Kind != KindLeaf {
		return nil, fmt.Errorf("%w: portions only apply to leaf foods", domain.ErrInvalidInput)
	}
	return s.repo.ListPortions(ctx, foodID)
}

// UpsertPortion creates or updates a portion override for a leaf food.
func (s *Service) UpsertPortion(ctx context.Context, p *Portion) error {
	if p.Unit == "" {
		return fmt.Errorf("%w: unit required", domain.ErrInvalidInput)
	}
	if p.Grams <= 0 {
		return fmt.Errorf("%w: grams must be positive", domain.ErrInvalidInput)
	}
	f, err := s.repo.Get(ctx, p.FoodID)
	if err != nil {
		return err
	}
	if f.Kind != KindLeaf {
		return fmt.Errorf("%w: portions only apply to leaf foods", domain.ErrInvalidInput)
	}
	return s.repo.UpsertPortion(ctx, p)
}

// DeletePortion removes a portion override.
func (s *Service) DeletePortion(ctx context.Context, foodID int64, unit string) error {
	return s.repo.DeletePortion(ctx, foodID, unit)
}

// SyncPortionsFromFDC fetches foodPortions from FDC for the food's fdc_id,
// normalizes unit names, groups by canonical key, takes the median gram weight
// per unit, and upserts each into food_portions. Only valid for leaf foods
// with an fdc_id. Returns the count of portions written.
func (s *Service) SyncPortionsFromFDC(ctx context.Context, id int64) (int, error) {
	f, err := s.repo.Get(ctx, id)
	if err != nil {
		return 0, err
	}
	if f.Kind != KindLeaf {
		return 0, fmt.Errorf("%w: portion sync only applies to leaf foods", domain.ErrInvalidInput)
	}
	if f.FdcID == nil || *f.FdcID == "" {
		return 0, fmt.Errorf("%w: %w", domain.ErrInvalidInput, ErrNoFdcID)
	}
	if s.portionProvider == nil {
		return 0, fmt.Errorf("%w: no portion provider configured", domain.ErrLookupFailed)
	}
	fdcID, err := strconv.Atoi(*f.FdcID)
	if err != nil {
		return 0, fmt.Errorf("%w: invalid fdc_id %q", domain.ErrInvalidInput, *f.FdcID)
	}
	portions, err := s.portionProvider.GetFoodPortions(ctx, fdcID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return 0, fmt.Errorf("%w: fdc food %d not found", domain.ErrNotFound, fdcID)
		}
		return 0, fmt.Errorf("%w: fdc portions: %v", domain.ErrLookupFailed, err)
	}
	grouped := groupPortions(portions)
	count := 0
	for unit, grams := range grouped {
		m := median(grams)
		if m <= 0 {
			continue
		}
		if err := s.repo.UpsertPortion(ctx, &Portion{
			FoodID: id,
			Unit:   unit,
			Grams:  m,
		}); err != nil {
			return count, fmt.Errorf("upsert portion %s: %w", unit, err)
		}
		count++
	}
	return count, nil
}

// ── Variants ──────────────────────────────────────────────────────────

// CreateVariant creates a skeleton composed food in the same variant group as
// parent. If parent has no group, one is created + assigned first.
func (s *Service) CreateVariant(ctx context.Context, parentID int64) (*Food, error) {
	parent, err := s.repo.Get(ctx, parentID)
	if err != nil {
		return nil, err
	}
	if parent.Kind != KindComposed {
		return nil, fmt.Errorf("%w: variants only apply to composed foods", domain.ErrInvalidInput)
	}
	if parent.VariantGroupID == nil {
		groupID, err := s.repo.CreateVariantGroup(ctx, parent.Name)
		if err != nil {
			return nil, fmt.Errorf("create variant group: %w", err)
		}
		parent.VariantGroupID = &groupID
		if err := s.repo.Update(ctx, parent); err != nil {
			return nil, fmt.Errorf("assign parent to group: %w", err)
		}
	}
	ref := float64(1)
	if parent.ReferencePortions != nil {
		ref = *parent.ReferencePortions
	}
	// Intentionally create with zero children — the variant is a draft that the
	// user populates. The ≥1 child invariant is enforced only by Update, not
	// Create, so this is valid per the domain model.
	variant := &Food{
		Name:              parent.Name + " (variant)",
		Kind:              KindComposed,
		Role:              parent.Role,
		VariantGroupID:    parent.VariantGroupID,
		ReferencePortions: &ref,
	}
	if err := s.repo.Create(ctx, variant); err != nil {
		return nil, fmt.Errorf("create variant: %w", err)
	}
	return variant, nil
}

// ListVariants returns sibling composed foods in the same variant group,
// excluding the given id.
func (s *Service) ListVariants(ctx context.Context, id int64) ([]Food, error) {
	f, err := s.repo.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if f.VariantGroupID == nil {
		return []Food{}, nil
	}
	return s.repo.Siblings(ctx, *f.VariantGroupID, id)
}

// ── Validation ────────────────────────────────────────────────────────

func (s *Service) validate(f *Food) error {
	if f.Name == "" {
		return fmt.Errorf("%w: name required", domain.ErrInvalidInput)
	}
	switch f.Kind {
	case KindLeaf:
		if f.Source == nil || *f.Source == "" {
			src := SourceManual
			f.Source = &src
		}
		if !validSources[*f.Source] {
			return fmt.Errorf("%w: invalid source %q", domain.ErrInvalidInput, *f.Source)
		}
		if err := validateLeafNutrition(f); err != nil {
			return err
		}
		if len(f.Children) > 0 {
			return fmt.Errorf("%w: leaf foods cannot have children", domain.ErrInvalidInput)
		}
		if len(f.Instructions) > 0 {
			return fmt.Errorf("%w: leaf foods cannot have instructions", domain.ErrInvalidInput)
		}
		if f.ReferencePortions != nil {
			return fmt.Errorf("%w: leaf foods cannot have reference_portions", domain.ErrInvalidInput)
		}
		if f.Role != nil && !validLeafRoles[*f.Role] {
			return fmt.Errorf("%w: leaf foods cannot have role %q", domain.ErrInvalidInput, *f.Role)
		}
		if f.VariantGroupID != nil {
			return fmt.Errorf("%w: leaf foods cannot have a variant group", domain.ErrInvalidInput)
		}
		if f.KeepDays != nil || f.Freezable != nil {
			return fmt.Errorf("%w: leaf foods cannot have keep_days or freezable", domain.ErrInvalidInput)
		}
	case KindComposed:
		if f.Role == nil || !ValidRole(*f.Role) {
			return fmt.Errorf("%w: invalid or missing role", domain.ErrInvalidInput)
		}
		if f.ReferencePortions == nil || *f.ReferencePortions <= 0 {
			r := float64(1)
			f.ReferencePortions = &r
		}
		if len(f.Children) == 0 {
			return fmt.Errorf("%w: composed foods require at least one child", domain.ErrInvalidInput)
		}
		if f.Source != nil {
			return fmt.Errorf("%w: composed foods cannot have a source", domain.ErrInvalidInput)
		}
		if f.KeepDays != nil && (*f.KeepDays < MinKeepDays || *f.KeepDays > MaxKeepDays) {
			return fmt.Errorf("%w: keep_days must be between %d and %d", domain.ErrInvalidInput, MinKeepDays, MaxKeepDays)
		}
		if f.Barcode != nil || f.OffID != nil || f.FdcID != nil {
			return fmt.Errorf("%w: composed foods cannot have provenance ids", domain.ErrInvalidInput)
		}
		for i, ch := range f.Children {
			if ch.ChildID == f.ID && f.ID != 0 {
				return fmt.Errorf("%w: child[%d] references its parent (self-loop)", domain.ErrInvalidInput, i)
			}
			if ch.Amount <= 0 {
				return fmt.Errorf("%w: child[%d] amount must be positive", domain.ErrInvalidInput, i)
			}
			if ch.Unit == "" {
				return fmt.Errorf("%w: child[%d] unit required", domain.ErrInvalidInput, i)
			}
		}
		for i, inst := range f.Instructions {
			if inst.Text == "" {
				return fmt.Errorf("%w: instruction[%d] text required", domain.ErrInvalidInput, i)
			}
		}
	default:
		return fmt.Errorf("%w: invalid kind %q", domain.ErrInvalidInput, f.Kind)
	}
	return nil
}

// Keep-days bounds of a composed food (Phase 2 D15); they match the
// plan.default_keep_days setting.
const (
	MinKeepDays = 1
	MaxKeepDays = 7
)

// validateLeafNutrition allows all-nil nutrition — OFF/FDC imports often have
// incomplete data and rejecting them would block valid ingredient creation.
func validateLeafNutrition(f *Food) error {
	checks := []*float64{
		f.Kcal100g, f.Protein100g, f.Fat100g, f.Carbs100g, f.Fiber100g, f.Sodium100g,
	}
	for _, v := range checks {
		if v != nil && *v < 0 {
			return fmt.Errorf("%w: nutrition values must not be negative", domain.ErrInvalidInput)
		}
	}
	return nil
}

// ── Grams resolver ────────────────────────────────────────────────────

// resolveGrams populates Grams + GramsSource for each child via the shared
// ResolveGrams chain. Each child's Unit is normalised in place so callers
// see the canonical key on success.
func (s *Service) resolveGrams(ctx context.Context, children []FoodComponent) error {
	for i := range children {
		ch := &children[i]
		normalized := units.Normalize(ch.Unit)
		if normalized == "" {
			return fmt.Errorf("%w: child[%d] unit required", domain.ErrInvalidInput, i)
		}
		ch.Unit = normalized
		grams, source, err := ResolveGrams(ctx, s.repo, ch.ChildID, ch.Amount, normalized, ch.Grams)
		if err != nil {
			return fmt.Errorf("child[%d]: %w", i, err)
		}
		ch.Grams = grams
		ch.GramsSource = source
	}
	return nil
}

// ── Cycle detection ───────────────────────────────────────────────────

// detectCycles walks the proposed children's reachable sets to make sure none
// can reach the parent (which would create a cycle after the update lands).
func (s *Service) detectCycles(ctx context.Context, f *Food) error {
	if f.ID == 0 {
		// On Create the food has no DB row yet — no existing food can reference
		// it, so a cycle is impossible. Self-loops are caught separately above.
		return nil
	}
	for _, ch := range f.Children {
		if ch.ChildID == f.ID {
			return fmt.Errorf("%w: child references parent (self-loop)", domain.ErrInvalidInput)
		}
		reach, err := s.repo.Reachable(ctx, ch.ChildID)
		if err != nil {
			return fmt.Errorf("reachability for %d: %w", ch.ChildID, err)
		}
		if _, ok := reach[f.ID]; ok {
			return fmt.Errorf("%w: adding child %d would create a cycle", domain.ErrInvalidInput, ch.ChildID)
		}
	}
	return nil
}

// ── Helpers: FDC portion grouping (preserved from ingredient service) ──

func groupPortions(portions []PortionInfo) map[string][]float64 {
	grouped := map[string][]float64{}
	for _, p := range portions {
		if p.GramWeight <= 0 {
			continue
		}
		raw := p.RawUnit
		if raw == "" || raw == "undetermined" {
			raw = p.Modifier
		}
		unit := simplifyFDCUnit(raw)
		if unit == "" {
			continue
		}
		grouped[unit] = append(grouped[unit], p.GramWeight)
	}
	return grouped
}

func simplifyFDCUnit(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" || s == "undetermined" {
		return ""
	}
	if i := strings.Index(s, "("); i > 0 {
		s = strings.TrimSpace(s[:i])
	}
	if i := strings.Index(s, ","); i > 0 {
		head := strings.TrimSpace(s[:i])
		if normed := units.Normalize(head); isKnownUnit(normed) {
			return normed
		}
	}
	switch {
	case s == "small", s == "medium", s == "large", s == "extra small",
		s == "extra large", s == "jumbo", s == "mini":
		return "piece"
	case strings.HasPrefix(s, "nlea serving"):
		return "serving"
	}
	if fields := strings.Fields(s); len(fields) > 1 {
		if normed := units.Normalize(fields[0]); isKnownUnit(normed) {
			return normed
		}
	}
	normed := units.Normalize(s)
	if !isKnownUnit(normed) {
		return ""
	}
	return normed
}

func isKnownUnit(normalized string) bool {
	if normalized == "" {
		return false
	}
	if _, ok := units.LookupDefault(normalized); ok {
		return true
	}
	return units.IsCount(normalized)
}

func median(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	sorted := append([]float64(nil), values...)
	sort.Float64s(sorted)
	n := len(sorted)
	if n%2 == 1 {
		return sorted[n/2]
	}
	return (sorted[n/2-1] + sorted[n/2]) / 2
}
