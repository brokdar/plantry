package planning

import (
	"cmp"
	"slices"

	"github.com/jaltszeimer/plantry/backend/internal/domain/food"
	"github.com/jaltszeimer/plantry/backend/internal/domain/plate"
)

// dayDishLimit is the most meals of one day a dish may be on (S12) and whether
// that is a limit: plan.max_dish_meals_per_day under NoDayDishLimit; 0 (a
// hand-built State) is none.
func (s Settings) dayDishLimit() (int, bool) {
	n := s.MaxDishMealsPerDay
	return n, n > 0 && n < NoDayDishLimit
}

// NoDayDishLimit is the plan.max_dish_meals_per_day that limits nothing.
const NoDayDishLimit = 3

// dayDishOf is the recipe a plate counts as for S12, 0 without one: its main,
// on a plate without stored positions (a proposal) without a lunch or dinner
// main its first standalone recipe. A food that is no recipe is no dish.
func (s State) dayDishOf(p Plate) int64 {
	if id := s.mainOf(p); id != 0 {
		if s.Foods[id].Composed() {
			return id
		}
		return 0
	}
	for _, c := range p.Components {
		if f := s.Foods[c.FoodID]; c.Position == "" && f.Composed() && f.Role == food.RoleStandalone {
			return c.FoodID
		}
	}
	return 0
}

// sameDish is the dish S12 counts id as: a variant group is one dish, a hidden
// substitution variant is its recipe.
func (s State) sameDish(id int64) int64 { return s.dish(s.mealDish(id)) }

// dayDishIssues reports S12 `dish_repeats_in_day`: one issue for every meal of
// a day of the window beyond the limit of meals its dish may be on that day.
// Every slot counts, pinned and routine meals too; the later meals are the ones
// beyond, a routine meal never is one (it is the household's own habit).
func (x *index) dayDishIssues() []Issue {
	limit, limited := x.s.Settings.dayDishLimit()
	if !limited {
		return nil
	}
	type key struct {
		day  int
		dish int64
	}
	on := map[key][]Plate{}
	for _, p := range x.s.Plates {
		if id := x.s.dayDishOf(p); id != 0 && x.s.Window.Contains(p.Date) {
			k := key{dayOf(p.Date), x.s.sameDish(id)}
			on[k] = append(on[k], p)
		}
	}
	var out []Issue
	for _, ps := range on {
		slices.SortStableFunc(ps, func(a, b Plate) int {
			return cmp.Or(boolCmp(!x.routine(a.Cell()), !x.routine(b.Cell())), plate.Compare(a.Cell(), b.Cell(), x.s.SlotOrder))
		})
		for i := limit; i < len(ps); i++ {
			if p := ps[i]; !x.routine(p.Cell()) {
				id := x.s.dayDishOf(p)
				out = append(out, issue("S12", CodeDishDayRepeats, SeveritySoft).onPlate(p).
					with("food_id", id).with("name", x.s.Foods[id].Name).with("meals", len(ps)).with("max", limit))
			}
		}
	}
	slices.SortFunc(out, func(a, b Issue) int {
		return cmp.Or(cmp.Compare(a.Date, b.Date), cmp.Compare(x.s.SlotOrder[*a.SlotID], x.s.SlotOrder[*b.SlotID]), cmp.Compare(*a.SlotID, *b.SlotID))
	})
	return out
}
