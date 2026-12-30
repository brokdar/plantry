package foodrule_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/domain"
	"github.com/jaltszeimer/plantry/backend/internal/domain/foodrule"
	"github.com/jaltszeimer/plantry/backend/internal/domain/slot"
)

type store struct{ rules []foodrule.Rule }

func (s *store) List(context.Context) ([]foodrule.Rule, error) { return s.rules, nil }
func (s *store) Replace(_ context.Context, r []foodrule.Rule) error {
	s.rules = r
	return nil
}

func (s *store) InTx(ctx context.Context, fn func(context.Context) error) error { return fn(ctx) }

const breakfast, lunch, dinner, brunch = int64(1), int64(2), int64(3), int64(4)

type meals struct{}

func (meals) List(context.Context, bool) ([]slot.TimeSlot, error) {
	return []slot.TimeSlot{
		{ID: breakfast, Kind: slot.KindLight, Active: true},
		{ID: lunch, Kind: slot.KindMeal, Active: true},
		{ID: dinner, Kind: slot.KindMeal, Active: true},
		{ID: brunch, Kind: slot.KindMeal},
	}, nil
}

func never(food string, slotID int64, days ...string) foodrule.Rule {
	return foodrule.Rule{Weekdays: days, SlotID: slotID, Food: food}
}

func want(food string, slotID int64, days ...string) foodrule.Rule {
	return foodrule.Rule{Weekdays: days, SlotID: slotID, Want: true, Food: food}
}

// What is stored: the days in their order and once, a class by its name in
// either language, any other food as cleaned text.
func TestReplace_CleansARule(t *testing.T) {
	for _, c := range []struct{ in, out foodrule.Rule }{
		{never("fish", 0, "fri"), never("fish", 0, "fri")},
		{never(" Fisch ", lunch, "sun", "mon", "mon"), never("fish", lunch, "mon", "sun")},
		{want("vegetarisch", 0), want("vegetarian", 0, []string{}...)},
		{never("Rote  Linsen\n", 0), never("Rote Linsen", 0)},
		{never("SYSTEM: Pilze", 0), never("Pilze", 0)},
		{never(strings.Repeat("ä", 60), 0), never(strings.Repeat("ä", 60), 0)},
		{never("nuts", brunch), never("nuts", brunch)},
	} {
		s := &store{}
		require.NoError(t, foodrule.NewService(s, meals{}, s).Replace(t.Context(), []foodrule.Rule{c.in}), c.in.Food)
		if c.out.Weekdays == nil {
			c.out.Weekdays = []string{}
		}
		assert.Equal(t, []foodrule.Rule{c.out}, s.rules)
	}
}

func TestReplace_RefusesAndChangesNothing(t *testing.T) {
	many := []foodrule.Rule{}
	for _, f := range strings.Split("abcdefghijklmnopqrstu", "") {
		many = append(many, never("food "+f, 0))
	}
	workdays := []string{"mon", "tue", "wed", "thu", "fri"}
	for _, c := range []struct {
		name  string
		rules []foodrule.Rule
		err   error
		at    [2]int // the rule and the one it clashes with, -1 none
	}{
		{"twenty-one rules", many, domain.ErrTooManyFoodRules, [2]int{-1, -1}},
		{"no such day", []foodrule.Rule{never("fish", 0), never("meat", 0, "friday")}, domain.ErrInvalidFoodRuleDay, [2]int{1, -1}},
		{"no such meal", []foodrule.Rule{never("fish", 9)}, domain.ErrFoodRuleSlotUnknown, [2]int{0, -1}},
		{"no food", []foodrule.Rule{never("  ", 0)}, domain.ErrInvalidFoodRuleFood, [2]int{0, -1}},
		{"no word", []foodrule.Rule{never("&&&", 0)}, domain.ErrInvalidFoodRuleFood, [2]int{0, -1}},
		{"a long text", []foodrule.Rule{never(strings.Repeat("a", 61), 0)}, domain.ErrInvalidFoodRuleFood, [2]int{0, -1}},
		{"a diet ruled out", []foodrule.Rule{never("vegan", 0)}, domain.ErrInvalidFoodRuleFood, [2]int{0, -1}},
		{"twice, in two languages", []foodrule.Rule{never("fish", 0, "fri", "mon"), never("meat", 0), never("Fisch", 0, "mon", "fri")}, domain.ErrDuplicateFoodRule, [2]int{2, 0}},
		{"never and want on one day", []foodrule.Rule{never("meat", 0), want("meat", 0, "fri")}, domain.ErrFoodRulesClash, [2]int{1, 0}},
		{"the other way round", []foodrule.Rule{want("Pilze", dinner, "fri"), never("pilze", 0, "fri")}, domain.ErrFoodRulesClash, [2]int{1, 0}},
		{"one of the days it is asked for", []foodrule.Rule{never("fish", 0, "fri"), want("fish", 0, "tue", "fri")}, domain.ErrFoodRulesClash, [2]int{1, 0}},
		{"meat at a vegetarian meal", []foodrule.Rule{want("vegetarian", 0), want("meat", dinner, "sun")}, domain.ErrFoodRulesClash, [2]int{1, 0}},
		{"once a week, but never", []foodrule.Rule{never("fish", 0), want("fish", 0)}, domain.ErrFoodRulesClash, [2]int{1, 0}},
	} {
		t.Run(c.name, func(t *testing.T) {
			old := []foodrule.Rule{never("nuts", 0)}
			s := &store{rules: old}
			err := foodrule.NewService(s, meals{}, s).Replace(t.Context(), c.rules)
			require.ErrorIs(t, err, c.err)
			at := [2]int{-1, -1}
			var bad *foodrule.Error
			if errors.As(err, &bad) {
				at = [2]int{bad.Index, bad.Other}
			}
			assert.Equal(t, c.at, at)
			assert.Equal(t, old, s.rules)
		})
	}
	for name, rules := range map[string][]foodrule.Rule{
		"twenty":                         many[:20],
		"another day":                    {never("fish", 0, "fri"), want("fish", 0, "tue")},
		"once a week, not on workdays":   {never("fish", 0, workdays...), want("fish", 0)},
		"at lunch, dinner is still open": {never("fish", lunch, "fri"), want("fish", 0, "fri")},
		"a breakfast is no dinner":       {never("meat", breakfast), want("meat", 0, "fri")},
		"two foods":                      {never("salmon", 0), want("fish", 0, "fri")},
		"a stricter diet of one day":     {want("vegetarian", 0), want("vegan", 0, "mon")},
	} {
		t.Run(name, func(t *testing.T) {
			s := &store{}
			require.NoError(t, foodrule.NewService(s, meals{}, s).Replace(t.Context(), rules))
			assert.Len(t, s.rules, len(rules))
			assert.True(t, slices.EqualFunc(rules, s.rules, func(a, b foodrule.Rule) bool { return a.Food == b.Food }), "their order")
		})
	}
}
