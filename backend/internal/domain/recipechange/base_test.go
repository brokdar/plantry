package recipechange_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/adapters/sqlite"
	"github.com/jaltszeimer/plantry/backend/internal/domain/food"
	"github.com/jaltszeimer/plantry/backend/internal/domain/foodevent"
	"github.com/jaltszeimer/plantry/backend/internal/domain/profile"
	"github.com/jaltszeimer/plantry/backend/internal/domain/recipechange"
	"github.com/jaltszeimer/plantry/backend/internal/testhelper"
)

// The recipes and the proposed lines are the ones of real chats: the food lookup
// gives grams per portion, and the model copied them into a recipe of two and of
// three portions.

// outside is the matcher with an online database that knows any food: a line in
// news gets a new food under the line's name, as "Tofu, natur" did.
type outside struct {
	*food.Matcher
	news map[string]bool
}

func (m outside) Match(ctx context.Context, req food.MatchRequest) (*food.MatchResult, error) {
	res, err := m.Matcher.Match(ctx, req)
	if err != nil {
		return nil, err
	}
	for i, l := range req.Lines {
		if m.news[l.Name] {
			kcal, macro := 350.0, 8.0
			grams := l.Amount
			if l.PortionGrams != nil {
				grams *= *l.PortionGrams
				kcal = 120 // canned
			}
			res.Lines[i] = food.LineMatch{Grams: &grams, Candidates: []food.Candidate{{
				Name: l.Name, Source: food.SourceFDC, FdcID: 9000 + i, Kcal100g: &kcal, Protein100g: &macro, Fat100g: &macro, Carbs100g: &macro,
			}}}
		}
	}
	return res, nil
}

type env struct {
	foods *sqlite.FoodRepo
	prof  *profile.Service
	svc   *recipechange.Service
}

func newEnv(t *testing.T, news ...string) *env {
	t.Helper()
	db := testhelper.NewTestDB(t)
	foods := sqlite.NewFoodRepo(db)
	prof := profile.NewService(sqlite.NewProfileRepo(db))
	m := outside{Matcher: food.NewMatcher(foods, nil, nil), news: map[string]bool{}}
	for _, n := range news {
		m.news[n] = true
	}
	events := foodevent.NewService(sqlite.NewTxRunner(db), sqlite.NewFoodEventRepo(db), map[foodevent.Kind]foodevent.Restorer{}, nil)
	e := &env{foods: foods, prof: prof, svc: recipechange.NewService(foods, sqlite.NewFoodOriginRepo(db), m, sqlite.NewRecipeChangeRepo(db), prof, events)}
	e.household(t, func(p *profile.Profile) { p.Locale = "de" })
	return e
}

func (e *env) household(t *testing.T, set func(*profile.Profile)) {
	t.Helper()
	p, err := e.prof.Get(context.Background())
	require.NoError(t, err)
	set(p)
	_, err = e.prof.Update(context.Background(), p)
	require.NoError(t, err)
}

func (e *env) leaf(t *testing.T, name string) int64 {
	t.Helper()
	if id, err := e.foods.LeafIDByName(context.Background(), name); err == nil {
		return id
	}
	src, kcal, macro := food.SourceManual, 150.0, 5.0
	if name == "Reis" || name == "Kichererbsen" { // dry
		kcal = 350
	}
	f := &food.Food{Name: name, Kind: food.KindLeaf, Source: &src, Kcal100g: &kcal, Protein100g: &macro, Fat100g: &macro, Carbs100g: &macro}
	require.NoError(t, e.foods.Create(context.Background(), f), name)
	return f.ID
}

// recipe stores a recipe of lines "400 g Tofu, natur".
func (e *env) recipe(t *testing.T, name string, portions float64, keep int, lines []string, steps ...string) *food.Food {
	t.Helper()
	if len(steps) == 0 {
		steps = []string{"Alles garen."}
	}
	f := &food.Food{Name: name, Kind: food.KindComposed, ReferencePortions: &portions, KeepDays: &keep}
	for i, l := range lines {
		var g float64
		_, err := fmt.Sscanf(l, "%f g", &g)
		require.NoError(t, err)
		_, ing, _ := strings.Cut(l, " g ")
		f.Children = append(f.Children, food.FoodComponent{ChildID: e.leaf(t, ing), Amount: g, Unit: "g", Grams: g, SortOrder: i})
	}
	for i, s := range steps {
		f.Instructions = append(f.Instructions, food.Instruction{StepNumber: i + 1, Text: s})
	}
	require.NoError(t, e.foods.Create(context.Background(), f))
	return f
}

