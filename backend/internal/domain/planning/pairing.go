package planning

import (
	"slices"
	"strings"

	"github.com/jaltszeimer/plantry/backend/internal/domain/diet"
	"github.com/jaltszeimer/plantry/backend/internal/domain/food"
)

// Pairing rules for a no-cook add-on (a gap filler, a protein add, a side
// bread). The library has roles, shop sections, DGE food groups and names but
// no cuisine or dish-type data, so a rule is only as good as those: where a
// rule needs a dish kind the data cannot give, the conservative version holds.
//
//   - Bread, fruit and plain dairy (yogurt, skyr, quark) go with most meals:
//     no rule.
//   - Cheese is never a filler. Whether a dish takes cheese needs a dish kind
//     (pasta, gratin) that the data lacks, and a cheese on a salad that
//     already holds parmesan or on a curry is the mistake the household named.
//     With plate fit on, the dish kind is read (toppingFits): a cheese or nut
//     tops a savoury main that takes one.
//   - Tofu, tempeh and eggs never go on a plate that holds meat or fish (the
//     DGE groups of its foods say so): a second protein of another kind next
//     to a meat main is not a meal anyone cooks.
//     With plate fit on, no tofu, egg, meat or fish leaf joins a main that
//     carries its own protein (legumes count: a lentil curry).
//   - Meat and fish leaves (smoked salmon, ham) never go on a plate that
//     already holds meat or fish.
//   - Nuts go with breakfast, with salads and with dairy; not on a curry or a
//     ragù.
//   - Sides fit the main: no second starch (bread or potatoes beside a pasta,
//     rice or potato dish, or a starch side already on the plate), no nuts
//     beside a pasta, and no sweet fruit dish (a dessert-role recipe such as a
//     fruit salad) beside a lunch or dinner main. Bread goes with soups and
//     salads, and a vegetable or salad is the side to reach for first
//     (sideFitRank orders the candidates).
//   - Breakfast foods (muesli, oats, cereal) are for breakfast cells only.
//   - A food the user removed earlier in the conversation (State.Avoid) is
//     never added again.
var (
	cheeseWords    = []string{"cheese", "kase", "parmesan", "mozzarella", "feta", "cheddar", "gouda", "emmental", "ricotta", "halloumi", "mascarpone", "pecorino", "gruyere"}
	nutWords       = []string{"nut", "nuss", "mandel", "almond", "peanut", "erdnuss", "cashew", "walnuss", "pistazie", "pistachio", "haselnuss"}
	dairyWords     = []string{"yogurt", "joghurt", "skyr", "quark", "milk", "milch", "kefir"}
	pastaWords     = []string{"pasta", "nudel", "spaghetti", "penne", "lasagn", "tagliatelle", "gnocchi", "fusilli", "macaroni", "makkaroni", "risotto"}
	starchWords    = []string{"rice", "reis", "kartoffel", "potato", "couscous", "polenta", "bulgur", "brot", "bread", "sandwich", "wrap"}
	breakfastWords = []string{"muesli", "musli", "oat", "hafer", "porridge", "cereal", "granola", "cornflake"}
	fruitWords     = []string{"fruit salad", "obstsalat", "fruchtsalat", "kompott", "compote"}
	saladWords     = []string{"salad", "salat"}
)

// MealFits reports whether food f belongs at a meal of slot (the plate's slot
// short name) at all, whatever else is on the plate: a breakfast dish
// (a recipe tagged Breakfast or Brunch, a recipe that is a whole standalone
// meal planned nowhere else, a leaf named muesli, oats, porridge, cereal) is
// not food for lunch or dinner unless the plan already eats it there, and a
// sweet leaf that is not a dessert only where the plan already has one at a
// lunch or dinner. Planner and chat tools share it.
func (s State) MealFits(f FoodFacts, slot string) bool {
	if slot == "breakfast" {
		return true
	}
	if s.breakfastFood(f) && !s.eatenAtMeals(func(g FoodFacts) bool { return g.ID == f.ID }) {
		return false
	}
	if f.Sweet && f.LeafRole != food.RoleDessert && !s.eatenAtMeals(func(g FoodFacts) bool { return g.Sweet }) {
		return false
	}
	return true
}

