package planning_test

import (
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/domain/availability"
	"github.com/jaltszeimer/plantry/backend/internal/domain/food"
	"github.com/jaltszeimer/plantry/backend/internal/domain/nutrition"
	"github.com/jaltszeimer/plantry/backend/internal/domain/planning"
)

const (
	riceLeaf int64 = 20
	apple    int64 = 21
)

// softState is Saturday only (every other cell is No plate): three plates
// of 600 kcal / 30 g protein, the dinner with 80 g of leaf rice on top.
func softState(kcalTarget float64) planning.State {
	s := baseState()
	for i := range s.Cells {
		if s.Cells[i].Date.Format("2006-01-02") != sat {
			s.Cells[i].Mode = availability.ModeNone
		}
	}
	s.Foods[riceLeaf] = planning.FoodFacts{
		ID: riceLeaf, Name: "Rice dry", Kind: food.KindLeaf, DietClass: "vegan",
		Macros: nutrition.Macros{Kcal: 130, Protein: 2.7}, NutritionComplete: true,
	}
	s.Foods[apple] = planning.FoodFacts{
		ID: apple, Name: "Apple", Kind: food.KindLeaf, DietClass: "vegan", NoCook: true,
		Macros: nutrition.Macros{Kcal: 52, Protein: 0.3}, NutritionComplete: true,
	}
	s.NoCook = []int64{apple}
	s.Profile.KcalTarget = f64(kcalTarget)
	s.Settings.MaxCookOccasionsPerDay = 3
	for i, slot := range []int64{breakfast, lunch, dinner} {
		id := int64(i + 1)
		s.Sessions = append(s.Sessions, persistedSession(id, chili, sat, slot, 1, false))
		p := persisted(id, sat, slot, false, chili, id)
		if slot == dinner {
			p.Components = append(p.Components, planning.Component{FoodID: riceLeaf, Grams: f64(80)})
		}
		s.Plates = append(s.Plates, p)
	}
	return s
}

func softOf(ev planning.Evaluation, rule string) []planning.Issue {
	var out []planning.Issue
	for _, is := range ev.Issues {
		if is.Rule == rule {
			out = append(out, is)
		}
	}
	return out
}

func TestEvaluate_S2BelowBandOffersRaiseAndNoCookSide(t *testing.T) {
	s := softState(2200)
	s.Profile.MeatDaysPerWeekMax = intp(7)
	ev := planning.Evaluate(s, windowTarget(s))

	s2 := softOf(ev, "S2")
	require.Len(t, s2, 1)
	assert.Equal(t, planning.SeveritySoft, s2[0].Severity)
	assert.Equal(t, planning.CodeKcalBelowBand, s2[0].Code)
	assert.Equal(t, sat, s2[0].Date)
	require.NotEmpty(t, s2[0].Options)
	require.LessOrEqual(t, len(s2[0].Options), 3)
	assert.Positive(t, ev.Totals.Soft)

	var raise, add bool
	for _, o := range s2[0].Options {
		assert.Positive(t, o.KcalDelta)
		assert.LessOrEqual(t, o.CookOccasions, 3, "H2 never worsened")
		if o.Action == "raise" && o.FoodID == riceLeaf {
			raise = true
			require.NotNil(t, o.Grams)
			require.NotNil(t, o.From)
			assert.InDelta(t, 80, *o.From, 0.01)
			assert.InDelta(t, 100, *o.Grams, 0.01, "rice 80 -> 100 g")
		}
		if o.Action == "add" && o.FoodID == apple {
			add = true
			assert.False(t, o.NewMeatDay)
		}
	}
	assert.True(t, raise, "options: %+v", s2[0].Options)
	assert.True(t, add, "options: %+v", s2[0].Options)
}

// C8: a leaf add is capped like the heuristic's adds (200 g and 20 % of the
// day's target), even when the gap is far bigger; it is still offered.
func TestEvaluate_S2LeafAddIsCapped(t *testing.T) {
	const parmesan int64 = 22
	s := softState(3000) // a gap of about 1100 kcal
	s.Foods[parmesan] = planning.FoodFacts{
		ID: parmesan, Name: "Parmesan", Kind: food.KindLeaf, DietClass: "vegetarian", NoCook: true,
		Macros: nutrition.Macros{Kcal: 400, Protein: 35}, NutritionComplete: true,
	}
	s.NoCook = []int64{parmesan}
	ev := planning.Evaluate(s, windowTarget(s))
	s2 := softOf(ev, "S2")
	require.Len(t, s2, 1)
	var found bool
	for _, o := range s2[0].Options {
		if o.Action == "add" && o.FoodID == parmesan {
			found = true
			require.NotNil(t, o.Grams)
			assert.LessOrEqual(t, *o.Grams, 200.0)
			assert.InDelta(t, 150, *o.Grams, 0.01, "20 %% of 3000 kcal is 600 kcal = 150 g")
			assert.InDelta(t, 600, o.KcalDelta, 0.5)
			assert.Less(t, o.DayKcal, 3000*0.9, "the capped add closes the gap only partly")
		}
	}
	assert.True(t, found, "options: %+v", s2[0].Options)
}