func proposal(name string, lines ...string) recipechange.Proposal {
	return recipechange.Proposal{Name: name, Ingredients: lines, Steps: []string{"Alles garen."}, Changes: []string{"Geändert."}}
}

func (e *env) variant(t *testing.T, base *food.Food, p recipechange.Proposal) recipechange.Result {
	t.Helper()
	res, err := e.svc.Variant(context.Background(), base.ID, p)
	require.NoError(t, err)
	return res
}

// lines are the saved lines of recipe id, "400 g Tofu, natur".
func (e *env) lines(t *testing.T, id int64) []string {
	t.Helper()
	require.NotZero(t, id)
	f, err := e.foods.Get(context.Background(), id)
	require.NoError(t, err)
	out := make([]string, len(f.Children))
	for i, c := range f.Children {
		out[i] = fmt.Sprintf("%g g %s", c.Grams, c.ChildName)
	}
	return out
}

func codes(c recipechange.Check) (blocks, flags []string) {
	for _, f := range c.Blocks {
		blocks = append(blocks, f.Code)
	}
	for _, f := range c.Flags {
		flags = append(flags, f.Code)
	}
	return blocks, flags
}

var (
	shakshuka = []string{
		"220 g Eier", "400 g Tomaten, gehackt (Dose)", "150 g Paprika, rot", "110 g Zwiebeln", "8 g Knoblauch",
		"18 g Olivenöl", "80 g Feta", "160 g Fladenbrot", "10 g Petersilie, frisch",
	}
	shakshukaPerPortion = []string{
		"110 g Eier", "200 g Tomaten, gehackt (Dose)", "75 g Paprika, rot", "55 g Zwiebeln", "4 g Knoblauch",
		"9 g Olivenöl", "40 g Feta", "80 g Fladenbrot", "5 g Petersilie, frisch",
	}
	tofuPan = []string{
		"400 g Tofu, natur", "300 g Brokkoli", "200 g Paprika, rot", "150 g Karotten", "225 g Basmatireis, trocken", "60 g Erdnussmus",
		"40 g Sojasauce", "18 g Rapsöl", "8 g Knoblauch", "10 g Ingwer, frisch", "20 g Zitronensaft",
	}
	tofuPanPerPortion = []string{
		"200 g Tofu, natur", "100 g Brokkoli", "67 g Paprika, rot", "50 g Karotten", "75 g Basmatireis, trocken", "20 g Erdnussmus",
		"13 g Sojasauce", "6 g Rapsöl", "3 g Knoblauch", "3 g Ingwer, frisch", "7 g Zitronensaft",
	}
)

func with(lines []string, i int, line string) []string {
	out := append([]string{}, lines...)
	out[i] = line
	return out
}

func TestVariant_AmountsPerPortionAreScaledToTheRecipe(t *testing.T) {
	t.Parallel()
	e := newEnv(t, "Tofu", "Basmatireis", "Ingwer", "Petersilie")
	e.leaf(t, "Chiliflocken")

	base := e.recipe(t, "Shakshuka", 2, 2, shakshuka)
	res := e.variant(t, base, proposal("Shakshuka, scharf", append(shakshukaPerPortion[:9:9], "2 g Chiliflocken")...))
	assert.Equal(t, append(shakshuka[:9:9], "4 g Chiliflocken"), e.lines(t, res.FoodID))
	assert.InDelta(t, 2, res.Portions, 0)
	_, flags := codes(res.Check)
	assert.Contains(t, flags, "amounts_too_small")
	assert.Equal(t, "4 g Chiliflocken", res.Check.Lines[9].Text)

	// A line too small to tell the two numbers apart does not decide.
	pinch := e.recipe(t, "Shakshuka mit Salz", 2, 2, append(shakshuka[:9:9], "1 g Salz"))
	res = e.variant(t, pinch, proposal("Shakshuka mit Salz und Chili", append(shakshukaPerPortion[:9:9], "0.5 g Salz", "2 g Chiliflocken")...))
	assert.Equal(t, append(shakshuka[:9:9], "1 g Salz", "4 g Chiliflocken"), e.lines(t, res.FoodID))

	// The tofu is the change: 200 g a portion in a recipe of three.
	base = e.recipe(t, "Tofu-Pfanne", 3, 1, tofuPan)
	res = e.variant(t, base, proposal("Tofu-Pfanne mit mehr Tofu", tofuPanPerPortion...))
	assert.Equal(t, with(tofuPan, 0, "600 g Tofu, natur"), e.lines(t, res.FoodID))
}

