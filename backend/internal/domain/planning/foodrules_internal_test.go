package planning

import (
	"fmt"
	"math/rand"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/domain/diet"
	"github.com/jaltszeimer/plantry/backend/internal/domain/food"
	"github.com/jaltszeimer/plantry/backend/internal/domain/plate"
	"github.com/jaltszeimer/plantry/backend/internal/testhelper"
)

// The pw window starts on a Saturday: day 0 is sat, day 6 fri.
var pwDays = []string{"sat", "sun", "mon", "tue", "wed", "thu", "fri"}

func pwRuled(in ChooseInput, rules ...FoodRule) ChooseInput {
	in.State = in.State.WithFoodRules(rules)
	return in
}

// pwFoodsAt are the foods the plan has at the meal c.
func pwFoodsAt(prop Proposal, c plate.CellKey) (out []int64) {
	for _, p := range prop.Plates {
		if p.Date.Equal(c.Date) && p.SlotID == c.SlotID {
			for _, comp := range p.Components {
				out = append(out, comp.FoodID)
			}
		}
	}
	return out
}

// barredAt over a small library: what a food holds decides, its day and its slot.
func TestBarredAt(t *testing.T) {
	s := pwInput(pwLibrary).State
	add := func(id int64, name string, role food.Role, class diet.Class, g FoodGroups, ingredients ...string) FoodFacts {
		f := FoodFacts{ID: id, Name: name, Kind: food.KindComposed, Role: role, DietClass: class, Groups: g, Ingredients: ingredients}
		s.Foods[id] = f
		return f
	}
	steak := add(50, "Steak", food.RoleMain, diet.Omnivore, FoodGroups{MeatG: 200})
	bacon := add(51, "Beans with bacon", food.RoleMain, diet.Omnivore, FoodGroups{MeatG: 5})
	cod := add(52, "Baked cod", food.RoleMain, diet.Pescetarian, FoodGroups{FishG: 150}, "Cod fillet", "Tomaten")
	soup := add(53, "Tomatensuppe", food.RoleMain, diet.Vegan, FoodGroups{})
	slaw := add(54, "Coleslaw", food.RoleSideVeg, diet.Vegetarian, FoodGroups{})
	ham := add(55, "Ham salad", food.RoleSideVeg, diet.Omnivore, FoodGroups{MeatG: 40})
	odd := add(56, "Mystery pan", food.RoleMain, "unknown", FoodGroups{})
	friLunch, friDinner, monDinner := pwCell(6, pwLunch), pwCell(6, pwDinner), pwCell(2, pwDinner)
	fri := []string{"fri"}
	for _, c := range []struct {
		name string
		rule FoodRule
		f    FoodFacts
		at   plate.CellKey
		want bool
	}{
		{"meat on the day", FoodRule{Weekdays: fri, Food: "meat"}, steak, friDinner, true},
		{"a trace of meat too", FoodRule{Weekdays: fri, Food: "meat"}, bacon, friDinner, true},
		{"another day", FoodRule{Weekdays: fri, Food: "meat"}, steak, monDinner, false},
		{"fish is no meat", FoodRule{Weekdays: fri, Food: "meat"}, cod, friDinner, false},
		{"the slot", FoodRule{Weekdays: fri, Slot: "lunch", Food: "meat"}, steak, friLunch, true},
		{"another slot", FoodRule{Weekdays: fri, Slot: "lunch", Food: "meat"}, steak, friDinner, false},
		{"every day", FoodRule{Food: "fish"}, cod, monDinner, true},
		{"a side", FoodRule{Food: "meat"}, ham, monDinner, true},
		{"a word of the name, German compound", FoodRule{Food: "Tomaten"}, soup, monDinner, true},
		{"an ingredient", FoodRule{Food: "Tomaten"}, cod, monDinner, true},
		{"neither", FoodRule{Food: "Tomaten"}, steak, monDinner, false},
		{"a vegan want bars a vegetarian side", FoodRule{Want: true, Food: "vegan"}, slaw, monDinner, true},
		{"a vegetarian want does not", FoodRule{Want: true, Food: "vegetarian"}, slaw, monDinner, false},
		{"a want bars no main", FoodRule{Want: true, Food: "vegetarian"}, steak, monDinner, false},
		{"a fish want bars nothing", FoodRule{Want: true, Food: "fish"}, ham, monDinner, false},
		{"an unknown dish is not guessed", FoodRule{Food: "meat"}, odd, monDinner, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			assert.Equal(t, c.want, s.WithFoodRules([]FoodRule{c.rule}).barredAt(c.f, c.at))
		})
	}
}

