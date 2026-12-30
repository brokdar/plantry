package planning

import (
	"cmp"
	"fmt"
	"iter"
	"maps"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/jaltszeimer/plantry/backend/internal/domain/availability"
	"github.com/jaltszeimer/plantry/backend/internal/domain/diet"
	"github.com/jaltszeimer/plantry/backend/internal/domain/food"
	"github.com/jaltszeimer/plantry/backend/internal/domain/foodrule"
	"github.com/jaltszeimer/plantry/backend/internal/domain/plate"
)

// FoodRule says what is eaten, or is not, at some meals ("no meat on Fridays",
// "vegetarian lunches"). It counts for the meal that eats a food, not for the
// one that cooks it. A rule only tightens: it lifts no other rule.
type FoodRule struct {
	// Weekdays are mon..sun; every day when empty.
	Weekdays []string
	// Slot is a slot's short name. Without one a never holds at every meal and a
	// want at the lunches and dinners.
	Slot string
	// Want asks for the food; else no meal of the rule holds it (never).
	Want bool
	// Food is a class (meat, fish, vegetarian, vegan), else the words of a dish
	// or an ingredient.
	Food string
	// Standing is a rule of the household (foodrule.Rule), kept by every run and
	// checked on every plan; else it is a wish's and holds for one run.
	Standing bool
	// SlotID is the slot of a standing rule; Slot is its name in a note.
	SlotID int64
}

const (
	foodMeat = foodrule.Meat
	foodFish = foodrule.Fish
)

// class is the diet a vegetarian or vegan want keeps the whole plate to.
func (r FoodRule) class() diet.Class {
	if c := diet.Class(r.Food); c == diet.Vegetarian || c == diet.Vegan {
		return c
	}
	return ""
}

// names reports whether the rule names a dish or an ingredient, not a class.
func (r FoodRule) names() bool {
	return r.class() == "" && r.Food != foodMeat && r.Food != foodFish
}

// VarietyNeedsFacts reports whether the variety rule needs what the dishes not
// eaten lately hold: for a rule that keeps some off a meal (index.ruledRepeat) or
// asks for a class of food (index.wantedAgain).
func VarietyNeedsFacts(rules []foodrule.Rule) bool {
	return slices.ContainsFunc(rules, func(r foodrule.Rule) bool { return !r.Want || !FoodRule{Food: r.Food}.names() })
}

// planFoodRule is a rule on one plan: its cells and the foods it names.
type planFoodRule struct {
	FoodRule
	cells map[cellID]bool
	foods map[int64]bool
	// eaten are the cells whose plates the rule judges and meets the foods that
	// meet a want: cells and foods, for a standing rule also the routine meals
	// and a dish that only holds the ingredient (the board knows no library, so it
	// cannot tell that another dish has the name).
	eaten map[cellID]bool
	meets map[int64]bool
}

// meal is what c counts for: one meal of the week meets the want of a food
// without a day ("fish this week"), one of the day the want without a slot
// ("fish on Tuesday"); else it is the meal c itself.
func (r planFoodRule) meal(c plate.CellKey) cellID {
	switch {
	case !r.Want || r.class() != "":
	case len(r.Weekdays) == 0:
		return cellID{}
	case r.Slot == "":
		return cellID{day: dayOf(c.Date)}
	}
	return idOf(c)
}

// weekly reports whether one meal of the week meets the want.
func (r planFoodRule) weekly() bool { return r.Want && len(r.Weekdays) == 0 && r.class() == "" }

// WithFoodRules is s with the rules of a run beside the standing ones; its
// passes keep them.
func (s State) WithFoodRules(rules []FoodRule) State {
	old, names := s.foodRules, foldedNames{}
	s.foodRules = nil
	for _, r := range old {
		if r.Standing {
			s.foodRules = append(s.foodRules, s.planRule(r.FoodRule, names))
		}
	}
	for _, r := range rules {
		s.foodRules = append(s.foodRules, s.planRule(r, names))
	}
	return s
}

// WithStandingRules is s with the household's rules, once its cells and foods
// are known (the builder and the board).
func (s State) WithStandingRules(rules []foodrule.Rule) State {
	names := foldedNames{}
	s.foodRules = nil
	for _, r := range rules {
		fr := FoodRule{Standing: true, Weekdays: r.Weekdays, SlotID: r.SlotID, Want: r.Want, Food: r.Food}
		if r.SlotID != 0 {
			fr.Slot = food.Data(slotName(s, r.SlotID))
		}
		s.foodRules = append(s.foodRules, s.planRule(fr, names))
	}
	return s
}

func (s State) planRule(r FoodRule, names foldedNames) planFoodRule {
	out := planFoodRule{FoodRule: r, cells: map[cellID]bool{}, foods: s.foodsIn(r, names)}
	out.eaten, out.meets = out.cells, out.foods
	x := index{s: s}
	if !r.Standing {
		for _, c := range s.plannedCells(r.Slot, r.Weekdays) {
			if !r.Want || r.Slot != "" || x.mealOf(c.SlotID) == mealFull {
				out.cells[idOf(c)] = true
			}
		}
		return out
	}
	out.eaten = map[cellID]bool{}
	means := func(c plate.CellKey) bool {
		return r.onDay(c.Date) && (r.SlotID == c.SlotID || (r.SlotID == 0 && (!r.Want || x.mealOf(c.SlotID) == mealFull)))
	}
	for _, c := range s.Cells {
		if k := c.Key(); means(k) && (!r.Want || s.Window.Contains(c.Date)) {
			out.eaten[idOf(k)] = true
			if c.Mode == availability.ModePlan {
				out.cells[idOf(k)] = true
			}
		}
	}
	if r.Want && r.names() {
		out.meets = s.foodsIn(FoodRule{Food: r.Food}, names)
	}
	for _, c := range slices.Concat(s.Ahead, s.AheadRun) { // a batch for the next week keeps its rules too
		if !r.Want && means(c) {
			out.cells[idOf(c)] = true
		}
	}
	return out
}

// onDay reports whether the rule holds on the day.
func (r FoodRule) onDay(d time.Time) bool {
	return len(r.Weekdays) == 0 || slices.ContainsFunc(r.Weekdays, func(w string) bool { return strings.EqualFold(w, d.Weekday().String()[:3]) })
}

// plannedCells are the window's planned cells of the slot with the short name
// (every slot when empty) on the weekdays (every day when none).
func (s State) plannedCells(slotShort string, weekdays []string) []plate.CellKey {
	slotShort = strings.ToLower(strings.TrimSpace(slotShort))
	var out []plate.CellKey
	for _, c := range s.Cells {
		if s.Window.Contains(c.Date) && c.Mode == availability.ModePlan && (slotShort == "" || s.slotIs(c.SlotID, slotShort)) &&
			(FoodRule{Weekdays: weekdays}).onDay(c.Date) {
			out = append(out, c.Key())
		}
	}
	return out
}

// pepperSpice is the pepper that is no vegetable.
var pepperSpice = regexp.MustCompile(`\b(black|white|ground|salt and)[ ,]+pepper\w*|\bpepper\w*[ ,]+(black|white|ground)\b`)

