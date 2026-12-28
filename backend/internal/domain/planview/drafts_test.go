package planview

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/domain/availability"
	"github.com/jaltszeimer/plantry/backend/internal/domain/diet"
	"github.com/jaltszeimer/plantry/backend/internal/domain/food"
	"github.com/jaltszeimer/plantry/backend/internal/domain/planning"
	"github.com/jaltszeimer/plantry/backend/internal/domain/plate"
	"github.com/jaltszeimer/plantry/backend/internal/domain/profile"
	"github.com/jaltszeimer/plantry/backend/internal/domain/slot"
)

// The AC-1 window runs Sat 2026-10-31 … Fri 2026-11-06.
var ac1Start = date("2026-10-31")

// fill puts a confirmed omelette plate on every empty cell of the AC-1
// window except skip, so H1 has nothing to report about them.
func (f *fixture) fill(skip ...cellKey) {
	taken := map[cellKey]bool{}
	for _, k := range skip {
		taken[k] = true
	}
	for _, p := range f.plates {
		taken[cellID(p.Date, p.SlotID)] = true
	}
	for d := ac1Start; !d.After(date("2026-11-06")); d = d.AddDate(0, 0, 1) {
		for _, sl := range []int64{breakfast, lunch, dinner} {
			if !taken[cellID(d, sl)] && f.overrides[cellID(d, sl)] != availability.ModeNone {
				f.leaf(d.Format("2006-01-02"), sl, appleID, "Apple", 150)
			}
		}
	}
}

func rulesAndCodes(issues []planning.Issue) [][2]string {
	out := [][2]string{}
	for _, is := range issues {
		out = append(out, [2]string{is.Rule, is.Code})
	}
	return out
}

// Plan redesign D2: the pin (confirmed) shows on each cell and session.
func TestPlan_PinState(t *testing.T) {
	t.Run("pinned and unpinned rows", func(t *testing.T) {
		f := newFixture()
		sid := f.draftSession(chiliID, "2026-11-01", dinner, 4, 7)
		f.draft(f.composed("2026-11-01", dinner, chiliID, sid), 7)
		f.draft(f.composed("2026-11-02", lunch, chiliID, sid), 7)
		f.ac1Confirmed()

		p, err := f.service().Plan(ctx, &ac1Start, date("2026-10-30"))
		require.NoError(t, err)
		states := map[plate.State]int{}
		for _, c := range p.Cells {
			if c.Plate != nil {
				states[c.Plate.State]++
			}
		}
		assert.Equal(t, map[plate.State]int{plate.StateDraft: 2, plate.StateConfirmed: 3}, states)
		for _, v := range p.Sessions {
			assert.Equal(t, v.ID == sid, v.State == plate.StateDraft)
		}
	})

	t.Run("a window without unpinned rows", func(t *testing.T) {
		f := newFixture()
		f.ac1()
		_, err := f.service().Plan(ctx, &ac1Start, date("2026-10-30"))
		require.NoError(t, err)
		assert.Zero(t, f.recipeListCalls, "H8's recipe list loads only for unpinned rows")
	})
}

// ac1Confirmed adds AC-1's batch on Tue/Wed as confirmed rows.
func (f *fixture) ac1Confirmed() {
	sid := f.session(chiliID, "2026-11-03", dinner, 6)
	f.composed("2026-11-03", dinner, chiliID, sid)
	f.composed("2026-11-04", lunch, chiliID, sid)
	f.composed("2026-11-04", dinner, chiliID, sid)
}

func TestPlan_RunningRunID(t *testing.T) {
	f := newFixture()
	p, err := f.service().Plan(ctx, &ac1Start, date("2026-10-30"))
	require.NoError(t, err)
	assert.Nil(t, p.RunningRunID, "no runner wired")

	f.progress = fakeProgress{"2026-10-31": 12}
	p, err = f.service().Plan(ctx, &ac1Start, date("2026-10-30"))
	require.NoError(t, err)
	assert.Equal(t, ptr(int64(12)), p.RunningRunID)

	next := date("2026-11-07")
	p, err = f.service().Plan(ctx, &next, date("2026-10-30"))
	require.NoError(t, err)
	assert.Nil(t, p.RunningRunID, "another window's run")
}

