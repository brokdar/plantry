package planning_test

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/domain/availability"
	"github.com/jaltszeimer/plantry/backend/internal/domain/food"
	"github.com/jaltszeimer/plantry/backend/internal/domain/nutrition"
	"github.com/jaltszeimer/plantry/backend/internal/domain/planning"
	"github.com/jaltszeimer/plantry/backend/internal/domain/plate"
	"github.com/jaltszeimer/plantry/backend/internal/domain/profile"
)

const (
	quark int64 = 50 // no-cook protein food
	roast int64 = 51 // main with much protein
)

// helpState is verdictState with components that can be edited, and none of
// the other foods of baseState.
func helpState(days ...verdictDay) planning.State {
	s := verdictState(days...)
	for _, id := range []int64{chili, curry, rice, soup, oats, stew, egg, bacon} {
		delete(s.Foods, id)
	}
	for i := range s.Plates {
		c := &s.Plates[i].Components[0]
		c.ID, c.Position = 1000+s.Plates[i].ID, plate.PositionMain
	}
	return s
}

func addQuark(s planning.State) planning.State {
	s.Foods[quark] = planning.FoodFacts{
		ID: quark, Name: "Quark", Kind: food.KindLeaf, LeafRole: food.RoleSideProtein, DietClass: "vegetarian", NoCook: true, NutritionComplete: true,
		Macros: nutrition.Macros{Kcal: 63, Protein: 11, Fat: 0.2, Carbs: 4},
	}
	return s
}

func addMain(s planning.State, id int64, kcal, protein float64) planning.State {
	s.Foods[id] = planning.FoodFacts{
		ID: id, Name: "Roast", Kind: food.KindComposed, Role: food.RoleMain, DietClass: "vegan", NutritionComplete: true, ReferencePortions: 4,
		Macros: nutrition.Macros{Kcal: kcal, Protein: protein, Fat: kcal * 0.3 / 9, Carbs: (kcal*0.7 - protein*4) / 4},
	}
	return s
}

// dropMeal takes a meal and its cook out of s.
func dropMeal(s *planning.State, date string, slot int64) {
	s.Plates = slices.DeleteFunc(s.Plates, func(p planning.Plate) bool { return p.Cell().Equal(cell(date, slot)) })
	s.Sessions = slices.DeleteFunc(s.Sessions, func(x planning.Session) bool { return x.CookCell().Equal(cell(date, slot)) })
}

func helpWeek(s planning.State, acc planning.Accepted) planning.WeekHelp {
	return planning.HelpWeek(s, windowTarget(s), acc)
}

func wayDates(h planning.WeekHelp) []string {
	out := []string{}
	for _, w := range h.Ways {
		out = append(out, w.Date)
	}
	return out
}