// foldedNames holds the names of foods and ingredients folded for the search, one
// map for all the rules of a state: with the pepper that is a spice, and without.
type foldedNames map[string][2]string

func (n foldedNames) of(name string, spice bool) string {
	f, ok := n[name]
	if !ok {
		f[0] = diet.Fold(name)
		f[1] = pepperSpice.ReplaceAllString(f[0], "")
		n[name] = f
	}
	if spice {
		return f[0]
	}
	return f[1]
}

// foodsNamed are the foods the rule means. A never takes a trace of meat or fish
// and an ingredient as well as a name; a want a real portion, and an ingredient
// only when no main has the name.
func (s State) foodsNamed(r FoodRule) map[int64]bool { return s.foodsIn(r, foldedNames{}) }

func (s State) foodsIn(r FoodRule, names foldedNames) map[int64]bool {
	spice := pepperSpice.MatchString(diet.Fold(r.Food))
	known := map[string]bool{} // many dishes share an ingredient
	named := func(name string) bool {
		name = names.of(name, spice)
		is, ok := known[name]
		if !ok {
			is = diet.NamesFood(name, r.Food)
			known[name] = is
		}
		return is
	}
	byName := func(f FoodFacts) bool { return named(f.Name) }
	is := func(f FoodFacts) bool { return named(f.Name) || slices.ContainsFunc(f.Ingredients, named) }
	switch {
	case r.class() != "":
		is = func(f FoodFacts) bool { return fitsDiet(f.DietClass, r.class()) }
	case r.Food == foodMeat && r.Want:
		is = func(f FoodFacts) bool { return f.Groups.MeatG >= minMealG }
	case r.Food == foodMeat:
		is = func(f FoodFacts) bool { return f.Groups.MeatG > 0 || f.dietFloor() == diet.Omnivore }
	case r.Food == foodFish && r.Want:
		is = func(f FoodFacts) bool { return f.Groups.FishG >= minMealG }
	case r.Food == foodFish:
		is = func(f FoodFacts) bool { return f.Groups.FishG > 0 || f.dietFloor() == diet.Pescetarian }
	case r.Want:
		for _, f := range s.Foods {
			if f.isDish() && !f.Archived && byName(f) {
				is = byName
				break
			}
		}
	}
	out := map[int64]bool{}
	for id, f := range s.Foods {
		if is(f) {
			out[id] = true
		}
	}
	return out
}

// isDish reports whether f is a recipe a meal is made of, not one beside it.
func (f FoodFacts) isDish() bool { return f.Composed() && varietyRole(f.Role) }

// barredAt reports whether a rule keeps f off the meal c: a never that names it,
// or a vegetarian (vegan) want for what goes beside the dish. The want's dish
// itself is a choice (openWants), not a bar.
func (s State) barredAt(f FoodFacts, c plate.CellKey) bool {
	return slices.ContainsFunc(s.foodRules, func(r planFoodRule) bool { return r.bars(f, c) })
}

func (r planFoodRule) bars(f FoodFacts, c plate.CellKey) bool {
	switch {
	case !r.cells[idOf(c)]:
		return false
	case r.Want:
		return r.class() != "" && !f.isDish() && breaksClass(f, r.class())
	}
	return r.foods[f.ID]
}

// wishAt reports whether a rule of the wish holds at the meal c.
func (s State) wishAt(c plate.CellKey) bool {
	return slices.ContainsFunc(s.foodRules, func(r planFoodRule) bool { return !r.Standing && r.cells[idOf(c)] })
}

// timeLeft reports whether the empty meal c had a cooking time: one its day's
// earlier meals left, for a breakfast or snack one the whole day left.
func (x *index) timeLeft(c plate.CellKey) bool {
	n := 0
	for o := range x.occasions[dayOf(c.Date)] {
		n += b2i(x.mealOf(c.SlotID) == mealLight || x.s.SlotOrder[o.slot] < x.s.SlotOrder[c.SlotID])
	}
	return !x.s.cookFull(c.Date, n) && !x.weekFull(c.Date)
}

// emptiedBy are the rules that leave the meal c without a dish: they keep off it
// every fresh one that could be cooked for it or, with no cooking time left before
// it, a batch that would feed it.
func (x *index) emptiedBy(c plate.CellKey) []planFoodRule {
	s := x.s
	if len(s.foodRules) == 0 {
		return nil
	}
	cooks := x.timeLeft(c)
	since := c.Date.AddDate(0, 0, -7*s.Settings.VarietyWeeks)
	by := map[int]bool{}
	for _, f := range s.Foods {
		if !f.isDish() || f.Archived || !isMain(f.Role, x.mealOf(c.SlotID)) || s.barred(f) != "" {
			continue
		}
		could := cooks && !s.tooSlow(f, c) && !s.slotBlocked(f, c, s.householdPlates(f))
		barred := s.barredAt(f, c)
		if could && !barred && (s.Settings.VarietyWeeks <= 0 || !x.usedSince(f.ID, since)) {
			return nil
		}
		if !barred || (!could && (cooks || !s.Settings.BatchCooking || !slices.ContainsFunc(s.Sessions, func(ss Session) bool {
			return ss.FoodID == f.ID && plate.Before(ss.CookCell(), c, s.SlotOrder) && s.feedsUntil(f, ss.CookCell(), c)
		}))) {
			continue
		}
		for i, r := range s.foodRules {
			by[i] = by[i] || r.bars(f, c)
		}
	}
	var out []planFoodRule
	for i, r := range s.foodRules {
		if by[i] {
			out = append(out, r)
		}
	}
	return out
}

// usedSince reports whether the dish was eaten on or after the day, or the state
// cooks it from then on.
func (x *index) usedSince(id int64, since time.Time) bool {
	if le := x.s.Foods[id].LastEaten; le != nil && !le.Before(since) {
		return true
	}
	if _, ok := x.s.earlierMeal(id, since); ok {
		return true
	}
	return slices.ContainsFunc(x.cooks, func(o cookEvent) bool {
		return x.s.dish(o.foodID) == x.s.dish(id) && !o.cell.Date.Before(since) && !x.routine(o.cell)
	})
}

// freshLeft reports whether a dish of the want is left that is not used and that
// the household and its rules leave for the meal c, whatever time it takes.
func (x *index) freshLeft(r planFoodRule, c plate.CellKey, used func(id int64) bool) bool {
	for id := range r.foods {
		if f := x.s.Foods[id]; x.dishAt(f, c) && !x.s.barredAt(f, c) && !used(id) {
			return true
		}
	}
	return false
}

// dishAt reports whether f is a dish for the meal c that the household may eat.
func (x *index) dishAt(f FoodFacts, c plate.CellKey) bool {
	return f.isDish() && !f.Archived && isMain(f.Role, x.mealOf(c.SlotID)) && x.s.barred(f) == ""
}

// fedBy are the meals that eat the cook, its own for one without a batch.
func (x *index) fedBy(ev cookEvent) []plate.CellKey {
	if ev.session < 0 {
		return []plate.CellKey{ev.cell}
	}
	var cells []plate.CellKey
	for _, l := range x.links[x.s.Sessions[ev.session].ref()] {
		cells = append(cells, l.Cell)
	}
	return cells
}