// B2-AC2
func TestPlan_Issues(t *testing.T) {
	t.Run("two cooking occasions on Sunday", func(t *testing.T) {
		f := newFixture()
		lunchID := f.session(omeletID, "2026-11-01", lunch, 2)
		f.composed("2026-11-01", lunch, omeletID, lunchID)
		f.ac1()
		f.fill()
		p, err := f.service().Plan(ctx, &ac1Start, date("2026-10-30"))
		require.NoError(t, err)
		require.Equal(t, [][2]string{{"H2", planning.CodeTooManyCookOccasions}}, rulesAndCodes(p.Issues))
		assert.Equal(t, "2026-11-01", p.Issues[0].Date)
		assert.Equal(t, planning.SeverityViolation, p.Issues[0].Severity)
	})

	t.Run("a plate in a none cell", func(t *testing.T) {
		f := newFixture()
		pid := f.leaf("2026-11-02", lunch, appleID, "Apple", 150)
		f.overrides[cellID(date("2026-11-02"), lunch)] = availability.ModeNone
		f.fill()
		p, err := f.service().Plan(ctx, &ac1Start, date("2026-10-30"))
		require.NoError(t, err)
		require.Equal(t, [][2]string{{"H1", planning.CodePlateInNoneCell}}, rulesAndCodes(p.Issues))
		assert.Equal(t, &pid, p.Issues[0].PlateID)
	})

	t.Run("empty plan cells without drafts need no attention", func(t *testing.T) {
		f := newFixture()
		f.ac1()
		p, err := f.service().Plan(ctx, &ac1Start, date("2026-10-30"))
		require.NoError(t, err)
		assert.Empty(t, p.Issues, "a hand-planned window may leave cells empty")
	})

	t.Run("a draft window misses plates from today on only", func(t *testing.T) {
		f := newFixture()
		sid := f.draftSession(chiliID, "2026-11-01", dinner, 2, 7)
		f.draft(f.composed("2026-11-01", dinner, chiliID, sid), 7)
		f.fill(cellID(date("2026-11-02"), lunch), cellID(date("2026-11-04"), lunch), cellID(date("2026-11-05"), dinner))
		p, err := f.service().Plan(ctx, &ac1Start, date("2026-11-04"))
		require.NoError(t, err)
		require.Equal(t, [][2]string{{"H1", planning.CodeMissingPlate}, {"H1", planning.CodeMissingPlate}}, rulesAndCodes(p.Issues))
		assert.Equal(t, []string{"2026-11-04", "2026-11-05"}, []string{p.Issues[0].Date, p.Issues[1].Date},
			"Mon lunch is past; today counts")
	})

	t.Run("chili on a vegetarian profile", func(t *testing.T) {
		f := newFixture()
		f.profile.p.DietType = profile.DietVegetarian
		f.ac1()
		f.fill()
		p, err := f.service().Plan(ctx, &ac1Start, date("2026-10-30"))
		require.NoError(t, err)
		codes := rulesAndCodes(p.Issues)
		require.Len(t, codes, 3, "one per chili plate")
		for _, c := range codes {
			assert.Equal(t, [2]string{"H5", planning.CodeDietIncompatible}, c)
		}
	})

	t.Run("a recipe of unknown class warns", func(t *testing.T) {
		f := newFixture()
		delete(f.diets, omeletID)
		sid := f.session(omeletID, "2026-11-03", breakfast, 2)
		f.composed("2026-11-03", breakfast, omeletID, sid)
		f.fill()
		p, err := f.service().Plan(ctx, &ac1Start, date("2026-10-30"))
		require.NoError(t, err)
		require.Equal(t, [][2]string{{"H5", planning.CodeDietUnknown}}, rulesAndCodes(p.Issues))
		assert.Equal(t, planning.SeverityWarning, p.Issues[0].Severity)
	})

	t.Run("a draft repeats a recently eaten main", func(t *testing.T) {
		f := newFixture()
		eaten := f.session(chiliID, "2026-10-25", dinner, 2)
		f.composed("2026-10-25", dinner, chiliID, eaten)
		sid := f.draftSession(chiliID, "2026-11-01", dinner, 2, 7)
		f.draft(f.composed("2026-11-01", dinner, chiliID, sid), 7)
		f.fill()
		p, err := f.service().Plan(ctx, &ac1Start, date("2026-10-30"))
		require.NoError(t, err)
		require.Equal(t, [][2]string{{"H8", planning.CodeVarietyRepeat}}, rulesAndCodes(p.Issues),
			"the omelette was an unrepeated main to pick, so this is a violation")
		assert.Equal(t, &sid, p.Issues[0].SessionID)
		assert.Equal(t, "2026-10-25", p.Issues[0].Params["last_eaten"])
	})

	t.Run("a repeat relaxes when no unrepeated main fits the diet", func(t *testing.T) {
		f := newFixture()
		f.profile.p.DietType = profile.DietVegan
		eaten := f.session(chiliID, "2026-10-25", dinner, 2)
		f.composed("2026-10-25", dinner, chiliID, eaten)
		sid := f.draftSession(chiliID, "2026-11-01", dinner, 2, 7)
		f.draft(f.composed("2026-11-01", dinner, chiliID, sid), 7)
		f.fill()
		p, err := f.service().Plan(ctx, &ac1Start, date("2026-10-30"))
		require.NoError(t, err)
		assert.ElementsMatch(t, [][2]string{{"H5", planning.CodeDietIncompatible}, {"H8", planning.CodeVarietyRelaxed}}, rulesAndCodes(p.Issues),
			"the unrepeated omelette is vegetarian, so it was no vegan pick")
	})

	t.Run("a repeat relaxes when the meat-day limit rules out every unrepeated main", func(t *testing.T) {
		f := newFixture()
		f.diets[omeletID] = diet.Omnivore
		f.profile.p.MeatDaysPerWeekMax = ptr(0)
		eaten := f.session(chiliID, "2026-10-25", dinner, 2)
		f.composed("2026-10-25", dinner, chiliID, eaten)
		sid := f.draftSession(chiliID, "2026-11-01", dinner, 2, 7)
		f.draft(f.composed("2026-11-01", dinner, chiliID, sid), 7)
		f.fill()
		p, err := f.service().Plan(ctx, &ac1Start, date("2026-10-30"))
		require.NoError(t, err)
		assert.ElementsMatch(t, [][2]string{{"H5", planning.CodeMeatDaysExceeded}, {"H8", planning.CodeVarietyRelaxed}}, rulesAndCodes(p.Issues),
			"the unrepeated omelette has meat and the week allows no meat day, so it was no pick")
	})

	t.Run("a repeat relaxes when the other main is planned for the week before", func(t *testing.T) {
		f := newFixture()
		eaten := f.session(chiliID, "2026-10-25", dinner, 2)
		f.composed("2026-10-25", dinner, chiliID, eaten)
		planned := f.draftSession(omeletID, "2026-10-30", dinner, 2, 5)
		f.draft(f.composed("2026-10-30", dinner, omeletID, planned), 5)
		sid := f.draftSession(chiliID, "2026-11-01", dinner, 2, 7)
		f.draft(f.composed("2026-11-01", dinner, chiliID, sid), 7)
		f.fill()
		p, err := f.service().Plan(ctx, &ac1Start, date("2026-10-28"))
		require.NoError(t, err)
		assert.Equal(t, [][2]string{{"H8", planning.CodeVarietyRelaxed}}, rulesAndCodes(p.Issues),
			"the omelette is planned after today and before this week, so it was no pick")
	})

	t.Run("a main planned for the week before is no pick although the window holds it too", func(t *testing.T) {
		f := newFixture()
		main := food.RoleMain
		f.foods[77] = &food.Food{ID: 77, Name: "Soup", Kind: food.KindComposed, Role: &main}
		eaten := f.session(chiliID, "2026-10-25", dinner, 2)
		f.composed("2026-10-25", dinner, chiliID, eaten)
		planned := f.draftSession(omeletID, "2026-10-30", dinner, 2, 5)
		f.draft(f.composed("2026-10-30", dinner, omeletID, planned), 5)
		sid := f.draftSession(chiliID, "2026-11-01", dinner, 2, 7)
		f.draft(f.composed("2026-11-01", dinner, chiliID, sid), 7)
		again := f.draftSession(omeletID, "2026-11-03", dinner, 2, 7)
		f.draft(f.composed("2026-11-03", dinner, omeletID, again), 7)
		f.fill()
		p, err := f.service().Plan(ctx, &ac1Start, date("2026-10-28"))
		require.NoError(t, err)
		assert.Equal(t, [][2]string{{"H8", planning.CodeVarietyRelaxed}, {"H8", planning.CodeVarietyRelaxed}}, rulesAndCodes(p.Issues),
			"two cooks and one unrepeated main, the soup")
	})

	// Monday is no cooking day and its breakfast takes no lunch or dinner dish:
	// only a recipe made without heat fits. The muesli comes again when it is
	// the only one, not beside an unrepeated other one.
	for _, other := range []bool{false, true} {
		t.Run(fmt.Sprintf("a breakfast made without heat repeats, another such recipe: %v", other), func(t *testing.T) {
			f := newFixture()
			f.slots[0].Kind, f.slots[0].TakesBatch = slot.KindLight, ptr(false)
			f.profile.p.Kitchen.CookDays = []int{2, 6}
			standalone := food.RoleStandalone
			recipe := func(id int64, name string, cook int) {
				f.foods[id] = &food.Food{ID: id, Name: name, Kind: food.KindComposed, Role: &standalone, PrepMinutes: ptr(5), CookMinutes: ptr(cook)}
				f.nutrition[id] = f.nutrition[omeletID]
			}
			recipe(70, "Muesli", 0)
			recipe(71, "Porridge", 10)
			if other {
				recipe(72, "Quark", 0)
			}
			f.composed("2026-10-25", breakfast, 70, f.session(70, "2026-10-25", breakfast, 2))
			f.draft(f.composed("2026-11-02", breakfast, 70, f.draftSession(70, "2026-11-02", breakfast, 2, 7)), 7)
			f.fill()
			p, err := f.service().Plan(ctx, &ac1Start, date("2026-10-30"))
			require.NoError(t, err)
			want := planning.CodeVarietyRelaxed
			if other {
				want = planning.CodeVarietyRepeat
			}
			got := rulesAndCodes(p.Issues)
			assert.Contains(t, got, [2]string{"H8", want})
		})
	}

	t.Run("a past unpinned plate counts as eaten", func(t *testing.T) {
		f := newFixture()
		old := f.draftSession(chiliID, "2026-10-25", dinner, 2, 5)
		f.draft(f.composed("2026-10-25", dinner, chiliID, old), 5)
		sid := f.draftSession(chiliID, "2026-11-01", dinner, 2, 7)
		f.draft(f.composed("2026-11-01", dinner, chiliID, sid), 7)
		f.fill()
		p, err := f.service().Plan(ctx, &ac1Start, date("2026-10-30"))
		require.NoError(t, err)
		assert.Equal(t, [][2]string{{"H8", planning.CodeVarietyRepeat}}, rulesAndCodes(p.Issues),
			"a planned meal is assumed eaten (plan redesign D1), so a week later it is a repeat")
	})
}