// A day under its range has one way: of the first kind that brings the day
// into range.
func TestHelpWeek_OneChangeByKind(t *testing.T) {
	lowProtein := week7(map[int]verdictDay{0: {1800, 55}}) // 63 g is the least
	t.Run("a portion goes before a food added", func(t *testing.T) {
		s := addQuark(helpState(week7(map[int]verdictDay{0: {1500, 75}})...))
		h := helpWeek(s, nil)
		require.Len(t, h.Ways, 1)
		w := h.Ways[0]
		assert.Equal(t, planning.WeekWayPortion, w.Kind)
		assert.Equal(t, sat, w.Date)
		assert.EqualValues(t, 100, w.FoodID)
		assert.Equal(t, "Dish", w.Food)
		assert.Equal(t, []any{1.0, 1.25, "portion"}, []any{w.From, w.To, w.Unit}, "the smallest step that is enough")
		assert.InDelta(t, 1500, w.DayBefore.Kcal, 1)
		assert.InDelta(t, 1625, w.DayAfter.Kcal, 1)
		assert.Equal(t, planning.VerdictFits, w.WeekStateAfter)
		require.Len(t, w.Ops, 1)
		assert.Equal(t, 1000+w.PlateID, *w.Ops[0].PlateComponentID)
		assert.Empty(t, h.Causes, "energy only: no cause is known")
	})
	t.Run("a day over its range gets a smaller portion", func(t *testing.T) {
		h := helpWeek(helpState(week7(map[int]verdictDay{0: {2060, 75}})...), nil)
		require.Len(t, h.Ways, 1)
		assert.Equal(t, []any{1.0, 0.75}, []any{h.Ways[0].From, h.Ways[0].To})
	})
	t.Run("a protein food goes before another main", func(t *testing.T) {
		h := helpWeek(addMain(addQuark(helpState(lowProtein...)), roast, 600, 60), nil)
		require.Len(t, h.Ways, 1)
		w := h.Ways[0]
		assert.Equal(t, planning.WeekWayAdd, w.Kind)
		assert.Equal(t, quark, w.FoodID)
		assert.Equal(t, "g", w.Unit)
		assert.Zero(t, w.From)
		assert.GreaterOrEqual(t, w.DayAfter.ProteinG, 63.0)
		assert.Equal(t, "add", w.Ops[0].Op)
	})
	t.Run("another main", func(t *testing.T) {
		h := helpWeek(addMain(helpState(lowProtein...), roast, 600, 40), nil)
		require.Len(t, h.Ways, 1)
		w := h.Ways[0]
		assert.Equal(t, planning.WeekWayMain, w.Kind)
		assert.Equal(t, []int64{roast, 100}, []int64{w.FoodID, w.Replaces})
		assert.InDelta(t, 55-55.0/3+40, w.DayAfter.ProteinG, 0.1)
	})
	t.Run("another side", func(t *testing.T) {
		s := helpState(week7(map[int]verdictDay{0: {1600, 55}})...)
		plain := recipe(rice, "Rice", food.RoleSideStarch, "vegan", 200)
		plain.Macros = nutrition.Macros{Kcal: 200, Protein: 5, Fat: 6, Carbs: 31}
		s.Foods[rice] = plain
		beans := recipe(potatoes, "Beans", food.RoleSideStarch, "vegan", 200)
		beans.Macros = nutrition.Macros{Kcal: 200, Protein: 14, Fat: 6, Carbs: 22}
		s.Foods[potatoes] = beans
		s.Sessions = append(s.Sessions, persistedSession(90, rice, sat, dinner, 1, false))
		i := slices.IndexFunc(s.Plates, func(p planning.Plate) bool { return p.Cell().Equal(cell(sat, dinner)) })
		s.Plates[i].Components = append(s.Plates[i].Components, planning.Component{ID: 900, FoodID: rice, Portions: f64(1), SessionID: 90, Position: plate.PositionSide})
		h := helpWeek(s, nil)
		require.Len(t, h.Ways, 1)
		assert.Equal(t, planning.WeekWaySide, h.Ways[0].Kind)
		assert.Equal(t, []int64{potatoes, rice}, []int64{h.Ways[0].FoodID, h.Ways[0].Replaces})
	})
}

// At most three days get a way, the one furthest off first; days before today,
// pinned meals and figures the user keeps get none.
func TestHelpWeek_WhichDays(t *testing.T) {
	days := week7(map[int]verdictDay{0: {1560, 75}, 1: {1500, 75}, 2: {1440, 75}, 3: {1530, 75}})
	s := helpState(days...)
	assert.Equal(t, []string{mon, sun, tue}, wayDates(helpWeek(s, nil)))

	s.Today = day(mon)
	assert.Equal(t, []string{mon, tue}, wayDates(helpWeek(s, nil)), "a day that is over is left as it is")

	for i := range s.Plates {
		if s.Plates[i].Date.Equal(day(mon)) {
			s.Plates[i].Confirmed = true
		}
	}
	assert.Equal(t, []string{tue}, wayDates(helpWeek(s, nil)), "pinned meals stay")

	ev, _, _ := verdicts(s, nil)
	acc := planning.Accepted{}
	for _, is := range ev.Issues {
		if is.Date == tue {
			acc[planning.AcceptKey(is)] = planning.Acceptance{}
		}
	}
	require.NotEmpty(t, acc)
	h := helpWeek(s, acc)
	assert.Equal(t, []string{}, wayDates(h), "a day the user keeps is no open day")
	assert.NotNil(t, h.Causes)
}

