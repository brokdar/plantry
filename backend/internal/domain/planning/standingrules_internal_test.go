package planning

import (
	"fmt"
	"maps"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/domain/availability"
	"github.com/jaltszeimer/plantry/backend/internal/domain/diet"
	"github.com/jaltszeimer/plantry/backend/internal/domain/food"
	"github.com/jaltszeimer/plantry/backend/internal/domain/foodrule"
	"github.com/jaltszeimer/plantry/backend/internal/domain/nutrition"
	"github.com/jaltszeimer/plantry/backend/internal/domain/plate"
	"github.com/jaltszeimer/plantry/backend/internal/domain/profile"
)

func never(food string, slotID int64, days ...string) foodrule.Rule {
	return foodrule.Rule{Weekdays: days, SlotID: slotID, Food: food}
}

func want(food string, slotID int64, days ...string) foodrule.Rule {
	return foodrule.Rule{Weekdays: days, SlotID: slotID, Want: true, Food: food}
}

// pwEats is s with a plate of the foods on each of the cells.
func pwEats(s State, foods []int64, cells ...plate.CellKey) State {
	one := 1.0
	for _, c := range cells {
		p := Plate{ID: int64(len(s.Plates) + 1), Date: c.Date, SlotID: c.SlotID, Eaters: 1}
		for _, id := range foods {
			p.Components = append(p.Components, Component{FoodID: id, Portions: &one})
		}
		s.Plates = append(s.Plates, p)
	}
	return s
}

func onlyCode(issues []Issue, code string) (out []Issue) {
	for _, is := range issues {
		if is.Code == code {
			out = append(out, is)
		}
	}
	return out
}

// Whatever part of a meal holds the food breaks the rule, also a routine meal's;
// another meal or day does not, nor does a want.
func TestRuleIssues(t *testing.T) {
	const pan, stew, snack = int64(4), int64(6), int64(60)
	in := pwInput(pwLibrary)
	in.State.Foods[snack] = FoodFacts{ID: snack, Name: "Dried chicken", Kind: "leaf", Ingredients: []string{"Chicken"}}
	fri, thu := pwCell(6, pwDinner), pwCell(5, pwDinner)
	rules := []foodrule.Rule{never("Chicken", 0, "fri"), never("meat", pwDinner, "fri"), want("fish", 0, "fri")}
	for name, c := range map[string]struct {
		foods []int64
		at    plate.CellKey
		n     int
	}{
		"the main, against two rules": {[]int64{pan}, fri, 2},
		"beside the main":             {[]int64{stew, snack}, fri, 1},
		"twice on the plate":          {[]int64{stew, snack, snack}, fri, 1},
		"at lunch, against one":       {[]int64{pan}, pwCell(6, pwLunch), 1},
		"the day before":              {[]int64{pan, snack}, thu, 0},
		"another dish":                {[]int64{stew}, fri, 0},
	} {
		t.Run(name, func(t *testing.T) {
			s := pwEats(in.State, c.foods, c.at).WithStandingRules(rules)
			got := onlyCode(Check(s, in.Target), CodeFoodRule)
			require.Len(t, got, c.n)
			keys := map[string]bool{}
			for _, is := range got {
				assert.Equal(t, SeverityViolation, is.Severity)
				keys[IssueKey(is)], keys[AcceptKey(is)] = true, true
			}
			assert.Len(t, keys, 2*c.n, "each its own issue")
		})
	}
	s := in.State
	for i, c := range s.Cells {
		if c.Key() == fri {
			s.Cells[i].Mode = availability.ModeRoutine
		}
	}
	got := onlyCode(Check(pwEats(s, []int64{pan}, fri).WithStandingRules(rules[1:2]), in.Target), CodeFoodRule)
	require.Len(t, got, 1, "a routine meal")
	assert.Equal(t, map[string]any{"food_id": pan, "name": "Chicken veg pan", "food_rule": "no meat (dinner, Fri)", "food_rule_de": "kein Fleisch (Abendessen, Fr)"}, got[0].Params)
}