// breakfastFood: the data says so by tag or name; a standalone recipe is a
// whole meal, never an add-on.
func (s State) breakfastFood(f FoodFacts) bool {
	if f.Composed() {
		for _, t := range f.Tags {
			if strings.EqualFold(t, "breakfast") || strings.EqualFold(t, "brunch") {
				return true
			}
		}
		return false
	}
	name := diet.Fold(f.Name)
	return slices.ContainsFunc(breakfastWords, func(w string) bool { return strings.Contains(name, w) })
}

// eatenAtMeals reports whether a lunch or dinner plate of the plan holds a
// food that matches.
func (s State) eatenAtMeals(match func(FoodFacts) bool) bool {
	for _, p := range s.Plates {
		if !slices.ContainsFunc(lightSlots, func(n string) bool { return s.slotIs(p.SlotID, n) }) {
			continue
		}
		for _, c := range p.Components {
			if g, ok := s.Foods[c.FoodID]; ok && match(g) {
				return true
			}
		}
	}
	return false
}

// addOnFits reports whether leaf f may be added to plate p (slot is the
// plate's slot short name).
func (s State) addOnFits(p Plate, f FoodFacts, slot string) bool {
	if s.barredAt(f, p.Cell()) {
		return false
	}
	if !s.PairAddOns {
		return true
	}
	if s.Avoid[f.ID] || !s.MealFits(f, slot) || (f.Composed() && f.Role == food.RoleStandalone) {
		return false // a standalone recipe is a whole meal, never an add-on
	}
	name := diet.Fold(f.Name)
	if f.Composed() {
		// A recipe added or swapped in as a side: the protein pairing, no second
		// starch and no sweet fruit dish beside a main (cheese and nuts are leaf rules).
		if s.secondStarch(p, f, name) || (slot != "breakfast" && s.sweetFruitDish(f, name) && s.mainOf(p) != 0) {
			return false
		}
		return s.pairsWithPlate(p, f, name, slot)
	}
	has := func(words []string) bool {
		return slices.ContainsFunc(words, func(w string) bool { return strings.Contains(name, w) })
	}
	if s.Settings.PlateFit && IsCheeseOrNut(f.Name) {
		// Plate fit reads the dish kind: a cheese or nut tops a dish that
		// takes one (toppingFits), beside a savoury lunch or dinner main.
		if m, ok := s.savouryMain(p, slot); ok {
			return s.toppingFits(p, m, name)
		}
	}
	if has(cheeseWords) {
		return false
	}
	if s.secondStarch(p, f, name) {
		return false
	}
	// A second cultured dairy (skyr on top of yogurt) is no new kind: raise the
	// one there instead.
	if has(dairyWords) && slices.ContainsFunc(p.Components, func(c Component) bool {
		g, ok := s.Foods[c.FoodID]
		gn := diet.Fold(g.Name)
		return ok && !g.Composed() && c.FoodID != f.ID && slices.ContainsFunc(dairyWords, func(w string) bool { return strings.Contains(gn, w) })
	}) {
		return false
	}
	if slot != "breakfast" && has(breakfastWords) {
		return false
	}
	if has(nutWords) && !strings.Contains(name, "coconut") && !strings.Contains(name, "kokos") {
		if slot != "breakfast" && s.mainHas(p, pastaWords) {
			return false
		}
		dairyOnPlate, saladMain := false, false
		for _, c := range p.Components {
			g, ok := s.Foods[c.FoodID]
			if !ok {
				continue
			}
			gn := diet.Fold(g.Name)
			for _, w := range dairyWords {
				dairyOnPlate = dairyOnPlate || strings.Contains(gn, w)
			}
			if c.FoodID == s.mainOf(p) {
				// A salad beside a ragù does not make the plate a salad: only a
				// main that is a salad takes nuts.
				for _, w := range saladWords {
					saladMain = saladMain || strings.Contains(gn, w)
				}
			}
		}
		return slot == "breakfast" || dairyOnPlate || saladMain
	}
	return s.pairsWithPlate(p, f, name, slot)
}

