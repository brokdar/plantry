package planning_test

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/domain/foodrule"
	"github.com/jaltszeimer/plantry/backend/internal/domain/planning"
	"github.com/jaltszeimer/plantry/backend/internal/domain/slot"
)

func TestSaidRule(t *testing.T) {
	t.Parallel()
	never := func(food, words string, days ...string) planning.ReadRule {
		return planning.ReadRule{Rule: "never", Food: food, Words: words, Weekdays: days}
	}
	want := func(food, words string, days ...string) planning.ReadRule {
		return planning.ReadRule{Rule: "want", Food: food, Words: words, Weekdays: days}
	}
	for _, c := range []struct {
		said []string // the newest first
		in   planning.ReadRule
		err  error
	}{
		{[]string{"Freitags nie Fisch"}, never("fish", "Freitags nie Fisch", "fri"), nil},
		{[]string{"Jeden Sonntag wollen wir Pizza!"}, want("pizza", "Jeden Sonntag wollen wir Pizza", "sun"), nil},
		{[]string{"No fish on Fridays please"}, never("fish", "No fish on Fridays", "fri"), nil},
		{[]string{"Grundsätzlich kein Fleisch"}, never("meat", "kein Fleisch"), nil},
		{[]string{"Einmal pro Woche Fisch, bitte"}, want("fish", "Einmal pro Woche Fisch"), nil},
		{[]string{"danke!", "Tausch das Abendessen am Freitag. Wir essen freitags nie Fisch."}, never("fish", "freitags nie Fisch", "fri"), nil},

		{[]string{"Kein Fisch am Freitag"}, never("fish", "Kein Fisch am Freitag", "fri"), planning.ErrRulePassing},
		{[]string{"Friday's dinner without fish please"}, never("fish", "without fish", "fri"), planning.ErrRulePassing},
		{[]string{"Diese Woche nie Fisch"}, never("fish", "nie Fisch"), planning.ErrRuleUnsure},
		{[]string{"Nächste Woche jeden Tag Suppe"}, want("Suppe", "jeden Tag Suppe"), planning.ErrRulePassing},
		{[]string{"Für heute immer noch kein Fisch"}, never("fish", "kein Fisch"), planning.ErrRulePassing},
		{[]string{"Linsencurry hatten wir noch nie"}, never("Linsencurry", "Linsencurry hatten wir noch nie"), planning.ErrRulePassing},
		{[]string{"Bitte nicht immer Fleisch"}, never("meat", "nicht immer Fleisch"), planning.ErrRulePassing},
		{[]string{"Warum gibt es freitags nie Fisch?"}, never("fish", "freitags nie Fisch", "fri"), planning.ErrRulePassing},
		// The newest message that has the words says how long.
		{[]string{"Heute nie Fisch", "Nie Fisch"}, never("fish", "nie Fisch"), planning.ErrRulePassing},
		{[]string{"Nie Fisch", "Heute nie Fisch"}, never("fish", "nie Fisch"), nil},
		{[]string{"aber nur diese Woche", "Nie Fisch."}, never("fish", "Nie Fisch"), planning.ErrRuleUnsure},

		// About a rule, for some time, how often, or somebody else's words.
		{[]string{"Merk dir bitte: kein Fisch am Freitag"}, never("fish", "kein Fisch am Freitag", "fri"), planning.ErrRulePassing},
		{[]string{"Remember: no fish on Friday"}, never("fish", "no fish on Friday", "fri"), planning.ErrRulePassing},
		{[]string{"Never fish on Fridays, right?"}, never("fish", "Never fish on Fridays", "fri"), planning.ErrRulePassing},
		{[]string{"Freitags nie Fisch gilt nicht mehr"}, never("fish", "Freitags nie Fisch", "fri"), planning.ErrRulePassing},
		{[]string{"We no longer eat fish on Fridays"}, never("fish", "We no longer eat fish on Fridays", "fri"), planning.ErrRulePassing},
		{[]string{"Freitags nie Fisch bis Ostern"}, never("fish", "Freitags nie Fisch", "fri"), planning.ErrRulePassing},
		{[]string{"Never fish till Easter"}, never("fish", "Never fish"), planning.ErrRulePassing},
		{[]string{"In den nächsten drei Wochen nie Fisch"}, never("fish", "nie Fisch"), planning.ErrRulePassing},
		{[]string{"Never fish for the next ten days"}, never("fish", "Never fish"), planning.ErrRulePassing},
		{[]string{"Nie mehr als einmal Fisch"}, never("fish", "Nie mehr als einmal Fisch"), planning.ErrRulePassing},
		{[]string{"Never fish more than once"}, never("fish", "Never fish"), planning.ErrRuleUnsure},
		{[]string{"My sister says never fish on Fridays"}, never("fish", "never fish on Fridays", "fri"), planning.ErrRulePassing},
		{[]string{"Meine Mutter sagt, freitags nie Fisch"}, never("fish", "freitags nie Fisch", "fri"), planning.ErrRulePassing},
		// The lasting word belongs to the other wish.
		{[]string{"Montags immer vegetarisch und am Freitag kein Fisch"}, never("fish", "am Freitag kein Fisch", "fri"), planning.ErrRulePassing},

		// The days.
		{[]string{"Montags immer vegetarisch und freitags immer Fisch"}, want("vegetarian", "Montags immer vegetarisch", "mon"), nil},
		{[]string{"Montags immer vegetarisch und freitags immer Fisch"}, want("fish", "freitags immer Fisch", "fri"), nil},
		{[]string{"Montags immer vegetarisch und freitags immer Fisch"}, want("fish", "freitags immer Fisch", "mon"), planning.ErrRuleDays},
		{[]string{"Montags nie Fleisch und freitags nie Fisch"}, never("fish", "Montags nie Fleisch und freitags nie Fisch", "fri"), planning.ErrRuleDays},
		{[]string{"Freitags nie Fisch"}, never("fish", "Freitags nie Fisch"), planning.ErrRuleDays},
		{[]string{"Freitags nie Fisch"}, never("fish", "nie Fisch", "fri"), planning.ErrRuleDays},
		{[]string{"Freitags nie Fisch"}, never("fish", "nie Fisch"), planning.ErrRuleDays},
		{[]string{"Nie Fisch"}, never("fish", "Nie Fisch", "fri"), planning.ErrRuleDays},
		{[]string{"Am Freitag grundsätzlich nie Fisch"}, never("fish", "Am Freitag grundsätzlich nie Fisch", "fri"), nil},
		{[]string{"Never fish at the weekend"}, never("fish", "Never fish at the weekend", "sat", "sun"), nil},
		{[]string{"Am Wochenende immer Pizza"}, want("Pizza", "Am Wochenende immer Pizza", "sat"), planning.ErrRuleDays},
		{[]string{"Werktags nie Pizza"}, never("Pizza", "Werktags nie Pizza", "mon", "tue", "wed", "thu", "fri"), nil},
		{[]string{"No pizza on weekdays"}, never("pizza", "No pizza on weekdays", "mon", "tue", "wed", "thu", "fri"), nil},
		{[]string{"Jeden Tag Salat"}, want("Salat", "Jeden Tag Salat", foodrule.Weekdays...), nil},
		{[]string{"Jeden Tag Salat"}, want("Salat", "Jeden Tag Salat"), planning.ErrRuleDays},
		{[]string{"Immer Salat, bitte"}, want("Salat", "Immer Salat"), planning.ErrRuleDays}, // no days is once a week
		{[]string{"Immer vegetarisch"}, want("vegetarian", "Immer vegetarisch"), nil},
		// Without a day vegetarian means every meal, not one a week.
		{[]string{"Immer vegetarisch"}, want("vegetarian", "Immer vegetarisch", foodrule.Weekdays...), nil},
		{[]string{"Jeden Tag vegetarisch"}, want("vegetarian", "Jeden Tag vegetarisch", foodrule.Weekdays...), nil},
		{[]string{"Einmal pro Woche vegetarisch"}, want("vegetarian", "Einmal pro Woche vegetarisch"), planning.ErrRuleUnsure},
		{[]string{"A vegetarian dinner every week"}, want("vegetarian", "A vegetarian dinner every week"), planning.ErrRuleUnsure},
		{[]string{"Jeden Freitag Fisch, kein Fleisch"}, never("fish", "Jeden Freitag Fisch, kein Fleisch", "fri"), planning.ErrRuleSense},
		// A lasting wish that starts now is no wish for now.
		{[]string{"Jeden Freitag bitte Fisch, auch schon diese Woche."}, want("fish", "Jeden Freitag bitte Fisch", "fri"), nil},
		{[]string{"Jeden Freitag bitte Fisch, auch schon diese Woche."}, want("fish", "Jeden Freitag bitte Fisch, auch schon diese Woche.", "fri"), nil},
		{[]string{"Fish every Friday, also this week"}, want("fish", "Fish every Friday", "fri"), nil},
		{[]string{"Never fish on Fridays, starting this week!"}, never("fish", "Never fish on Fridays", "fri"), nil},
		{[]string{"Diese Woche nie Fleisch"}, never("meat", "nie Fleisch"), planning.ErrRuleUnsure},
		{[]string{"Auch diese Woche nie Fleisch"}, never("meat", "nie Fleisch"), planning.ErrRuleUnsure},
		{[]string{"Bitte, auch diese Woche nie Fleisch"}, never("meat", "nie Fleisch"), planning.ErrRuleUnsure},
		{[]string{"Kein Fisch am Freitag, auch diese Woche"}, never("fish", "Kein Fisch am Freitag", "fri"), planning.ErrRulePassing},
		{[]string{"Jeden Freitag Fisch, auch diese Woche?"}, want("fish", "Jeden Freitag Fisch", "fri"), planning.ErrRulePassing},
		{[]string{"Sonntags immer Sonntagsbraten"}, want("Sonntagsbraten", "Sonntags immer Sonntagsbraten", "sun"), nil},

		// Never or want.
		{[]string{"Don't plan pizza every Sunday"}, want("pizza", "pizza every Sunday", "sun"), planning.ErrRuleSense},
		{[]string{"Pizza every Sunday, please not"}, want("pizza", "Pizza every Sunday", "sun"), planning.ErrRuleSense},
		{[]string{"Freitags nie Fisch"}, want("fish", "Freitags nie Fisch", "fri"), planning.ErrRuleSense},
		{[]string{"Freitags immer Fisch"}, never("fish", "Freitags immer Fisch", "fri"), planning.ErrRuleSense},
		{[]string{"Freitags immer Fisch, nie Fleisch"}, never("fish", "Freitags immer Fisch, nie Fleisch", "fri"), planning.ErrRuleSense},
		{[]string{"Freitags immer ohne Fleisch"}, never("meat", "Freitags immer ohne Fleisch", "fri"), nil},
		{[]string{"We don't ever eat fish on Fridays"}, never("fish", "We don't ever eat fish on Fridays", "fri"), nil},
		{[]string{"Montags immer Suppe und freitags nie Fisch"}, want("Suppe", "Montags immer Suppe", "mon"), nil},

		// The food: never meat allows the fish a vegetarian day does not.
		{[]string{"Montags immer vegetarisch"}, never("meat", "Montags immer vegetarisch", "mon"), planning.ErrRuleDiet},
		{[]string{"Always vegan on Mondays"}, want("vegetarian", "Always vegan on Mondays", "mon"), planning.ErrRuleDiet},
		{[]string{"Freitags nie Fisch"}, never("meat", "Freitags nie Fisch", "fri"), planning.ErrRuleNotSaid},
		{[]string{"Freitags nie Fisch", "Leber mag ich"}, never("Leber", "Freitags nie Fisch", "fri"), planning.ErrRuleNotSaid},
		{[]string{"Nie Thunfisch"}, never("fish", "Nie Thunfisch"), planning.ErrRuleNotSaid},

		{[]string{"Plan den Freitag"}, never("fish", "freitags nie Fisch", "fri"), planning.ErrRuleNotSaid},
		{[]string{"Nie Fisch!", "Was gibt es freitags?"}, never("fish", "freitags nie Fisch", "fri"), planning.ErrRuleNotSaid},
		{[]string{"Freitags nie Fisch"}, never("Leber", "Freitags nie Fisch", "fri"), planning.ErrRuleNotSaid},
		{[]string{"Freitags nie Fisch"}, never("fish", "", "fri"), planning.ErrRuleNotSaid},
		{[]string{"Fleisch immer höchstens zweimal pro Woche"}, want("meat", "Fleisch immer"), planning.ErrRuleUnsure},
		{[]string{"Nie Fisch außer Lachs"}, never("fish", "Nie Fisch"), planning.ErrRuleUnsure},

		{[]string{"Lena hat eine Nussallergie, also nie Nüsse"}, never("Nüsse", "nie Nüsse"), planning.ErrRuleIllness},
		{[]string{"Bitte nie Haselnüsse", "ok", "Lena hat eine Nussallergie"}, never("Haselnüsse", "nie Haselnüsse"), planning.ErrRuleIllness},
		{[]string{"Freitags nie Fisch", "ok", "Lena hat eine Nussallergie"}, never("fish", "Freitags nie Fisch", "fri"), nil},
	} {
		got, err := planning.SaidRule(c.said, c.in, 0, nil)
		if c.err != nil {
			assert.ErrorIs(t, err, c.err, "%v", c.said) //nolint:testifylint // each case says so
			continue
		}
		if !assert.NoError(t, err, "%v", c.said) { //nolint:testifylint // each case says so
			continue
		}
		assert.Equal(t, c.in.Rule == "want", got.Want)
		assert.Equal(t, c.in.Weekdays, got.Weekdays)
	}
	got, err := planning.SaidRule([]string{"Bitte nie Pilze"}, never("mushrooms", "nie Pilze", foodrule.Weekdays...), 0, nil)
	require.NoError(t, err)
	assert.Equal(t, foodrule.Rule{Food: "Pilze"}, got, "the user's own word, and no days for all of them")
}

