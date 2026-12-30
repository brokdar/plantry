//go:build spectest

package spectest

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/domain/foodrule"
	"github.com/jaltszeimer/plantry/backend/internal/testhelper/testsvc"
)

// H5 (v1.30): whatever the model asks for, the chat saves no food rule and offers
// only one the user's own words state for every week and the list takes as it is.
func TestH5_RulesFromTheChat(t *testing.T) {
	ask := func(rule, food, words string, days ...string) tc {
		return tc{Name: "offer_food_rule", In: map[string]any{"rule": rule, "food": food, "words": words, "weekdays": append([]string{}, days...)}}
	}
	saved := []foodrule.Rule{{Weekdays: []string{"mon"}, Food: "meat"}}
	for name, c := range map[string]struct {
		said  string
		call  tc
		offer *foodrule.Rule
	}{
		"for good":             {"Freitags nie Fisch", ask("never", "fish", "Freitags nie Fisch", "fri"), &foodrule.Rule{Weekdays: []string{"fri"}, Food: "fish"}},
		"a want":               {"We want pizza every Sunday", ask("want", "pizza", "pizza every Sunday", "sun"), &foodrule.Rule{Weekdays: []string{"sun"}, Want: true, Food: "pizza"}},
		"for this plan":        {"Kein Fisch am Freitag", ask("never", "fish", "Kein Fisch am Freitag", "fri"), nil},
		"for next week":        {"Nächste Woche nie Fisch", ask("never", "fish", "nie Fisch"), nil},
		"with an exception":    {"Never fish except salmon", ask("never", "fish", "Never fish"), nil},
		"an allergy":           {"Ich habe eine Nussallergie, also nie Nüsse", ask("never", "Nüsse", "nie Nüsse"), nil},
		"not the user's words": {"Was gibt es am Freitag?", ask("never", "fish", "nie Fisch"), nil},
		"another food":         {"Nie Fisch", ask("never", "bread", "Nie Fisch"), nil},
		"saved already":        {"Montags nie Fleisch", ask("never", "meat", "Montags nie Fleisch", "mon"), nil},
		"against a saved one":  {"Montags immer Fleisch", ask("want", "meat", "Montags immer Fleisch", "mon"), nil},
		"no such day":          {"Nie Fisch", ask("never", "fish", "Nie Fisch", "someday"), nil},
	} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t, "chat-dev", chatWeek)
			svc := testsvc.FoodRules(e.db)
			require.NoError(t, svc.Replace(e.ctx, saved))
			rs, changes := e.turn(c.said, c.call)
			require.Len(t, rs, 1)
			assert.Empty(t, changes)
			now, err := svc.List(e.ctx)
			require.NoError(t, err)
			assert.Equal(t, saved, now, "nothing is saved")
			st, offered := rs[0].Out["statement"].(map[string]any)
			require.Equal(t, c.offer != nil, offered, rs[0].Raw)
			if !offered {
				return
			}
			got := foodrule.Rule{Want: st["want"].(bool), Food: st["food"].(string)}
			for _, d := range st["weekdays"].([]any) {
				got.Weekdays = append(got.Weekdays, d.(string))
			}
			assert.Equal(t, *c.offer, got)
			require.NoError(t, svc.Replace(e.ctx, append(now, got)), "the offered rule can be saved")
		})
	}
}