// A rule counts where a meal is eaten: the batch of Thursday's lunch feeds
// Thursday's dinner, no longer Friday's lunch.
func TestFoodRules_ALeftoverIsKeptOffTheDay(t *testing.T) {
	const pan = int64(4)
	one := 1.0
	in := pwInput(pwWithout(5, 7, 11))
	s := &in.State
	s.Settings.MaxDishMealsPerDay = 3
	cook := pwCell(5, pwLunch)
	s.Sessions = []Session{{CookSession: plate.CookSession{ID: 1, FoodID: pan, CookDate: cook.Date, CookSlotID: cook.SlotID, Portions: 6}, Confirmed: true}}
	s.Plates = []Plate{{ID: 1, Date: cook.Date, SlotID: cook.SlotID, Eaters: 1, Confirmed: true, Components: []Component{{ID: 1, FoodID: pan, Portions: &one, SessionID: 1}}}}
	in.Target.Cells = []plate.CellKey{pwCell(5, pwDinner), pwCell(6, pwBreakfast), pwCell(6, pwLunch), pwCell(6, pwDinner)}

	free, _ := pwPlan(t, in)
	require.Contains(t, append(pwFoodsAt(free, pwCell(6, pwLunch)), pwFoodsAt(free, pwCell(6, pwDinner))...), pan, "without the wish Friday eats the leftover")

	got, _ := pwPlan(t, pwRuled(in, FoodRule{Weekdays: []string{"fri"}, Food: "meat"}))
	assert.Contains(t, pwFoodsAt(got, pwCell(5, pwDinner)), pan, "the leftover goes elsewhere")
	for _, sl := range []int64{pwLunch, pwDinner} {
		ids := pwFoodsAt(got, pwCell(6, sl))
		assert.NotEmpty(t, ids, "Friday is not empty")
		assert.NotContains(t, ids, pan)
	}
}

// Few cooking days: the batch for the barred day is another one.
func TestFoodRules_WithFewCookingDays(t *testing.T) {
	free, _, _ := pwFewPlan(t, pwFew(2, 6))
	in := pwRuled(pwFew(2, 6), FoodRule{Weekdays: []string{"fri"}, Food: "meat"}, FoodRule{Weekdays: []string{"tue"}, Slot: "dinner", Want: true, Food: "vegetarian"})
	prop, merged, _ := pwFewPlan(t, in)
	assert.Empty(t, newIndex(merged, in.Target).ruleBreaks())
	assert.Zero(t, pwOffDayCooks(in, prop))
	for i := range 7 {
		for _, sl := range []int64{pwLunch, pwDinner} {
			assert.Equal(t, len(pwFoodsAt(free, pwCell(i, sl))) > 0, len(pwFoodsAt(prop, pwCell(i, sl))) > 0, "the rules empty no meal: %s %d", pwDays[i], sl)
		}
	}
	assert.Equal(t, 1, merged.wantsMet())
}

// A meat day over the limit stays the last resort of the meals no rule touches;
// the one a rule touches stays empty.
func TestFoodRules_OnlyTheMealsOfARuleStayEmpty(t *testing.T) {
	i := slices.IndexFunc(pwVariants(), func(v pwVariant) bool { return v.name == "3 days a week, 1 a day, cold dishes" })
	plan := func(rules ...FoodRule) Proposal {
		in, limit := pwVariants()[i].input(), 4
		for _, id := range []int64{1, 2, 3, 6, 8, 9} { // most dishes hold meat
			delete(in.State.Foods, id)
		}
		in.State.Profile.MeatDaysPerWeekMax = &limit
		prop, err := Heuristic{}.Choose(t.Context(), pwRuled(in, rules...))
		require.NoError(t, err)
		return prop
	}
	free := plan()
	require.Contains(t, free.Notes, "Freitag ist ein Fleischtag über dem Wochenlimit")
	assert.Equal(t, free, plan(FoodRule{Weekdays: []string{"mon"}, Food: "fish"}), "a rule for Monday leaves Friday alone")
	assert.NotContains(t, plan(FoodRule{Weekdays: []string{"fri"}, Food: "fish"}).Notes, "Freitag ist ein Fleischtag")
}

