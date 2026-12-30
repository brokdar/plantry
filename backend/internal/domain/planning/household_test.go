package planning_test

import (
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/adapters/sqlite"
	"github.com/jaltszeimer/plantry/backend/internal/domain/airun"
	"github.com/jaltszeimer/plantry/backend/internal/domain/diet"
	"github.com/jaltszeimer/plantry/backend/internal/domain/food"
	"github.com/jaltszeimer/plantry/backend/internal/domain/planning"
	"github.com/jaltszeimer/plantry/backend/internal/testhelper"
	"github.com/jaltszeimer/plantry/backend/internal/testhelper/testsvc"
)

// allergenEnv is the batch cooker with peanut butter in Main 04 and Main 06,
// a pesto in Main 08 and oat milk in Main 10, and chips as its restrictions.
func allergenEnv(t *testing.T, chips string) *svcEnv {
	t.Helper()
	e := newSvcEnv(t)
	leaf := func(name string) int64 {
		return e.insert(`INSERT INTO foods (name, kind, source, kcal_100g, protein_100g, fat_100g, carbs_100g) VALUES (?, 'leaf', 'manual', 300, 10, 20, 20)`, name)
	}
	peanut, pesto, oat := leaf("Erdnussbutter"), leaf("Pesto Genovese"), leaf("Hafermilch")
	for _, c := range []struct{ main, leaf int64 }{{e.mains[3], peanut}, {e.mains[5], peanut}, {e.mains[7], pesto}, {e.mains[9], oat}} {
		e.exec(`INSERT INTO food_components (parent_id, child_id, amount, unit, grams) VALUES (?, ?, 40, 'g', 40)`, c.main, c.leaf)
	}
	e.exec(`UPDATE user_profile SET dietary_restrictions = ? WHERE id = 1`, chips)
	return e
}

func plannedMains(byDate map[string][]int64) []int64 { return weekDishes(byDate) }

// A household whose chips name peanuts, nuts and milk, in English or in
// German, never gets a dish holding them, a compound ingredient included
// (pesto: nuts, dairy); oat milk is no milk. Without the chips the same
// library plans them.
func TestService_AllergenChipsKeepTheirDishesOutOfTheWeek(t *testing.T) {
	without := plannedMains(allergenEnv(t, `[]`).generateWeek(0))
	e := allergenEnv(t, `[]`)
	peanutDishes := []int64{e.mains[3], e.mains[5], e.mains[7]}
	require.True(t, slices.ContainsFunc(peanutDishes, func(id int64) bool { return slices.Contains(without, id) }),
		"without the chips the week plans a dish holding them: %v", without)

	for _, chips := range []string{`["peanuts", "tree nuts", "milk"]`, `["Erdnüsse", "Nüsse", "Milch"]`} {
		t.Run(chips, func(t *testing.T) {
			e := allergenEnv(t, chips)
			mains := plannedMains(e.generateWeek(0))
			require.NotEmpty(t, mains)
			for _, id := range []int64{e.mains[3], e.mains[5], e.mains[7]} {
				assert.NotContains(t, mains, id, "a dish holding a listed allergen is never planned")
			}
			s := e.weekState(0)
			assert.True(t, s.Foods[e.mains[3]].Never)
			assert.Equal(t, "Erdnussbutter", s.Foods[e.mains[3]].Allergens["peanut"])
			assert.Equal(t, "Pesto Genovese", s.Foods[e.mains[7]].Allergens["nuts"])
			assert.Equal(t, "Pesto Genovese", s.Foods[e.mains[7]].Allergens["dairy"])
			assert.False(t, s.Foods[e.mains[9]].Never, "oat milk is no milk")
			assert.Empty(t, only(planning.Check(s, planning.WindowTarget(s)), "H5"))
		})
	}
}

