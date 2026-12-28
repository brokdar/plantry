package food

import (
	"context"
	"fmt"
	"math"
	"slices"

	"github.com/jaltszeimer/plantry/backend/internal/domain"
	"github.com/jaltszeimer/plantry/backend/internal/domain/diet"
)

// DietSource says where a food's effective diet class comes from (D28).
type DietSource string

// The diet class sources.
const (
	// DietSourceAuto: a leaf classified from its name (diet.Classify).
	DietSourceAuto DietSource = "auto"
	// DietSourceUser: the food's override.
	DietSourceUser DietSource = "user"
	// DietSourceDerived: a recipe's max over its children.
	DietSourceDerived DietSource = "derived"
)

// ownDiet is the class a food has without looking at its children: its
// override, or a leaf's classification from all its names. ok is false for a recipe without an
// override.
func ownDiet(f *Food) (diet.Class, DietSource, bool) {
	switch {
	case f.DietOverride != nil:
		return *f.DietOverride, DietSourceUser, true
	case f.Kind == KindLeaf:
		names := f.nameVariants()
		return diet.ClassifyNames(names[0], names[1:]...), DietSourceAuto, true
	}
	return diet.Unknown, DietSourceDerived, false
}

// nameVariants are the names a leaf is classified by: the one it shows and
// every stored one (German, English, the database's original), each once.
func (f *Food) nameVariants() []string {
	out := []string{f.Name}
	for _, l := range []string{LangDE, LangEN, LangSource} {
		if n := f.Names[l]; n != "" && !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	return out
}

// derivedDiet is a food's class and what it is at least (Food.DietAtLeast).
type derivedDiet struct{ class, atLeast diet.Class }

// SetDietClasses sets DietClass, DietClassSource and DietAtLeast on every food
// of nodes, a LoadTrees result. A recipe without an override takes the max of
// its children (diet.Max), so any unknown child makes it unknown unless
// another is omnivore; a child missing from nodes, and a cycle, count as
// unknown.
func SetDietClasses(nodes map[int64]*Food) {
	memo := make(map[int64]derivedDiet, len(nodes))
	for id := range nodes {
		dietOf(nodes, id, memo)
	}
}

func dietOf(nodes map[int64]*Food, id int64, memo map[int64]derivedDiet) derivedDiet {
	if d, ok := memo[id]; ok {
		return d
	}
	unknown := derivedDiet{diet.Unknown, diet.Unknown}
	f, ok := nodes[id]
	if !ok {
		return unknown
	}
	memo[id] = unknown // a cycle reads unknown
	c, src, ok := ownDiet(f)
	d := derivedDiet{c, c}
	if !ok {
		classes, atLeast := make([]diet.Class, len(f.Children)), make([]diet.Class, len(f.Children))
		for i, ch := range f.Children {
			child := dietOf(nodes, ch.ChildID, memo)
			classes[i], atLeast[i] = child.class, child.atLeast
		}
		d = derivedDiet{diet.Max(classes...), diet.AtLeast(atLeast...)}
	}
	f.DietClass, f.DietClassSource, f.DietAtLeast = d.class, src, d.atLeast
	memo[id] = d
	return d
}

// DeriveDiet sets the effective diet class on foods whose class is not set
// yet (a List with the diet filter already derived it). The recipes without
// an override load their trees once, together (LoadTrees).
func (s *Service) DeriveDiet(ctx context.Context, foods ...*Food) error {
	foods = slices.DeleteFunc(slices.Clone(foods), func(f *Food) bool { return f.DietClass != "" })
	var recipes []int64
	for _, f := range foods {
		if _, _, ok := ownDiet(f); !ok {
			recipes = append(recipes, f.ID)
		}
	}
	nodes := map[int64]*Food{}
	if len(recipes) > 0 {
		var err error
		if nodes, err = LoadTrees(ctx, s.repo, recipes); err != nil {
			return err
		}
		SetDietClasses(nodes)
	}
	for _, f := range foods {
		if c, src, ok := ownDiet(f); ok {
			f.DietClass, f.DietClassSource, f.DietAtLeast = c, src, c
			continue
		}
		n := nodes[f.ID]
		f.DietClass, f.DietClassSource, f.DietAtLeast = n.DietClass, DietSourceDerived, n.DietAtLeast
	}
	return nil
}

// SetDietClass sets a food's diet class override; nil clears it so the class
// is derived again.
func (s *Service) SetDietClass(ctx context.Context, id int64, class *diet.Class) (*Food, error) {
	if class != nil && !diet.Valid(*class) {
		return nil, fmt.Errorf("%w: %q", domain.ErrInvalidDietClass, *class)
	}
	return s.repo.SetDietClass(ctx, id, class)
}

// SetNoCook sets a food's "needs no cooking" override; nil clears it so
// planning.NoCook derives it again. servingG is the grams of one serving of a
// leaf (nil clears it).
func (s *Service) SetNoCook(ctx context.Context, id int64, value *bool, servingG *float64) (*Food, error) {
	if servingG != nil {
		if *servingG <= 0 || math.IsNaN(*servingG) || math.IsInf(*servingG, 0) {
			return nil, fmt.Errorf("%w: %v", domain.ErrInvalidServing, *servingG)
		}
		f, err := s.repo.Get(ctx, id)
		if err != nil {
			return nil, err
		}
		if f.Kind != KindLeaf {
			return nil, fmt.Errorf("%w: food %d", domain.ErrServingLeafOnly, id)
		}
	}
	return s.repo.SetNoCook(ctx, id, value, servingG)
}

// listByDiet is List with the diet filter: the class is derived, not stored,
// so every other filter runs in the repository, the diet filter here, and
// the page is cut afterwards.
func (s *Service) listByDiet(ctx context.Context, q ListQuery) (*ListResult, error) {
	if !diet.Valid(q.Diet) {
		return nil, fmt.Errorf("%w: %q", domain.ErrInvalidDietClass, q.Diet)
	}
	limit, offset := q.Limit, max(q.Offset, 0)
	q.Limit, q.Offset = maxListLimit, 0
	all, err := s.repo.List(ctx, q)
	if err != nil {
		return nil, err
	}
	foods := make([]*Food, len(all.Items))
	for i := range all.Items {
		foods[i] = &all.Items[i]
	}
	if err := s.DeriveDiet(ctx, foods...); err != nil {
		return nil, err
	}
	kept := make([]Food, 0, len(all.Items))
	for _, f := range all.Items {
		if diet.Compatible(f.DietClass, q.Diet) {
			kept = append(kept, f)
		}
	}
	out := &ListResult{Total: len(kept), Items: []Food{}}
	if offset < len(kept) {
		out.Items = kept[offset:min(len(kept), offset+limit)]
	}
	return out, nil
}
