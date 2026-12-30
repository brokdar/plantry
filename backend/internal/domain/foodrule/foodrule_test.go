package foodrule_test

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/domain"
	"github.com/jaltszeimer/plantry/backend/internal/domain/airun"
	"github.com/jaltszeimer/plantry/backend/internal/domain/foodrule"
	"github.com/jaltszeimer/plantry/backend/internal/domain/profile"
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

// household has notes, a model that reads found in them and saved rules.
type household struct {
	notes   *string
	found   []foodrule.Suggestion
	err     error
	noModel bool
	asked   int
	slots   []slot.TimeSlot
}

func (h *household) Get(context.Context) (*profile.Profile, error) {
	return &profile.Profile{SystemPrompt: h.notes}, nil
}

func (h *household) Ready(context.Context) error {
	if h.noModel {
		return domain.ErrAIProviderMissing
	}
	return nil
}

func (h *household) ReadNotes(_ context.Context, slots []slot.TimeSlot, _ time.Time, _ string) ([]foodrule.Suggestion, error) {
	h.asked++
	h.slots = slots
	return h.found, h.err
}
func (*household) Version() string { return "x" }

// runs are the ends of the logged runs.
type runs struct {
	airun.Store
	kinds []airun.Kind
	ends  []string
}

func (r *runs) CreateRun(_ context.Context, s airun.RunStart) (int64, error) {
	r.kinds = append(r.kinds, s.Kind)
	return 1, nil
}

func (r *runs) FinishRun(_ context.Context, e airun.RunEnd) error {
	r.ends = append(r.ends, string(e.Status)+" "+e.ErrorKey)
	return nil
}

func suggest(t *testing.T, h *household, saved ...foodrule.Rule) (foodrule.Suggestions, *runs, error) {
	t.Helper()
	s, log := &store{rules: saved}, &runs{}
	out, err := (&foodrule.Suggester{
		Rules: foodrule.NewService(s, meals{}, s), Profile: h, Reader: h, Now: time.Now,
		Recorder: airun.NewRecorder(log, slog.New(slog.DiscardHandler), time.Now),
	}).Suggest(t.Context())
	assert.Equal(t, saved, s.rules, "nothing is saved")
	return out, log, err
}

func from(r foodrule.Rule) foodrule.Suggestion {
	return foodrule.Suggestion{Rule: r, Quote: "words " + r.Food}
}

// Only what the list would take beside the saved rules is offered, as it would
// be stored.
func TestSuggest_OffersWhatCouldBeSaved(t *testing.T) {
	notes, ill := "notes", from(never("nuts", 0))
	ill.Illness = true
	h := &household{notes: &notes, found: []foodrule.Suggestion{
		from(never("Fisch", 0, "fri")), // saved already
		from(want("meat", 0, "mon")),   // against a saved rule
		from(never("vegan", 0)), from(never("", 0)), from(never("meat", 0, "friday")), from(never(strings.Repeat("a", 61), 0)),
		ill,
		from(want("Pizza", dinner, "sun", "sat")),
		from(want("pizza", dinner, "sat", "sun")),
		// Allergen groups: only the never of every meal may be an allergy.
		from(never("Haselnüsse", 0)), from(never("Eier", 0, "fri")), from(never("Milch", lunch)), from(want("Käse", 0, "sun")),
	}}
	out, log, err := suggest(t, h, never("fish", 0, "fri"), never("meat", 0, "mon"))
	require.NoError(t, err)
	assert.Equal(t, foodrule.Suggestions{Allergy: true, Items: []foodrule.Suggestion{
		{Rule: want("Pizza", dinner, "sat", "sun"), Quote: "words Pizza"},
		{Rule: never("Haselnüsse", 0, []string{}...), Quote: "words Haselnüsse", Allergen: true},
		{Rule: never("Eier", 0, "fri"), Quote: "words Eier"},
		{Rule: never("Milch", lunch, []string{}...), Quote: "words Milch"},
		{Rule: want("Käse", 0, "sun"), Quote: "words Käse"},
	}}, out)
	assert.Equal(t, []airun.Kind{airun.KindNoteRules}, log.kinds)
	assert.Len(t, h.slots, 3, "no meal that is not in use")
	assert.Equal(t, []string{"ok "}, log.ends)

	h.found = nil
	for _, f := range strings.Split("abcdefghijklmn", "") {
		h.found = append(h.found, from(never("food "+f, 0)))
	}
	out, _, err = suggest(t, h)
	require.NoError(t, err)
	assert.Len(t, out.Items, 10)
	assert.False(t, out.Allergy)
}