// ruledRepeat reports whether a cook repeats a dish within days because the
// standing rules leave a meal it feeds no other: they keep off it every dish not
// used in that time.
func (x *index) ruledRepeat(ev cookEvent, days int) bool {
	if len(x.s.foodRules) == 0 {
		return false
	}
	return slices.ContainsFunc(x.fedBy(ev), func(c plate.CellKey) bool {
		since, kept := c.Date.AddDate(0, 0, -days), false
		for id, f := range x.s.Foods {
			if !x.dishAt(f, c) || x.usedSince(id, since) {
				continue
			}
			if !slices.ContainsFunc(x.s.foodRules, func(r planFoodRule) bool { return r.Standing && !r.Want && r.bars(f, c) }) {
				return false
			}
			kept = true
		}
		return kept
	})
}

// wantedAgain reports whether a cook that repeats a dish within span days meets a
// standing want no earlier meal meets: one that names the dish, or a class (fish)
// that has no fresh dish left.
func (x *index) wantedAgain(ev cookEvent, span int) bool {
	cells := x.fedBy(ev)
	return slices.ContainsFunc(x.s.foodRules, func(r planFoodRule) bool {
		return r.Standing && r.Want && r.meets[ev.foodID] && slices.ContainsFunc(cells, func(c plate.CellKey) bool {
			since := c.Date.AddDate(0, 0, -span)
			return r.eaten[idOf(c)] && !slices.ContainsFunc(x.s.Plates, func(p Plate) bool {
				return r.eaten[idOf(p.Cell())] && r.meal(p.Cell()) == r.meal(c) && plate.Before(p.Cell(), c, x.s.SlotOrder) && r.metBy(x.s, foodIDs(p))
			}) && (r.names() || !x.freshLeft(r, c, func(id int64) bool { return x.usedSince(id, since) }))
		})
	})
}

func breaksClass(f FoodFacts, c diet.Class) bool {
	return diet.Valid(f.dietFloor()) && !diet.Compatible(f.dietFloor(), c)
}

// refusesAt reports whether no batch of f may feed the meal c: the slot's
// setting (refusesBatch) or a rule.
func (s State) refusesAt(f FoodFacts, c plate.CellKey) bool {
	return s.refusesBatch(f, c.SlotID) || s.barredAt(f, c)
}

// barredFoods is skip with the foods the rules keep off c.
func (s State) barredFoods(skip map[int64]bool, c plate.CellKey) map[int64]bool {
	if len(s.foodRules) == 0 {
		return skip
	}
	out := map[int64]bool{}
	for id, f := range s.Foods {
		if skip[id] || s.barredAt(f, c) {
			out[id] = true
		}
	}
	return out
}

// eatingCells are the meals of prop that eat the session key; cook when none does.
func eatingCells(prop Proposal, key string, cook plate.CellKey) []plate.CellKey {
	var out []plate.CellKey
	for _, p := range prop.Plates {
		if key != "" && slices.ContainsFunc(p.Components, func(c ProposedComponent) bool { return c.SessionKey == key }) {
			out = append(out, plate.CellKey{Date: p.Date, SlotID: p.SlotID})
		}
	}
	if len(out) == 0 {
		return []plate.CellKey{cook}
	}
	return out
}

// allowedAt are the cands no rule keeps off one of the cells, those that miss
// the fewest wants there first.
func (s State) allowedAt(cands []FoodFacts, cells []plate.CellKey) []FoodFacts {
	if len(s.foodRules) == 0 {
		return cands
	}
	out := slices.DeleteFunc(cands, func(f FoodFacts) bool {
		return slices.ContainsFunc(cells, func(c plate.CellKey) bool { return s.barredAt(f, c) })
	})
	missed := func(f FoodFacts) (n int) {
		for _, r := range s.foodRules {
			for _, c := range cells {
				if r.Want && !r.weekly() && r.cells[idOf(c)] && !r.foods[f.ID] {
					n += r.weight()
				}
			}
		}
		return n
	}
	slices.SortStableFunc(out, func(a, b FoodFacts) int { return cmp.Compare(missed(a), missed(b)) })
	return out
}

// takesFish reports whether a fish dish may be eaten at one of the target's
// lunches and dinners.
func (s State) takesFish(t Target) bool {
	x := newIndex(s, t)
	return slices.ContainsFunc(t.Cells, func(c plate.CellKey) bool {
		if x.mealOf(c.SlotID) != mealFull {
			return false
		}
		for _, f := range s.Foods {
			if f.Composed() && isMain(f.Role, mealFull) && f.Groups.FishG >= minMealG && !s.barredAt(f, c) {
				return true
			}
		}
		return false
	})
}

// metBy reports whether a plate of the foods holds what the want asks for.
func (r planFoodRule) metBy(s State, ids []int64) bool {
	if r.class() == "" {
		return slices.ContainsFunc(ids, func(id int64) bool { return r.meets[id] })
	}
	return !slices.ContainsFunc(ids, func(id int64) bool {
		f := s.Foods[id]
		return breaksClass(f, r.class()) || (f.isDish() && !r.foods[id])
	})
}

// ruleMeal is the meal, or the meals one of which is enough, a want asks for.
type ruleMeal struct {
	rule  planFoodRule
	cells []plate.CellKey
	met   bool
}

// wants are the wants of the window's meals, each with whether a plate meets it.
func (s State) wants() []ruleMeal {
	var out []ruleMeal
	for _, r := range s.foodRules {
		first := len(out)
		if !r.Want {
			continue
		}
		for _, c := range s.Cells {
			if !r.cells[idOf(c.Key())] {
				continue
			}
			if n := len(out) - 1; n >= first && r.meal(out[n].cells[0]) == r.meal(c.Key()) {
				out[n].cells = append(out[n].cells, c.Key())
			} else {
				out = append(out, ruleMeal{rule: r, cells: []plate.CellKey{c.Key()}})
			}
			m := &out[len(out)-1]
			m.met = m.met || slices.ContainsFunc(s.Plates, func(p Plate) bool {
				return r.eaten[idOf(p.Cell())] && r.meal(p.Cell()) == r.meal(c.Key()) && r.metBy(s, foodIDs(p))
			})
		}
	}
	return out
}

func foodIDs(p Plate) []int64 {
	out := make([]int64, len(p.Components))
	for i, c := range p.Components {
		out[i] = c.FoodID
	}
	return out
}

// neverFish reports standing rules that leave fish no lunch or dinner: no hint
// asks for a fish meal then.
func (s State) neverFish() bool {
	x, meals := index{s: s}, 0
	for _, c := range s.Cells {
		if x.mealOf(c.SlotID) != mealFull {
			continue
		}
		meals++
		if !slices.ContainsFunc(s.foodRules, func(r planFoodRule) bool {
			return r.Standing && r.eaten[idOf(c.Key())] && ((!r.Want && r.Food == foodFish) || (r.Want && r.class() != ""))
		}) {
			return false
		}
	}
	return meals > 0
}

// weight is what a want counts when wants compete for a meal: a standing one
// goes before every want of a wish in the same group of missed.
func (r FoodRule) weight() int {
	if r.Standing {
		return 100
	}
	return 1
}

