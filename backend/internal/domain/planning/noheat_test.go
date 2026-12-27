package planning_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/domain/food"
	"github.com/jaltszeimer/plantry/backend/internal/domain/planning"
	"github.com/jaltszeimer/plantry/backend/internal/domain/profile"
)

// A recipe is made without heat when the user says so, else when its cooking
// time is recorded as 0. No recorded cooking time is unknown, not "no heat",
// and a leaf is never cooked for its plate.
func TestNoHeat(t *testing.T) {
	yes, no := true, false
	main := food.RoleMain
	tests := []struct {
		name string
		f    food.Food
		want bool
	}{
		{"preparation only", food.Food{Kind: food.KindComposed, PrepMinutes: intPtr(5), CookMinutes: intPtr(0)}, true},
		{"a main too", food.Food{Kind: food.KindComposed, Role: &main, PrepMinutes: intPtr(10), CookMinutes: intPtr(0)}, true},
		{"cooking time 0, no preparation time", food.Food{Kind: food.KindComposed, CookMinutes: intPtr(0)}, true},
		{"no time at all", food.Food{Kind: food.KindComposed}, false},
		{"preparation time only", food.Food{Kind: food.KindComposed, PrepMinutes: intPtr(5)}, false},
		{"cooked", food.Food{Kind: food.KindComposed, PrepMinutes: intPtr(5), CookMinutes: intPtr(20)}, false},
		{"the user says no cooking", food.Food{Kind: food.KindComposed, NoCookOverride: &yes}, true},
		{"the user says it is cooked", food.Food{Kind: food.KindComposed, CookMinutes: intPtr(0), NoCookOverride: &no}, false},
		{"a leaf", food.Food{Kind: food.KindLeaf, Name: "Apfel", NoCookOverride: &yes}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, planning.NoHeat(&tt.f))
			assert.Equal(t, tt.want, planning.BaseFacts(&tt.f).NoHeat, "the facts carry it")
		})
	}
	// The add-on flag keeps its meaning: a main is never an add-on.
	salad := food.Food{Kind: food.KindComposed, Role: &main, CookMinutes: intPtr(0)}
	assert.False(t, planning.NoCook(&salad))
}

// noHeat marks recipe id of s as made without heat, with prep minutes of
// preparation.
func noHeat(s *planning.State, id int64, prep int) {
	f := s.Foods[id]
	f.NoHeat, f.PrepMinutes, f.PrepKnown, f.Minutes = true, prep, true, prep
	s.Foods[id] = f
}

// H2: a meal made without heat is no cooking time of its day. A recipe
// without time data still is one, and so are two cooked meals.
func TestCheck_H2NoHeatIsNoCookingTime(t *testing.T) {
	satAll := func(planning.State) planning.Target {
		return targetCells(cell(sat, breakfast), cell(sat, lunch), cell(sat, dinner))
	}
	cold := func() planning.State {
		s := baseState()
		noHeat(&s, oats, 5)
		return s
	}
	breakfastAndDinner := planning.Proposal{
		Sessions: []planning.ProposedSession{session("s1", chili, sat, dinner, 1), session("s2", oats, sat, breakfast, 1)},
		Plates:   []planning.ProposedPlate{pplate(sat, dinner, onKey(chili, "s1")), pplate(sat, breakfast, onKey(oats, "s2"))},
	}
	runRule(t, "H2", []ruleCase{
		{name: "a cooked dinner and a breakfast made without heat", target: satAll, state: cold, prop: breakfastAndDinner},
		{
			name: "the same breakfast without time data counts", target: satAll, prop: breakfastAndDinner,
			want: []string{planning.CodeTooManyCookOccasions},
		},
		{
			name: "made without heat and without a session", target: satAll, state: cold,
			prop: planning.Proposal{
				Sessions: []planning.ProposedSession{session("s1", chili, sat, dinner, 1)},
				Plates:   []planning.ProposedPlate{pplate(sat, dinner, onKey(chili, "s1")), pplate(sat, breakfast, fresh(oats))},
			},
		},
		{
			name: "two cooked meals still break it", target: satAll, state: cold,
			prop: planning.Proposal{
				Sessions: []planning.ProposedSession{session("s1", chili, sat, dinner, 1), session("s2", curry, sat, lunch, 1), session("s3", oats, sat, breakfast, 1)},
				Plates:   []planning.ProposedPlate{pplate(sat, dinner, onKey(chili, "s1")), pplate(sat, lunch, onKey(curry, "s2")), pplate(sat, breakfast, onKey(oats, "s3"))},
			},
			want: []string{planning.CodeTooManyCookOccasions},
		},
	})

	// The day's count is the cooked meals: what the board, the assistant and
	// the alternatives read.
	s := cold()
	tgt := satAll(s)
	merged := planning.Merge(s, tgt, breakfastAndDinner)
	ev := planning.Evaluate(merged, tgt)
	found := false
	for _, d := range ev.Days {
		if d.Date == sat {
			found = true
			assert.Equal(t, 1, d.CookOccasions)
		}
	}
	assert.True(t, found, "the evaluation has the day")
	assert.Equal(t, 1, planning.ComputeScore(merged, tgt, nil, 0).CookOccasions.PerDay[sat])
}

// S11: the preparation of a meal made without heat is time in the kitchen
// all the same, whatever the kitchen counts.
func TestKitchenMinutes_IncludeAMealMadeWithoutHeat(t *testing.T) {
	for _, count := range []profile.MinutesCount{"", profile.CountPreparation, profile.CountTotal} {
		s := baseState()
		s.Profile.MinutesWeekday, s.Profile.MinutesWeekend, s.Profile.MinutesCount = 30, 30, count
		s.Foods[101] = timed(101, "Stir-fry", 20, 5)
		noHeat(&s, oats, 15)
		require.Equal(t, 15, s.KitchenMinutes(s.Foods[oats]))
		tgt := windowTarget(s)
		prop := planning.Proposal{Plates: []planning.ProposedPlate{pplate(tue, dinner, fresh(101)), pplate(tue, breakfast, fresh(oats))}}
		ev := planning.Evaluate(planning.Merge(s, tgt, prop), tgt)

		got := kitchenIssues(ev)
		require.Len(t, got, 1, "count %q: 20 (or 25) and 15 minutes are over 30", count)
		want := 35
		if count == profile.CountTotal {
			want = 40
		}
		assert.EqualValues(t, want, got[0].Params["minutes"], "count %q", count)
		for _, is := range ev.Issues {
			assert.NotEqual(t, planning.CodeTooManyCookOccasions, is.Code, "and the day cooks once")
		}
	}
}
