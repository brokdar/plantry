package planning

import (
	"cmp"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/jaltszeimer/plantry/backend/internal/domain/availability"
	"github.com/jaltszeimer/plantry/backend/internal/domain/diet"
	"github.com/jaltszeimer/plantry/backend/internal/domain/food"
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
}

const (
	foodMeat = "meat"
	foodFish = "fish"
)

// class is the diet a vegetarian or vegan want keeps the whole plate to.
func (r FoodRule) class() diet.Class {
	if c := diet.Class(r.Food); c == diet.Vegetarian || c == diet.Vegan {
		return c
	}
	return ""
}

// planFoodRule is a rule on one plan: its cells and the foods it names.
type planFoodRule struct {
	FoodRule
	cells map[cellID]bool
	foods map[int64]bool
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

// WithFoodRules is s with the rules of a run; its passes keep them.
func (s State) WithFoodRules(rules []FoodRule) State {
	s.foodRules = nil
	for _, r := range rules {
		s.foodRules = append(s.foodRules, s.planRule(r))
	}
	return s
}

func (s State) planRule(r FoodRule) planFoodRule {
	out := planFoodRule{FoodRule: r, cells: map[cellID]bool{}, foods: s.foodsNamed(r)}
	x := newIndex(s, Target{})
	for _, c := range s.plannedCells(r.Slot, r.Weekdays) {
		if !r.Want || r.Slot != "" || x.mealOf(c.SlotID) == mealFull {
			out.cells[idOf(c)] = true
		}
	}
	return out
}

// plannedCells are the window's planned cells of the slot with the short name
// (every slot when empty) on the weekdays (every day when none).
func (s State) plannedCells(slotShort string, weekdays []string) []plate.CellKey {
	slotShort = strings.ToLower(strings.TrimSpace(slotShort))
	var out []plate.CellKey
	for _, c := range s.Cells {
		onDay := func(w string) bool { return strings.EqualFold(w, c.Date.Weekday().String()[:3]) }
		if s.Window.Contains(c.Date) && c.Mode == availability.ModePlan && (slotShort == "" || s.slotIs(c.SlotID, slotShort)) &&
			(len(weekdays) == 0 || slices.ContainsFunc(weekdays, onDay)) {
			out = append(out, c.Key())
		}
	}
	return out
}

// pepperSpice is the pepper that is no vegetable.
var pepperSpice = regexp.MustCompile(`\b(black|white|ground|salt and)[ ,]+pepper\w*|\bpepper\w*[ ,]+(black|white|ground)\b`)

// foodsNamed are the foods the rule means. A never takes a trace of meat or fish
// and an ingredient as well as a name; a want a real portion, and an ingredient
// only when no main has the name.
func (s State) foodsNamed(r FoodRule) map[int64]bool {
	words, spice := diet.Words(r.Food), pepperSpice.MatchString(diet.Fold(r.Food))
	named := func(name string) bool {
		if name = diet.Fold(name); !spice {
			name = pepperSpice.ReplaceAllString(name, "")
		}
		return len(words) > 0 && !slices.ContainsFunc(words, func(w string) bool { return !diet.NamesFood(name, w) })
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
	return slices.ContainsFunc(s.foodRules, func(r planFoodRule) bool {
		if !r.cells[idOf(c)] {
			return false
		}
		if r.Want {
			return r.class() != "" && !f.isDish() && breaksClass(f, r.class())
		}
		return r.foods[f.ID]
	})
}

// ruledAt reports whether a rule holds at the meal c.
func (s State) ruledAt(c plate.CellKey) bool {
	return slices.ContainsFunc(s.foodRules, func(r planFoodRule) bool { return r.cells[idOf(c)] })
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
				n += b2i(r.Want && !r.weekly() && r.cells[idOf(c)] && !r.foods[f.ID])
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
		return slices.ContainsFunc(ids, func(id int64) bool { return r.foods[id] })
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
				return p.Cell().Equal(c.Key()) && r.metBy(s, foodIDs(p))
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

// wantsMet counts the wants a plate meets.
func (s State) wantsMet() (n int) {
	for _, m := range s.wants() {
		n += b2i(m.met)
	}
	return n
}

// ruleBreaks are the plates of the run that hold a food a rule keeps off them.
// The planner's own passes read them as a hard issue (evaluateLean), so none of
// them makes one; no saved plan, board or tool result shows them.
func (x *index) ruleBreaks() []Issue {
	var out []Issue
	if len(x.s.foodRules) == 0 {
		return nil
	}
	for _, p := range x.s.Plates {
		for _, c := range p.Components {
			if c.Proposed && x.s.barredAt(x.s.Foods[c.FoodID], p.Cell()) {
				out = append(out, issue("wish", "food_rule", SeverityViolation).onPlate(p).with("food_id", c.FoodID))
			}
		}
	}
	return out
}

// openWants are the wants of c that no meal of the plan so far meets and a dish
// could still meet at c: from a batch, or cooked there without breaking the
// time limit, the meat days or the variety weeks.
func (h *planner) openWants(c plate.CellKey) []planFoodRule {
	var out []planFoodRule
	for _, r := range h.s.foodRules {
		if !r.Want || !r.cells[idOf(c)] || h.wantMet(r, c) {
			continue
		}
		if slices.ContainsFunc(h.supplies, func(sup *supply) bool {
			_, ok := h.kindAt(sup, c)
			return ok && r.foods[sup.food] && !h.supplyOverMeat(sup, c) && !h.s.refusesAt(h.s.Foods[sup.food], c)
		}) || len(h.freshFor(r, c)) > 0 {
			out = append(out, r)
		}
	}
	return out
}

// freshFor are the dishes the rule names that may be cooked on c and repeat none.
func (h *planner) freshFor(r planFoodRule, c plate.CellKey) []FoodFacts {
	var out []FoodFacts
	for id := range r.foods {
		if f := h.s.Foods[id]; h.mainCandidate(f, c) && !h.s.tooSlow(f, c) && !h.overMeat(f, c) && h.usedDish[h.s.dish(id)] == 0 && !h.recent(id, c.Date, h.keptDays()) {
			out = append(out, f)
		}
	}
	return out
}

// wantsElse reports whether the meal c, or its day, wants something else than f.
// What one meal of the week is enough for keeps no batch off a meal.
func (h *planner) wantsElse(c plate.CellKey, f FoodFacts) bool {
	return slices.ContainsFunc(h.openWants(c), func(r planFoodRule) bool { return !r.weekly() && !r.foods[f.ID] })
}

// wantMet reports whether a meal already meets what r wants of the meal o.
func (h *planner) wantMet(r planFoodRule, o plate.CellKey) bool {
	if r.meal(o) == idOf(o) {
		return false // o is still open
	}
	met := func(c plate.CellKey, ids []int64) bool {
		return r.cells[idOf(c)] && r.meal(c) == r.meal(o) && r.metBy(h.s, ids)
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

// missed is how many of the wants a dish does not meet.
func missed(wants []planFoodRule, f FoodFacts) (n int) {
	for _, r := range wants {
		n += b2i(!r.foods[f.ID])
	}
	return n
}

// wantRank ranks the dishes for c by the wants: the wants of c a dish misses,
// then -1 for one a later meal wants that cannot cook it and that a batch from c
// reaches, 1 for one of the last a later want can be met with.
func (h *planner) wantRank(c plate.CellKey) func(FoodFacts) (miss, later float64) {
	if len(h.s.foodRules) == 0 {
		return func(FoodFacts) (float64, float64) { return 0, 0 }
	}
	here := h.openWants(c)
	ahead, scarce := map[int64]bool{}, map[int64]bool{}
	limit, limited := h.s.cookLimit(c.Date)
	last := limited && len(h.occasions[dayOf(c.Date)]) >= limit-1 // c takes its day's last cooking time
	for _, r := range h.s.foodRules {
		if !r.Want {
			continue
		}
		var open []plate.CellKey
		for _, o := range h.open {
			if r.cells[idOf(o)] && !h.done[idOf(o)] && plate.Before(c, o, h.order) && r.meal(o) != r.meal(c) && !h.wantMet(r, o) {
				open = append(open, o)
			}
		}
		if len(open) == 0 {
			continue
		}
		if fresh := h.freshFor(r, open[0]); len(fresh) <= len(open) {
			for _, f := range fresh {
				scarce[f.ID] = true
			}
		}
		for _, o := range open {
			if (h.s.cooksOn(o.Date) && (!last || dayOf(o.Date) != dayOf(c.Date))) || slices.ContainsFunc(h.supplies, func(sup *supply) bool {
				return r.foods[sup.food] && h.s.feedsUntil(h.s.Foods[sup.food], sup.cook.CookCell(), o)
			}) {
				continue
			}
			for id := range r.foods {
				ahead[id] = ahead[id] || (h.s.feedsUntil(h.s.Foods[id], c, o) && !h.s.refusesAt(h.s.Foods[id], o))
			}
		}
	}
	return func(f FoodFacts) (float64, float64) {
		later := b2f(scarce[f.ID])
		if ahead[f.ID] {
			later = -1
		}
		return float64(missed(here, f)), later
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
	daily, once           string
	date                  string
	why                   map[unmetWhy]string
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
		eaters: "%s at the table (%s)", to: "%s to %s", daily: "every day", once: "once this week",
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
		eaters: "%s am Tisch (%s)", to: "%s bis %s", daily: "jeden Tag", once: "einmal diese Woche",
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

// foodRuleNotes name, for the plan s, the wants of the target's days no meal
// meets, with the reason, the meals no dish was left for and the meals the run
// did not plan that break a rule.
func foodRuleNotes(s State, t Target, lang string) []string {
	if len(s.foodRules) == 0 {
		return nil
	}
	w, x := wishRuleWords[lang], newIndex(s, t)
	days := map[int]bool{}
	for _, c := range t.Cells {
		days[dayOf(c.Date)] = true
	}
	type group struct {
		text string
		why  unmetWhy
	}
	var order []group
	meals := map[group][]string{}
	for _, m := range s.wants() {
		if m.met || !slices.ContainsFunc(m.cells, func(c plate.CellKey) bool { return days[dayOf(c.Date)] }) {
			continue
		}
		g := group{w.text(m.rule.FoodRule), x.whyUnmet(m)}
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
			unmet = append(unmet, fmt.Sprintf("%s (%s)", g.text, w.why[g.why]))
			continue
		}
		if n := len(at) - maxWishParts; n > 0 {
			at = append(at[:maxWishParts:maxWishParts], fmt.Sprintf(w.more, n))
		}
		unmet = append(unmet, fmt.Sprintf(w.part, g.text, strings.Join(at, ", "), w.why[g.why]))
	}
	if len(unmet) > 0 {
		out = append(out, fmt.Sprintf(w.unmet, w.list(unmet)))
	}
	var empty, rules []string
	for _, c := range emptyMeals(s, t) {
		if !s.Profile.CookDays.Cooks(c.Date.Weekday()) || (!s.ruledAt(c) && capUsed(s, t, c.Date)) {
			continue // the lines of the cooking times name it
		}
		empty = append(empty, cellIn(s, c.Date, c.SlotID, lang))
		for _, r := range s.foodRules {
			if text := w.text(r.FoodRule); r.cells[idOf(c)] && !slices.Contains(rules, text) {
				rules = append(rules, text)
			}
		}
	}
	if len(empty) > 0 {
		out = append(out, strings.Replace(fmt.Sprintf(w.empty, w.list(empty), w.list(rules)), " ()", "", 1))
	}
	for _, p := range s.Plates {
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

// foodRulesAt are the rules a plate the run did not plan is under: a routine
// meal is no planned cell, but the user's rule means it too.
func (s State) foodRulesAt(p Plate, days map[int]bool) []planFoodRule {
	if !days[dayOf(p.Date)] {
		return nil
	}
	return slices.DeleteFunc(slices.Clone(s.foodRules), func(r planFoodRule) bool {
		onDay := func(d string) bool { return strings.EqualFold(d, p.Date.Weekday().String()[:3]) }
		return (len(r.Weekdays) > 0 && !slices.ContainsFunc(r.Weekdays, onDay)) || (r.Slot != "" && !s.slotIs(p.SlotID, r.Slot))
	})
}

// whyUnmet is why the want m has no meal: what no dish passes, unmetOther when
// one does not fit for this and another for that.
func (x *index) whyUnmet(m ruleMeal) unmetWhy {
	if !slices.ContainsFunc(m.cells, func(c plate.CellKey) bool {
		at := x.byCell[idOf(c)]
		return len(at) == 0 || x.s.Plates[at[0]].Proposed()
	}) {
		return unmetKept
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
		{unmetRule, func(f FoodFacts, c plate.CellKey) bool { return !x.s.barredAt(f, c) }},
	}
	last := []step{
		{unmetTime, func(f FoodFacts, c plate.CellKey) bool {
			return x.s.Profile.CookDays.Cooks(c.Date.Weekday()) && !x.s.tooSlow(f, c) && !x.s.slotBlocked(f, c, x.s.householdPlates(f))
		}},
		{unmetRecent, func(f FoodFacts, c plate.CellKey) bool {
			return x.s.Settings.VarietyWeeks <= 0 || x.lastSeen(f.ID, c.Date).Before(since)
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
		if left = slices.DeleteFunc(left, func(o option) bool { return !st.ok(o.f, o.c) }); len(left) == 0 {
			return st.why
		}
	}
	for _, st := range last {
		if !slices.ContainsFunc(left, func(o option) bool { return st.ok(o.f, o.c) }) {
			return st.why
		}
	}
	return unmetOther
}

// in reports whether the text names the rule's food.
func (r FoodRule) in(text string) bool {
	return slices.ContainsFunc(diet.Words(text), func(w string) bool {
		if c := foodClass(w); c != "" {
			return c == r.Food
		}
		return slices.ContainsFunc(diet.Words(r.Food), func(f string) bool { return len(f) > 3 && diet.NamesFood(diet.Fold(w), f) })
	})
}