// wantsMet counts the wants a plate meets, by weight: those of a meal or day, which
// go first, and those one meal of the week is enough for.
func (s State) wantsMet() (n [2]int) {
	for _, m := range s.wants() {
		if m.met {
			n[b2i(m.rule.weekly())] += m.rule.weight()
		}
	}
	return n
}

// ruleIssues are the target's meals that eat a food a standing rule never wants
// there (CodeFoodRule, one per food and rule), whoever put it there: a rule is
// about the meal that eats a food, also as a leftover. food_rule and food_rule_de are
// the rule in words.
func (x *index) ruleIssues() []Issue {
	var out []Issue
	for _, r := range x.s.foodRules {
		if !r.Standing || r.Want {
			continue
		}
		for _, p := range x.s.Plates {
			if !r.eaten[idOf(p.Cell())] || !x.inTarget(p.Cell()) {
				continue
			}
			seen := map[int64]bool{}
			for _, c := range p.Components {
				if r.foods[c.FoodID] && !seen[c.FoodID] {
					seen[c.FoodID] = true
					out = append(out, issue("H5", CodeFoodRule, SeverityViolation).onPlate(p).
						with("food_id", c.FoodID).with("name", x.s.Foods[c.FoodID].Name).inWords(r.FoodRule))
				}
			}
		}
	}
	return out
}

func (i Issue) inWords(r FoodRule) Issue {
	return i.with("food_rule", ruleText(r, "en")).with("food_rule_de", ruleText(r, "de"))
}

// unmetRuleIssues are the standing wants no meal meets (S13), one hint per rule
// and week: the first from today on whose planned meals are all there, as an
// empty meal may still meet it.
func (x *index) unmetRuleIssues() []Issue {
	var out []Issue
	planned := func(c plate.CellKey) bool { return len(x.byCell[idOf(c)]) > 0 }
	last := ""
	for _, m := range x.s.wants() {
		end := m.cells[len(m.cells)-1]
		rule := ruleText(m.rule.FoodRule, "en")
		if !m.rule.Standing || m.met || rule == last || end.Date.Before(x.s.Today) || slices.ContainsFunc(m.cells, func(c plate.CellKey) bool { return !planned(c) }) {
			continue
		}
		last = rule
		is := issue("S13", CodeFoodRuleUnmet, SeveritySoft).inWords(m.rule.FoodRule)
		switch c := m.cells[0]; {
		case m.rule.weekly():
		case m.rule.meal(c) == idOf(c):
			is = is.atCell(c)
		default:
			is = is.onDate(c.Date)
		}
		out = append(out, is)
	}
	return out
}

// ruleText is the rule in words with its meals ("no fish (Fri)").
func ruleText(r FoodRule, lang string) string {
	w := wishRuleWords[lang]
	none := w.daily
	if (planFoodRule{FoodRule: r}).weekly() {
		none = w.weekly
	}
	return fmt.Sprintf("%s (%s)", w.text(r), w.when(r.Slot, r.Weekdays, none, lang))
}

// FoodRuleLimit tells the assistant what it cannot do about a food rule, and what
// the user can.
const FoodRuleLimit = "you cannot change, lift or skip a food rule, not for one day either: never offer it, and offer only dishes that keep to the rules. The user can change a rule in the settings under Taste (Geschmack), or put the dish on the plan by hand and keep it"

// StandingRules are the household's food rules in words, for the models.
func StandingRules(s State) []string {
	var out []string
	for _, r := range s.foodRules {
		if !r.Standing {
			continue
		}
		text := ruleText(r.FoodRule, "en")
		if r.Want {
			text = "wanted: " + text
		}
		out = append(out, text)
	}
	return out
}

// ruleBreaks are the plates of the run that hold a food a rule keeps off them,
// but what a standing never does (ruleIssues tells it).
// The planner's own passes read them as a hard issue (evaluateLean), so none of
// them makes one; no saved plan, board or tool result shows them.
func (x *index) ruleBreaks() []Issue {
	var out []Issue
	if len(x.s.foodRules) == 0 {
		return nil
	}
	for _, p := range x.s.Plates {
		for _, c := range p.Components {
			if c.Proposed && slices.ContainsFunc(x.s.foodRules, func(r planFoodRule) bool {
				return (!r.Standing || r.Want) && r.bars(x.s.Foods[c.FoodID], p.Cell())
			}) {
				out = append(out, issue("wish", CodeFoodRule, SeverityViolation).onPlate(p).with("food_id", c.FoodID))
			}
		}
	}
	return out
}

// openWants are the wants of c that no meal of the plan so far meets and a dish
// could still meet at c: from a batch, or cooked there (dishesFor).
func (h *planner) openWants(c plate.CellKey) []planFoodRule {
	var out []planFoodRule
	for _, r := range h.s.foodRules {
		if h.isOpenWant(r, c) && !h.waits(r, c) {
			out = append(out, r)
		}
	}
	return out
}

// isOpenWant is openWants for one want, whether it waits or not.
func (h *planner) isOpenWant(r planFoodRule, c plate.CellKey) bool {
	if !r.Want || !r.cells[idOf(c)] || h.wantMet(r, c) {
		return false
	}
	if slices.ContainsFunc(h.supplies, func(sup *supply) bool {
		_, ok := h.kindAt(sup, c)
		return ok && r.foods[sup.food] && !h.supplyOverMeat(sup, c) && !h.s.refusesAt(h.s.Foods[sup.food], c)
	}) {
		return true
	}
	dishes, _ := h.dishesFor(r, c)
	return len(dishes) > 0
}

// dayWants are the open wants of the meals without those of the week.
func (h *planner) dayWants(meals ...plate.CellKey) (out []planFoodRule) {
	for _, o := range meals {
		for _, r := range h.s.foodRules {
			if !r.weekly() && h.isOpenWant(r, o) {
				out = append(out, r)
			}
		}
	}
	return out
}

// waits reports whether the want of the week r leaves the meal c to a later day that
// asks for such a dish itself. In doubt it does not: that day needs a cooking time left
// and a dish of r that breaks no rule of its open meals.
func (h *planner) waits(r planFoodRule, c plate.CellKey) bool {
	return r.weekly() && slices.ContainsFunc(h.open, func(o plate.CellKey) bool {
		if !r.cells[idOf(o)] || h.done[idOf(o)] || dayOf(o.Date) <= dayOf(c.Date) || h.s.cookFull(o.Date, len(h.occasions[dayOf(o.Date)])) {
			return false
		}
		if !slices.ContainsFunc(h.dayWants(o), func(q planFoodRule) bool {
			return !slices.ContainsFunc(slices.Collect(maps.Keys(q.foods)), func(id int64) bool { return h.s.Foods[id].isDish() && !r.foods[id] })
		}) {
			return false
		}
		meals := slices.DeleteFunc(slices.Clone(h.open), func(p plate.CellKey) bool { return dayOf(p.Date) != dayOf(o.Date) || h.done[idOf(p)] })
		asked := h.dayWants(meals...)
		dishes, _ := h.dishesFor(r, o)
		return slices.ContainsFunc(dishes, func(f FoodFacts) bool {
			broken, _ := missed(asked, f)
			return broken == 0 && !h.overDay(f, o, 0) && !slices.ContainsFunc(meals, func(p plate.CellKey) bool { return h.s.refusesAt(f, p) })
		})
	})
}

