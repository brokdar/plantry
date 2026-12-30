package planning

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/jaltszeimer/plantry/backend/internal/domain/foodrule"
	"github.com/jaltszeimer/plantry/backend/internal/domain/profile"
)

// Two dishes wanted on a day that cooks once: the batch of one is cooked the day before.
func TestDayBefore_TwoDishesOfADay(t *testing.T) {
	for name, c := range map[string]struct {
		rules []foodrule.Rule
		wish  []FoodRule
	}{
		"fish and goulash":               {rules: []foodrule.Rule{want("fish", pwLunch, "mon"), want("Goulash", pwDinner, "mon")}},
		"vegetarian lunch, fish dinner":  {rules: []foodrule.Rule{want("vegetarian", pwLunch, "fri"), want("fish", pwDinner, "fri")}},
		"goulash at any meal":            {rules: []foodrule.Rule{want("Goulash", 0, "mon"), want("vegetarian", pwLunch, "mon")}},
		"two dishes at any meal":         {rules: []foodrule.Rule{want("Goulash", 0, "wed"), want("fish", 0, "wed")}},
		"a rule and a wish":              {[]foodrule.Rule{want("Goulash", pwLunch, "wed")}, []FoodRule{{Slot: "dinner", Weekdays: []string{"wed"}, Want: true, Food: "fish"}}},
		"and one the day before":         {rules: []foodrule.Rule{want("vegetarian", pwDinner, "sun"), want("vegan", pwLunch, "mon"), want("Goulash", pwDinner, "mon")}},
		"the batch feeds the lunch only": {rules: []foodrule.Rule{want("fish", pwLunch, "wed"), want("vegetarian", pwDinner, "wed")}},
	} {
		t.Run(name, func(t *testing.T) {
			in := pwWide(c.rules...)
			if c.wish != nil {
				in.State = in.State.WithFoodRules(c.wish)
			}
			assertWantsMet(t, in)
			_, ev := pwPlan(t, in)
			for _, is := range ev.Issues {
				assert.NotEqual(t, SeverityViolation, is.Severity, "%s %s", is.Code, is.Date)
			}
		})
	}
}

// Where the day before cannot help, one of the two stays missed and nothing else is lost.
func TestDayBefore_OnlyWhereTheDayBeforeMayCookForIt(t *testing.T) {
	keep := map[int64]int{}
	for id := range pwWide().State.Foods {
		keep[id] = 0
	}
	noBatch, noSunday := pwWide(), pwWide()
	noBatch.State.Settings.BatchCooking = false
	noSunday.State.Profile.CookDays = profile.CookDaysOf([]int{0, 1, 2, 3, 4, 5})
	for name, c := range map[string]struct {
		in  ChooseInput
		day string
	}{
		"the first day of the week":        {pwWide(), "sat"},
		"no batch cooking":                 {noBatch, "mon"},
		"no cooking on the day before":     {noSunday, "mon"},
		"no dish keeps until the next day": {pwKeep(pwWide(), keep), "mon"},
	} {
		t.Run(name, func(t *testing.T) {
			c.in.State = c.in.State.WithStandingRules([]foodrule.Rule{want("fish", pwLunch, c.day), want("Goulash", pwDinner, c.day)})
			prop, ev := pwPlan(t, c.in)
			assert.Equal(t, 100, Merge(c.in.State, c.in.Target, prop).wantsMet()[0])
			for _, d := range ev.Days {
				assert.LessOrEqual(t, d.CookOccasions, 1, d.Date)
			}
		})
	}
}

// A want met now is never given for the missed one: the day before keeps its own dish.
func TestDayBefore_TheDayBeforeKeepsItsWant(t *testing.T) {
	in := pwWide(want("Goulash", 0, "sun"), want("Goulash", 0, "mon"), want("fish", 0, "mon"))
	for _, m := range Merge(in.State, in.Target, first(pwPlan(t, in))).wants() {
		if m.rule.Weekdays[0] == "sun" {
			assert.True(t, m.met)
		}
	}
}

// The earlier cook is for a want the plan would miss: where the later passes meet both
// without it, the week has no cooking time more.
func TestDayBefore_NoCookWithoutAWantGained(t *testing.T) {
	in := pwScarce()
	in.State.Foods[pwGoulash] = pwDish(pwGoulash, "Beef goulash", "omnivore", FoodGroups{MeatG: 150})
	in.State.Foods[pwCod] = pwDish(pwCod, "Baked cod", "pescetarian", FoodGroups{FishG: 150})
	in.State = in.State.WithStandingRules([]foodrule.Rule{want("Chicken", 0, "wed"), want("Goulash", 0, "wed")})
	assertWantsMet(t, in)
	_, ev := pwPlan(t, in)
	cooks := 0
	for _, d := range ev.Days {
		cooks += d.CookOccasions
	}
	assert.Equal(t, 5, cooks)
}

func first(p Proposal, _ Evaluation) Proposal { return p }