// pairsWithPlate is the protein pairing of a food (leaf or recipe) next to a
// plate: tofu, tempeh, egg, meat and fish never go on a plate that holds meat
// or fish, nor (plate fit, a leaf) beside a main that carries its own protein.
func (s State) pairsWithPlate(p Plate, f FoodFacts, name, slot string) bool {
	meatOrFish := false
	for _, c := range p.Components {
		if g, ok := s.Foods[c.FoodID]; ok && (g.Groups.MeatG > 0 || g.Groups.FishG > 0) {
			meatOrFish = true
		}
	}
	if meatOrFish && proteinAdd(f, name) {
		return false
	}
	return !s.proteinBesideProteinMain(p, f)
}

// proteinAdd reports whether food f (folded name) is a protein of its own as
// an add: tofu, tempeh, egg, meat or fish.
func proteinAdd(f FoodFacts, name string) bool {
	words := strings.FieldsFunc(name, func(r rune) bool { return r == ' ' || r == ',' || r == '(' || r == ')' })
	tofuOrEgg := slices.ContainsFunc(words, func(w string) bool {
		return strings.HasPrefix(w, "tofu") || strings.HasPrefix(w, "tempeh") || w == "egg" || w == "eggs" || w == "ei" || w == "eier"
	})
	return tofuOrEgg || f.Groups.MeatG > 0 || f.Groups.FishG > 0
}

// proteinBesideProteinMain is secondProteinAdd with plate fit on.
func (s State) proteinBesideProteinMain(p Plate, f FoodFacts) bool {
	return s.Settings.PlateFit && s.secondProteinAdd(p, f)
}

// secondProteinAdd reports whether leaf f is a protein add (proteinAdd)
// beside a main of p that carries its own protein (carriesProtein: a lentil
// curry, a chickpea stew), as secondProtein rules for cooked sides.
func (s State) secondProteinAdd(p Plate, f FoodFacts) bool {
	m, ok := s.Foods[s.mainOf(p)]
	return !f.Composed() && ok && m.ID != f.ID && proteinAdd(f, diet.Fold(f.Name)) && carriesProtein(m)
}

// sideRole is the role of a food as a side: a recipe's role, a leaf's role.
func sideRoleOf(f FoodFacts) food.Role {
	if f.Composed() {
		return f.Role
	}
	return f.LeafRole
}

// mainHas reports whether the plate's main has one of words in its name.
func (s State) mainHas(p Plate, words []string) bool {
	m, ok := s.Foods[s.mainOf(p)]
	if !ok {
		return false
	}
	n := diet.Fold(m.Name)
	return slices.ContainsFunc(words, func(w string) bool { return strings.Contains(n, w) })
}

// secondStarch reports whether f is a starch side that would be a second
// starch: the plate already holds one, or its main is a pasta, rice or potato
// dish.
func (s State) secondStarch(p Plate, f FoodFacts, name string) bool {
	if sideRoleOf(f) != food.RoleSideStarch {
		return false
	}
	if s.mainHas(p, pastaWords) || s.mainHas(p, starchWords) {
		return true
	}
	return slices.ContainsFunc(p.Components, func(c Component) bool {
		g, ok := s.Foods[c.FoodID]
		return ok && c.FoodID != s.mainOf(p) && sideRoleOf(g) == food.RoleSideStarch
	})
}