// dishesFor are the dishes of the want that may be cooked on c without breaking the
// time limit or the meat days: those that repeat none, and when there is none, for a
// standing want, those that come again (as index.wantedAgain judges them).
func (h *planner) dishesFor(r planFoodRule, c plate.CellKey) (out []FoodFacts, again bool) {
	out, old := h.cookable(maps.Keys(r.foods), c)
	if len(out) > 0 || !r.Standing || (!r.names() && h.x.freshLeft(r, c, h.eatenBefore(c, 7*h.s.Settings.VarietyWeeks))) {
		return out, false
	}
	return old, true
}

// cookable are the dishes that may be cooked on c without breaking the time limit
// or the meat days: those that repeat none, and those that do.
func (h *planner) cookable(ids iter.Seq[int64], c plate.CellKey) (fresh, old []FoodFacts) {
	recent := h.eatenBefore(c, h.keptDays())
	for id := range ids {
		switch f := h.s.Foods[id]; {
		case !h.mainCandidate(f, c) || h.s.tooSlow(f, c) || h.overMeat(f, c):
		case recent(id):
			old = append(old, f)
		default:
			fresh = append(fresh, f)
		}
	}
	return fresh, old
}

// eatenBefore reports whether the plan cooks a dish or it was eaten within span days
// before c.
func (h *planner) eatenBefore(c plate.CellKey, span int) func(id int64) bool {
	return func(id int64) bool { return h.usedDish[h.s.dish(id)] > 0 || h.recent(id, c.Date, span) }
}

// starvedBy are the lunches and dinners that a cook on c, which takes its day's last
// cooking time, leaves to its batch: the others of its day and those of the days after
// it without a cooking time, which no other batch feeds.
func (h *planner) starvedBy(c plate.CellKey) (out []plate.CellKey) {
	if !h.s.Settings.BatchCooking || h.coldOnly || h.aheadPick {
		return nil
	}
	for _, o := range h.open {
		if dayOf(o.Date) > dayOf(c.Date) && !h.s.cookFull(o.Date, len(h.occasions[dayOf(o.Date)])) {
			break
		}
		if !h.done[idOf(o)] && plate.Before(c, o, h.order) && h.x.mealOf(o.SlotID) == mealFull && !h.batchReaches(o, h.eaters(o.Date)) {
			out = append(out, o)
		}
	}
	return out
}

// meatDaysAt are the meat days of the plan as the choice of f for c sees them: with
// the days of later meals that still want a dish of meat, unless c wants f itself.
func (h *planner) meatDaysAt(f FoodFacts, c plate.CellKey) map[int]bool {
	if len(h.meatWants) == 0 || slices.ContainsFunc(h.meatWants, func(r planFoodRule) bool { return r.cells[idOf(c)] && r.foods[f.ID] && !h.wantMet(r, c) }) {
		return h.meatDays
	}
	if key := (meatKey{idOf(c), len(h.prop.Plates)}); h.meatDue == nil || key != h.meatDueAt {
		h.meatDueAt, h.meatDue = key, maps.Clone(h.meatDays)
		for _, o := range h.open {
			if !h.done[idOf(o)] && plate.Before(c, o, h.order) && slices.ContainsFunc(h.meatWants, func(r planFoodRule) bool {
				return r.cells[idOf(o)] && !h.wantMet(r, o) && slices.ContainsFunc(slices.Collect(maps.Keys(r.foods)), func(id int64) bool { return h.mainCandidate(h.s.Foods[id], o) })
			}) {
				h.meatDue[dayOf(o.Date)] = true
			}
		}
	}
	return h.meatDue
}

// meatKey is what meatDaysAt depends on: the meal and how far the plan is.
type meatKey struct {
	cell   cellID
	plates int
}

// onlyMeat are the wants of a day or meal only a dish of meat meets.
func (s State) onlyMeat() (out []planFoodRule) {
	for _, r := range s.foodRules {
		if !r.Want || r.weekly() || r.class() != "" || len(r.foods) == 0 {
			continue
		}
		if !slices.ContainsFunc(slices.Collect(maps.Keys(r.foods)), func(id int64) bool { f := s.Foods[id]; return f.isDish() && f.DietClass != diet.Omnivore }) {
			out = append(out, r)
		}
	}
	return out
}

// wantsElse reports whether the meal c, or its day, wants something else than f.
// What one meal of the week is enough for keeps no batch off a meal, nor does a want
// the walk cooks another wanted dish the day before for (cookedBefore).
func (h *planner) wantsElse(c plate.CellKey, f FoodFacts) bool {
	return !h.cookedBefore(c)[f.ID] && slices.ContainsFunc(h.openWants(c), func(r planFoodRule) bool { return !r.weekly() && !r.foods[f.ID] })
}

// wantMet reports whether a meal already meets what r wants of the meal o.
func (h *planner) wantMet(r planFoodRule, o plate.CellKey) bool {
	if r.meal(o) == idOf(o) {
		return false // o is still open
	}
	met := func(c plate.CellKey, ids []int64) bool {
		return r.eaten[idOf(c)] && r.meal(c) == r.meal(o) && r.metBy(h.s, ids)
	}
	return slices.ContainsFunc(h.s.Plates, func(p Plate) bool { return met(p.Cell(), foodIDs(p)) }) ||
		slices.ContainsFunc(h.prop.Plates, func(p ProposedPlate) bool {
			ids := make([]int64, len(p.Components))
			for i, c := range p.Components {
				ids[i] = c.FoodID
			}
			return met(plate.CellKey{Date: p.Date, SlotID: p.SlotID}, ids)
		})
}

// missed is how many of the wants a dish does not meet, by weight: those of the meal
// or its day, and those one meal of the week is enough for, which another day can meet.
func missed(wants []planFoodRule, f FoodFacts) (day, week int) {
	for _, r := range wants {
		switch {
		case r.foods[f.ID]:
		case r.weekly():
			week += r.weight()
		default:
			day += r.weight()
		}
	}
	return day, week
}

