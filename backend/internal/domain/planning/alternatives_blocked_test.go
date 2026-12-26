package planning_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/domain/food"
	"github.com/jaltszeimer/plantry/backend/internal/domain/planning"
	"github.com/jaltszeimer/plantry/backend/internal/domain/plate"
	"github.com/jaltszeimer/plantry/backend/internal/domain/profile"
)

// oneCookSunday is altState with one cooking time a day, today Sunday and a
// soup cooked at Sunday dinner: a fresh main at Sunday lunch is the day's
// second cooking time (H2), and Saturday is past, so nothing cooks there.
func oneCookSunday() planning.State {
	s := altState()
	s.Today = day(sun)
	s.Settings.MaxCookOccasionsPerDay = 1
	s.Sessions = append(s.Sessions, persistedSession(5, soup, sun, dinner, 1, false))
	p := persisted(13, sun, dinner, false, soup, 5)
	p.Components[0].Position = plate.PositionMain
	s.Plates = append(s.Plates, p)
	return s
}

func blockedBy(t *testing.T, list []planning.Alternative, foodID int64) planning.Alternative {
	t.Helper()
	for _, a := range list {
		if a.FoodID == foodID {
			return a
		}
	}
	require.Failf(t, "not blocked", "food %d is not in %v", foodID, altIDs(list))
	return planning.Alternative{}
}

// A candidate that would break a hard rule is listed with the issue it would
// open when the caller asks for the blocked ones, and only then.
func TestAlternatives_BlockedCarryTheIssueTheyOpen(t *testing.T) {
	s := oneCookSunday()
	req := planning.AltRequest{PlateID: altSunLunch, What: planning.AltMain}

	plain, err := planning.Alternatives(s, windowTarget(s), req)
	require.NoError(t, err)
	assert.Nil(t, plain.Blocked, "a caller that did not ask gets no rule-breaking option")

	req.Blocked = true
	res, err := planning.Alternatives(s, windowTarget(s), req)
	require.NoError(t, err)
	assert.Equal(t, altIDs(plain.Alternatives), altIDs(res.Alternatives), "the clean list is the same")
	a := blockedBy(t, res.Blocked, lasagne)
	assert.Equal(t, planning.SourceFresh, a.Source)
	require.Len(t, a.Breaks, 1)
	is := a.Breaks[0]
	assert.Equal(t, "H2", is.Rule)
	assert.Equal(t, planning.CodeTooManyCookOccasions, is.Code)
	assert.Equal(t, planning.SeverityViolation, is.Severity)
	assert.Equal(t, sun, is.Date)
	assert.EqualValues(t, 2, is.Params["count"])
	assert.EqualValues(t, 1, is.Params["max"])
	assert.Empty(t, is.Options)
	require.NotEmpty(t, a.Ops, "a blocked dish can still be applied")
	assert.Equal(t, "swap", a.Ops[0].Op)
	for _, b := range res.Blocked {
		assert.NotEmpty(t, b.Breaks, "%s", b.Name)
		assert.NotContains(t, altIDs(res.Alternatives), b.FoodID, "a dish with a clean way is not blocked")
	}
}

// Asking for the blocked candidates changes nothing about the clean ones:
// same dishes, same order, same content.
func TestAlternatives_BlockedLeavesTheCleanListAlone(t *testing.T) {
	for _, s := range []planning.State{altState(), oneCookSunday()} {
		for _, p := range s.Plates {
			req := planning.AltRequest{PlateID: p.ID, What: planning.AltMain, Limit: 10}
			plain, err := planning.Alternatives(s, windowTarget(s), req)
			require.NoError(t, err)
			req.Blocked = true
			with, err := planning.Alternatives(s, windowTarget(s), req)
			require.NoError(t, err)
			want, err := json.Marshal(plain.Alternatives)
			require.NoError(t, err)
			got, err := json.Marshal(with.Alternatives)
			require.NoError(t, err)
			assert.JSONEq(t, string(want), string(got), "plate %d", p.ID)
			assert.LessOrEqual(t, len(with.Blocked), 10)
		}
	}
}