// A chip that names no allergen group changes nothing: it is not read as one,
// and the week is the week without it.
// The check reads every stored name of an ingredient: a leaf shown under a
// name on no keyword list holds the allergen its English or source name
// names, and the reason names the leaf as shown.
func TestService_AllergenFoundInAnyStoredName(t *testing.T) {
	e := allergenEnv(t, `["peanuts"]`)
	spread := e.insert(`INSERT INTO foods (name, kind, source, kcal_100g, protein_100g, fat_100g, carbs_100g) VALUES ('Brotaufstrich Nr. 3', 'leaf', 'manual', 300, 10, 20, 20)`)
	e.exec(`INSERT INTO food_names (food_id, lang, name) VALUES (?, 'de', 'Brotaufstrich Nr. 3'), (?, 'source', 'Peanut butter, smooth style')`, spread, spread)
	e.exec(`INSERT INTO food_components (parent_id, child_id, amount, unit, grams) VALUES (?, ?, 40, 'g', 40)`, e.mains[1], spread)
	s := e.weekState(0)
	assert.Equal(t, "Brotaufstrich Nr. 3", s.Foods[e.mains[1]].Allergens["peanut"])
	assert.True(t, s.Foods[e.mains[1]].Never)
	assert.NotContains(t, plannedMains(e.generateWeek(0)), e.mains[1])
}

// A lactose chip keeps out milk but not lactose-free milk; a milk chip keeps
// out both.
func TestService_LactoseChipAllowsLactoseFreeDairy(t *testing.T) {
	for _, c := range []struct {
		chips          string
		milk, freeMilk bool
	}{
		{`["Laktoseintoleranz"]`, true, false},
		{`["lactose intolerance"]`, true, false},
		{`["Milch"]`, true, true},
		{`["Milcheiweißallergie"]`, true, true},
		{`["casein"]`, true, true},
	} {
		t.Run(c.chips, func(t *testing.T) {
			e := allergenEnv(t, c.chips)
			leaf := func(name string) int64 {
				return e.insert(`INSERT INTO foods (name, kind, source, kcal_100g, protein_100g, fat_100g, carbs_100g) VALUES (?, 'leaf', 'manual', 60, 3, 3, 5)`, name)
			}
			milk, free := leaf("Vollmilch"), leaf("Laktosefreie Milch")
			e.exec(`INSERT INTO food_components (parent_id, child_id, amount, unit, grams) VALUES (?, ?, 100, 'g', 100), (?, ?, 100, 'g', 100)`, e.mains[1], milk, e.mains[2], free)
			s := e.weekState(0)
			assert.Equal(t, c.milk, s.Foods[e.mains[1]].Never, "whole milk")
			assert.Equal(t, c.freeMilk, s.Foods[e.mains[2]].Never, "lactose-free milk")
		})
	}
}