// A want no meal has is one hint per rule and week, only once its meals are
// planned; the meals of the past ask for nothing.
func TestUnmetRuleIssues(t *testing.T) {
	const lasagne, stew = int64(7), int64(6)
	in := pwInput(pwLibrary)
	hints := func(s State, rules ...foodrule.Rule) (out []string) {
		for _, is := range onlyCode(BoardSoftIssues(s, Evaluate(s.WithStandingRules(rules), in.Target).Issues), CodeFoodRuleUnmet) {
			slot := int64(0)
			if is.SlotID != nil {
				slot = *is.SlotID
			}
			out = append(out, is.Params["food_rule"].(string)+"|"+is.Date+"|"+slotName(s, slot))
		}
		return out
	}
	full := pwEats(in.State, []int64{stew}, in.Target.Cells...)
	assert.Equal(t, []string{`"Lasagne" (once a week)||slot 0`}, hints(full, want("Lasagne", 0)))
	assert.Equal(t, []string{`"Lasagne" (Mon, Fri)|2026-12-21|slot 0`}, hints(full, want("Lasagne", 0, "mon", "fri")), "once for two days")
	assert.Equal(t, []string{"meat (dinner, Fri)|2026-12-25|dinner", `"Lasagne" (once a week)||slot 0`}, hints(full, want("meat", pwDinner, "fri"), want("Lasagne", 0)))
	assert.Empty(t, hints(full, want("vegetarian", 0), want("Lentil", 0)), "met")
	assert.Empty(t, hints(pwEats(in.State, []int64{stew}, in.Target.Cells[2:]...), want("Lasagne", 0, "sat")), "Saturday is not planned yet")
	assert.Empty(t, hints(full, never("meat", 0)))

	past := full
	past.Today = pwStart.AddDate(0, 0, 3)
	assert.Equal(t, []string{`"Lasagne" (Mon, Fri)|2026-12-25|slot 0`}, hints(past, want("Lasagne", 0, "mon", "fri")))

	routine := pwEats(in.State, []int64{stew}, in.Target.Cells...)
	routine.Cells = append([]Cell{}, routine.Cells...)
	for i := range routine.Cells {
		if routine.Cells[i].Key() == pwCell(6, pwDinner) {
			routine.Cells[i].Mode = availability.ModeRoutine
			routine.Plates = append([]Plate{}, routine.Plates...)
			routine.Plates[i].Components[0].FoodID = lasagne
		}
	}
	assert.Empty(t, hints(routine, want("Lasagne", 0, "fri")), "a routine dinner meets the day's want")
}

// A wish never lifts a standing rule: the rule holds and the lines about the wish
// name it. What a wish asks for beside it is planned as before.
func TestStandingRules_WinOverAWish(t *testing.T) {
	plan := func(rules []foodrule.Rule, wish ...FoodRule) (State, []string, []string) {
		in := pwInput(pwLibrary)
		in.State = in.State.WithStandingRules(rules).WithFoodRules(wish)
		prop, _ := pwPlan(t, in)
		s := Merge(in.State, in.Target, prop)
		assert.Empty(t, onlyCode(Check(s, in.Target), CodeFoodRule))
		return s, foodRuleNotes(s, in.Target, "en"), standingRuleNotes(s, in.Target, "en")
	}
	friLasagne := FoodRule{Weekdays: []string{"fri"}, Want: true, Food: "Lasagne"}

	_, wish, own := plan([]foodrule.Rule{never("meat", 0, "fri")}, friLasagne)
	assert.Equal(t, []string{`Your wish could not be met everywhere: "Lasagne": Fri (your rule: no meat (Fri)).`}, wish)
	assert.Empty(t, own)

	s, wish, own := plan([]foodrule.Rule{want("vegetarian", 0, "fri")}, FoodRule{Weekdays: []string{"fri"}, Slot: "dinner", Want: true, Food: "meat"})
	assert.Equal(t, []string{"Your wish could not be met everywhere: meat: Fri dinner (your rule: vegetarian (Fri))."}, wish)
	assert.Empty(t, own)
	assert.GreaterOrEqual(t, s.wantsMet()[0], 200, "both meals of the day are vegetarian")

	// The wish rules out what the household asks for: it only tightens.
	_, wish, own = plan([]foodrule.Rule{want("Lasagne", 0, "fri")}, FoodRule{Food: "meat"})
	assert.Empty(t, wish)
	assert.Equal(t, []string{`Your food rules could not be met everywhere: "Lasagne": Fri (your wish also rules it out).`}, own)

	s, wish, own = plan([]foodrule.Rule{never("Pancakes", 0)}, friLasagne)
	assert.Empty(t, append(wish, own...))
	assert.Equal(t, [2]int{1, 0}, s.wantsMet())
}