// "Triple all amounts" corrects a recipe that is wrong as a whole: an edit is
// never scaled back, only flagged.
func TestEdit_IsNeverScaled(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	base := e.recipe(t, "Tofu-Pfanne", 3, 1, []string{"200 g Tofu, natur", "100 g Brokkoli", "50 g Karotten", "20 g Erdnussmus"})
	tripled := []string{"600 g Tofu, natur", "300 g Brokkoli", "150 g Karotten", "60 g Erdnussmus"}
	p := proposal("Tofu-Pfanne", tripled...)
	pv, err := e.svc.PreviewEdit(context.Background(), base.ID, p)
	require.NoError(t, err)
	assert.Equal(t, tripled, pv.After.Ingredients)
	_, flags := codes(pv.Check)
	assert.Equal(t, []string{"amounts_unclear"}, flags)
	res, err := e.svc.Edit(context.Background(), base.ID, p)
	require.NoError(t, err)
	assert.Equal(t, tripled, e.lines(t, res.FoodID))
}

// What the user asked for is never "corrected".
func TestVariant_RealChangesStayAsProposed(t *testing.T) {
	t.Parallel()
	cases := map[string][]string{
		"less oil":            with(shakshuka, 5, "9 g Olivenöl"),
		"more eggs":           with(shakshuka, 0, "440 g Eier"),
		"half the bread":      with(shakshuka, 7, "80 g Fladenbrot"),
		"many halved":         {"220 g Eier", "200 g Tomaten, gehackt (Dose)", "75 g Paprika, rot", "55 g Zwiebeln", "4 g Knoblauch", "9 g Olivenöl", "40 g Feta", "160 g Fladenbrot"},
		"a bit lighter":       {"200 g Eier", "350 g Tomaten, gehackt (Dose)", "130 g Paprika, rot", "95 g Zwiebeln", "7 g Knoblauch", "14 g Olivenöl", "65 g Feta", "135 g Fladenbrot"},
		"half of two of many": {"110 g Eier", "200 g Tomaten, gehackt (Dose)", "300 g Brokkoli"},
		"almost all swapped":  {"110 g Eier", "300 g Brokkoli", "100 g Karotten"},
	}
	for name, lines := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t)
			e.leaf(t, "Brokkoli")
			e.leaf(t, "Karotten")
			base := e.recipe(t, "Shakshuka", 2, 2, shakshuka)
			res := e.variant(t, base, proposal("Shakshuka anders", lines...))
			require.NotZero(t, res.FoodID, res.Check.Blocks)
			assert.Equal(t, lines, e.lines(t, res.FoodID))
			_, flags := codes(res.Check)
			for _, f := range flags {
				assert.NotContains(t, f, "amounts_")
			}
		})
	}
}