// sweetFruitDish reports whether f is a dessert-role recipe or a fruit salad.
func (s State) sweetFruitDish(f FoodFacts, name string) bool {
	return f.Composed() && (f.Role == food.RoleDessert || slices.ContainsFunc(fruitWords, func(w string) bool { return strings.Contains(name, w) }))
}

// sideFitRank orders the sides that fit: a vegetable or salad first, then
// bread, then the rest (lower first).
func sideFitRank(f FoodFacts) int {
	switch sideRoleOf(f) {
	case food.RoleSideVeg:
		return 0
	case food.RoleSideStarch:
		return 1
	}
	return 2
}

// MisfitSides are the ids of the plate's side components that do not fit its
// main (any more): a starch beside a pasta, rice or potato main, nuts beside a
// pasta, a second starch among the sides, a second cultured dairy. Used after
// a main was replaced, so a side that belonged to the old main goes.
func (s State) MisfitSides(p Plate) []int64 {
	mainID := s.mainOf(p)
	var out []int64
	starches := 0
	dairy := 0
	for _, c := range p.Components {
		f, ok := s.Foods[c.FoodID]
		if !ok || c.FoodID == mainID || c.ID <= 0 {
			continue
		}
		name := diet.Fold(f.Name)
		misfit := false
		if sideRoleOf(f) == food.RoleSideStarch {
			starches++
			misfit = s.mainHas(p, pastaWords) || s.mainHas(p, starchWords) || starches > 1
		}
		if !f.Composed() && slices.ContainsFunc(nutWords, func(w string) bool { return strings.Contains(name, w) }) && !strings.Contains(name, "coconut") && s.mainHas(p, pastaWords) {
			misfit = true
		}
		if !f.Composed() && slices.ContainsFunc(dairyWords, func(w string) bool { return strings.Contains(name, w) }) {
			dairy++
			misfit = misfit || dairy > 1
		}
		if misfit {
			out = append(out, c.ID)
		}
	}
	return out
}

// SameKind says whether adding food f to plate p would put a second food of
// the same kind on it (cultured dairy on dairy, a starch on a starch, bread on
// bread or on a pasta, rice or potato main). existing is the component already
// there when it is a side that can be raised instead (ID > 0).
func (s State) SameKind(p Plate, f FoodFacts) (existing Component, kind string, ok bool) {
	name := diet.Fold(f.Name)
	mainID := s.mainOf(p)
	if !f.Composed() && slices.ContainsFunc(dairyWords, func(w string) bool { return strings.Contains(name, w) }) {
		for _, c := range p.Components {
			g, found := s.Foods[c.FoodID]
			gn := diet.Fold(g.Name)
			if found && !g.Composed() && c.FoodID != f.ID && slices.ContainsFunc(dairyWords, func(w string) bool { return strings.Contains(gn, w) }) {
				return c, "cultured dairy", true
			}
		}
	}
	if sideRoleOf(f) == food.RoleSideStarch {
		for _, c := range p.Components {
			g, found := s.Foods[c.FoodID]
			if found && c.FoodID != mainID && c.FoodID != f.ID && sideRoleOf(g) == food.RoleSideStarch {
				return c, "starch", true
			}
		}
		if s.mainHas(p, pastaWords) || s.mainHas(p, starchWords) {
			return Component{}, "starch (the main is a pasta, rice or potato dish)", true
		}
	}
	return Component{}, "", false
}

// IsCheeseOrNut reports whether a food name is a cheese or a nut (not coconut):
// never a calorie filler the household accepts.
func IsCheeseOrNut(name string) bool {
	n := diet.Fold(name)
	if strings.Contains(n, "coconut") || strings.Contains(n, "kokos") {
		return false
	}
	has := func(words []string) bool {
		return slices.ContainsFunc(words, func(w string) bool { return strings.Contains(n, w) })
	}
	// Fold writes ä as ae and ü as ue: Käse, Nüsse.
	return has(cheeseWords) || has(nutWords) || has([]string{"kaese", "nuess"})
}