// A rule is about a meal only when the user names it, and then it needs it.
func TestSaidRule_Meal(t *testing.T) {
	t.Parallel()
	slots := []slot.TimeSlot{{ID: 1, NameKey: "slot.breakfast"}, {ID: 2, NameKey: "slot.lunch"}, {ID: 3, NameKey: "slot.dinner"}, {ID: 4, NameKey: "Brotzeit"}}
	for _, c := range []struct {
		said, words string
		slot        int64
		ok          bool
	}{
		{"Nie Pilze", "", 0, true},
		{"Nie Pilze", "", 3, false},
		{"Nie Pilze zum Abendessen", "", 3, true},
		{"Nie Pilze zum Abendessen", "", 2, false},
		{"Nie Pilze zum Abendessen", "", 0, false},
		{"Nie Pilze zum Abendessen", "Nie Pilze", 0, false},
		{"Nie Pilze zum Abendessen", "Nie Pilze", 3, false},
		{"Abends nie Pilze", "", 3, true},
		{"Mittags und abends nie Pilze", "", 2, true},
		{"Mittags und abends nie Pilze", "", 0, false},
		{"Zum Frühstück nie Pilze", "", 1, true},
		{"Morgens nie Pilze", "", 1, true},
		{"Morgens nie Pilze", "", 0, false},
		{"Never Pilze in the morning", "", 1, true},
		{"Morgen und auch sonst nie Pilze", "", 0, true}, // tomorrow
		{"Never Pilze for supper", "", 3, true},
		{"Never Pilze for lunch", "", 2, true},
		{"Zur Brotzeit nie Pilze", "", 4, true},
		{"Zur Brotzeit nie Pilze", "", 0, false},
	} {
		if c.words == "" {
			c.words = c.said
		}
		got, err := planning.SaidRule([]string{c.said}, planning.ReadRule{Rule: "never", Food: "Pilze", Words: c.words}, c.slot, slots)
		if !c.ok {
			require.ErrorIs(t, err, planning.ErrRuleMeal, "%s %d", c.said, c.slot)
			continue
		}
		require.NoError(t, err, "%s %d", c.said, c.slot)
		assert.Equal(t, c.slot, got.SlotID, c.said)
	}
	// A meal beside the quoted words is about them in their own clause only.
	for _, c := range []struct {
		said, words string
		err         error
	}{
		{"Fridays never meat, and pizza every Saturday night.", "Fridays never meat", nil},
		{"Pizza every Saturday night, and Fridays never meat", "Fridays never meat", nil},
		{"Freitags nie Fleisch, und samstags abends Pizza", "Freitags nie Fleisch", nil},
		{"Samstagabends Pizza und freitags nie Fleisch", "freitags nie Fleisch", nil},
		{"Fridays never meat for dinner", "Fridays never meat", planning.ErrRuleMeal},
		{"Fridays never meat for dinner, and pizza every Saturday", "Fridays never meat", planning.ErrRuleMeal},
		{"Fridays never meat, and swap that dinner", "Fridays never meat", nil},
		{"Freitags nie Fleisch, tausch bitte das Abendessen am Freitag", "Freitags nie Fleisch", nil},
		{"Zum Abendessen freitags nie Fleisch, samstags Pizza", "freitags nie Fleisch", planning.ErrRuleMeal},
	} {
		_, err := planning.SaidRule([]string{c.said}, planning.ReadRule{Rule: "never", Food: "meat", Words: c.words, Weekdays: []string{"fri"}}, 0, slots)
		assert.True(t, errors.Is(err, c.err), "%s: %v", c.said, err) //nolint:testifylint // nil is a case too
	}
	_, err := planning.SaidRule([]string{"Bitte jeden Freitagabend Pizza"}, planning.ReadRule{Rule: "want", Food: "Pizza", Words: "jeden Freitagabend Pizza", Weekdays: []string{"fri"}}, 3, slots)
	require.NoError(t, err)
	_, err = planning.SaidRule([]string{"Jeden Morgen Obst"}, planning.ReadRule{Rule: "want", Food: "Obst", Words: "Jeden Morgen Obst", Weekdays: foodrule.Weekdays}, 1, slots)
	require.NoError(t, err)
	// The evening of a day is a meal too; Sonnabend is a day.
	_, err = planning.SaidRule([]string{"Sonntagabends nie Pilze"}, planning.ReadRule{Rule: "never", Food: "Pilze", Words: "Sonntagabends nie Pilze", Weekdays: []string{"sun"}}, 3, slots)
	require.NoError(t, err)
	_, err = planning.SaidRule([]string{"Sonnabends nie Pilze"}, planning.ReadRule{Rule: "never", Food: "Pilze", Words: "Sonnabends nie Pilze", Weekdays: []string{"sat"}}, 0, slots)
	require.NoError(t, err)
}
