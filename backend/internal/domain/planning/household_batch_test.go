package planning_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/domain/planning"
	"github.com/jaltszeimer/plantry/backend/internal/domain/plate"
	"github.com/jaltszeimer/plantry/backend/internal/domain/slot"
	"github.com/jaltszeimer/plantry/backend/internal/testhelper"
)

// cookedYesterday cooks a pinned batch of four portions of food for the dinner
// before the window: three of them are left for the week.
func (e *svcEnv) cookedYesterday(food int64) int64 {
	e.t.Helper()
	p := e.userPlate(svcToday, e.dinner, food)
	id := *p.Components[0].CookSessionID
	_, err := e.plates.SetSessionPortions(e.ctx, id, plate.SessionPortions{Portions: 4})
	require.NoError(e.t, err)
	return id
}

// mealsOf lists the window's meals that eat batch id.
func (e *svcEnv) mealsOf(id int64) []string {
	var out []string
	for k, p := range e.window() {
		for _, c := range p.Components {
			if c.CookSessionID != nil && *c.CookSessionID == id {
				out = append(out, k)
			}
		}
	}
	return out
}

// A batch cooked before the household's rules changed is no food for the plan
// any more: the week saves without it, the batch keeps its portions, and the
// note says why its rest is not planned. Before, the plan served it and the
// run ended with nothing saved (error.plan.hard_rule_open).
func TestService_ABatchTheHouseholdMustNotEatIsNotPlanned(t *testing.T) {
	testhelper.Slow(t, "plans a week per rule; one goroutine, nothing for -race to find")
	for _, c := range []struct {
		name, rule string
		main       int // Main 04 holds peanut butter, Main 05 beef
		note       string
	}{
		{
			"allergen", `UPDATE user_profile SET dietary_restrictions = '["peanuts"]' WHERE id = 1`, 3,
			"The rest of Main 04 is not planned: it holds Erdnussbutter, which your allergies list (peanuts).",
		},
		{
			"never item", `INSERT INTO never_items (food_id) SELECT id FROM foods WHERE name = 'Erdnussbutter'`, 3,
			"The rest of Main 04 is not planned: it is or holds Erdnussbutter, which you never eat.",
		},
		{
			"diet type", `UPDATE user_profile SET diet_type = 'vegetarian' WHERE id = 1`, 4,
			"The rest of Main 05 is not planned: it does not suit your diet.",
		},
		{
			"no meat days", `UPDATE user_profile SET meat_days_per_week_max = 0 WHERE id = 1`, 4,
			"The rest of Main 05 is not planned: it holds meat, and you plan no meat days.",
		},
		{
			"German", `UPDATE user_profile SET dietary_restrictions = '["Erdnüsse"]', locale = 'de' WHERE id = 1`, 3,
			"Der Rest des Gerichts Main 04 ist nicht eingeplant: es enthält Erdnussbutter, das bei deinen Allergien steht (Erdnüsse).",
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := allergenEnv(t, `[]`)
			batch := e.cookedYesterday(e.mains[c.main])
			e.exec(c.rule)
			end := e.ok(e.generate(e.req()))
			assert.Empty(t, e.mealsOf(batch))
			assert.Len(t, e.window(), 21, "every meal is planned")
			assert.Empty(t, only(planning.Check(e.weekState(0), planning.WindowTarget(e.weekState(0))), "H5"))
			assert.Contains(t, end.Notes, c.note)
			v, err := e.plates.Session(e.ctx, batch)
			require.NoError(t, err)
			assert.InDelta(t, 4, v.Portions, 1e-9, "the batch itself stays as it is")
		})
	}
}

// On a day whose one cooking time a pinned meal uses, a batch is the last
// resort for the meals before it: with no meat days a batch holding meat is not
// even that. Before, the plan served it there and nothing was saved.
func TestService_ABatchWithMeatIsNoLastResortWithoutMeatDays(t *testing.T) {
	e := newSvcEnv(t)
	batch := e.cookedYesterday(e.mains[4])
	e.userPlate(sat, e.dinner, e.mains[5])
	e.exec(`UPDATE user_profile SET meat_days_per_week_max = 0 WHERE id = 1`)
	end := finished(t, e, e.generate(e.req()))
	assert.Empty(t, e.mealsOf(batch))
	assert.Empty(t, only(planning.Check(e.weekState(0), planning.WindowTarget(e.weekState(0))), "H5"))
	assert.Contains(t, end.Notes, "The rest of Main 05 is not planned")
}

// The household may eat the batch: its rest feeds the week's first meals. A
// chip set afterwards leaves those meals as they are (pinned like their batch),
// the week planned again saves, and nothing new eats the batch.
func TestService_MealsThatAlreadyEatABatchStayWhenItIsListed(t *testing.T) {
	e := allergenEnv(t, `[]`)
	batch := e.cookedYesterday(e.mains[3])
	end := e.ok(e.generate(e.req()))
	eaten := e.mealsOf(batch)
	require.Len(t, eaten, 3)
	assert.NotContains(t, end.Notes, "is not planned")

	_, err := e.plates.SetSessionPortions(e.ctx, batch, plate.SessionPortions{Portions: 6})
	require.NoError(t, err)
	e.exec(`UPDATE user_profile SET dietary_restrictions = '["peanuts"]' WHERE id = 1`)
	end = finished(t, e, e.generate(e.req()))
	assert.ElementsMatch(t, eaten, e.mealsOf(batch))
	assert.Contains(t, end.Notes, "The plan does not change a routine or kept meal")
	assert.Contains(t, end.Notes, "The rest of Main 04 is not planned")
}

