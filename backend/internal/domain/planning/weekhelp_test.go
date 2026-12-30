package planning_test

import (
	"fmt"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/domain/availability"
	"github.com/jaltszeimer/plantry/backend/internal/domain/diet"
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

// The library's protein is told when at most half of the mains have it.
func TestHelpWeek_LibraryProtein(t *testing.T) {
	low := verdictDay{1800, 40}
	s := helpState(low, low, low, low, fitDay, fitDay, fitDay) // 3 of 7 dishes have the 70 g in 1800 kcal
	s.Profile.DietType = profile.DietVegan
	for id, class := range map[int64]diet.Class{roast: "omnivore", quark: "unknown"} {
		addMain(s, id, 600, 60)
		f := s.Foods[id]
		f.DietClass = class
		s.Foods[id] = f // not known to be eaten here: does not count
	}
	want := func(enough, mains int) []planning.WeekCause {
		return []planning.WeekCause{{Code: planning.CauseLibraryProtein, Params: map[string]any{"enough": enough, "mains": mains}}}
	}
	assert.Equal(t, want(3, 7), helpWeek(s, nil).Causes)
	addMain(s, 60, 600, 60)
	assert.Equal(t, want(4, 8), helpWeek(s, nil).Causes)
	addMain(s, 61, 600, 60)
	assert.Empty(t, helpWeek(s, nil).Causes, "5 of 9: the library is not short of it")
}

// Without an energy goal no day is judged, whatever the protein goal.
func TestHelpWeek_NoEnergyGoal(t *testing.T) {
	s := helpState(week7(map[int]verdictDay{0: {1500, 40}})...)
	s.Profile.KcalTarget, s.Profile.ProteinGPerKg = nil, f64(1.6)
	h := helpWeek(s, nil)
	assert.Empty(t, h.Ways)
	assert.Empty(t, h.Causes)
}

func kinds(h planning.WeekHelp) []string {
	out := []string{}
	for _, w := range h.Ways {
		out = append(out, w.Kind)
	}
	return out
}

// A dish the household must not eat, by a rule newer than the plan, gets no
// other portion, neither a larger nor a smaller one.
func TestHelpWeek_NoPortionOfAForbiddenDish(t *testing.T) {
	dish := func(change func(f *planning.FoodFacts)) func(s *planning.State) {
		return func(s *planning.State) {
			f := s.Foods[100]
			change(&f)
			s.Foods[100] = f
		}
	}
	for name, forbid := range map[string]func(s *planning.State){
		"allergen": func(s *planning.State) {
			s.Profile.Allergens = map[string]string{"nuts": "nuts"}
			dish(func(f *planning.FoodFacts) { f.Allergens = map[string]string{"nuts": "walnuts"} })(s)
		},
		"never item": dish(func(f *planning.FoodFacts) { f.Never, f.NeverItem = true, "dish" }),
		"diet": func(s *planning.State) {
			s.Profile.DietType = profile.DietVegan
			dish(func(f *planning.FoodFacts) { f.DietClass = "omnivore" })(s)
		},
		"food rule": func(s *planning.State) {
			dish(func(f *planning.FoodFacts) { f.Name = "Liver" })(s)
			*s = s.WithFoodRules([]planning.FoodRule{{Food: "liver", Standing: true}})
		},
	} {
		for _, kcal := range []float64{1500, 2060} {
			t.Run(fmt.Sprintf("%s %.0f", name, kcal), func(t *testing.T) {
				s := helpState(week7(map[int]verdictDay{0: {kcal, 75}})...)
				require.Equal(t, []string{planning.WeekWayPortion}, kinds(helpWeek(s, nil)))
				forbid(&s)
				assert.NotContains(t, kinds(helpWeek(s, nil)), planning.WeekWayPortion)
			})
		}
	}
}

// Nobody eats at an away cell, whatever still lies there.
func TestHelpWeek_NoWayOnAnAwayCell(t *testing.T) {
	s := addQuark(helpState(week7(map[int]verdictDay{0: {1500, 75}})...))
	require.Equal(t, breakfast, helpWeek(s, nil).Ways[0].SlotID)
	setMode(&s, cell(sat, breakfast), availability.ModeNone)
	for _, w := range helpWeek(s, nil).Ways {
		assert.NotEqual(t, breakfast, w.SlotID, "%+v", w)
	}
	for _, slot := range []int64{lunch, dinner} {
		setMode(&s, cell(sat, slot), availability.ModeNone)
	}
	assert.Empty(t, helpWeek(s, nil).Ways)
}

// A pot cooked before today does not grow: a larger portion, or a meal more, is
// only there when the pot has it left.
func TestHelpWeek_ACookedPotDoesNotGrow(t *testing.T) {
	pot := func(portions float64, today string) planning.State {
		s := helpState(week7(map[int]verdictDay{1: {1500, 75}})...)
		s.Today = day(today)
		s.Sessions = slices.DeleteFunc(s.Sessions, func(x planning.Session) bool { return x.FoodID == 101 })
		s.Sessions = append(s.Sessions, persistedSession(90, 101, sat, dinner, portions, false))
		for i := range s.Plates {
			if s.Plates[i].Date.Equal(day(sun)) {
				s.Plates[i].Components[0].SessionID = 90
			}
		}
		return s
	}
	assert.Equal(t, []string{planning.WeekWayPortion}, kinds(helpWeek(pot(3, sat), nil)), "still to be cooked")
	assert.Equal(t, []string{planning.WeekWayPortion}, kinds(helpWeek(pot(3.25, sun), nil)), "a quarter is left")
	assert.NotContains(t, kinds(helpWeek(pot(3, sun), nil)), planning.WeekWayPortion)

	// Monday's meal joining Saturday's pot, which exactly feeds Sunday.
	s := pot(3, sun)
	for id, d := range map[int64]verdictDay{101: {1800, 105}, 102: {1800, 55}} {
		f := s.Foods[id]
		f.Macros = addMain(s, 60, d.kcal/3, d.protein/3).Foods[60].Macros
		delete(s.Foods, 60)
		s.Foods[id] = f
	}
	s.Settings.VarietyWeeks = 0
	s.Settings.MaxDishMealsPerWeek = 7
	joins := func(h planning.WeekHelp) bool {
		return slices.ContainsFunc(h.Ways, func(w planning.WeekWay) bool { return w.Ops[0].SessionID != nil })
	}
	assert.False(t, joins(helpWeek(s, nil)))
	s.Today = day(sat)
	assert.True(t, joins(helpWeek(s, nil)), "still to be cooked")
}

// A side cooked with a meal is a dish of its cooking time like the others: two
// are the most.
func TestHelpWeek_NoThirdDishOnACookingTime(t *testing.T) {
	s := helpState(week7(map[int]verdictDay{0: {1600, 53}})...)
	beans := recipe(potatoes, "Beans", food.RoleSideProtein, "vegan", 150)
	beans.Macros = nutrition.Macros{Kcal: 150, Protein: 14, Fat: 4, Carbs: 14}
	s.Foods[potatoes] = beans
	s.Foods[broccoli] = recipe(broccoli, "Broccoli", food.RoleSideVeg, "vegan", 20)
	h := helpWeek(s, nil)
	require.Equal(t, []string{planning.WeekWayAdd}, kinds(h))
	require.Equal(t, "Beans", h.Ways[0].Food)
	for i := range s.Plates {
		if p := &s.Plates[i]; p.Date.Equal(day(sat)) {
			sid := 90 + p.SlotID
			s.Sessions = append(s.Sessions, persistedSession(sid, broccoli, sat, p.SlotID, 1, false))
			p.Components = append(p.Components, planning.Component{ID: 900 + sid, FoodID: broccoli, Portions: f64(1), SessionID: sid, Position: plate.PositionSide})
		}
	}
	assert.NotContains(t, kinds(helpWeek(s, nil)), planning.WeekWayAdd)
}

// A figure of the week that is out of its range gets no worse, not even by a
// step too small to be told.
func TestHelpWeek_AnOpenWeekFigureGetsNoWorse(t *testing.T) {
	days := week7(map[int]verdictDay{0: {2060, 80}})
	assert.Equal(t, []string{planning.WeekWayPortion}, kinds(helpWeek(helpState(days...), nil)))
	for i := range days[1:] {
		days[i+1].protein = 63.5 // the day is fine, the week needs 66.5 g
	}
	_, week, _ := verdicts(helpState(days...), nil)
	require.Equal(t, planning.FigureLow, figure(t, week.Verdict, planning.QuantityProtein).State)
	assert.Empty(t, helpWeek(helpState(days...), nil).Ways, "a gram a day less")
}

// At most 25 candidates of a kind are tried for a day.
func TestHelpWeek_TriesTheBest25(t *testing.T) {
	week := func(blockers int64) planning.State {
		s := helpState(week7(map[int]verdictDay{0: {1800, 55}})...)
		// One meat day a week, and Sunday is it: meat on Saturday breaks the rule.
		s.Profile.MeatDaysPerWeekMax = intp(1)
		f := s.Foods[101]
		f.DietClass = "omnivore"
		s.Foods[101] = f
		for i := range blockers {
			addMain(s, 200+i, 600, 60)
			f := s.Foods[200+i]
			f.DietClass = "omnivore"
			s.Foods[200+i] = f
		}
		// Breakfast and lunch are the user's own: one meal to change.
		for i := range s.Plates {
			s.Plates[i].Confirmed = s.Plates[i].SlotID != dinner
		}
		return addMain(s, 300, 600, 60)
	}
	assert.Equal(t, []string{planning.WeekWayMain}, kinds(helpWeek(week(24), nil)))
	assert.Empty(t, helpWeek(week(25), nil).Ways)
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