// A routine breakfast holding a listed allergen or a never item is the
// user's own choice there: generation still saves the week, the break stays
// open on each routine meal with Keep, the notes say why, and after Keep the
// next generation runs as well.
func TestService_RoutineMealWithAHouseholdBreakSavesAndStaysOpen(t *testing.T) {
	testhelper.Slow(t, "plans four weeks that cannot reach their minimum, so every lift of every day is tried; one goroutine, nothing for -race to find")
	for _, c := range []struct{ name, code, note string }{
		{"allergen", planning.CodeAllergen, "which your allergies list (peanuts)"},
		{"never", planning.CodeNeverFood, "which you never eat"},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newSvcEnv(t)
			extra := e.insert(`INSERT INTO foods (name, kind, source, kcal_100g, protein_100g, fat_100g, carbs_100g) VALUES ('Erdnussbutter', 'leaf', 'manual', 600, 25, 50, 15)`)
			e.exec(`INSERT INTO food_components (parent_id, child_id, amount, unit, grams) VALUES (?, ?, 20, 'g', 20)`, e.oats, extra)
			if c.code == planning.CodeAllergen {
				e.exec(`UPDATE user_profile SET dietary_restrictions = '["peanuts"]' WHERE id = 1`)
			} else {
				e.exec(`INSERT INTO never_items (food_id) VALUES (?)`, extra)
			}
			// With a calorie goal the week has a verdict (#369).
			e.exec(`UPDATE user_profile SET kcal_target = 2000 WHERE id = 1`)
			open := func() []planning.Issue {
				p, err := testsvc.PlanView(e.db).Plan(e.ctx, &e.start, day(svcToday))
				require.NoError(t, err)
				var out []planning.Issue
				for _, is := range p.Issues {
					if is.Rule == "H5" && is.Severity == planning.SeverityViolation {
						require.Equal(t, c.code, is.Code)
						require.Equal(t, e.breakfast, *is.SlotID, "only the routine breakfast breaks it")
						assert.False(t, p.Accepted.Covers(is))
						out = append(out, is)
					}
				}
				require.NotNil(t, p.Verdict)
				assert.Equal(t, planning.VerdictOff, p.Verdict.State, "the saved week with an open break on a routine meal does not fit")
				assert.Equal(t, len(out), p.Verdict.Breaks)
				return out
			}

			end := e.runs.end(e.generate(e.req()))
			require.NotEqual(t, airun.StatusError, end.Status, "%s %s", end.ErrorKey, end.Notes)
			assert.Contains(t, end.Notes, c.note)
			assert.Contains(t, end.Notes, "The plan does not change a routine or kept meal")
			breaks := open()
			require.NotEmpty(t, breaks, "the break is open on the routine meals")
			for _, is := range breaks {
				assert.EqualValues(t, e.oats, is.Params["food_id"])
			}

			store := sqlite.NewPlanAcceptRepo(e.db)
			for _, is := range breaks {
				require.NoError(t, store.Put(e.ctx, e.start, planning.Accept(is)))
			}
			p, err := testsvc.PlanView(e.db).Plan(e.ctx, &e.start, day(svcToday))
			require.NoError(t, err)
			for _, is := range p.Issues {
				if is.Code == c.code {
					assert.True(t, p.Accepted.Covers(is), "kept")
				}
			}
			require.NotNil(t, p.Verdict)
			assert.Zero(t, p.Verdict.Breaks)
			assert.Equal(t, len(breaks), p.Verdict.BreaksKept, "kept, not fine")
			assert.NotEqual(t, planning.VerdictFits, p.Verdict.State)

			end = e.runs.end(e.generate(e.req()))
			assert.NotEqual(t, airun.StatusError, end.Status, "%s %s", end.ErrorKey, end.Notes)
		})
	}
}

// Pinned meals with meat, then a vegetarian household or a lower meat-day
// limit: the week saves without meat of its own, the break stays open with its
// Keep, and the note names the meals. Before, nothing was saved
// (error.plan.hard_rule_open).
func TestService_KeptMeatAgainstTheDietOrTheMeatDaysSavesAndStaysOpen(t *testing.T) {
	testhelper.Slow(t, "plans a week per rule; one goroutine, nothing for -race to find")
	for _, c := range []struct{ name, set, code, note string }{
		{
			"diet", `diet_type = 'vegetarian'`, planning.CodeDietIncompatible,
			"Mon dinner: Main 05 does not suit your diet. The plan does not change a routine or kept meal",
		},
		{
			"diet, German", `diet_type = 'vegan', locale = 'de'`, planning.CodeDietIncompatible,
			"Mo Abendessen: Main 05 passt nicht zu deiner Ernährung. Der Plan ändert keine Routine- oder behaltene Mahlzeit",
		},
		{
			"meat days", `meat_days_per_week_max = 1`, planning.CodeMeatDaysExceeded,
			"Meat days this week: 2, your limit is 1 (Mon dinner: Main 05, Wed dinner: Main 07). The plan does not change a routine or kept meal",
		},
		{
			"no meat days, German", `meat_days_per_week_max = 0, locale = 'de'`, planning.CodeMeatDaysExceeded,
			"Fleischtage diese Woche: 2, vorgesehen sind höchstens 0 (Mo Abendessen: Main 05, Mi Abendessen: Main 07). Der Plan ändert keine Routine- oder behaltene Mahlzeit",
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newSvcEnv(t)
			e.userPlate(mon, e.dinner, e.mains[4])
			e.userPlate(wed, e.dinner, e.mains[6])
			e.exec(`UPDATE user_profile SET ` + c.set + ` WHERE id = 1`)
			breaks := func() (out []planning.Issue, acc planning.Accepted) {
				p, err := testsvc.PlanView(e.db).Plan(e.ctx, &e.start, day(svcToday))
				require.NoError(t, err)
				for _, is := range p.Issues {
					if is.Rule == "H5" && is.Severity == planning.SeverityViolation {
						assert.Equal(t, c.code, is.Code)
						out = append(out, is)
					}
				}
				return out, p.Accepted
			}
			end := finished(t, e, e.generate(e.req()))
			assert.Contains(t, end.Notes, c.note)
			var meat []string
			s := e.weekState(0)
			for _, p := range s.Plates {
				if s.Window.Contains(p.Date) && slices.ContainsFunc(p.Components, func(c planning.Component) bool { return s.Foods[c.FoodID].DietClass == diet.Omnivore }) {
					meat = append(meat, p.Date.Format(time.DateOnly))
				}
			}
			assert.ElementsMatch(t, []string{mon, wed}, meat, "the run plans no meat of its own")
			open, acc := breaks()
			require.Len(t, open, map[string]int{planning.CodeDietIncompatible: 2, planning.CodeMeatDaysExceeded: 1}[c.code])
			for _, is := range open {
				assert.False(t, acc.Covers(is))
				require.NoError(t, sqlite.NewPlanAcceptRepo(e.db).Put(e.ctx, e.start, planning.Accept(is)))
			}
			open, acc = breaks()
			for _, is := range open {
				assert.True(t, acc.Covers(is), "kept")
			}
			finished(t, e, e.generate(e.req()))
		})
	}
}