func TestEvaluate_LightDayInBandIsUntouched(t *testing.T) {
	s := softState(1850) // 1800 / 1850 = 97 %
	ev := planning.Evaluate(s, windowTarget(s))
	assert.Empty(t, softOf(ev, "S2"))
	assert.Empty(t, softOf(ev, "S3"))
	assert.Zero(t, ev.Totals.Soft)
}

func TestEvaluate_S3ProteinBelowTarget(t *testing.T) {
	s := softState(1850)
	s.Profile.ProteinPct = f64(30) // the day holds 20 %
	ev := planning.Evaluate(s, windowTarget(s))
	s3 := softOf(ev, "S3")
	require.Len(t, s3, 1)
	assert.Equal(t, planning.CodeProteinLow, s3[0].Code)
	// 90 % of the share's grams, the same rule and params as g per kg.
	assert.InDelta(t, 138.8, s3[0].Params["target_g"], 0.01) // 1850 kcal x 30 % / 4
	assert.InDelta(t, 124.9, s3[0].Params["min_g"], 0.01)
	assert.Contains(t, s3[0].Params, "protein_g")

	s.Profile.ProteinPct = f64(21) // the day holds 20 %: over 90 % of it
	assert.Empty(t, softOf(planning.Evaluate(s, windowTarget(s)), "S3"))
}

func TestEvaluate_S2AboveBandHasNoOptions(t *testing.T) {
	s := softState(1500) // 1800 / 1500 = 120 %
	ev := planning.Evaluate(s, windowTarget(s))
	s2 := softOf(ev, "S2")
	require.Len(t, s2, 1)
	assert.Equal(t, planning.CodeKcalAboveBand, s2[0].Code)
	assert.Empty(t, s2[0].Options)
}

func satDay(ev planning.Evaluation) planning.DayEval {
	for _, d := range ev.Days {
		if d.Date == sat {
			return d
		}
	}
	return planning.DayEval{}
}

const quarkLeaf int64 = 23

// withQuark adds a no-cook protein food to the library.
func withQuark(s planning.State) planning.State {
	s.Foods[quarkLeaf] = planning.FoodFacts{
		ID: quarkLeaf, Name: "Quark", Kind: food.KindLeaf, DietClass: "vegetarian", NoCook: true,
		Macros: nutrition.Macros{Kcal: 60, Protein: 11}, NutritionComplete: true,
	}
	s.NoCook = append(s.NoCook, quarkLeaf)
	return s
}

// An S3 option must raise the day's protein grams, also for a share goal, by
// a real step (planning.RelMinProteinG): the option that closes the most of
// the gap comes first and is the recommended one.
func TestEvaluate_S3OptionsRaiseTheProteinGrams(t *testing.T) {
	s := withQuark(softState(1850))
	s.Profile.ProteinPct = f64(30)
	s.Profile.MeatDaysPerWeekMax = intp(7)
	before := planning.Evaluate(s, windowTarget(s))
	s3 := softOf(before, "S3")
	require.Len(t, s3, 1)
	require.NotEmpty(t, s3[0].Options)
	assert.False(t, s3[0].NoFixFound)
	for i, o := range s3[0].Options {
		assert.GreaterOrEqual(t, o.ProteinDeltaG, planning.RelMinProteinG, "option %+v", o)
		assert.NotEqual(t, apple, o.FoodID, "an apple closes nothing of a protein gap")
		assert.Equal(t, i == 0, o.Recommended, "option %d", i)
		if i > 0 {
			assert.LessOrEqual(t, math.Round(o.ProteinDeltaG), math.Round(s3[0].Options[i-1].ProteinDeltaG), "ranked by the gap closed")
		}
	}
	assert.Equal(t, quarkLeaf, s3[0].Options[0].FoodID)
}