// No list, no change: the same state, so the same plan, prompt and check.
func TestStandingRules_NoneIsTheSameState(t *testing.T) {
	s := pwInput(pwLibrary).State
	assert.Equal(t, s, s.WithStandingRules(nil))
	assert.Equal(t, s, s.WithStandingRules([]foodrule.Rule{}).WithFoodRules(nil))
	with := RenderPlanSummary(s.WithStandingRules([]foodrule.Rule{never("fish", 0, "fri"), want("vegetarian", pwLunch)}), nil)
	assert.Contains(t, with, "\n- food rule of the user: no fish (Fri)\n- food rule of the user: wanted: vegetarian (lunch, every day)\n- food rules: "+FoodRuleLimit+".\n")
	assert.NotContains(t, RenderPlanSummary(s, nil), "food rule")
	prompt := RenderPrompt(ChooseInput{State: s.WithStandingRules([]foodrule.Rule{never("fish", 0, "fri")})})
	assert.Contains(t, prompt, "no fish (Fri)")
}

// A batch cooked for the next week's first days keeps to the rules of those days.
func TestCarries_KeepsToTheRulesOfTheNextWeek(t *testing.T) {
	const pan = int64(4)
	s := pwInput(pwLibrary).State
	next := plate.CellKey{Date: pwStart.AddDate(0, 0, 7), SlotID: pwLunch}
	s.Ahead = []plate.CellKey{next}
	cook := plate.CookSession{FoodID: pan, CookDate: pwCell(6, pwDinner).Date, CookSlotID: pwDinner}
	_, ok := carries(s, pan, cook, next)
	assert.True(t, ok)
	_, ok = carries(s.WithStandingRules([]foodrule.Rule{never("meat", 0, "sat")}), pan, cook, next)
	assert.False(t, ok)
	_, ok = carries(s.WithFoodRules([]FoodRule{{Weekdays: []string{"sat"}, Food: "meat"}}), pan, cook, next)
	assert.True(t, ok, "a wish is about its own week")
}

// pwDish is a lunch or dinner dish of 600 kcal.
func pwDish(id int64, name string, class diet.Class, g FoodGroups) FoodFacts {
	return FoodFacts{
		ID: id, Name: name, Kind: food.KindComposed, Role: food.RoleMain, DietClass: class, Groups: g,
		Macros:            nutrition.Macros{Kcal: 600, Protein: 35, Fat: 15, Carbs: 70, Fiber: 6},
		NutritionComplete: true, ReferencePortions: 4, Minutes: 30,
	}
}

// pwWide is the week over a library that keeps its dishes apart for the variety
// weeks: 28 vegan pans beside the usual ones, one goulash and one fish dish.
func pwWide(rules ...foodrule.Rule) ChooseInput {
	in := pwInput(pwLibrary)
	for i := range int64(28) {
		in.State.Foods[200+i] = pwDish(200+i, fmt.Sprintf("Pan %d", i), "vegan", FoodGroups{})
	}
	in.State.Foods[pwGoulash] = pwDish(pwGoulash, "Beef goulash", "omnivore", FoodGroups{MeatG: 150})
	in.State.Foods[pwCod] = pwDish(pwCod, "Baked cod", "pescetarian", FoodGroups{FishG: 150})
	in.State = in.State.WithStandingRules(rules)
	return in
}

const pwGoulash, pwCod = int64(70), int64(71)

// pwLastWeek is s with the dishes eaten a week before the window.
func pwLastWeek(s State, ids ...int64) State {
	s.Foods = maps.Clone(s.Foods)
	d := s.Window.Start.AddDate(0, 0, -7)
	for _, id := range ids {
		f := s.Foods[id]
		f.LastEaten = &d
		s.Foods[id] = f
	}
	return s
}