// pinnedMeat has pinned dinners with meat on Monday and Wednesday, made
// without heat, and a model's plan for the other meals without meat but, with
// ownMeat, on Sunday. No heuristic plan can replace it (PL1b): the run gate
// decides on the model's.
func pinnedMeat(t *testing.T, ownMeat bool) (*llmEnv, *jsonPlan) {
	t.Helper()
	e := newLLMEnv(t)
	e.deps.Choosers[airun.ChooserHeuristic] = failingChooser{err: errors.New("no heuristic plan")}
	e.exec(`UPDATE foods SET prep_minutes = 10, cook_minutes = 0 WHERE id IN (?, ?)`, e.mains[0], e.mains[2])
	e.exec(`UPDATE food_components SET child_id = (SELECT id FROM foods WHERE name = 'Kichererbsen') WHERE parent_id IN (?, ?)`, e.mains[6], e.mains[8])
	if !ownMeat {
		e.exec(`UPDATE food_components SET child_id = (SELECT id FROM foods WHERE name = 'Kichererbsen') WHERE parent_id = ?`, e.mains[4])
	}
	e.userPlate(mon, e.dinner, e.mains[0])
	e.userPlate(wed, e.dinner, e.mains[2])
	p := e.validPlan()
	p.Sessions[2]["portions"], p.Sessions[4]["portions"] = 1, 1
	p.Plates = slices.DeleteFunc(p.Plates, func(pl map[string]any) bool {
		return (pl["date"] == mon || pl["date"] == wed) && pl["slot_id"] == e.dinner
	})
	return e, p
}

// The model cannot change a pinned meal, so what one breaks is no repair: the
// first plan is saved, with the break open.
func TestLLMChooser_KeptMeatIsNotTheModelsToRepair(t *testing.T) {
	for name, set := range map[string]string{
		"diet":       `UPDATE user_profile SET diet_type = 'vegetarian' WHERE id = 1`,
		"meat days":  `UPDATE user_profile SET meat_days_per_week_max = 1 WHERE id = 1`,
		"never item": `INSERT INTO never_items (food_id) SELECT id FROM foods WHERE name IN ('Main 01', 'Main 03')`,
	} {
		t.Run(name, func(t *testing.T) {
			e, p := pinnedMeat(t, false)
			e.exec(set)
			id := e.gen(submit(t, "tu_1", p), submit(t, "tu_2", p), submit(t, "tu_3", p))
			r := e.run(id)
			assert.Equal(t, "partial", r.Status, "notes %s", r.Notes)
			assert.Contains(t, r.Notes, "The plan does not change a routine or kept meal")
			assert.Zero(t, r.RepairAttempts)
			assert.Len(t, e.client.Requests(), 1)
		})
	}
}