// A day's protein gap that only a negligible add-on or a quarter portion
// touches has no option and says so: 200 g of lettuce for 3 g of protein was
// the recommended fix of a 20 g gap (lab chats A2, D1, D5).
func TestEvaluate_S3WithoutARealStepSaysSo(t *testing.T) {
	s := softState(1850) // the library's only add-on is an apple
	s.Profile.ProteinPct = f64(30)
	s.Profile.MeatDaysPerWeekMax = intp(7)
	s3 := softOf(planning.Evaluate(s, windowTarget(s)), "S3")
	require.Len(t, s3, 1)
	assert.Empty(t, s3[0].Options)
	assert.True(t, s3[0].NoFixFound)
	assert.Contains(t, s3[0].NoFixReason, "10 g of protein")
}

// The recommended protein option never takes the week out of its range: on a
// week just under the top of its energy range the same add is still listed,
// with no recommendation.
func TestEvaluate_S3RecommendedKeepsTheWeek(t *testing.T) {
	for name, tt := range map[string]struct {
		atTop       bool
		recommended bool
	}{
		"room in the week":            {false, true},
		"the week at its range's top": {true, false},
	} {
		t.Run(name, func(t *testing.T) {
			s := withQuark(verdictState(week7(nil)...))
			other := 1800.0
			if tt.atTop {
				// The other six days lift the week's average to 2 kcal under its top.
				other = math.Floor((7*(1800*planning.PolicyOf(s.Profile).WeekHigh-2) - 1800) / 6)
			}
			s = withQuark(verdictState(week7(map[int]verdictDay{0: {1800, 45}, 1: {other, 75}, 2: {other, 75}, 3: {other, 75}, 4: {other, 75}, 5: {other, 75}, 6: {other, 75}})...))
			ev := planning.Evaluate(s, windowTarget(s))
			require.Empty(t, planning.WeekBreaks(planning.DiffIssues(nil, ev.Issues)), "the week fits before")
			s3 := softOf(ev, "S3")
			require.Len(t, s3, 1)
			require.NotEmpty(t, s3[0].Options, "%s", s3[0].NoFixReason)
			rec := 0
			for _, o := range s3[0].Options {
				if o.Recommended {
					rec++
				}
			}
			assert.Equal(t, tt.recommended, rec == 1, "options %+v", s3[0].Options)
		})
	}
}

// An S2 option moves the day toward its target without leaving the band,
// and options that bring the day into the band come first. Each option's op
// is a valid apply_changes op.
func TestEvaluate_S2OptionsCloseTheGapAndCarryOps(t *testing.T) {
	s := softState(2200)
	s.Profile.MeatDaysPerWeekMax = intp(7)
	ev := planning.Evaluate(s, windowTarget(s))
	s2 := softOf(ev, "S2")
	require.Len(t, s2, 1)
	opts := s2[0].Options
	require.NotEmpty(t, opts)
	dayKcal := satDay(ev).Kcal
	seenOut := false
	for _, o := range opts {
		assert.Less(t, math.Abs(2200-o.DayKcal), math.Abs(2200-dayKcal), "closer to the target: %+v", o)
		assert.LessOrEqual(t, o.DayKcal, 2200*1.1)
		inBand := o.DayKcal >= 2200*0.9
		assert.False(t, seenOut && inBand, "in-band options come first")
		seenOut = seenOut || !inBand
		switch o.Op.Op {
		case "set_quantity":
			require.NotNil(t, o.Op.PlateComponentID)
			assert.Equal(t, "g", o.Op.Unit)
			require.NotNil(t, o.Op.Amount)
		case "add":
			assert.NotZero(t, o.Op.FoodID)
			assert.True(t, o.Op.PlateID != nil || (o.Op.Date != "" && o.Op.SlotID != 0))
			assert.True(t, o.Op.Portions != nil || (o.Op.Amount != nil && o.Op.Unit == "g"))
		default:
			t.Fatalf("op %q is not an apply_changes op", o.Op.Op)
		}
	}
}

// d1: the day's energy issue says the gap to the target and the gap to its
// range as two fields; one number never carries both meanings.
func TestEvaluate_S2GapToRangeAndTargetAreSeparate(t *testing.T) {
	s := softState(2200)
	ev := planning.Evaluate(s, windowTarget(s))
	s2 := softOf(ev, "S2")
	require.Len(t, s2, 1)
	p := s2[0].Params
	assert.NotContains(t, p, "gap_kcal")
	kcal, target, low := p["kcal"].(float64), p["target_kcal"].(float64), p["band_low_kcal"].(float64)
	assert.InDelta(t, target-kcal, p["gap_to_target_kcal"], 0.51)
	assert.InDelta(t, low-kcal, p["gap_to_range_kcal"], 0.51)
	assert.NotEqual(t, p["gap_to_target_kcal"], p["gap_to_range_kcal"])
}