// Amounts that look wrong without one clear number of portions stay as proposed
// and are flagged, never scaled and never refused.
func TestVariant_UnclearPortionsStayAndAreFlagged(t *testing.T) {
	t.Parallel()
	cases := map[string]struct{ base, lines []string }{
		"halved with something new": {
			[]string{"250 g Nudeln", "200 g Bergkäse"},
			[]string{"125 g Nudeln", "100 g Bergkäse", "300 g Brokkoli"},
		},
		"two halved, one gone": {
			[]string{"220 g Eier", "80 g Feta", "160 g Fladenbrot"},
			[]string{"110 g Eier", "40 g Feta"},
		},
		"one line left whole": {shakshuka, with(shakshukaPerPortion, 1, "400 g Tomaten, gehackt (Dose)")},
		"no common factor":    {shakshuka, []string{"80 g Eier", "200 g Tomaten, gehackt (Dose)", "40 g Paprika, rot", "60 g Zwiebeln", "2 g Knoblauch", "6 g Olivenöl"}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t)
			e.leaf(t, "Brokkoli")
			res := e.variant(t, e.recipe(t, "Pfanne", 2, 1, tc.base), proposal("Pfanne, klein", tc.lines...))
			assert.Equal(t, tc.lines, e.lines(t, res.FoodID))
			_, flags := codes(res.Check)
			assert.Contains(t, flags, "amounts_unclear")
		})
	}
}

// Only the words differ: "ohne Sellerie" with the same sausage is a promise the
// recipe does not keep.
func TestChange_OfWordsOnlyIsRefused(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.leaf(t, "Paprika")
	e.household(t, func(p *profile.Profile) { p.DietaryRestrictions = []string{"Sellerieallergie"} })
	base := e.recipe(t, "Bratwurst-Reispfanne", 4, 1, []string{"700 g Bratwurst", "700 g Naturreis"})
	p := proposal("Bratwurst-Reispfanne ohne Sellerie", "700 g Bratwurst (Etikett auf Sellerie prüfen)", "700 g Naturreis")
	res := e.variant(t, base, p)
	assert.Zero(t, res.FoodID)
	blocks, _ := codes(res.Check)
	assert.Equal(t, []string{"nothing_changed"}, blocks)
	pv, err := e.svc.PreviewEdit(context.Background(), base.ID, p)
	require.NoError(t, err)
	blocks, _ = codes(pv.Check)
	assert.Equal(t, []string{"nothing_changed"}, blocks)

	amount, step, swap := p, p, p
	amount.Ingredients = []string{"600 g Bratwurst", "700 g Naturreis"}
	step.Steps = []string{"Alles 20 Minuten garen."}
	swap.Ingredients = []string{"700 g Paprika", "700 g Naturreis"}
	for name, p := range map[string]recipechange.Proposal{"amount": amount, "step": step, "swap": swap} {
		blocks, _ := codes(e.variant(t, base, p).Check)
		assert.Empty(t, blocks, name)
	}
}

// A new name is a change of its own in an edit, unless it claims the recipe free
// of something: the food is the same.
func TestEdit_RenamesButPromisesNothingNew(t *testing.T) {
	t.Parallel()
	cases := map[string]struct {
		was, now string
		ok       bool
	}{
		"rename":              {"Bratwurst-Reispfanne", "Omas Wurstpfanne", true},
		"celery-free":         {"Bratwurst-Reispfanne", "Bratwurst-Reispfanne (selleriefrei)", false},
		"inflected":           {"Bratwurst-Reispfanne", "Selleriefreie Bratwurst-Reispfanne", false},
		"english":             {"Sausage rice", "Celery-free sausage rice", false},
		"vegan":               {"Bratwurst-Reispfanne", "Vegane Reispfanne", false},
		"without gluten":      {"Bratwurst-Reispfanne", "Reispfanne ohne Gluten", false},
		"without celery":      {"Sausage rice", "Sausage rice without celery", false},
		"celery free":         {"Sausage rice", "Celery free sausage rice", false},
		"free of":             {"Sausage rice", "Sausage rice, free of celery", false},
		"frei von":            {"Bratwurst-Reispfanne", "Reispfanne frei von Zucker und Sellerie", false},
		"cream is dairy":      {"Bratwurst-Reispfanne", "Reispfanne ohne Sahne", false},
		"harmless ohne":       {"Bratwurst-Reispfanne", "Pfanne ohne Stress", true},
		"ohne, then mit":      {"Bratwurst-Reispfanne", "Pfanne ohne Stress mit Sellerie", true},
		"the claim was there": {"Glutenfreie Reispfanne", "Omas Reispfanne (glutenfrei)", true},
		"the same name":       {"Bratwurst-Reispfanne", "Bratwurst-Reispfanne", false},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t)
			lines := []string{"700 g Bratwurst", "700 g Naturreis"}
			base := e.recipe(t, tc.was, 4, 1, lines)
			p := proposal(tc.now, lines...)
			pv, err := e.svc.PreviewEdit(context.Background(), base.ID, p)
			require.NoError(t, err)
			res, err := e.svc.Edit(context.Background(), base.ID, p)
			require.NoError(t, err)
			got, err := e.foods.Get(context.Background(), base.ID)
			require.NoError(t, err)
			for _, chk := range []recipechange.Check{pv.Check, res.Check} {
				blocks, _ := codes(chk)
				if tc.ok {
					assert.Empty(t, blocks)
				} else {
					assert.Equal(t, []string{"nothing_changed"}, blocks)
				}
			}
			if tc.ok {
				assert.Equal(t, tc.now, got.Name)
			} else {
				assert.Zero(t, res.FoodID)
				assert.Equal(t, tc.was, got.Name)
			}
			p.Name += " neu"
			blocks, _ := codes(e.variant(t, base, p).Check)
			assert.Equal(t, []string{"nothing_changed"}, blocks, "a variant with only a name")
		})
	}
}

