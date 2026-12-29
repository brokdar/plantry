package planning

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/domain/availability"
	"github.com/jaltszeimer/plantry/backend/internal/domain/foodrule"
	"github.com/jaltszeimer/plantry/backend/internal/domain/plate"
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
	assert.GreaterOrEqual(t, s.wantsMet(), 200, "both meals of the day are vegetarian")

	// The wish rules out what the household asks for: it only tightens.
	_, wish, own = plan([]foodrule.Rule{want("Lasagne", 0, "fri")}, FoodRule{Food: "meat"})
	assert.Empty(t, wish)
	assert.Equal(t, []string{`Your food rules could not be met everywhere: "Lasagne": Fri (your wish also rules it out).`}, own)

	s, wish, own = plan([]foodrule.Rule{never("Pancakes", 0)}, friLasagne)
	assert.Empty(t, append(wish, own...))
	assert.Equal(t, 1, s.wantsMet())
}

// No list, no change: the same state, so the same plan, prompt and check.
func TestStandingRules_NoneIsTheSameState(t *testing.T) {
	s := pwInput(pwLibrary).State
	assert.Equal(t, s, s.WithStandingRules(nil))
	assert.Equal(t, s, s.WithStandingRules([]foodrule.Rule{}).WithFoodRules(nil))
	with := RenderPlanSummary(s.WithStandingRules([]foodrule.Rule{never("fish", 0, "fri"), want("vegetarian", pwLunch)}), nil)
	assert.Contains(t, with, "\n- food rule of the user: no fish (Fri)\n- food rule of the user: wanted: vegetarian (lunch, every day)\n")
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