// Plan redesign D1: Today reads every planned row, pinned or not; there is
// no draft-only state any more.
func TestToday_UnpinnedRowsCount(t *testing.T) {
	t.Run("an unpinned batch cooks and is eaten", func(t *testing.T) {
		f := newFixture()
		sid := f.draftSession(chiliID, "2026-11-01", dinner, 4, 7)
		f.draft(f.composed("2026-11-01", dinner, chiliID, sid), 7)
		f.draft(f.composed("2026-11-02", lunch, chiliID, sid), 7)
		td, err := f.service().Today(ctx, date("2026-11-01"))
		require.NoError(t, err)
		assert.Equal(t, VerdictCook, td.Verdict.Kind)
		assert.Equal(t, sid, td.Verdict.SessionID)
		require.Len(t, td.Cook, 1)
		var eaten int
		for _, m := range td.Meals {
			if m.Plate != nil {
				eaten++
			}
		}
		assert.Equal(t, 1, eaten)
	})

	t.Run("an unpinned plate can be the one to rate", func(t *testing.T) {
		f := newFixture()
		f.ac1()
		sid := f.draftSession(omeletID, "2026-11-03", breakfast, 2, 7)
		f.draft(f.composed("2026-11-03", breakfast, omeletID, sid), 7)
		td, err := f.service().Today(ctx, date("2026-11-04"))
		require.NoError(t, err)
		require.NotNil(t, td.Rate)
		assert.Equal(t, "Omelette", td.Rate.FoodName)
	})
}