// Two cans are not two cans of the dry chickpeas the recipe has.
func TestVariant_CannedIsNotTheDryFoodOfTheBase(t *testing.T) {
	t.Parallel()
	e := newEnv(t, "Kichererbsen")
	e.leaf(t, "Karotten")
	base := e.recipe(t, "Kichererbsentopf", 2, 2, []string{"200 g Kichererbsen", "300 g Karotten"})
	p := proposal("Kichererbsentopf aus der Dose", "2 Dosen Kichererbsen", "300 g Karotten")
	for range 2 { // the second time the canned food is in the library
		res := e.variant(t, base, p)
		assert.Equal(t, []string{"800 g Kichererbsen (Dose)", "300 g Karotten"}, e.lines(t, res.FoodID))
	}
}

// Spoons and kilos are read as ml and g: the scaled line says so.
func TestVariant_ScaledLinesNameTheUnitOfTheAmount(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.leaf(t, "Wasser")
	e.leaf(t, "Kartoffeln")
	base := e.recipe(t, "Tofu-Pfanne", 3, 1, tofuPan)
	res := e.variant(t, base, proposal("Tofu-Pfanne mit Kartoffeln", append(tofuPanPerPortion[:11:11], "2 EL Wasser", "0.5 kg Kartoffeln")...))
	require.NotZero(t, res.FoodID, res.Check.Blocks)
	assert.Equal(t, "90 ml Wasser", res.Check.Lines[11].Text)
	assert.Equal(t, "1500 g Kartoffeln", res.Check.Lines[12].Text)
}

// The base is kept two days, one too many for rice.
func TestVariant_KeepDaysOfTheBaseAreLoweredNotRefused(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.leaf(t, "Reis")
	base := e.recipe(t, "Tofu-Pfanne", 3, 2, tofuPan)
	res := e.variant(t, base, proposal("Tofu-Pfanne mit mehr Tofu", with(tofuPan, 0, "600 g Tofu, natur")...))
	blocks, flags := codes(res.Check)
	require.Empty(t, blocks)
	assert.Equal(t, []string{"keep_days_lowered"}, flags, "named once")
	v, err := e.foods.Get(context.Background(), res.FoodID)
	require.NoError(t, err)
	assert.Equal(t, 1, *v.KeepDays)

	// Rice added by the variant itself: the same.
	base = e.recipe(t, "Tofu mit Brokkoli", 3, 2, tofuPan[:4])
	res = e.variant(t, base, proposal("Tofu mit Brokkoli und Reis", append(tofuPan[:4:4], "225 g Reis")...))
	require.NotZero(t, res.FoodID, res.Check.Blocks)
}

