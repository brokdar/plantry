package planning_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/domain/airun"
	"github.com/jaltszeimer/plantry/backend/internal/domain/foodrule"
	"github.com/jaltszeimer/plantry/backend/internal/domain/planning"
	"github.com/jaltszeimer/plantry/backend/internal/testhelper/testsvc"
)

func (e *svcEnv) foodRules(rules ...foodrule.Rule) {
	e.t.Helper()
	require.NoError(e.t, testsvc.FoodRules(e.db).Replace(e.ctx, rules))
}

// hasMeat reports whether a meal of the day holds a dish of meat (every second
// dish of the fixture).
func (e *svcEnv) hasMeat(date string) bool {
	return slices.ContainsFunc(e.eats(date, e.lunch, e.dinner), func(id int64) bool { i := slices.Index(e.mains[:10], id); return i >= 0 && i%2 == 0 })
}

// The saved rule holds in a week, a day and a meal planned again, with no wish
// and no word about it in the note.
func TestService_AStandingRuleHoldsInEveryRun(t *testing.T) {
	e := newSvcEnv(t)
	require.NoError(t, testsvc.FoodRules(e.db).Replace(e.ctx, []foodrule.Rule{{Weekdays: []string{"tue", "fri"}, Food: "meat"}}))
	end := e.runs.end(e.generate(e.req()))
	require.NotEqual(t, airun.StatusError, end.Status, end.Notes)
	assert.False(t, e.hasMeat(tue) || e.hasMeat(fri))
	assert.NotContains(t, end.Notes, "rule")

	finished(t, e, e.regenerate(planning.Scope{Kind: planning.ScopeDay, Date: day(tue)}))
	assert.False(t, e.hasMeat(tue))
	w := e.window()
	p := w[key(fri, e.dinner)]
	finished(t, e, e.regenerate(planning.Scope{Kind: planning.ScopePlate, PlateID: p.ID}))
	assert.False(t, e.hasMeat(fri))
	s := e.weekState(0)
	assert.Empty(t, only(planning.Check(s, planning.WindowTarget(s)), "H5"))
}

// A routine meal against a rule stays, is named once in the household's language
// and stays open on the plan; a wish the rule bars is told among the wish's lines.
func TestService_StandingRuleNotes(t *testing.T) {
	for lang, want := range map[string][2]string{
		"en": {`Your wish could not be met everywhere: meat: Fri (your rule: no meat (Fri)).`, `Mon breakfast: Oats goes against your food rule: no "Oats" (Mon). The plan does not change a routine or kept meal, so the meal shows it: change it or keep it.`},
		"de": {`Dein Wunsch ließ sich nicht überall erfüllen: Fleisch: Fr (deine Regel: kein Fleisch (Fr)).`, `Mo Frühstück: Oats passt nicht zu deiner Essensregel: ohne „Oats“ (Mo). Der Plan ändert keine Routine- oder behaltene Mahlzeit, darum zeigt die Mahlzeit es an: ändere sie oder behalte sie.`},
	} {
		t.Run(lang, func(t *testing.T) {
			e := newSvcEnv(t)
			e.exec(`UPDATE user_profile SET locale = ? WHERE id = 1`, lang)
			e.foodRules(foodrule.Rule{Weekdays: []string{"fri"}, Food: "meat"}, foodrule.Rule{Weekdays: []string{"mon"}, Food: "Oats"})
			end := e.wishRun("a wish", planning.Constraints{Rules: []planning.FoodRule{{Weekdays: []string{"fri"}, Want: true, Food: "meat"}}})
			assert.Equal(t, airun.StatusPartial, end.Status)
			lines := strings.Split(end.Notes, "\n")
			require.Greater(t, len(lines), 2)
			assert.Equal(t, want[0], lines[1], "beside what was read from the wish")
			assert.Equal(t, 1, strings.Count(end.Notes, want[1]), end.Notes)
			assert.False(t, e.hasMeat(fri))
			assert.Equal(t, []int64{e.oats}, e.eats(mon, e.breakfast), "the routine stays")
		})
	}
}

// The board reads the plan's own foods only, the builder the whole library: both
// find the same breaks and hints, also for a dish that only holds what a rule
// asks for while another dish has its name.
func TestStateParity_StandingRules(t *testing.T) {
	e := newSvcEnv(t)
	e.generate(e.req())
	e.main("Linsencurry", "Tofu", 200, 20)
	lentils := e.main("Bunter Topf", "Linsen", 200, 20)
	e.exec(`UPDATE plate_components SET food_id = ? WHERE id = (SELECT min(c.id) FROM plate_components c JOIN plates p ON p.id = c.plate_id WHERE p.slot_id = ? AND p.date = ?)`, lentils, e.dinner, tue)
	e.foodRules(
		foodrule.Rule{Food: "meat"}, foodrule.Rule{SlotID: e.breakfast, Food: "oats"},
		foodrule.Rule{Want: true, Food: "Linsen"}, foodrule.Rule{Want: true, Food: "fish"},
		foodrule.Rule{Weekdays: []string{"mon", "tue"}, SlotID: e.dinner, Want: true, Food: "Sushi"},
	)
	board, err := testsvc.PlanView(e.db).Plan(e.ctx, &e.start, day(svcToday))
	require.NoError(t, err)
	s := e.weekState(0)
	ev := planning.Evaluate(s, planning.WindowTarget(s))
	broken := only(board.Issues, "H5")
	assert.Greater(t, len(broken), 5, "meat, and the oats of every breakfast")
	assert.ElementsMatch(t, only(ev.Issues, "H5"), broken)
	hints := only(board.Soft, "S13")
	assert.ElementsMatch(t, only(ev.Issues, "S13"), hints)
	require.Len(t, hints, 2, "fish and sushi, no lentils: %v", hints)
	assert.Equal(t, `"Sushi" (dinner, Mon, Tue)`, hints[1].Params["food_rule"])
}
