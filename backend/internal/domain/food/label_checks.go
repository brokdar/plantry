package food

import (
	"cmp"
	"context"
	"slices"
	"strings"

	"github.com/jaltszeimer/plantry/backend/internal/domain/gates"
)

// OpenAllergens are the groups of listed (the household's) for which only the
// label can tell whether the ingredient holds them (gates.OpenAllergens).
func (l LeafName) OpenAllergens(listed []string) []string {
	return gates.OpenAllergens(append([]string{l.Name}, l.Other...), l.Said, listed)
}

// LabelCheck is an ingredient whose label the household should read: Open are
// the groups in question and Recipes the recipes that use it, by name.
type LabelCheck struct {
	LeafName
	Open    []string
	Recipes []RecipeRef
}

// RecipeRef names a recipe.
type RecipeRef struct {
	ID   int64
	Name string
}

// LabelChecks lists the ingredients with an open group of listed: those of
// recipe id, or, with id 0, those of every recipe the planner may pick (not
// archived), the ingredient most recipes use first. An ingredient of a recipe
// inside a recipe counts for both.
func (s *Service) LabelChecks(ctx context.Context, listed []string, id int64) ([]LabelCheck, error) {
	if len(listed) == 0 {
		return nil, nil
	}
	ids := []int64{id}
	if id == 0 {
		res, err := s.repo.List(ctx, ListQuery{Kind: KindComposed, Limit: maxListLimit})
		if err != nil {
			return nil, err
		}
		ids = ids[:0]
		for _, f := range res.Items {
			ids = append(ids, f.ID)
		}
	}
	nodes, err := LoadTrees(ctx, s.repo, ids)
	if err != nil {
		return nil, err
	}
	w := &walk{nodes: nodes}
	at := map[int64]int{}
	var out []LabelCheck
	for _, rid := range ids {
		f := nodes[rid]
		for _, in := range w.ingredients(f, 0, map[int64]bool{}, nil) {
			i, seen := at[in.ID]
			if !seen {
				i = len(out)
				at[in.ID] = i
				out = append(out, LabelCheck{LeafName: in, Open: in.OpenAllergens(listed)})
			}
			out[i].Recipes = append(out[i].Recipes, RecipeRef{ID: f.ID, Name: f.Name})
		}
	}
	out = slices.DeleteFunc(out, func(c LabelCheck) bool { return len(c.Open) == 0 })
	byName := func(a, b string) int { return cmp.Compare(strings.ToLower(a), strings.ToLower(b)) }
	for _, c := range out {
		slices.SortFunc(c.Recipes, func(a, b RecipeRef) int { return byName(a.Name, b.Name) })
	}
	slices.SortStableFunc(out, func(a, b LabelCheck) int {
		return cmp.Or(cmp.Compare(len(b.Recipes), len(a.Recipes)), byName(a.Name, b.Name))
	})
	return out, nil
}