// wantRank ranks the dishes for c by the rules: starves is 1 for one that leaves a
// later meal of the day empty (starvedBy), missDay and missWeek are the wants of c it
// misses (missed), later is -1 for one a later meal wants that cannot cook it and that
// a batch from c reaches, 1 for one of the last a later want can be met with or a later
// meal of a never can eat. While a want of the week is open, missFed are the wants for
// a day the meals left to the batch (starvedBy) miss with the dish. h.again are the
// dishes a want takes again: they rank as if they were not eaten lately.
func (h *planner) wantRank(c plate.CellKey) func(FoodFacts) (starves, missDay, missFed, missWeek, later float64) {
	if len(h.s.foodRules) == 0 {
		return func(FoodFacts) (float64, float64, float64, float64, float64) { return 0, 0, 0, 0, 0 }
	}
	here := h.openWants(c)
	h.again = map[int64]bool{}
	comesAgain := func(r planFoodRule, o plate.CellKey) {
		if dishes, again := h.dishesFor(r, o); again {
			for _, f := range dishes {
				h.again[f.ID] = true
			}
		}
	}
	for _, r := range here {
		comesAgain(r, c)
	}
	ahead, scarce := map[int64]bool{}, map[int64]bool{}
	limit, limited := h.s.cookLimit(c.Date)
	last := limited && len(h.occasions[dayOf(c.Date)]) >= limit-1 // c takes its day's last cooking time
	var starved []plate.CellKey
	if last {
		starved = h.starvedBy(c)
	}
	fed := map[plate.CellKey][]planFoodRule{}
	if slices.ContainsFunc(h.s.foodRules, func(r planFoodRule) bool { return r.weekly() && !h.wantMet(r, c) }) {
		for _, o := range starved {
			fed[o] = h.dayWants(o)
		}
	}
	for _, r := range h.s.foodRules {
		ruled := r.cells[idOf(c)]
		if !r.Want && ruled {
			continue // c is no better place for a dish than the later meals
		}
		if h.waits(r, c) {
			continue
		}
		var open []plate.CellKey
		for _, o := range h.open {
			if !r.cells[idOf(o)] || h.done[idOf(o)] || !plate.Before(c, o, h.order) {
				continue
			}
			if (!r.Want && h.x.mealOf(o.SlotID) == mealFull) || (r.Want && (!ruled || r.meal(o) != r.meal(c)) && !h.wantMet(r, o)) {
				open = append(open, o)
			}
		}
		if len(open) == 0 {
			continue
		}
		if !r.Want {
			if dishes, _ := h.cookable(maps.Keys(h.s.Foods), open[0]); len(dishes) <= len(open) {
				for _, f := range dishes {
					scarce[f.ID] = true
				}
			}
			continue
		}
		if dishes, _ := h.dishesFor(r, open[0]); len(dishes) <= len(open) {
			for _, f := range dishes {
				scarce[f.ID] = true
			}
		}
		for _, o := range open {
			if (h.s.cooksOn(o.Date) && (!last || dayOf(o.Date) != dayOf(c.Date))) || slices.ContainsFunc(h.supplies, func(sup *supply) bool {
				return r.foods[sup.food] && h.s.feedsUntil(h.s.Foods[sup.food], sup.cook.CookCell(), o)
			}) {
				continue
			}
			comesAgain(r, o)
			for id := range r.foods {
				f := h.s.Foods[id]
				ahead[id] = ahead[id] || (h.s.feedsUntil(f, c, o) && !h.s.refusesAt(f, o))
			}
		}
	}
	return func(f FoodFacts) (float64, float64, float64, float64, float64) {
		later := b2f(scarce[f.ID])
		if ahead[f.ID] {
			later = -1
		}
		starves := slices.ContainsFunc(starved, func(o plate.CellKey) bool { return dayOf(o.Date) == dayOf(c.Date) && h.s.barredAt(f, o) })
		day, week := missed(here, f)
		missFed := 0
		for o, wants := range fed {
			dish := f
			if !h.s.feedsUntil(f, c, o) {
				dish = FoodFacts{} // it meets none
			}
			n, _ := missed(wants, dish)
			missFed += n
		}
		return b2f(starves), float64(day), float64(missFed), float64(week), later
	}
}

// ruleWords are the notes about a wish's rules, per language.
type ruleWords struct {
	never, noMeat, noFish string
	classes               map[string]string
	quote, part           string
	more                  string
	read, unused          string
	unmet, kept           string
	empty                 string
	noMeal, household     string
	unclear               string
	unread                string
	light, hearty         string
	lights                string
	guests, quick, cooks  string
	eaters, to            string
	daily, once, weekly   string
	date                  string
	// The same about the household's standing rules; yours names the one that
	// rules out what a wish asks for.
	unmetYours, emptyYours, yours string
	why                           map[unmetWhy]string
}

var wishRuleWords = map[string]ruleWords{
	"en": {
		never: "no %s", noMeat: "no meat", noFish: "no fish",
		classes: map[string]string{foodMeat: "meat", foodFish: "fish", string(diet.Vegetarian): "vegetarian", string(diet.Vegan): "vegan"},
		quote:   `"%s"`, part: "%s: %s (%s)", more: "and %d more",
		read:   "Read from your wish: %s.",
		unused: "Not used from your wish: %s.",
		unmet:  "Your wish could not be met everywhere: %s.",
		kept:   "Not as you wished: %s. The plan does not change a routine or kept meal: change it or keep it.",
		empty:  "Left empty: %s. No dish is left there that keeps to your wish (%s).",
		noMeal: "no such meal in this plan", household: "your diet, allergies or never items", unclear: "not clear what is meant",
		unread: "the wish could not be read",
		light:  "light food (%s)", hearty: "filling food (%s)", lights: "light or filling meals",
		guests: "guests on %s", quick: "at most %d minutes", cooks: "cooking days: at most %d", date: "2 Jan 2006",
		eaters: "%s at the table (%s)", to: "%s to %s", daily: "every day", once: "once this week", weekly: "once a week",
		unmetYours: "Your food rules could not be met everywhere: %s.",
		emptyYours: "Left empty: %s. No dish is left there that keeps to your food rules (%s).",
		yours:      "your rule: %s",
		why: map[unmetWhy]string{
			unmetNoRecipe: "no such recipe in your library", unmetRule: "your wish also rules it out", unmetHousehold: "your diet, allergies or never items",
			unmetTime: "does not fit the cooking times", unmetRecent: "every such recipe was eaten or planned shortly before", unmetKept: "that meal was planned already", unmetOther: "did not fit the plan",
		},
	},
	"de": {
		never: "ohne %s", noMeat: "kein Fleisch", noFish: "kein Fisch",
		classes: map[string]string{foodMeat: "Fleisch", foodFish: "Fisch", string(diet.Vegetarian): "vegetarisch", string(diet.Vegan): "vegan"},
		quote:   "„%s“", part: "%s: %s (%s)", more: "und %d weitere",
		read:   "Aus deinem Wunsch gelesen: %s.",
		unused: "Nicht verwendet aus deinem Wunsch: %s.",
		unmet:  "Dein Wunsch ließ sich nicht überall erfüllen: %s.",
		kept:   "Anders als gewünscht: %s. Der Plan ändert keine Routine- oder behaltene Mahlzeit: ändere sie oder behalte sie.",
		empty:  "Leer geblieben: %s. Dafür ist kein Gericht übrig, das zu deinem Wunsch passt (%s).",
		noMeal: "keine solche Mahlzeit in diesem Plan", household: "deine Ernährung, Allergien oder was du nie isst", unclear: "nicht klar, was gemeint ist",
		unread: "der Wunsch ließ sich nicht lesen",
		light:  "leichtes Essen (%s)", hearty: "deftiges Essen (%s)", lights: "leichte oder deftige Mahlzeiten",
		guests: "Gäste am %s", quick: "höchstens %d Minuten", cooks: "Kochtage: höchstens %d", date: "2.1.2006",
		eaters: "%s am Tisch (%s)", to: "%s bis %s", daily: "jeden Tag", once: "einmal diese Woche", weekly: "einmal pro Woche",
		unmetYours: "Deine Essensregeln ließen sich nicht überall erfüllen: %s.",
		emptyYours: "Leer geblieben: %s. Dafür ist kein Gericht übrig, das zu deinen Essensregeln passt (%s).",
		yours:      "deine Regel: %s",
		why: map[unmetWhy]string{
			unmetNoRecipe: "kein solches Rezept vorhanden", unmetRule: "dein Wunsch schließt es auch aus", unmetHousehold: "deine Ernährung, Allergien oder was du nie isst",
			unmetTime: "passt nicht in die Kochzeiten", unmetRecent: "jedes solche Rezept gab es kurz vorher schon", unmetKept: "diese Mahlzeit war schon geplant", unmetOther: "passte nicht in den Plan",
		},
	},
}

