package recipechange

import (
	"context"
	"math"
	"regexp"

	"github.com/jaltszeimer/plantry/backend/internal/domain/food"
)

// Figures are the energy and the protein of one portion, rounded as the recipe
// page shows them.
type Figures struct {
	Kcal     int `json:"kcal"`
	ProteinG int `json:"protein_g"`
}

// PerPortion compares one portion of the changed recipe with the original.
type PerPortion struct {
	Before Figures `json:"before"`
	After  Figures `json:"after"`
	// Shown: the user is told, as the change moves a figure or the request was
	// about them.
	Shown bool `json:"shown"`
}

// The least change of a portion worth a line.
const (
	minKcal     = 10
	minProteinG = 1
)

// figureWords name energy or protein, or wish for a light dish: "lighter", "a
// light version", "mach es leicht", not "light soy sauce" or "leicht schärfer".
var figureWords = regexp.MustCompile(`(?i)protein|eiwei(ß|ss)|\bkcal\b|calori|kalori|\benerg(y|ie)|\blighter\b|\bleichter(e[nmrs]?)?\b` +
	`|\b(light|leichte[nmrs]?)\s+(version|varia|recipe|rezept|dish|gericht|meal|mahlzeit|\w*essen\b|lunch|dinner)` +
	`|\b(light|leicht)\s*([.,;!?]|please\b|bitte\b|$)`)

// AsksFigures reports a request about energy or protein ("lighter", "mehr
// Eiweiß"): it gets the figures also when they do not move.
func AsksFigures(request string) bool { return figureWords.MatchString(request) }

// answer shows the figures when request asks about them.
func (p *PerPortion) answer(request string) {
	if p != nil && AsksFigures(request) {
		p.Shown = true
	}
}

// perPortion compares the recipe pl plans with base. It is nil when an ingredient
// of either has no nutrition: no number is better than a wrong one. A food that is
// not in the library yet counts with the values it will be stored with.
func (s *Service) perPortion(ctx context.Context, base *food.Food, pl planned) (*PerPortion, error) {
	next := &food.Food{Kind: food.KindComposed, ReferencePortions: base.ReferencePortions}
	added := map[int64]*food.Food{}
	for i, m := range pl.lines {
		c := m.Candidates[m.Pick]
		id := c.LeafID
		if c.ExistingID != nil {
			id = *c.ExistingID
		}
		if id == 0 {
			id = -int64(i + 1)
			added[id] = &food.Food{ID: id, Name: c.Name, Kind: food.KindLeaf, Kcal100g: c.Kcal100g, Protein100g: c.Protein100g, Fat100g: c.Fat100g, Carbs100g: c.Carbs100g}
		}
		next.Children = append(next.Children, pl.component(i, id))
	}
	res := food.NewNutritionResolver(s.foods)
	was, err := res.PerPortionDetailed(ctx, base.ID)
	if err != nil {
		return nil, err
	}
	now, err := res.PerPortionOf(ctx, next, added)
	if err != nil || !was.Complete || !now.Complete {
		return nil, err
	}
	figures := func(d food.Detailed) Figures {
		return Figures{Kcal: int(math.Round(d.Macros.Kcal)), ProteinG: int(math.Round(d.Macros.Protein))}
	}
	moved := func(a, b, least float64) bool { return math.Abs(a-b) >= least-1e-9 }
	return &PerPortion{
		Before: figures(was), After: figures(now),
		Shown: moved(was.Macros.Kcal, now.Macros.Kcal, minKcal) || moved(was.Macros.Protein, now.Macros.Protein, minProteinG),
	}, nil
}
