package planning

import (
	"time"

	"github.com/jaltszeimer/plantry/backend/internal/domain/availability"
	"github.com/jaltszeimer/plantry/backend/internal/domain/diet"
	"github.com/jaltszeimer/plantry/backend/internal/domain/food"
	"github.com/jaltszeimer/plantry/backend/internal/domain/nutrition"
	"github.com/jaltszeimer/plantry/backend/internal/domain/plate"
	"github.com/jaltszeimer/plantry/backend/internal/domain/profile"
	"github.com/jaltszeimer/plantry/backend/internal/domain/slot"
	"github.com/jaltszeimer/plantry/backend/internal/domain/window"
)

// The pw fixture is a one-person week (1800 kcal, goal lose, batch cooking,
// breakfast a light slot) over a small library of made-up recipes: role,
// portions per batch and kcal per portion. Omnivore recipes hold 150 g meat
// per portion.
type pwRecipe struct {
	id       int64
	name     string
	role     food.Role
	portions float64
	kcal     float64
	class    diet.Class
}

const (
	pwBreakfast, pwLunch, pwDinner = int64(3), int64(1), int64(2)
	pwOats                         = int64(13)
	pwSalad                        = int64(12)
)

var pwLibrary = []pwRecipe{
	{1, "Cheese spaetzle", food.RoleMain, 4, 882, "vegetarian"},
	{2, "Fried rice", food.RoleMain, 4, 778, "vegetarian"},
	{3, "Falafel", food.RoleMain, 4, 338, "vegan"},
	{4, "Chicken veg pan", food.RoleMain, 2, 440, "omnivore"},
	{5, "Chicken rice pan", food.RoleMain, 3, 308, "omnivore"},
	{6, "Lentil stew", food.RoleMain, 4, 789, "vegan"},
	{7, "Lasagne", food.RoleMain, 4, 988, "omnivore"},
	{8, "Risotto", food.RoleMain, 4, 560, "vegetarian"},
	{9, "Pasta bake", food.RoleMain, 4, 997, "vegetarian"},
	{10, "Pancakes", food.RoleMain, 3, 1146, "vegetarian"},
	{11, "Quiche", food.RoleMain, 1, 5556, "omnivore"},
	{pwSalad, "Greek salad", food.RoleSideVeg, 4, 355, "vegetarian"},
	{pwOats, "Overnight oats", food.RoleStandalone, 1, 413, "vegetarian"},
}

// pwWithout is the library without the recipes of ids.
func pwWithout(ids ...int64) []pwRecipe {
	var out []pwRecipe
	for _, r := range pwLibrary {
		keep := true
		for _, id := range ids {
			keep = keep && r.id != id
		}
		if keep {
			out = append(out, r)
		}
	}
	return out
}

var pwStart = time.Date(2026, 12, 19, 0, 0, 0, 0, time.UTC)

// pwNone is the cell of day i (0 = the window's first) and slot.
func pwCell(i int, slotID int64) plate.CellKey {
	return plate.CellKey{Date: pwStart.AddDate(0, 0, i), SlotID: slotID}
}

// pwInput is the chooser input for the window of lib with the none cells
// not planned.
func pwInput(lib []pwRecipe, none ...plate.CellKey) ChooseInput {
	w := window.Window{Start: pwStart, End: pwStart.AddDate(0, 0, 6)}
	k := 1800.0
	bands := []slot.Band{{SlotID: pwBreakfast, MinPct: 20, MaxPct: 30}, {SlotID: pwLunch, MinPct: 30, MaxPct: 40}, {SlotID: pwDinner, MinPct: 25, MaxPct: 40}}
	s := State{
		Window:    w,
		Today:     pwStart.AddDate(0, 0, -2),
		SlotOrder: plate.SlotOrder{pwBreakfast: 0, pwLunch: 1, pwDinner: 2},
		SlotNames: map[int64]string{pwBreakfast: "slot.breakfast", pwLunch: "slot.lunch", pwDinner: "slot.dinner"},
		SlotKind:  map[int64]slot.Kind{pwBreakfast: slot.KindLight, pwLunch: slot.KindMeal, pwDinner: slot.KindMeal},
		SlotBand:  map[int64]slot.Band{pwBreakfast: bands[0], pwLunch: bands[1], pwDinner: bands[2]},
		SlotShare: slot.Shares(bands),
		Foods:     map[int64]FoodFacts{},
		Settings: Settings{
			BatchSettings:          plate.BatchSettings{DefaultKeepDays: 3, FreezerKeepDays: 90},
			MaxCookOccasionsPerDay: 1, VarietyWeeks: 3, BatchCooking: true, PlateFit: true, BatchVariation: true,
		},
		Profile: Profile{DietType: profile.DietOmnivore, HouseholdPortions: 1, KcalTarget: &k, Goal: profile.GoalLose, Locale: "de", MinutesWeekday: 45, MinutesWeekend: 90},
	}
	for _, r := range lib {
		meat := 0.0
		if r.class == diet.Omnivore {
			meat = 150
		}
		s.Foods[r.id] = FoodFacts{
			ID: r.id, Name: r.name, Kind: food.KindComposed, Role: r.role, DietClass: r.class,
			Macros:            nutrition.Macros{Kcal: r.kcal, Protein: r.kcal / 20, Fat: r.kcal / 45, Carbs: r.kcal / 8, Fiber: 4},
			NutritionComplete: true, ReferencePortions: r.portions, Minutes: 30, Groups: FoodGroups{MeatG: meat},
		}
	}
	in := ChooseInput{State: s, Locale: "de"}
	for _, d := range w.Days() {
		for _, sl := range []int64{pwBreakfast, pwLunch, pwDinner} {
			mode := availability.ModePlan
			for _, n := range none {
				if n.Date.Equal(d) && n.SlotID == sl {
					mode = availability.ModeNone
				}
			}
			in.State.Cells = append(in.State.Cells, Cell{Date: d, SlotID: sl, Mode: mode})
			if mode != availability.ModeNone {
				in.Target.Cells = append(in.Target.Cells, plate.CellKey{Date: d, SlotID: sl})
			}
		}
	}
	return in
}