// A meat day the run itself adds over the limit stops it, also when the
// pinned meals alone are over it; the repair asks for that day only.
func TestLLMChooser_MeatTheRunPlansOverTheLimitStopsTheRun(t *testing.T) {
	for _, limit := range []int{2, 1} {
		t.Run(fmt.Sprintf("limit %d", limit), func(t *testing.T) {
			e, p := pinnedMeat(t, true)
			e.exec(`UPDATE user_profile SET meat_days_per_week_max = ? WHERE id = 1`, limit)
			before := len(e.window())
			id := e.gen(submit(t, "tu_1", p), submit(t, "tu_2", p), submit(t, "tu_3", p))
			r := e.run(id)
			assert.Equal(t, "error", r.Status, "notes %s", r.Notes)
			assert.Equal(t, "error.plan.hard_rule_open", r.ErrorKey)
			assert.Contains(t, r.Notes, "nothing was saved: meat days per week")
			assert.Len(t, e.window(), before)
			feedback := toolResult(t, e.client.Requests()[1])
			assert.Contains(t, feedback, "H5: 3 days of the week have an omnivore recipe")
			assert.Contains(t, feedback, "replace the omnivore recipes of 1 day(s)")
		})
	}
}

// Without batch cooking and with one cooking time a day the second meal of a
// day and the open breakfasts are filled with recipes made without heat
// (cookCold) and cold plates. With a milk chip none of them holds milk: the
// library's no-heat recipes all do, so without the chip the week plans them.
func TestService_ColdFillsKeepOutTheListedAllergens(t *testing.T) {
	coldWeek := func(chips string) (*svcEnv, []int64, []int64) {
		e := newSvcEnv(t)
		require.NoError(t, testsvc.Settings(e.db).Set(e.ctx, "plan.batch_cooking", "false"))
		e.exec(`UPDATE user_profile SET dietary_restrictions = ? WHERE id = 1`, chips)
		var cold []int64
		for _, r := range []struct{ name, role, leaf string }{
			{"Joghurt-Müsli", "standalone", "Naturjoghurt"},
			{"Caprese", "main", "Mozzarella"},
			{"Griechischer Salat", "main", "Feta"},
			{"Quarkbrot", "main", "Speisequark"},
		} {
			id := e.insert(`INSERT INTO foods (name, kind, role, reference_portions, prep_minutes, cook_minutes) VALUES (?, 'composed', ?, 1, 10, 0)`, r.name, r.role)
			leaf := e.insert(`INSERT INTO foods (name, kind, source, kcal_100g, protein_100g, fat_100g, carbs_100g) VALUES (?, 'leaf', 'manual', 250, 15, 15, 15)`, r.leaf)
			e.exec(`INSERT INTO food_components (parent_id, child_id, amount, unit, grams) VALUES (?, ?, 250, 'g', 250)`, id, leaf)
			cold = append(cold, id)
		}
		end := e.runs.end(e.generate(e.req()))
		require.NotEqual(t, airun.StatusError, end.Status, "%s %s", end.ErrorKey, end.Notes)
		var planned []int64
		for _, p := range e.window() {
			for _, c := range p.Components {
				planned = append(planned, c.FoodID)
			}
		}
		return e, cold, planned
	}

	_, cold, planned := coldWeek(`[]`)
	require.True(t, slices.ContainsFunc(cold, func(id int64) bool { return slices.Contains(planned, id) }),
		"without the chip the week plans a no-heat recipe: %v", planned)

	e, cold, planned := coldWeek(`["Milch"]`)
	require.NotEmpty(t, planned)
	for _, id := range cold {
		assert.NotContains(t, planned, id, "a no-heat recipe holding milk is never planned")
	}
	s := e.weekState(0)
	for _, id := range planned {
		assert.Empty(t, s.Foods[id].Allergens, "no cold fill holds a listed allergen: %d", id)
	}
	assert.Empty(t, only(planning.Check(s, planning.WindowTarget(s)), "H5"))
}