// say is a text of the user's, or a food's name, inside a note: cleaned as data.
func (w ruleWords) say(s string) string {
	return fmt.Sprintf(w.quote, strings.NewReplacer(`"`, "'", "„", "'", "“", "'").Replace(food.Data(s)))
}

// text is what the rule asks for ("no meat", "fish", `"pizza"`).
func (w ruleWords) text(r FoodRule) string {
	switch {
	case !r.Want && r.Food == foodMeat:
		return w.noMeat
	case !r.Want && r.Food == foodFish:
		return w.noFish
	}
	t, ok := w.classes[r.Food]
	if !ok {
		t = w.say(r.Food)
	}
	if r.Want {
		return t
	}
	return fmt.Sprintf(w.never, t)
}

// maxWishParts is the most parts of a wish a note names.
const maxWishParts = 4

// list joins the parts, at most maxWishParts and how many more.
func (w ruleWords) list(parts []string) string {
	if n := len(parts) - maxWishParts; n > 0 {
		parts = append(slices.Clone(parts[:maxWishParts]), fmt.Sprintf(w.more, n))
	}
	return strings.Join(parts, "; ")
}

// when names the meals of a rule or limit: the slot and the days, none for every
// day.
func (w ruleWords) when(slot string, weekdays []string, none, lang string) string {
	var days []string
	for i := range 7 { // Monday first; three or more in a row are a span
		d := time.Weekday((i + 1) % 7)
		if !slices.ContainsFunc(weekdays, func(s string) bool { return strings.EqualFold(s, d.String()[:3]) }) {
			days = append(days, "")
			continue
		}
		days = append(days, lightWords[lang].weekdays[d])
	}
	var parts []string
	if slot != "" {
		parts = append(parts, cmp.Or(noteTexts[lang].slots[slot], slot))
	}
	switch {
	case len(weekdays) == 0:
		return strings.Join(append(parts, none), ", ")
	case !slices.Contains(days, ""):
		return strings.Join(append(parts, w.daily), ", ")
	}
	for i := 0; i < len(days); i++ {
		end := i
		for end < len(days) && days[end] != "" {
			end++
		}
		if end-i > 2 {
			parts = append(parts, fmt.Sprintf(w.to, days[i], days[end-1]))
			i = end
		} else if days[i] != "" {
			parts = append(parts, days[i])
		}
	}
	return strings.Join(parts, ", ")
}

// readNote says how a wish was read: every part of it the run plans by, ""
// for none.
func readNote(c Constraints, lang string) string {
	parts, w := readParts(c, lang), wishRuleWords[lang]
	if len(parts) == 0 {
		return ""
	}
	line := fmt.Sprintf(w.read, w.list(parts))
	if len(parts) > maxWishParts {
		line = joinNotes(line, lightNote(c.Light, lang)) // the list is cut: nothing else would name them
	}
	return line
}

// readParts are the parts of the wish that were read.
func readParts(c Constraints, lang string) []string {
	w := wishRuleWords[lang]
	var parts []string
	for _, r := range c.Rules {
		none := w.daily
		if (planFoodRule{FoodRule: r}).weekly() {
			none = w.once
		}
		parts = append(parts, fmt.Sprintf("%s (%s)", w.text(r), w.when(r.Slot, r.Weekdays, none, lang)))
	}
	if q := c.Quick; q != nil {
		parts = append(parts, fmt.Sprintf(w.quick+" (%s)", q.Minutes, w.when(strings.ToLower(strings.TrimSpace(q.Slot)), q.Weekdays, w.daily, lang)))
	}
	day := func(date string) string {
		d, _ := time.Parse(time.DateOnly, date) // validated by ParseConstraints
		return noteDay(d, lang)
	}
	var light, hearty []string
	for _, l := range c.Light {
		at := day(l.Date)
		if l.Scope == LightScopeMeal {
			at += " " + lightWords[lang].slots[l.Slot]
		}
		if l.TargetKcal > 0 {
			at += " " + kcalNum(l.TargetKcal, lang) + " kcal"
		}
		if l.Hearty() {
			hearty = append(hearty, at)
		} else {
			light = append(light, at)
		}
	}
	if len(light) > 0 {
		parts = append(parts, fmt.Sprintf(w.light, strings.Join(light, ", ")))
	}
	if len(hearty) > 0 {
		parts = append(parts, fmt.Sprintf(w.hearty, strings.Join(hearty, ", ")))
	}
	for _, d := range slices.Sorted(maps.Keys(c.Eaters)) {
		parts = append(parts, fmt.Sprintf(w.eaters, numL(c.Eaters[d], lang), day(d)))
	}
	if c.MaxCookDays > 0 {
		parts = append(parts, fmt.Sprintf(w.cooks, c.MaxCookDays))
	}
	return parts
}

// unmetWhy is why a want has no meal.
type unmetWhy int

const (
	unmetOther unmetWhy = iota
	unmetNoRecipe
	unmetRule
	unmetHousehold
	unmetTime
	unmetRecent
	unmetKept
)

// foodRuleNotes name, for the plan s, the wants of the wish in the target's days
// no meal meets, with the reason, the meals no dish was left for and the meals
// the run did not plan that break a rule.
func foodRuleNotes(s State, t Target, lang string) []string { return ruleNotes(s, t, lang, false) }

// standingRuleNotes are foodRuleNotes for the household's own rules; what a kept
// meal breaks is an issue with its own line (unplannedHouseholdBreaks).
func standingRuleNotes(s State, t Target, lang string) []string { return ruleNotes(s, t, lang, true) }

