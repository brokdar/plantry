package planning

import (
	"cmp"
	"slices"
	"time"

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

// dayFull reports whether dish id is on as many other meals of c's day as S12
// allows, counting the fixed plates and the ones proposed until now; false in a
// walk that does not spread c (ChooseInput.spread).
func (h *planner) dayFull(id int64, c plate.CellKey) bool {
	limit, limited := h.s.Settings.dayDishLimit()
	return limited && h.spreads(c) && h.dayMeals(id, c) >= limit
}

// spreads reports whether the walk keeps c free of a dish its day holds as
// often as S12 allows.
func (h *planner) spreads(c plate.CellKey) bool {
	if h.in.spread == 0 {
		return false
	}
	return h.x.mealOf(c.SlotID) == mealLight || dayOf(c.Date)-dayOf(h.s.Window.Start) < h.in.spread-1
}

func (h *planner) dayMeals(id int64, c plate.CellKey) int {
	n := 0
	for _, p := range h.s.Plates {
		if dayOf(p.Date) == dayOf(c.Date) && p.SlotID != c.SlotID && h.s.sameDish(h.s.dayDishOf(p)) == h.s.sameDish(id) {
			n++
		}
	}
	for _, pp := range h.prop.Plates {
		if dayOf(pp.Date) == dayOf(c.Date) && pp.SlotID != c.SlotID && h.s.sameDish(h.s.proposedDish(pp)) == h.s.sameDish(id) {
			n++
		}
	}
	return n
}

// proposedDish is dayDishOf for a proposed plate.
func (s State) proposedDish(pp ProposedPlate) int64 {
	if id := s.proposedMain(pp); id != 0 {
		return id
	}
	for _, c := range pp.Components {
		if f := s.Foods[c.FoodID]; f.Composed() && f.Role == food.RoleStandalone {
			return c.FoodID
		}
	}
	return 0
}

// spreadsPast reports whether the batch cooked on c leaves the meal o to
// another dish: o's day holds the batch's dish as often as S12 allows (out: the
// meals the batch feeds so far) and may still cook, so the portion waits for a
// later day.
func (h *planner) spreadsPast(cook plate.CookSession, c, o plate.CellKey, out []covered) bool {
	limit, limited := h.s.Settings.dayDishLimit()
	if !limited || !h.spreads(o) {
		return false
	}
	n := h.dayMeals(cook.FoodID, o)
	for _, cc := range out {
		n += b2i(dayOf(cc.cell.Date) == dayOf(o.Date))
	}
	if n < limit {
		return false
	}
	if h.s.Foods[cook.FoodID].Role == food.RoleStandalone {
		return true
	}
	cooks := len(h.occasions[dayOf(o.Date)])
	if dayOf(o.Date) == dayOf(c.Date) && !h.occasions[dayOf(c.Date)][idOf(c)] {
		cooks++
	}
	return !h.s.cookFull(o.Date, cooks)
}

// coldInstead makes a breakfast recipe without heat for the light meal c in
// place of a lunch or dinner dish, which its day most likely eats again. Only a
// walk that spreads c does, and only with a recipe that repeats none against the
// variety rule.
func (h *planner) coldInstead(c plate.CellKey) (bool, error) {
	if _, limited := h.s.Settings.dayDishLimit(); !limited || !h.spreads(c) {
		return false, nil
	}
	strict := h.in.coldStrict
	h.coldOnly, h.coldLight, h.in.coldStrict = true, true, true
	defer func() { h.coldOnly, h.coldLight, h.coldSkip, h.in.coldStrict = false, false, nil, strict }()
	return h.coldPick(c)
}

// spreadDishes walks the target again under the day's dish limit (S12) and
// returns the walk that repeats fewer dishes on a day than the plain one (h,
// prop) and costs nothing that one gives (dayCost.holds). The lunches and
// dinners of all days are spread first, then of one day less at the week's end
// until a walk holds, at last those of no day, only the breakfasts and snacks.
func spreadDishes(in ChooseInput, h *planner, prop Proposal, err error) (*planner, Proposal) {
	if _, limited := in.State.Settings.dayDishLimit(); !limited || err != nil {
		return h, prop
	}
	plain := dayCostOf(in, prop, true)
	if plain.repeats == 0 {
		return h, prop
	}
	taken := plain
	var refused []dayCost
	for n := len(in.State.Window.Days()) + 1; n > 0; n-- {
		in.spread = n
		sh, sp, err := walkWeek(in)
		if err != nil {
			continue
		}
		c := dayCostOf(in, sp, true)
		if c.holds(plain) {
			h, prop, taken = sh, sp, c
			break
		}
		refused = append(refused, c)
	}
	prop.dayLost = walksLost(plain, taken, refused)
	return h, prop
}

// walksLost names what the refused walks give up against the plain one: those
// with fewer repeats than the walk taken, as the others explain none that stays.
func walksLost(plain, taken dayCost, refused []dayCost) []string {
	var lost []string
	for _, c := range refused {
		if c.repeats < taken.repeats {
			lost = append(lost, c.lost(plain)...)
		}
	}
	slices.Sort(lost)
	return slices.Compact(lost)
}

// dayCost is what a plan costs the household in everything ranked above the
// day's dish limit, and its meals beyond that limit (repeats). A figure of
// costs is kept per reason the run log gives when it rises and per rule under
// it; goals are the open energy, protein, carbs and fat issues.
type dayCost struct {
	repeats int
	costs   map[[2]string]float64
	goals   []Issue
}

// dayCostOf is the cost of p. The finishing steps set the quantities of a walk
// (walk): its nutrition says nothing yet.
func dayCostOf(in ChooseInput, p Proposal, walk bool) dayCost {
	s := Merge(in.State, in.Target, p)
	ev := evaluateLean(s, in.Target)
	c := dayCost{costs: map[[2]string]float64{}}
	add := func(why, what string, n float64) { c.costs[[2]string{why, what}] += n }
	for _, is := range ev.Issues {
		if is.Severity == SeverityViolation {
			add("hard_rules", is.Code, 1)
		}
		over, _ := Badness(is)
		switch is.Rule {
		case "H8":
			// The same breakfast on several days is normal, a lunch dish at
			// breakfast is not: only a main's repeat over the weeks is a loss.
			if in.State.Foods[paramID(is, "food_id")].Role != food.RoleStandalone {
				add("variety", "", 1)
			}
		case "S12":
			c.repeats++
		case "S8":
			add("dish_meals_per_week", "dishes", 1)
			add("dish_meals_per_week", "over", over)
		case "S11":
			add("kitchen_minutes", "days", 1)
			add("kitchen_minutes", "over", over)
		case "S7":
			if !walk {
				fish, _ := is.Params["fish_meals"].(int) // no Badness: more meals over its limit
				add("meat_fish_legumes", is.Code, 1)
				add("meat_fish_legumes", is.Code+" over", over+float64(fish))
			}
		case "S2", "S3", "S4", "S5":
			if !walk {
				c.goals = append(c.goals, is)
			}
		}
	}
	if !walk {
		c.goals = append(c.goals, OpenDayIssues(s, ev)...) // S2 judges no day with an empty meal
	}
	for _, d := range ev.Days {
		add("cooking_times", "", float64(d.CookOccasions))
	}
	add("same_dish_days", "", -float64(ev.runs))
	add("next_week_fed", "", -float64(ev.ahead))
	add("wants_met", "day", -float64(ev.wants[0]))
	add("wants_met", "week", -float64(ev.wants[1]))
	return c
}

// lost names what a plan of cost c gives up against one of cost o: any figure
// that rises, and any goal missed on a day, or in the week, that o reaches or
// misses by less (DiffIssues).
func (c dayCost) lost(o dayCost) []string {
	var out []string
	for k, n := range c.costs {
		if n > o.costs[k] {
			out = append(out, k[0])
		}
	}
	if d := DiffIssues(o.goals, c.goals); len(d.New)+len(d.Worsened) > 0 {
		out = append(out, "nutrition_goals")
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// holds reports whether a plan of cost c repeats fewer dishes on a day than one
// of cost o and gives up nothing for it.
func (c dayCost) holds(o dayCost) bool { return c.repeats < o.repeats && len(c.lost(o)) == 0 }

// dayRepeat is the run log's line for a meal that repeats a dish of its day
// beyond the limit, with why.
type dayRepeat struct {
	Date   string   `json:"date"`
	SlotID int64    `json:"slot_id"`
	FoodID int64    `json:"food_id"`
	Why    []string `json:"why"`
}

// dayRepeats are the finished plan's meals beyond the day's dish limit, each
// with why: `kept_meals` where the run planned none of the day's meals with the
// dish, `no_cooking_time_left` where the day cooks as often as it may and no
// batch the run cooks of another dish keeps until the meal, else what the plans with fewer
// repeats gave up (lost; `none_better`: the planner found none). In a plan made
// without the limit (dropped) lost comes before the cooking times.
func dayRepeats(s State, t Target, lost []string, dropped bool) []dayRepeat {
	x := newIndex(s, t)
	out := []dayRepeat{}
	for _, is := range x.dayDishIssues() {
		r := dayRepeat{Date: is.Date, SlotID: *is.SlotID, FoodID: paramID(is, "food_id"), Why: lost}
		kept := true
		var c plate.CellKey
		for _, p := range s.Plates {
			if p.Date.Format(time.DateOnly) != r.Date || s.sameDish(s.dayDishOf(p)) != s.sameDish(r.FoodID) {
				continue
			}
			kept = kept && (p.ID > 0 || x.routine(p.Cell()))
			if p.SlotID == r.SlotID {
				c = p.Cell()
			}
		}
		switch {
		case kept:
			r.Why = []string{"kept_meals"}
		case !dropped && x.nothingElse(c, r.FoodID):
			r.Why = []string{"no_cooking_time_left"}
		case len(lost) == 0:
			r.Why = []string{"none_better"}
		}
		out = append(out, r)
	}
	return out
}

// nothingElse reports whether the day of c cooks as often as it may without c,
// the run cooks no batch of another dish than id that keeps until c, and c is no
// breakfast or snack with another recipe made without heat to choose from.
func (x *index) nothingElse(c plate.CellKey, id int64) bool {
	if x.mealOf(c.SlotID) == mealLight {
		for _, f := range x.s.Foods {
			if f.Composed() && !f.Archived && f.NoHeat && f.Role == food.RoleStandalone && x.s.sameDish(f.ID) != x.s.sameDish(id) && x.s.barred(f) == "" {
				return false
			}
		}
	}
	n := 0
	for o := range x.occasions[dayOf(c.Date)] {
		n += b2i(o != idOf(c))
	}
	if !x.s.cookFull(c.Date, n) {
		return false
	}
	return !slices.ContainsFunc(x.s.Sessions, func(ss Session) bool {
		f := x.s.Foods[ss.FoodID]
		return ss.Proposed() && x.s.sameDish(ss.FoodID) != x.s.sameDish(id) && isMain(f.Role, x.mealOf(c.SlotID)) && !x.s.refusesAt(f, c) &&
			plate.Before(ss.CookCell(), c, x.s.SlotOrder) && reaches(f, ss.CookCell(), c, x.s.Settings)
	})
}