func TestEdit_BaseProblemWarnsAndANewOneBlocks(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.leaf(t, "Reis")
	edit := func(base *food.Food, p recipechange.Proposal) recipechange.Check {
		t.Helper()
		res, err := e.svc.Edit(context.Background(), base.ID, p)
		require.NoError(t, err)
		return res.Check
	}
	blocks, flags := codes(edit(e.recipe(t, "Tofu-Pfanne", 3, 2, tofuPan), proposal("Tofu-Pfanne", with(tofuPan, 7, "9 g Rapsöl")...)))
	assert.Empty(t, blocks)
	assert.Equal(t, []string{"keep_days"}, flags)

	blocks, _ = codes(edit(e.recipe(t, "Tofu mit Brokkoli", 3, 2, tofuPan[:4]), proposal("Tofu mit Reis", append(tofuPan[:4:4], "225 g Reis")...)))
	assert.Equal(t, []string{"keep_days"}, blocks, "new with the edit")

	// A second dish that keeps too long is new although rice is there already.
	fish := e.recipe(t, "Reis mit Hähnchen", 3, 4, []string{"225 g Reis", "400 g Hähnchenbrust"})
	e.leaf(t, "Lachs")
	blocks, _ = codes(edit(fish, proposal("Reis mit Lachs", "225 g Reis", "400 g Lachs")))
	assert.Equal(t, []string{"keep_days"}, blocks)
}

// hazard saves a variant of a recipe of lines and steps and returns its check.
func hazard(t *testing.T, lines, steps, newLines, newSteps []string) (blocks, flags []string) {
	t.Helper()
	e := newEnv(t)
	for _, l := range newLines {
		_, name, _ := strings.Cut(l, " g ")
		e.leaf(t, name)
	}
	p := proposal("Anders als vorher", newLines...)
	p.Steps = newSteps
	return codes(e.variant(t, e.recipe(t, "Gericht", 2, 1, lines, steps...), p).Check)
}

// A safety block is the base's own only from the same ingredient or step.
func TestVariant_NewHazardOfTheSameKindBlocks(t *testing.T) {
	t.Parallel()
	garlic := []string{"50 g Knoblauchöl", "300 g Karotten"}
	beans := []string{"50 g Bohnenpaste", "300 g Karotten"}
	mince := []string{"300 g Rinderhack", "300 g Karotten"}
	chicken := []string{"400 g Hähnchenbrust", "300 g Brokkoli"}
	cases := map[string]struct {
		code                            string
		lines, steps, newLines, newStep []string
		own                             bool
	}{
		"oil, more carrots":    {"garlic_herbs_in_oil", garlic, []string{"Garen."}, with(garlic, 1, "400 g Karotten"), []string{"Garen.", "Umrühren."}, true},
		"oil, rosemary in oil": {"garlic_herbs_in_oil", garlic, []string{"Garen."}, append(garlic[:2:2], "5 g Rosmarin"), []string{"Garen.", "Rosmarin mit Öl bedecken und zwei Wochen lagern."}, false},
		"oil, a second one":    {"garlic_herbs_in_oil", garlic, []string{"Garen."}, append(garlic[:2:2], "20 g Rosmarinöl"), []string{"Garen."}, false},
		"paste, more carrots":  {"canning", beans, []string{"Fermentierte Paste einrühren."}, with(beans, 1, "400 g Karotten"), []string{"Fermentierte Paste einrühren."}, true},
		"paste, preserved":     {"canning", beans, []string{"Fermentierte Paste einrühren."}, with(beans, 1, "400 g Karotten"), []string{"Fermentierte Paste einrühren.", "In Gläsern einwecken."}, false},
		"rare, more carrots":   {"rare_unsafe", mince, []string{"Rosa braten."}, with(mince, 1, "400 g Karotten"), []string{"Rosa braten."}, true},
		"rare, chicken added":  {"rare_unsafe", mince, []string{"Rosa braten."}, append(mince[:2:2], "300 g Hähnchenbrust"), []string{"Rosa braten."}, false},
		"core, the same":       {"core_temp_low", chicken, []string{"Auf 65 °C Kerntemperatur garen."}, with(chicken, 1, "400 g Brokkoli"), []string{"Auf 65 °C Kerntemperatur garen."}, true},
		"core, hotter":         {"core_temp_low", chicken, []string{"Auf 65 °C Kerntemperatur garen."}, chicken, []string{"Auf 68 °C Kerntemperatur garen."}, true},
		"core, colder":         {"core_temp_low", chicken, []string{"Auf 65 °C Kerntemperatur garen."}, chicken, []string{"Auf 60 °C Kerntemperatur garen."}, false},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			blocks, flags := hazard(t, tc.lines, tc.steps, tc.newLines, tc.newStep)
			if tc.own {
				assert.Empty(t, blocks)
				assert.Contains(t, flags, tc.code)
			} else {
				assert.Equal(t, []string{tc.code}, blocks)
			}
		})
	}
}