// A plate that breaks a rule already: another dish that breaks the same rule is
// no clean choice for it.
func TestAlternatives_OnAPlateInBreach(t *testing.T) {
	in := pwWide()
	s := pwEats(in.State, []int64{pwGoulash}, pwCell(2, pwDinner)).WithStandingRules([]foodrule.Rule{never("meat", 0)})
	res, err := Alternatives(s, in.Target, AltRequest{PlateID: 1, What: AltMain, Limit: 10, Blocked: true})
	require.NoError(t, err)
	require.NotEmpty(t, res.Alternatives)
	for _, a := range res.Alternatives {
		assert.NotEqual(t, diet.Omnivore, s.Foods[a.FoodID].DietClass, "%s is offered", a.Name)
	}
	require.NotEmpty(t, res.Blocked)
	assert.Len(t, onlyCode(res.Blocked[0].Breaks, CodeFoodRule), 1)
}

// A dish wanted every week comes every week, five in a row, though the variety
// weeks are three and one recipe matches; the check has nothing against it.
func TestStandingRules_AWantIsMetEveryWeek(t *testing.T) {
	in := pwWide()
	foods := in.State.Foods
	rules := []foodrule.Rule{want("Goulash", 0), want("fish", pwDinner, "fri")}
	for week := range 5 {
		in = pwWide()
		in.State.Foods = foods
		shiftDays(&in, 7*week)
		in.State = in.State.WithStandingRules(rules)
		prop, ev := pwPlan(t, in)
		s := Merge(in.State, in.Target, prop)
		assert.Equal(t, [2]int{100, 100}, s.wantsMet(), "week %d", week+1)
		for _, is := range onlyRule(ev.Issues, "H8") {
			assert.Equal(t, pwOats, is.Params["food_id"], "week %d", week+1)
		}
		foods = maps.Clone(foods)
		for _, p := range prop.Plates {
			for _, c := range p.Components {
				f, d := foods[c.FoodID], p.Date
				f.LastEaten = &d
				foods[c.FoodID] = f
			}
		}
	}
}

// shiftDays moves the week by n days.
func shiftDays(in *ChooseInput, n int) {
	in.State.Window.Start, in.State.Window.End = in.State.Window.Start.AddDate(0, 0, n), in.State.Window.End.AddDate(0, 0, n)
	in.State.Today = in.State.Today.AddDate(0, 0, n)
	for i := range in.State.Cells {
		in.State.Cells[i].Date = in.State.Cells[i].Date.AddDate(0, 0, n)
	}
	for i := range in.Target.Cells {
		in.Target.Cells[i].Date = in.Target.Cells[i].Date.AddDate(0, 0, n)
	}
}

func onlyRule(issues []Issue, rule string) (out []Issue) {
	for _, is := range issues {
		if is.Rule == rule {
			out = append(out, is)
		}
	}
	return out
}

// A fresh dish that matches goes first; only without one a dish comes again, and
// a class (fish) then gives no reason to repeat one while another is fresh.
func TestStandingRules_WantsAndVariety(t *testing.T) {
	const stew = int64(72)
	fri := pwCell(6, pwDinner)
	repeats := func(s State, id int64, rules ...foodrule.Rule) int {
		return len(onlyRule(Check(pwEats(s, []int64{id}, fri).WithStandingRules(rules), WindowTarget(s)), "H8"))
	}
	s := pwLastWeek(pwWide().State, pwGoulash, pwCod)
	assert.Equal(t, 1, repeats(s, pwGoulash))
	assert.Equal(t, 1, repeats(s, pwGoulash, want("Goulash", 0, "mon")), "wanted another day")
	assert.Equal(t, 0, repeats(s, pwGoulash, want("Goulash", 0, "fri")))
	assert.Equal(t, 0, repeats(s, pwGoulash, want("Goulash", 0)))
	assert.Equal(t, 0, repeats(s, pwCod, want("fish", 0, "fri")), "no other fish dish")
	assert.Equal(t, 1, repeats(pwEats(s, []int64{pwGoulash}, pwCell(0, pwLunch)), pwGoulash, want("Goulash", 0)), "once a week is met")

	s.Foods[stew] = pwDish(stew, "Fish stew", "pescetarian", FoodGroups{FishG: 150})
	assert.Equal(t, 1, repeats(s, pwCod, want("fish", 0, "fri")), "another fish dish is fresh")
	s.Foods[73] = pwDish(73, "Mushroom goulash", "vegan", FoodGroups{})
	in := pwWide()
	in.State = s.WithStandingRules([]foodrule.Rule{want("fish", pwDinner, "fri"), want("Goulash", pwDinner, "mon")})
	prop, _ := pwPlan(t, in)
	assert.Contains(t, pwFoodsAt(prop, fri), stew)
	assert.Contains(t, pwFoodsAt(prop, pwCell(2, pwDinner)), int64(73))
}

