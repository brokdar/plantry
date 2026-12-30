package food

import (
	"context"
	"fmt"
	"slices"

	"github.com/jaltszeimer/plantry/backend/internal/domain"
	"github.com/jaltszeimer/plantry/backend/internal/domain/gates"
)

// AllergenGroups is what the ingredient holds and what the user says it does
// not hold (gates.Allergens).
func (l LeafName) AllergenGroups() []gates.Allergen {
	return gates.Allergens(append([]string{l.Name}, l.Other...), l.Said)
}

// AllergenGroups is what leaf f holds and what the user says it does not
// hold.
func (f *Food) AllergenGroups() []gates.Allergen { return ingredientName(f).AllergenGroups() }

// AllergensInName lists the allergen groups leaf f's names show, whatever the
// user said.
func (f *Food) AllergensInName() []string {
	l := ingredientName(f)
	l.Said = nil
	codes := []string{}
	for _, a := range l.AllergenGroups() {
		codes = append(codes, a.Code)
	}
	return codes
}

// HeldAllergen is an allergen group a recipe holds, with one ingredient that
// brings it.
type HeldAllergen struct {
	gates.Allergen
	FoodID     int64
	Ingredient string
}

// AllergensIn lists the allergen groups the ingredients hold, one entry per
// group and ingredient holding it: in gates.AllergenCodes order, then in
// ingredient order.
func AllergensIn(ings []LeafName) []HeldAllergen {
	held := map[string][]HeldAllergen{}
	for _, in := range ings {
		for _, a := range in.AllergenGroups() {
			if a.Holds {
				held[a.Code] = append(held[a.Code], HeldAllergen{Allergen: a, FoodID: in.ID, Ingredient: in.Name})
			}
		}
	}
	var out []HeldAllergen
	for _, code := range gates.AllergenCodes {
		out = append(out, held[code]...)
	}
	return out
}

// GateAllergens is what leaf f holds as the gates read it
// (gates.Ingredient.Stored).
func (f *Food) GateAllergens() map[string]bool {
	out := map[string]bool{}
	for _, a := range f.AllergenGroups() {
		out[a.Code] = a.Holds
	}
	return out
}

// IngredientsOf lists the leaves of recipe id once, in recipe order; nodes is
// a LoadTrees result.
func IngredientsOf(nodes map[int64]*Food, id int64) []LeafName {
	return (&walk{nodes: nodes}).ingredients(nodes[id], 0, map[int64]bool{}, nil)
}

// GateAllergensOf is GateAllergens for any food of nodes, a LoadTrees result.
// A recipe holds what its ingredients hold. It is said not to hold a group
// when the user denied it on an ingredient whose name shows it and no other
// ingredient holds it; every other group is left to the recipe's own name.
func GateAllergensOf(nodes map[int64]*Food, id int64) map[string]bool {
	f := nodes[id]
	if f.Kind == KindLeaf {
		return f.GateAllergens()
	}
	out := map[string]bool{}
	for _, in := range IngredientsOf(nodes, id) {
		shown := LeafName{Name: in.Name, Other: in.Other}.AllergenGroups()
		for _, a := range in.AllergenGroups() {
			denied := !a.Holds && slices.ContainsFunc(shown, func(s gates.Allergen) bool { return s.Code == a.Code })
			if a.Holds || (denied && !out[a.Code]) {
				out[a.Code] = a.Holds
			}
		}
	}
	return out
}

// SetAllergens sets the user's word on allergen groups of leaf id: true, it
// holds the group, false, it does not, nil, nothing said, so the group is
// detected from the names again. Groups not in words keep what is stored.
func (s *Service) SetAllergens(ctx context.Context, id int64, words map[string]*bool) (*Food, error) {
	if len(words) == 0 {
		return nil, fmt.Errorf("%w: no allergen group given", domain.ErrInvalidInput)
	}
	for code := range words {
		if !slices.Contains(gates.AllergenCodes, code) {
			return nil, fmt.Errorf("%w: %q", domain.ErrInvalidAllergen, code)
		}
	}
	f, err := s.repo.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if f.Kind != KindLeaf {
		return nil, fmt.Errorf("%w: food %d", domain.ErrAllergenLeafOnly, id)
	}
	return s.repo.SetAllergens(ctx, id, words)
}
