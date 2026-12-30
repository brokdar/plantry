package planning_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/domain/foodrule"
	"github.com/jaltszeimer/plantry/backend/internal/domain/planning"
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
		{[]string{"We want soup every Monday evening."}, want("soup", "soup every Monday", "mon"), nil},
		{[]string{"No fish on Fridays please"}, never("fish", "No fish on Fridays", "fri"), nil},
		{[]string{"Grundsätzlich kein Fleisch"}, never("meat", "kein Fleisch"), nil},
		{[]string{"Einmal pro Woche Fisch, bitte"}, want("fish", "Einmal pro Woche Fisch"), nil},
		{[]string{"Merk dir bitte: kein Fisch am Freitag"}, never("fish", "kein Fisch am Freitag", "fri"), nil},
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
		got, err := planning.SaidRule(c.said, c.in)
		if c.err != nil {
			require.ErrorIs(t, err, c.err, "%v", c.said)
			continue
		}
		require.NoError(t, err, "%v", c.said)
		assert.Equal(t, c.in.Rule == "want", got.Want)
		assert.Equal(t, c.in.Weekdays, got.Weekdays)
	}
	got, err := planning.SaidRule([]string{"Bitte nie Pilze"}, never("mushrooms", "nie Pilze", foodrule.Weekdays...))
	require.NoError(t, err)
	assert.Equal(t, foodrule.Rule{Food: "Pilze"}, got, "the user's own word, and no days for all of them")
}