// A limit of meat days leaves the day its meat dish is wanted on.
func TestStandingRules_AWantKeepsItsMeatDay(t *testing.T) {
	limit := 3
	for _, food := range []string{"meat", "Goulash"} {
		for _, batch := range []bool{true, false} {
			in := pwWide(want(food, 0, "fri"))
			in.State.Profile.MeatDaysPerWeekMax, in.State.Settings.BatchCooking = &limit, batch
			for id := int64(200); id < 212; id++ { // what the household likes best
				f := pwDish(id, in.State.Foods[id].Name, "omnivore", FoodGroups{MeatG: 60})
				f.Taste = 5
				in.State.Foods[id] = f
			}
			prop, ev := pwPlan(t, in)
			assert.Equal(t, [2]int{100, 0}, Merge(in.State, in.Target, prop).wantsMet(), "%s, batch %t", food, batch)
			assert.Empty(t, onlyCode(ev.Issues, CodeMeatDaysExceeded))
		}
	}
}

// A rule is named for an empty meal only when it left it without a dish: not one
// no recipe was free for, nor one a rule takes a single dish of many from.
func TestStandingRuleNotes_EmptyMeals(t *testing.T) {
	note := func(prep func(*State), rules ...foodrule.Rule) []string {
		in := pwInput(pwLibrary)
		prep(&in.State)
		in.Target.Cells = []plate.CellKey{pwCell(6, pwDinner)}
		return standingRuleNotes(in.State.WithStandingRules(rules), in.Target, "en")
	}
	any := func(*State) {}
	assert.Equal(t, []string{`Left empty: Fri dinner. No dish is left there that keeps to your food rules (no meat; no "Lentil").`},
		note(func(s *State) {
			for id := range s.Foods {
				if id != 4 && id != 6 {
					delete(s.Foods, id)
				}
			}
		}, never("meat", 0), never("Lentil", 0), never("fish", 0)))
	assert.Empty(t, note(any, never("Lentil", 0)), "every other dish is free")
	assert.Empty(t, note(func(s *State) { s.Foods = map[int64]FoodFacts{} }, never("meat", 0)), "no dish at all")
	cooked := func(food int64) func(*State) {
		return func(s *State) { // lunch took the day's cooking time
			s.Sessions = []Session{{CookSession: plate.CookSession{ID: 1, FoodID: food, CookDate: pwCell(6, pwLunch).Date, CookSlotID: pwLunch, Portions: 4}}}
		}
	}
	assert.Empty(t, note(cooked(6), never("meat", 0)), "no cooking time is left")
	assert.Len(t, note(cooked(4), never("meat", 0)), 1, "the rule keeps the day's batch off it")
}

// A run of one day says nothing of a rule for the week while other days of it
// are still to be planned.
func TestStandingRuleNotes_ADayOfAnOpenWeek(t *testing.T) {
	in := pwInput(pwLibrary)
	in.Target.Cells = []plate.CellKey{pwCell(0, pwLunch), pwCell(0, pwDinner)}
	s := pwEats(in.State, []int64{6}, in.Target.Cells...).WithStandingRules([]foodrule.Rule{want("Lasagne", 0), want("Risotto", 0, "sat")})
	got := standingRuleNotes(s, in.Target, "en")
	require.Len(t, got, 1)
	assert.Contains(t, got[0], "Risotto")
	assert.NotContains(t, got[0], "Lasagne")
}