// A change that brings its day into range but takes the week out of its own is
// no way.
func TestHelpWeek_OpensNothing(t *testing.T) {
	low, high := verdictDay{1500, 75}, verdictDay{1950, 75}
	assert.Len(t, helpWeek(helpState(low, fitDay, high, high, high, high, high), nil).Ways, 1, "the week has room")
	assert.Empty(t, helpWeek(helpState(low, high, high, high, high, high, high), nil).Ways, "125 kcal more and the week is over 1890 a day")

	// Sunday's dish has the protein Saturday lacks, but cooked on Saturday it
	// repeats on Sunday: the warning is on Sunday's cook, not on the change.
	s := helpState(week7(map[int]verdictDay{0: {1800, 55}, 1: {1800, 120}})...)
	for _, slot := range []int64{lunch, dinner} {
		dropMeal(&s, sun, slot)
		setMode(&s, cell(sun, slot), availability.ModeNone)
	}
	assert.Empty(t, helpWeek(s, nil).Ways)
	s.Settings.VarietyWeeks = 0
	assert.Len(t, helpWeek(s, nil).Ways, 1, "a household without the rule may repeat it")
}

// A food new on the plate says which label to read.
func TestHelpWeek_LabelToRead(t *testing.T) {
	s := addQuark(helpState(week7(map[int]verdictDay{0: {1800, 55}})...))
	s.Profile.Restrictions = []string{"nuts"}
	f := s.Foods[quark]
	f.Named = []food.LeafName{{Name: "Granola"}}
	s.Foods[quark] = f
	h := helpWeek(s, nil)
	require.Len(t, h.Ways, 1)
	assert.Equal(t, []planning.LabelCheck{{Name: "Granola", Allergens: []string{"nuts"}}}, h.Ways[0].CheckLabel)
}

func TestHelpWeek_LibraryProtein(t *testing.T) {
	low := week7(map[int]verdictDay{0: {1800, 40}, 1: {1800, 40}}) // 5 of 7 dishes have the 70 g in 1800 kcal
	s := addMain(helpState(low...), roast, 600, 60)
	s.Profile.DietType = profile.DietVegan
	f := s.Foods[roast]
	f.DietClass = "omnivore"
	s.Foods[roast] = f // not eaten here: does not count
	assert.Equal(t, []planning.WeekCause{{Code: planning.CauseLibraryProtein, Params: map[string]any{"enough": 5, "mains": 7}}}, helpWeek(s, nil).Causes)
}

func TestHelpWeek_MealsEmpty(t *testing.T) {
	s := helpState(week7(nil)...)
	s.Settings.MaxCookOccasionsPerDay = 2
	dropMeal(&s, tue, dinner)
	want := []planning.WeekCause{{Code: planning.CauseMealsEmpty, Params: map[string]any{"empty": 1, "cooks_per_day": 2, "batch": false, "cooking_days": 7}}}
	assert.Equal(t, want, helpWeek(s, nil).Causes, "both cooking times of Tuesday are used")

	dropMeal(&s, tue, lunch)
	assert.Empty(t, helpWeek(s, nil).Causes, "a cooking time is free: the settings are not why")

	setMode(&s, cell(tue, lunch), availability.ModeNone)
	s.Profile.CookDays = profile.CookDays(1) // Monday
	want[0].Params["cooking_days"] = 1
	assert.Equal(t, want, helpWeek(s, nil).Causes)
}