// Random rules over the planner's fixtures: no meal of the plan breaks a never.
func TestFoodRules_NoMealEverBreaksANever(t *testing.T) {
	testhelper.Slow(t, "plans 32 households under 6 sets of rules each")
	r := rand.New(rand.NewSource(1))
	foods := []string{"meat", "vegetarian", "vegan", "lentil", "chicken", "pasta", "salad"}
	broken := 0
	for _, v := range pwVariants() {
		for n := range 6 {
			var rules []FoodRule
			for range 1 + r.Intn(3) {
				rule := FoodRule{Want: r.Intn(3) == 0, Slot: []string{"", "lunch", "dinner"}[r.Intn(3)], Food: foods[r.Intn(len(foods))]}
				if rule.class() != "" {
					rule.Want = true
				}
				for range r.Intn(4) {
					rule.Weekdays = append(rule.Weekdays, pwDays[r.Intn(7)])
				}
				rules = append(rules, rule)
			}
			in := v.input()
			free, _ := pwPlan(t, in)
			in = pwRuled(in, rules...)
			broken += len(newIndex(Merge(in.State, in.Target, free), in.Target).ruleBreaks())
			prop, _ := pwPlan(t, in)
			breaks := newIndex(Merge(in.State, in.Target, prop), in.Target).ruleBreaks()
			assert.Empty(t, breaks, fmt.Sprintf("%s, %d: %+v", v.name, n, rules))
		}
	}
	assert.Greater(t, broken, 100, "the plans without the rules break them")
}

// The reason of a want without a meal is the first thing no dish of it passes.
func TestWhyUnmet(t *testing.T) {
	const lasagne = int64(7)
	one := 1.0
	want := FoodRule{Weekdays: []string{"mon"}, Slot: "dinner", Want: true, Food: "Lasagne"}
	for _, c := range []struct {
		name string
		rule FoodRule
		prep func(*State)
		why  string
	}{
		{"no recipe", FoodRule{Slot: "dinner", Want: true, Food: "Sushi"}, func(*State) {}, `"Sushi": Sat dinner, Sun dinner, Mon dinner, Tue dinner, and 3 more (no such recipe in your library)`},
		{"never item", want, func(s *State) { f := s.Foods[lasagne]; f.Never = true; s.Foods[lasagne] = f }, `"Lasagne": Mon dinner (your diet, allergies or never items)`},
		{"no cooking day", want, func(s *State) { s.Profile.CookDays = pwSunWed }, `"Lasagne": Mon dinner (does not fit the cooking times)`},
		{"eaten last week", want, func(s *State) {
			f, d := s.Foods[lasagne], pwStart.AddDate(0, 0, -3)
			f.LastEaten = &d
			s.Foods[lasagne] = f
		}, `"Lasagne": Mon dinner (every such recipe is on the plan already or was recently)`},
		{"a kept meal", want, func(s *State) {
			at := pwCell(2, pwDinner)
			s.Plates = []Plate{{ID: 1, Date: at.Date, SlotID: at.SlotID, Eaters: 1, Components: []Component{{FoodID: 6, Portions: &one}}}}
		}, `"Lasagne": Mon dinner (that meal was planned already)`},
		{"the week", want, func(*State) {}, `"Lasagne": Mon dinner (nothing that suits fitted the week)`},
	} {
		t.Run(c.name, func(t *testing.T) {
			in := pwInput(pwLibrary)
			c.prep(&in.State)
			notes := foodRuleNotes(in.State.WithFoodRules([]FoodRule{c.rule}), in.Target, "en")
			assert.Equal(t, []string{"Your wish could not be met everywhere: " + c.why + "."}, notes)
		})
	}
}