// No hint asks for the week's fish once the rules leave fish no lunch or dinner,
// however they say it.
func TestNeverFish(t *testing.T) {
	s := pwInput(pwLibrary).State
	for name, c := range map[string]struct {
		rules []foodrule.Rule
		want  bool
	}{
		"every meal":        {[]foodrule.Rule{never("fish", 0)}, true},
		"all seven days":    {[]foodrule.Rule{never("fish", 0, pwDays...)}, true},
		"lunch and dinner":  {[]foodrule.Rule{never("fish", pwLunch), never("fish", pwDinner)}, true},
		"vegetarian always": {[]foodrule.Rule{want("vegetarian", 0)}, true},
		"six days":          {[]foodrule.Rule{never("fish", 0, pwDays[1:]...)}, false},
		"dinners":           {[]foodrule.Rule{never("fish", pwDinner), never("meat", pwLunch)}, false},
		"none":              {nil, false},
	} {
		assert.Equal(t, c.want, s.WithStandingRules(c.rules).neverFish(), name)
	}
}

// pwScarce is the week over a library of ten meat dishes, two others and nothing
// for breakfast, one cooking time a day: a breakfast cooks the day's dish.
func pwScarce(rules ...foodrule.Rule) ChooseInput {
	in := pwInput(nil)
	for i := range int64(10) {
		in.State.Foods[100+i] = pwDish(100+i, fmt.Sprintf("Chicken pan %d", i), "omnivore", FoodGroups{MeatG: 100})
	}
	in.State.Foods[1] = pwDish(1, "Spaetzle", "vegetarian", FoodGroups{})
	in.State.Foods[2] = pwDish(2, "Lasagne", "vegetarian", FoodGroups{})
	in.State = in.State.WithStandingRules(rules)
	return in
}

// pwLikes is in with the dishes at the top of the household's taste.
func pwLikes(in ChooseInput, ids ...int64) ChooseInput {
	for _, id := range ids {
		f := in.State.Foods[id]
		f.Taste = 5
		in.State.Foods[id] = f
	}
	return in
}

// The day's one cooking time goes to a dish its later meals may eat, and to the one
// the day wants, also when the breakfast takes it.
func TestStandingRules_TheDaysOnlyCook(t *testing.T) {
	sat := []plate.CellKey{pwCell(0, pwBreakfast), pwCell(0, pwLunch), pwCell(0, pwDinner)}
	in := pwLikes(pwScarce(never("Chicken", pwDinner)), 100)
	in.Target.Cells = sat
	prop, _ := pwPlan(t, in)
	assert.NotEmpty(t, pwFoodsAt(prop, sat[2]), "the dinner is not left without a dish")

	in.State = pwLastWeek(in.State, 1, 2)
	prop, _ = pwPlan(t, in)
	assert.NotEmpty(t, pwFoodsAt(prop, sat[2]), "nor when only the others were eaten lately")

	in = pwLikes(pwScarce(want("Lasagne", 0, "sat")), 100)
	prop, _ = pwPlan(t, in)
	s := Merge(in.State, in.Target, prop)
	assert.Equal(t, [2]int{100, 0}, s.wantsMet())
	assert.Contains(t, pwFoodsAt(prop, sat[2]), int64(2))
}