// Replacing the main of a batch's cooking meal moves the cook to the batch's
// next meal when the change is saved (R1). The list foresees it: where that
// gives the next day a second cooking time, the candidate is blocked by it.
func TestAlternatives_ForeseesTheReanchorOfTheReplacedBatch(t *testing.T) {
	s := altState()
	s.Today = day(sat)
	// Saturday dinner cooks the chili Sunday lunch eats; Sunday dinner cooks
	// soup and Sunday allows one cooking time. Without the chili on Saturday
	// its cook moves to Sunday lunch.
	s.Settings.MaxCookOccasionsPerDay = 1
	s.Sessions = []planning.Session{
		persistedSession(1, chili, sat, dinner, 2, false),
		persistedSession(5, soup, sun, dinner, 1, false),
	}
	main := func(p planning.Plate) planning.Plate {
		p.Components[0].ID, p.Components[0].Position = p.ID*10, plate.PositionMain
		return p
	}
	s.Plates = []planning.Plate{
		main(persisted(altSatDinner, sat, dinner, false, chili, 1)),
		main(persisted(altSunLunch, sun, lunch, false, chili, 1)),
		main(persisted(13, sun, dinner, false, soup, 5)),
	}
	res, err := planning.Alternatives(s, windowTarget(s), planning.AltRequest{PlateID: altSatDinner, What: planning.AltMain, Limit: 10, Blocked: true})
	require.NoError(t, err)
	assert.Empty(t, res.Alternatives, "every replacement moves the chili cook to Sunday")
	a := blockedBy(t, res.Blocked, curry)
	require.Len(t, a.Breaks, 1)
	assert.Equal(t, planning.CodeTooManyCookOccasions, a.Breaks[0].Code)
	assert.Equal(t, sun, a.Breaks[0].Date, "the day the cook moves to")
	assert.EqualValues(t, 2, a.Breaks[0].Params["count"])

	// A batch cooked ahead stays where it is: the chili cooked at Saturday
	// lunch, with nothing eaten there, does not move.
	s.Sessions[0].CookSlotID = lunch
	res, err = planning.Alternatives(s, windowTarget(s), planning.AltRequest{PlateID: altSatDinner, What: planning.AltMain, Limit: 10, Blocked: true})
	require.NoError(t, err)
	for _, b := range res.Blocked {
		for _, is := range b.Breaks {
			assert.NotEqual(t, sun, is.Date, "%s: no cook moves to Sunday", b.Name)
		}
	}
}

// A dish outside the household's diet breaks a hard rule of the user (H5):
// it is blocked with that reason, after the dishes this meal's plan blocks.
// A food the household never eats and one of unknown diet stay out.
func TestAlternatives_BlockedByTheHouseholdDiet(t *testing.T) {
	s := oneCookSunday()
	s.Profile.DietType = profile.DietVegetarian
	veg := s.Foods[chili]
	veg.DietClass = "vegetarian" // the plate itself fits the diet
	s.Foods[chili] = veg
	const steak, never int64 = 50, 51
	s.Foods[steak] = recipe(steak, "Steak", food.RoleMain, "omnivore", 700)
	nf := recipe(never, "Liver", food.RoleMain, "vegetarian", 500)
	nf.Never = true
	s.Foods[never] = nf

	res, err := planning.Alternatives(s, windowTarget(s), planning.AltRequest{PlateID: altSunLunch, What: planning.AltMain, Blocked: true})
	require.NoError(t, err)
	a := blockedBy(t, res.Blocked, steak)
	codes := make([]string, len(a.Breaks))
	for i, is := range a.Breaks {
		codes[i] = is.Code
	}
	assert.Contains(t, codes, planning.CodeDietIncompatible)
	assert.Equal(t, steak, res.Blocked[len(res.Blocked)-1].FoodID, "after the dishes the plan blocks")
	assert.NotContains(t, altIDs(res.Blocked), never)
	assert.NotContains(t, altIDs(res.Blocked), stew, "an unknown diet is no broken rule")
	assert.NotContains(t, altIDs(res.Alternatives), steak)

	plain, err := planning.Alternatives(s, windowTarget(s), planning.AltRequest{PlateID: altSunLunch, What: planning.AltMain})
	require.NoError(t, err)
	assert.Equal(t, altIDs(plain.Alternatives), altIDs(res.Alternatives), "the clean list is the same")

	// With nothing clean left, the dishes the diet blocks are no candidates
	// of the empty reason.
	for _, req := range []planning.AltRequest{{}, {Blocked: true}} {
		req.PlateID, req.What, req.Constraints.Search = altSunLunch, planning.AltMain, "steak"
		res, err := planning.Alternatives(s, windowTarget(s), req)
		require.NoError(t, err)
		require.NotNil(t, res.EmptyReason)
		assert.Zero(t, res.EmptyReason.Candidates)
	}
}