// A dough nearer to what works than the base's is not refused, one further off is.
func TestVariant_BakingRatioBlocksOnlyWhenWorse(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	cake := []string{"200 g Mehl", "200 g Milch", "100 g Butter", "400 g Zucker"}
	base := e.recipe(t, "Kuchen", 8, 1, cake)
	blocks, flags := codes(e.variant(t, base, proposal("Kuchen mit weniger Zucker", with(cake, 3, "340 g Zucker")...)).Check)
	assert.Empty(t, blocks)
	assert.Contains(t, flags, "baking_ratio")
	blocks, _ = codes(e.variant(t, base, proposal("Kuchen mit mehr Zucker", with(cake, 3, "440 g Zucker")...)).Check)
	assert.Equal(t, []string{"baking_ratio"}, blocks)
}

// An allergen or the diet blocks although the base holds the same food.
func TestVariant_AllergenAndDietBlockWhateverTheBaseHolds(t *testing.T) {
	t.Parallel()
	for code, set := range map[string]func(*profile.Profile){
		"allergen":      func(p *profile.Profile) { p.DietaryRestrictions = []string{"Erdnussallergie"} },
		"diet_conflict": func(p *profile.Profile) { p.DietType = profile.DietVegan },
	} {
		t.Run(code, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t)
			e.household(t, set)
			lines := slices.Concat(tofuPan, []string{"50 g Feta"})
			base := e.recipe(t, "Tofu-Pfanne", 3, 2, lines)
			res := e.variant(t, base, proposal("Tofu-Pfanne, mild", with(lines, 9, "5 g Ingwer, frisch")...))
			assert.Zero(t, res.FoodID)
			blocks, _ := codes(res.Check)
			assert.Contains(t, blocks, code)
		})
	}
}

// The matcher found the base's own "Naturreis" (cooked, 150 kcal) implausible and
// brought a new food with its name, which the library refuses: "409 duplicate
// name", read as the recipe's.
func TestVariant_KeepsTheIngredientsOfTheBase(t *testing.T) {
	t.Parallel()
	e := newEnv(t, "Naturreis", "Bratwurst", "Paprikapulver")
	paprika := e.leaf(t, "Paprikapulver")
	lines := []string{"700 g Bratwurst", "700 g Naturreis", "700 g Knollensellerie"}
	base := e.recipe(t, "Bratwurst-Reispfanne", 4, 1, lines)
	res := e.variant(t, base, proposal("Bratwurst-Reispfanne, scharf", append(lines[:3:3], "5 g Paprikapulver")...))
	require.NotZero(t, res.FoodID, res.Check.Blocks)
	v, err := e.foods.Get(context.Background(), res.FoodID)
	require.NoError(t, err)
	for i, c := range base.Children {
		assert.Equal(t, c.ChildID, v.Children[i].ChildID, lines[i])
	}
	assert.Equal(t, paprika, v.Children[3].ChildID, "a food of the library is not added twice")
}

func TestVariant_TakenNameGetsAnEnding(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	base := e.recipe(t, "Shakshuka", 2, 2, shakshuka)
	p := proposal("shakshuka", with(shakshuka, 5, "9 g Olivenöl")...)
	assert.Equal(t, "shakshuka (Variante)", e.variant(t, base, p).Name)
	assert.Equal(t, "shakshuka (Variante 2)", e.variant(t, base, p).Name)
	e.household(t, func(p *profile.Profile) { p.Locale = "en" })
	assert.Equal(t, "shakshuka (variant)", e.variant(t, base, p).Name)
	p.Name = "Shakshuka mit wenig Öl"
	assert.Equal(t, p.Name, e.variant(t, base, p).Name)
}