// A dish wanted once a week goes to another day than the one whose own want it
// breaks, however much the household likes it and whichever meal takes the day's
// one cooking time.
func TestStandingRules_AWeeklyDishLeavesADayItsWant(t *testing.T) {
	const pan = "Chicken pan 0"
	veg := func(slot int64) foodrule.Rule { return want("vegetarian", slot, "sat") }
	for name, c := range map[string]struct {
		in    ChooseInput
		rules []foodrule.Rule
		from  int // the first meal of the day that is planned
	}{
		"the breakfast cooks":            {pwLikes(pwScarce(), 100), []foodrule.Rule{want(pan, pwDinner), veg(0)}, 0},
		"either order":                   {pwLikes(pwScarce(), 100), []foodrule.Rule{veg(0), want(pan, pwDinner)}, 0},
		"the breakfast cooks, any meal":  {pwLikes(pwScarce(), 100), []foodrule.Rule{want(pan, 0), veg(pwDinner)}, 0},
		"the dinner cooks":               {pwLikes(pwScarce(), 100), []foodrule.Rule{want(pan, 0), veg(pwDinner)}, 2},
		"the lunch cooks for the dinner": {pwWide(), []foodrule.Rule{want("Goulash", 0), veg(pwDinner)}, 1},
		"the same, a dish they like":     {pwLikes(pwWide(), pwGoulash), []foodrule.Rule{want("Goulash", 0), veg(pwDinner)}, 0},
	} {
		t.Run(name, func(t *testing.T) {
			c.in.Target.Cells = c.in.Target.Cells[c.from:]
			c.in.State = c.in.State.WithStandingRules(c.rules)
			assertWantsMet(t, c.in)
		})
	}
}

func assertWantsMet(t *testing.T, in ChooseInput) {
	t.Helper()
	prop, _ := pwPlan(t, in)
	for _, m := range Merge(in.State, in.Target, prop).wants() {
		assert.True(t, m.met, "%s at %v", m.rule.Food, m.cells[0])
	}
}

// What a meal or day asks for goes before a dish of the week, whoever says it; a
// standing want goes before a wish's inside each.
func TestStandingRules_AWishForADayGoesBeforeADishOfTheWeek(t *testing.T) {
	in := pwLikes(pwWide(want("Goulash", 0)), pwGoulash)
	in.State = in.State.WithFoodRules([]FoodRule{{Weekdays: []string{"sat"}, Want: true, Food: "vegetarian"}})
	assertWantsMet(t, in)

	goulash, cod := in.State.Foods[pwGoulash], in.State.Foods[pwCod]
	rule := func(food int64, standing bool, days ...string) planFoodRule {
		return planFoodRule{FoodRule: FoodRule{Want: true, Food: "x", Standing: standing, Weekdays: days}, foods: map[int64]bool{food: true}}
	}
	day, week := missed([]planFoodRule{rule(pwGoulash, true), rule(pwCod, false, "sat")}, goulash)
	assert.Equal(t, []int{1, 0}, []int{day, week})
	day, week = missed([]planFoodRule{rule(pwGoulash, true, "sat"), rule(pwGoulash, false)}, cod)
	assert.Equal(t, []int{100, 1}, []int{day, week})
}

// A dish wanted once a week and for a day is cooked for the day, which meets both.
func TestStandingRules_AWeeklyDishWaitsForItsDay(t *testing.T) {
	assertWantsMet(t, pwWide(want("Goulash", 0), want("Goulash", 0, "fri")))
	in := pwWide(want("Goulash", 0))
	in.State = in.State.WithFoodRules([]FoodRule{{Weekdays: []string{"fri"}, Want: true, Food: "Goulash"}})
	assertWantsMet(t, in)
}

// It waits only for a day that can cook the dish: else it is cooked while it can be.
func TestStandingRules_AWeeklyDishWaitsForNoDayThatCannotCookIt(t *testing.T) {
	cooksOn := func(in ChooseInput, days ...int) ChooseInput {
		in.State.Profile.CookDays = profile.CookDaysOf(days)
		return in
	}
	keep := map[int64]int{}
	for id := range pwWide().State.Foods {
		keep[id] = 1
	}
	for name, c := range map[string]struct {
		in   ChooseInput
		also []foodrule.Rule
	}{
		"a kept meal took the cooking time": {pwEaten(pwWide(), 1, pwCell(6, pwLunch), []int{6}, nil), nil},
		"cooking on the weekend only":       {cooksOn(pwWide(), 5, 6), nil},
		"no cooking the day before either":  {pwKeep(cooksOn(pwWide(), 0, 1, 2, 5, 6), keep), nil},
		"the day wants a vegetarian dish":   {pwWide(), []foodrule.Rule{want("vegetarian", 0, "fri")}},
		"the day wants fish":                {pwWide(), []foodrule.Rule{want("fish", 0, "fri")}},
		"the day's lunch wants fish":        {pwWide(), []foodrule.Rule{want("fish", pwLunch, "fri")}},
		"the day's lunch never holds meat":  {pwWide(), []foodrule.Rule{never("meat", pwLunch, "fri")}},
	} {
		t.Run(name, func(t *testing.T) {
			c.in.State = c.in.State.WithStandingRules(append(c.also, want("Goulash", 0), want("Goulash", 0, "fri")))
			prop, _ := pwPlan(t, c.in)
			assert.Equal(t, 100, Merge(c.in.State, c.in.Target, prop).wantsMet()[1], "goulash once a week")
		})
	}
}