func TestService_AChipNamingNoAllergenChangesNothing(t *testing.T) {
	without := allergenEnv(t, `[]`).generateWeek(0)
	e := allergenEnv(t, `["no pork", "spicy"]`)
	assert.Equal(t, without, e.generateWeek(0))
	s := e.weekState(0)
	assert.Nil(t, s.Profile.Allergens)
	assert.False(t, s.Foods[e.mains[3]].Never)
}

// The user's word on an ingredient decides the week: Ketchup they say holds
// celery keeps its dishes out for a celery chip, and a cold cut whose source
// name names egg comes back once they say it holds none. A word about a group
// no chip lists changes no plan.
func TestService_TheUsersWordOnAnIngredientDecidesTheWeek(t *testing.T) {
	testhelper.Slow(t, "generates four weeks")
	run := func(ketchup, coldCut map[string]*bool) (*svcEnv, []int64) {
		t.Helper()
		e := newSvcEnv(t)
		leaf := func(name string) int64 {
			return e.insert(`INSERT INTO foods (name, kind, source, kcal_100g, protein_100g, fat_100g, carbs_100g) VALUES (?, 'leaf', 'manual', 300, 10, 20, 20)`, name)
		}
		ids := []int64{leaf("Ketchup"), leaf("Veganer Aufschnitt")}
		e.exec(`INSERT INTO food_names (food_id, lang, name) VALUES (?, 'de', 'Veganer Aufschnitt'), (?, 'source', 'Luncheon slices with egg')`, ids[1], ids[1])
		for i, main := range e.mains {
			e.exec(`INSERT INTO food_components (parent_id, child_id, amount, unit, grams) VALUES (?, ?, 40, 'g', 40)`, main, ids[i%2])
		}
		e.exec(`UPDATE user_profile SET dietary_restrictions = '["Sellerie", "Eier"]' WHERE id = 1`)
		for i, words := range []map[string]*bool{ketchup, coldCut} {
			if words != nil {
				_, err := sqlite.NewFoodRepo(e.db).SetAllergens(e.ctx, ids[i], words)
				require.NoError(t, err)
			}
		}
		return e, plannedMains(e.generateWeek(0))
	}
	// planned counts the planned dishes with ketchup and with the cold cut.
	planned := func(e *svcEnv, mains []int64) (n [2]int) {
		for i, id := range e.mains {
			if slices.Contains(mains, id) {
				n[i%2]++
			}
		}
		return n
	}
	yes, no := true, false

	e, first := run(nil, nil)
	n := planned(e, first)
	assert.NotZero(t, n[0], "no name of ketchup names celery")
	assert.Zero(t, n[1], "a stored name of the cold cut names egg")

	_, same := run(map[string]*bool{"lupin": &yes}, nil)
	assert.Equal(t, first, same)

	e, mains := run(nil, map[string]*bool{"egg": &no})
	assert.NotZero(t, planned(e, mains)[1], "denied, so its dishes are back")

	e, mains = run(map[string]*bool{"celery": &yes}, map[string]*bool{"egg": &no})
	n = planned(e, mains)
	assert.Zero(t, n[0], "the user says ketchup holds celery")
	assert.NotZero(t, n[1])
	s := e.weekState(0)
	assert.Equal(t, "Ketchup", s.Foods[e.mains[0]].Allergens["celery"])
	assert.NotContains(t, s.Foods[e.mains[1]].Allergens, "egg")
	assert.Empty(t, only(planning.Check(s, planning.WindowTarget(s)), "H5"))
}

// food.AllergensIn lists every holder; the check still names the first one.
func TestWithHousehold_NamesTheFirstIngredientHoldingAnAllergen(t *testing.T) {
	d := food.Detailed{Ingredients: []food.LeafName{
		{ID: 1, Name: "Ketchup", Said: map[string]bool{"celery": true}}, {ID: 2, Name: "Gemüsebrühe"},
	}}
	ff := planning.WithHousehold(planning.FoodFacts{ID: 9, Name: "Pfanne"}, d, nil, planning.Profile{})
	assert.Equal(t, "Ketchup", ff.Allergens["celery"])
	assert.Equal(t, "Gemüsebrühe", ff.Allergens["gluten"])
}