func ruleNotes(s State, t Target, lang string, standing bool) []string {
	of := func(r planFoodRule) bool { return r.Standing == standing }
	if !slices.ContainsFunc(s.foodRules, of) {
		return nil
	}
	w, x := wishRuleWords[lang], newIndex(s, t)
	if standing {
		w.unmet, w.empty = w.unmetYours, w.emptyYours
	}
	days := map[int]bool{}
	for _, c := range t.Cells {
		days[dayOf(c.Date)] = true
	}
	type group struct {
		text string
		why  string
	}
	var order []group
	meals := map[group][]string{}
	for _, m := range s.wants() {
		if m.met || !of(m.rule) || !slices.ContainsFunc(m.cells, func(c plate.CellKey) bool { return days[dayOf(c.Date)] }) {
			continue
		}
		if standing && slices.ContainsFunc(m.cells, func(c plate.CellKey) bool { return !x.inTarget(c) && len(x.byCell[idOf(c)]) == 0 }) {
			continue // a meal still to be planned may meet it
		}
		g := group{w.text(m.rule.FoodRule), x.whyUnmet(m, lang)}
		if _, ok := meals[g]; !ok {
			order = append(order, g)
		}
		switch c := m.cells[0]; {
		case m.rule.weekly():
			meals[g] = nil // no day to name
		case m.rule.meal(c) == idOf(c):
			meals[g] = append(meals[g], cellIn(s, c.Date, c.SlotID, lang))
		default:
			meals[g] = append(meals[g], noteDay(c.Date, lang))
		}
	}
	var out, unmet, kept []string
	for _, g := range order {
		at := meals[g]
		if len(at) == 0 {
			unmet = append(unmet, fmt.Sprintf("%s (%s)", g.text, g.why))
			continue
		}
		if n := len(at) - maxWishParts; n > 0 {
			at = append(at[:maxWishParts:maxWishParts], fmt.Sprintf(w.more, n))
		}
		unmet = append(unmet, fmt.Sprintf(w.part, g.text, strings.Join(at, ", "), g.why))
	}
	if len(unmet) > 0 {
		out = append(out, fmt.Sprintf(w.unmet, w.list(unmet)))
	}
	var empty, rules []string
	for _, c := range emptyMeals(s, t) {
		by := x.emptiedBy(c)
		if len(by) == 0 || !s.Profile.CookDays.Cooks(c.Date.Weekday()) {
			continue // the line of its own reason names it
		}
		if slices.ContainsFunc(by, func(r planFoodRule) bool { return !r.Standing }) == standing {
			continue // named once: beside the wish when one of its rules is there too
		}
		empty = append(empty, cellIn(s, c.Date, c.SlotID, lang))
		for _, r := range by {
			if text := w.text(r.FoodRule); !slices.Contains(rules, text) {
				rules = append(rules, text)
			}
		}
	}
	if len(empty) > 0 {
		out = append(out, fmt.Sprintf(w.empty, w.list(empty), w.list(rules)))
	}
	for _, p := range s.Plates {
		if standing {
			break
		}
		for _, r := range s.foodRulesAt(p, days) {
			for _, c := range p.Components {
				if !r.Want && !c.Proposed && r.foods[c.FoodID] {
					kept = append(kept, fmt.Sprintf(w.part, cellIn(s, p.Date, p.SlotID, lang), plainName(s, c.FoodID), w.text(r.FoodRule)))
				}
			}
		}
	}
	if len(kept) > 0 {
		out = append(out, fmt.Sprintf(w.kept, w.list(kept)))
	}
	return out
}

// foodRulesAt are the wish's rules a plate the run did not plan is under: a routine
// meal is no planned cell, but the user's rule means it too.
func (s State) foodRulesAt(p Plate, days map[int]bool) []planFoodRule {
	if !days[dayOf(p.Date)] {
		return nil
	}
	return slices.DeleteFunc(slices.Clone(s.foodRules), func(r planFoodRule) bool {
		return r.Standing || !r.onDay(p.Date) || (r.Slot != "" && !s.slotIs(p.SlotID, r.Slot))
	})
}

// whyUnmet is why the want m has no meal: what no dish passes, unmetOther when
// one does not fit for this and another for that. A standing rule that rules it
// out is named: a wish never lifts one.
func (x *index) whyUnmet(m ruleMeal, lang string) string {
	why, by := x.unmetBy(m)
	if by != nil {
		return fmt.Sprintf(wishRuleWords[lang].yours, ruleText(by.FoodRule, lang))
	}
	return wishRuleWords[lang].why[why]
}

// unmetBy is why the want has no meal, and for unmetRule the standing rule that
// is it, nil for a rule of the wish.
func (x *index) unmetBy(m ruleMeal) (unmetWhy, *planFoodRule) {
	// against is a rule that keeps the dish off the meal: a bar, or against a
	// wish a standing want of that meal the dish does not meet.
	against := func(f FoodFacts, c plate.CellKey) *planFoodRule {
		for i, r := range x.s.foodRules { // the standing ones are first
			if r.bars(f, c) || (r.Standing && r.Want && !m.rule.Standing && r.cells[idOf(c)] && r.meal(c) == idOf(c) && !r.foods[f.ID]) {
				return &x.s.foodRules[i]
			}
		}
		return nil
	}
	if !slices.ContainsFunc(m.cells, func(c plate.CellKey) bool {
		at := x.byCell[idOf(c)]
		return len(at) == 0 || x.s.Plates[at[0]].Proposed()
	}) {
		return unmetKept, nil
	}
	since := x.s.Window.Start.AddDate(0, 0, -7*x.s.Settings.VarietyWeeks)
	type step struct {
		why unmetWhy
		ok  func(FoodFacts, plate.CellKey) bool
	}
	steps := []step{
		{unmetNoRecipe, func(f FoodFacts, c plate.CellKey) bool {
			return f.Composed() && !f.Archived && isMain(f.Role, x.mealOf(c.SlotID))
		}},
		{unmetHousehold, func(f FoodFacts, _ plate.CellKey) bool { return x.s.barred(f) == "" }},
		{unmetRule, func(f FoodFacts, c plate.CellKey) bool { return against(f, c) == nil }},
	}
	last := []step{
		{unmetTime, func(f FoodFacts, c plate.CellKey) bool {
			return x.s.Profile.CookDays.Cooks(c.Date.Weekday()) && !x.s.tooSlow(f, c) && !x.s.slotBlocked(f, c, x.s.householdPlates(f))
		}},
		{unmetRecent, func(f FoodFacts, c plate.CellKey) bool {
			return m.rule.Standing || x.s.Settings.VarietyWeeks <= 0 || x.lastSeen(f.ID, c.Date).Before(since)
		}},
	}
	type option struct {
		f FoodFacts
		c plate.CellKey
	}
	var left []option
	for id := range m.rule.foods {
		for _, c := range m.cells {
			left = append(left, option{x.s.Foods[id], c})
		}
	}
	for _, st := range steps {
		was := slices.Clone(left)
		if left = slices.DeleteFunc(left, func(o option) bool { return !st.ok(o.f, o.c) }); len(left) > 0 {
			continue
		}
		if st.why == unmetRule && len(was) > 0 {
			if by := against(was[0].f, was[0].c); by.Standing {
				return st.why, by
			}
		}
		return st.why, nil
	}
	for _, st := range last {
		if !slices.ContainsFunc(left, func(o option) bool { return st.ok(o.f, o.c) }) {
			return st.why, nil
		}
	}
	return unmetOther, nil
}

// in reports whether the text names the rule's food.
func (r FoodRule) in(text string) bool {
	return slices.ContainsFunc(diet.Words(text), func(w string) bool {
		if c := foodrule.ClassOf(w); c != "" {
			return c == r.Food
		}
		return slices.ContainsFunc(diet.Words(r.Food), func(f string) bool { return len(f) > 3 && diet.NamesWord(diet.Fold(w), f) })
	})
}