func TestSuggest_AsksNoModelWithoutNotesOrProvider(t *testing.T) {
	blank, notes := " \n", "no fish"
	for _, n := range []*string{nil, &blank} {
		h := &household{notes: n, noModel: true}
		out, log, err := suggest(t, h)
		require.NoError(t, err)
		assert.Equal(t, foodrule.Suggestions{}, out)
		assert.Zero(t, h.asked)
		assert.Empty(t, log.kinds)
	}
	h := &household{notes: &notes, noModel: true}
	_, log, err := suggest(t, h)
	require.ErrorIs(t, err, domain.ErrAIProviderMissing)
	assert.Zero(t, h.asked)
	assert.Empty(t, log.kinds)
}

func TestSuggest_AFailedReadIsSaidAndLogged(t *testing.T) {
	notes := "no fish"
	for _, c := range []struct {
		err, want error
		run       string
	}{
		{domain.ErrNotesUnread, domain.ErrNotesUnread, "error error.food_rule.notes_unread"},
		{domain.ErrAIProviderFailed, domain.ErrNotesUnread, "error error.ai.provider_error"},
		{domain.ErrAIRateLimited, domain.ErrAIRateLimited, "error error.ai.rate_limited"},
	} {
		_, log, err := suggest(t, &household{notes: &notes, err: c.err})
		key, _ := domain.MessageKey(err, "")
		want, _ := domain.MessageKey(c.want, "")
		assert.Equal(t, want, key)
		assert.Equal(t, []string{c.run}, log.ends)
	}
}

// Offer says what a rule would be saved as, or which saved rules keep it out,
// and saves nothing.
func TestService_Offer(t *testing.T) {
	t.Parallel()
	saved := []foodrule.Rule{never("fish", 0, "fri"), want("Pizza", 0, "sat")}
	many := make([]foodrule.Rule, foodrule.MaxRules)
	for _, c := range []struct {
		name     string
		saved    []foodrule.Rule
		in, out  foodrule.Rule
		allergen bool
		err      error
		atFault  []foodrule.Rule
	}{
		{"cleaned", saved, never("Fleisch", 0, "sun", "mon"), never("meat", 0, "mon", "sun"), false, nil, nil},
		{"an allergen at every meal", saved, never("Nüsse", 0), foodrule.Rule{Weekdays: []string{}, Food: "Nüsse"}, true, nil, nil},
		{"an allergen on one day", saved, never("Nüsse", 0, "mon"), never("Nüsse", 0, "mon"), false, nil, nil},
		{"saved already", saved, never("Fisch", 0, "fri"), foodrule.Rule{}, false, domain.ErrDuplicateFoodRule, saved[:1]},
		{"against a saved one", saved, never("pizza", 0), foodrule.Rule{}, false, domain.ErrFoodRulesClash, saved[1:]},
		{"no such food", saved, never("vegan", 0), foodrule.Rule{}, false, domain.ErrInvalidFoodRuleFood, nil},
		{"a meal not in use", saved, never("meat", brunch), foodrule.Rule{}, false, domain.ErrFoodRuleSlotUnknown, nil},
		{"no such meal", saved, never("meat", 9), foodrule.Rule{}, false, domain.ErrFoodRuleSlotUnknown, nil},
		{"two saved ones contradict each other", []foodrule.Rule{never("meat", 0), want("meat", 0, "fri")}, never("fish", 0), foodrule.Rule{}, false, domain.ErrFoodRulesClash, []foodrule.Rule{never("meat", 0), want("meat", 0, "fri")}},
		{"the list is full", many, never("fish", 0), foodrule.Rule{}, false, domain.ErrTooManyFoodRules, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			s := &store{rules: slices.Clone(c.saved)}
			got, atFault, err := foodrule.NewService(s, meals{}, s).Offer(t.Context(), c.in)
			require.ErrorIs(t, err, c.err)
			assert.Equal(t, foodrule.Suggestion{Rule: c.out, Allergen: c.allergen}, got)
			assert.Equal(t, c.atFault, atFault)
			assert.Equal(t, c.saved, s.rules)
		})
	}
}