// The day's last cooking time goes to a dish that keeps what the later meals ask for:
// taking the preference from the dish of the week alone lost both wants.
func TestStandingRules_AWeeklyDishAgainstEveryDinner(t *testing.T) {
	for food, from := range map[string]int{"Goulash": 0, "meat": 2} {
		in := pwWide(want(food, 0), want("vegetarian", pwDinner))
		in.Target.Cells = in.Target.Cells[from:]
		prop, _ := pwPlan(t, in)
		met := Merge(in.State, in.Target, prop).wantsMet()
		assert.GreaterOrEqual(t, met[0]+met[1], 700, "%s: at most one of the eight wants is missed", food)
	}
}

// No later pass gives up what a wish asks of a day for the household's dish of the week.
func TestStandingRules_ALaterPassKeepsAWishForADay(t *testing.T) {
	in := pwWide(want("fish", pwDinner))
	in.State = in.State.WithFoodRules([]FoodRule{{Slot: "dinner", Want: true, Food: "vegan"}})
	prop, _ := pwPlan(t, in)
	assert.Equal(t, 7, Merge(in.State, in.Target, prop).wantsMet()[0], "every dinner is vegan")
}

// The last dishes that keep to a day's rule are left for that day, however much the
// household likes them.
func TestStandingRules_KeepsTheDishesOfARuledDay(t *testing.T) {
	in := pwLikes(pwScarce(never("meat", 0, "fri")), 1, 2)
	prop, ev := pwPlan(t, in)
	for _, slot := range []int64{pwLunch, pwDinner} {
		assert.NotEmpty(t, pwFoodsAt(prop, pwCell(6, slot)))
	}
	assert.Empty(t, onlyRule(ev.Issues, "H8"))
	assert.Empty(t, onlyCode(ev.Issues, CodeMissingPlate))
}

// A dish comes again where the rules leave a meal no fresh one: a warning, and no
// meal stays empty for it. While they leave one it is a repeat like any other.
func TestStandingRules_ComesAgainOnARuledDay(t *testing.T) {
	in := pwWide()
	fri, friday := pwCell(6, pwDinner), []foodrule.Rule{never("Pan", 0, "fri"), never("meat", 0, "fri")}
	for id, f := range in.State.Foods {
		if id < 200 && id != pwCod && f.isDish() && f.Role != food.RoleStandalone {
			delete(in.State.Foods, id) // the pans, the cod and the oats are left
		}
	}
	s := pwLastWeek(in.State, pwCod)
	h8 := func(s State, rules ...foodrule.Rule) []Issue {
		return onlyRule(Check(pwEats(s, []int64{pwCod}, fri).WithStandingRules(rules), WindowTarget(s)), "H8")
	}
	code := func(issues []Issue) string { require.Len(t, issues, 1); return issues[0].Code }
	assert.Equal(t, CodeVarietyRepeat, code(h8(s)))
	assert.Equal(t, CodeVarietyRepeat, code(h8(s, never("Pan", 0, "thu"))), "another day")
	assert.Equal(t, CodeVarietyRelaxed, code(h8(s, friday...)))

	in.State = s.WithStandingRules(friday)
	prop, ev := pwPlan(t, in)
	assert.Contains(t, pwFoodsAt(prop, fri), pwCod)
	for _, is := range onlyRule(ev.Issues, "H8") {
		assert.Equal(t, CodeVarietyRelaxed, is.Code)
	}

	s.Foods[80] = pwDish(80, "Risotto", "vegetarian", FoodGroups{})
	assert.Equal(t, CodeVarietyRepeat, code(h8(s, friday...)), "the risotto is fresh")
}