// Planning one day again leaves the batch out too.
func TestService_ADayReplanLeavesOutABatchTheHouseholdMustNotEat(t *testing.T) {
	e := allergenEnv(t, `["peanuts"]`)
	e.ok(e.generate(e.req()))
	batch := e.cookedYesterday(e.mains[3])
	end := finished(t, e, e.regenerate(planning.Scope{Kind: planning.ScopeDay, Date: day(sat)}))
	assert.Empty(t, e.mealsOf(batch))
	assert.Contains(t, end.Notes, "The rest of Main 04 is not planned")
}

// Cooking on Wednesday and Sunday, the week cooks for the next Saturday too.
// When that dish goes on the never list, the next week's note does not also say
// that nothing cooked last week is left: the batch is there, and named.
func TestService_CookDaysNoteWithABatchTheHouseholdMustNotEat(t *testing.T) {
	for locale, want := range map[string]struct{ days, none, rest string }{
		"en": {"stay empty. These days come before this week's first cooking day.", "nothing cooked last week is left", " is not planned: it is or holds "},
		"de": {"bleiben leer. Diese Tage liegen vor dem ersten Kochtag dieser Woche.", "nichts Gekochtes", " ist nicht eingeplant: es ist oder enthält "},
	} {
		t.Run(locale, func(t *testing.T) {
			e := newSvcEnv(t)
			e.exec(`UPDATE user_profile SET cook_days = 68, locale = ? WHERE id = 1`, locale)
			first := finished(t, e, e.generate(e.req()))
			require.Contains(t, first.Notes, want.none, "the first week has no batch of the week before")

			var dish int64
			wed := e.start.AddDate(0, 0, 4).Format(time.DateOnly)
			require.NoError(t, e.db.QueryRow(`SELECT food_id FROM cook_sessions WHERE cook_date = ? AND cook_slot_id = ?`, wed, e.lunch).Scan(&dish))
			e.exec(`INSERT INTO never_items (food_id) VALUES (?)`, dish)
			e.start = e.start.AddDate(0, 0, 7)
			second := finished(t, e, e.generate(e.req()))
			assert.Contains(t, second.Notes, want.rest)
			assert.Contains(t, second.Notes, want.days)
			assert.NotContains(t, second.Notes, want.none)
		})
	}
}

// The planner reads the batch as one with nothing left, in the fridge and in
// the freezer, for lunches, dinners and breakfasts alike: the same plan.
func TestHeuristic_ABatchTheHouseholdMustNotEatHasNothingLeft(t *testing.T) {
	for _, c := range []struct {
		name string
		food int64
		set  func(s *planning.State, ss *planning.Session)
	}{
		{"fridge", 104, func(*planning.State, *planning.Session) {}},
		{"freezer", 104, func(s *planning.State, ss *planning.Session) {
			s.Settings.FreezingEnabled = true
			f := s.Foods[ss.FoodID]
			f.Freezable = true
			s.Foods[ss.FoodID] = f
			ss.CookDate, ss.FrozenPortions = day("2026-10-20"), 3
		}},
		{"breakfast", oats, func(*planning.State, *planning.Session) {}},
	} {
		t.Run(c.name, func(t *testing.T) {
			plan := func(portions float64, never bool) (planning.Proposal, int) {
				s := batchCooker()
				s.SlotKind = map[int64]slot.Kind{breakfast: slot.KindLight}
				ss := persistedSession(7, c.food, "2026-11-06", dinner, 4, true)
				c.set(&s, &ss)
				ss.Portions = portions
				ss.FrozenPortions = min(ss.FrozenPortions, portions-1)
				s.Sessions = []planning.Session{ss}
				s.Plates = append(s.Plates, persisted(70, ss.CookDate.Format("2006-01-02"), dinner, true, c.food, 7))
				f := s.Foods[c.food]
				f.Never = never
				s.Foods[c.food] = f
				p := choose(t, planning.ChooseInput{State: s, Target: windowTarget(s)})
				n := 0
				for _, pp := range p.Plates {
					if pp.Components[0].SessionID == 7 {
						n++
					}
				}
				return p, n
			}
			_, eaten := plan(4, false)
			require.Positive(t, eaten, "allowed, the batch feeds meals")
			got, eaten := plan(4, true)
			assert.Zero(t, eaten)
			want, _ := plan(1, true)
			assert.Equal(t, want, got)
		})
	}
}

// The model is not told to eat such a batch first.
func TestLLMChooser_IsNotOfferedABatchTheHouseholdMustNotEat(t *testing.T) {
	const offer = "Fixed sessions with portions left (eat them first)"
	for never, offered := range map[bool]bool{false: true, true: false} {
		e := newLLMEnv(t)
		e.cookedYesterday(e.mains[3])
		if never {
			e.exec(`INSERT INTO never_items (food_id) VALUES (?)`, e.mains[3])
		}
		e.gen(submit(t, "tu_1", e.validPlan()))
		reqs := e.client.Requests()
		require.NotEmpty(t, reqs)
		if offered {
			assert.Contains(t, reqs[0].System, offer)
		} else {
			assert.NotContains(t, reqs[0].System, offer)
		}
	}
}
