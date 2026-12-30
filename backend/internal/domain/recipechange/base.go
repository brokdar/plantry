package recipechange

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/jaltszeimer/plantry/backend/internal/domain"
	"github.com/jaltszeimer/plantry/backend/internal/domain/diet"
	"github.com/jaltszeimer/plantry/backend/internal/domain/food"
	"github.com/jaltszeimer/plantry/backend/internal/domain/gates"
	"github.com/jaltszeimer/plantry/backend/internal/domain/importer"
	"github.com/jaltszeimer/plantry/backend/internal/domain/units"
)

// What a changed recipe takes from its base: the foods of the lines it keeps,
// the number of portions, and the checks the base breaks already.

// ownFoods gives a line that names an ingredient of the base that very food,
// and a line whose match would be a new food with the name of a library
// ingredient that ingredient. The matcher may pick another food for either
// ("Naturreis" with the user's own kcal), which changed the numbers of a line
// nobody touched, or failed the save on the taken name. It returns per line the
// index of the base line it keeps, -1 for none.
func (s *Service) ownFoods(ctx context.Context, base *food.Food, nodes map[int64]*food.Food, drafts []importer.DraftIngredient, lines []food.LineMatch, lang string) ([]int, error) {
	kept := make([]int, len(lines))
	for i := range lines {
		d, m := drafts[i], &lines[i]
		kept[i] = keptLine(base.Children, kept[:i], d, *m)
		if kept[i] >= 0 {
			c := base.Children[kept[i]]
			if n := nodes[c.ChildID]; n.Kind == food.KindComposed || n.Kcal100g != nil {
				useFood(m, c.ChildID, c.ChildName, food.GateAllergensOf(nodes, c.ChildID))
				if d.Amount > 0 && c.Amount > 0 && d.Unit == c.Unit && !d.ToTaste && !c.ToTaste {
					g := d.Amount * c.Grams / c.Amount
					m.Grams = &g
				}
				continue
			}
		}
		if m.Pick < 0 || m.Candidates[m.Pick].ExistingID != nil || m.Candidates[m.Pick].Stored != nil {
			continue
		}
		c := &m.Candidates[m.Pick]
		f, err := s.leafNamed(ctx, c.Name, c.Names[food.LangDE], c.Names[food.LangEN])
		if err != nil {
			return nil, err
		}
		if word := container(d.RawText); f != nil && word != "" && container(f.Name) == "" {
			// "2 cans of chickpeas" is another food than the dry "Chickpeas".
			c.Name += " (" + containerWords[word][lang] + ")"
			c.Names = food.Names{food.LangSource: c.Names[food.LangSource]}
			if f, err = s.leafNamed(ctx, c.Name); err != nil {
				return nil, err
			}
		}
		switch {
		case f == nil:
		case f.Kcal100g == nil:
			m.Pick, m.Reason = -1, food.ReasonNutrition
		default:
			useFood(m, f.ID, f.Name, f.GateAllergens())
		}
	}
	return kept, nil
}

// leafNamed is the library ingredient with the first of names that is taken,
// nil when none is.
func (s *Service) leafNamed(ctx context.Context, names ...string) (*food.Food, error) {
	for _, name := range names {
		if name == "" {
			continue
		}
		id, err := s.foods.LeafIDByName(ctx, name)
		if errors.Is(err, domain.ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		return s.foods.Get(ctx, id)
	}
	return nil, nil
}

var containerWords = map[string]map[string]string{"can": {"de": "Dose", "en": "can"}, "jar": {"de": "Glas", "en": "jar"}}

// container is "can" or "jar" when text names one, else "".
func container(text string) string {
	for _, w := range strings.FieldsFunc(text, func(r rune) bool { return !unicode.IsLetter(r) }) {
		if u := units.Normalize(w); containerWords[u] != nil {
			return u
		}
	}
	return ""
}

func useFood(m *food.LineMatch, id int64, name string, stored map[string]bool) {
	m.Pick = 0
	m.Candidates = []food.Candidate{{Name: name, Source: food.SourceLocal, ExistingID: &id, Stored: stored}}
}

// keptLine is the base line a proposed line keeps: the one it names, else the
// one whose food it was matched to; -1 when it keeps none that is not taken. A
// can or jar against a weight may be another state of the food (canned and dry
// chickpeas), so there the name decides nothing.
func keptLine(children []food.FoodComponent, taken []int, d importer.DraftIngredient, m food.LineMatch) int {
	for _, same := range []func(c food.FoodComponent) bool{
		func(c food.FoodComponent) bool {
			return names(d, c.ChildName) && (container(d.RawText) == "") == (container(lineText(c)) == "")
		},
		func(c food.FoodComponent) bool {
			return m.Pick >= 0 && m.Candidates[m.Pick].ExistingID != nil && *m.Candidates[m.Pick].ExistingID == c.ChildID
		},
	} {
		for k, c := range children {
			if same(c) && !slices.Contains(taken, k) {
				return k
			}
		}
	}
	return -1
}

// names reports a line that is an amount and exactly this name: "200 g Tofu,
// natur" names "Tofu, natur", "5 g red onions" does not name "onions".
func names(d importer.DraftIngredient, name string) bool {
	if d.Note == "" && diet.Fold(d.Name) == diet.Fold(name) {
		return true
	}
	rest, ok := strings.CutSuffix(diet.Fold(strings.TrimSpace(d.RawText)), diet.Fold(name))
	if !ok {
		return false
	}
	rest = strings.TrimSpace(strings.TrimLeft(rest, "0123456789.,/ ½¼¾"))
	return rest == "" || rest == diet.Fold(d.OriginalUnit) || rest == diet.Fold(d.Unit)
}

const maxGivenPortions = 12

// givenPortions finds amounts that were given for another number of portions
// than ref, the base's: usually one portion, as the food lookup shows them. off
// is a proposal whose amounts look wrong for ref without one clear number: they
// stay as proposed and the user is told.
//
// It looks only at the weighed lines the proposal keeps, never at the totals,
// so a real change is not taken for a slip. A real change ("less oil", "more
// tofu") leaves ingredients of the base at their amount, and one line at its old
// amount is enough for given to be 0. In a slip none is: all moved by one factor
// n/ref, but for the line the user wanted changed. So given takes at least three
// lines and two thirds of the base's at one such factor, and a factor of 2/3 or
// less or 3/2 or more: "a bit lighter" is never one.
func givenPortions(base []food.FoodComponent, kept []int, lines []food.LineMatch, ref float64) (given int, off bool) {
	type pair struct{ was, now float64 }
	var ps []pair
	weighed := 0
	for _, c := range base {
		if !c.ToTaste && c.Grams > 0 {
			weighed++
		}
	}
	for i, k := range kept {
		if k >= 0 && lines[i].Grams != nil && !base[k].ToTaste && base[k].Grams > 0 {
			ps = append(ps, pair{base[k].Grams, *lines[i].Grams})
		}
	}
	// at counts the lines at f times the base, not those too small to tell it
	// from g times.
	at := func(f, g float64) (n int) {
		for _, p := range ps {
			if near(p.now, p.was*f) && !near(p.now, p.was*g) {
				n++
			}
		}
		return n
	}
	agree := 0
	for n := 1; n <= maxGivenPortions; n++ {
		f := float64(n) / ref
		if f > 0.67 && f < 1.5 {
			continue
		}
		if c := at(f, 1); c > agree {
			given, agree = n, c
		}
	}
	if agree >= 2 && agree*2 >= weighed && agree*3 >= len(ps)*2 {
		old := at(1, float64(given)/ref)
		if old == 0 && agree >= 3 && agree*3 >= weighed*2 {
			return given, false
		}
		return 0, old*4 <= agree
	}
	// Every kept ingredient far down, or every one far up, by different factors.
	far := func(p pair) bool { return p.now <= p.was*0.67 }
	if len(ps) > 0 && ps[0].now > ps[0].was {
		far = func(p pair) bool { return p.now >= p.was*1.5 }
	}
	return 0, len(ps) >= 3 && len(ps)*2 >= weighed && !slices.ContainsFunc(ps, func(p pair) bool { return !far(p) })
}

// near compares grams as a model rounds them: to whole grams or by a few percent.
func near(a, b float64) bool { return math.Abs(a-b) <= max(0.6, b*0.05) }

// rescale turns amounts given for f times the base's portions into amounts for
// the base's portions. A kept line that only was rounded gets the base's amount.
func rescale(base []food.FoodComponent, kept []int, drafts []importer.DraftIngredient, lines []food.LineMatch, f float64) {
	for i := range lines {
		d, m := &drafts[i], &lines[i]
		if m.Grams == nil || d.ToTaste {
			continue
		}
		name := d.Name
		if d.Note != "" {
			name += ", " + d.Note
		}
		if k := kept[i]; k >= 0 {
			c := base[k]
			name = c.ChildName
			if !c.ToTaste && near(*m.Grams, c.Grams*f) {
				d.Amount, d.Unit, m.Grams, d.RawText = c.Amount, c.Unit, &c.Grams, lineText(c)
				continue
			}
		}
		g := math.Round(*m.Grams/f*100) / 100
		d.Amount, m.Grams = math.Round(d.Amount/f*100)/100, &g
		unit := d.Unit
		if units.IsCount(unit) && d.OriginalUnit != "" {
			unit = d.OriginalUnit // the user's word for it; spoons and kilos are ml and g by now
		}
		d.RawText = strings.Join(strings.Fields(formatAmount(d.Amount)+" "+unit+" "+name), " ")
	}
}

// renames reports an edit that gives the recipe another name, which claims no
// more to be free of something than the old one: with the same foods that would
// be a false promise.
func renames(was, now string) bool {
	old := gates.FreeClaims(was)
	return !sameText(was, now) &&
		!slices.ContainsFunc(gates.FreeClaims(now), func(c string) bool { return !slices.Contains(old, c) })
}

// unchanged reports a proposal with the foods, amounts and steps of the base:
// only its words differ.
func unchanged(base *food.Food, kept []int, drafts []importer.DraftIngredient, lines []food.LineMatch, steps []string) bool {
	if len(lines) != len(base.Children) {
		return false
	}
	for i, k := range kept {
		if k < 0 {
			return false
		}
		c, taste := base.Children[k], drafts[i].ToTaste || lines[i].Grams == nil
		if taste != c.ToTaste || !taste && math.Abs(*lines[i].Grams-c.Grams) > 0.05 {
			return false
		}
	}
	return slices.EqualFunc(stepTexts(instructions(steps)), stepTexts(base.Instructions), sameText)
}

func sameText(a, b string) bool {
	return diet.Fold(strings.TrimSpace(a)) == diet.Fold(strings.TrimSpace(b))
}

// againstBase runs the gates on the changed recipe r and turns each safety block
// that is the base's own into a flag: the user did not ask about it. base are
// the blocks of the base, steps its steps.
func againstBase(r gates.Recipe, h gates.Household, kept []int, base []gates.Finding, steps []string) gates.Result {
	res := gates.Check(r, h)
	out := gates.Result{Flags: res.Flags}
	for _, b := range res.Blocks {
		if baseOwns(r, kept, b, base, steps) {
			out.Flags = append(out.Flags, b)
		} else {
			out.Blocks = append(out.Blocks, b)
		}
	}
	return out
}

// baseOwns reports a safety block the base has too, no worse, and that no new
// ingredient or step brings. Never an allergen, a never item, the diet or a
// missing part. In doubt the block is new.
func baseOwns(r gates.Recipe, kept []int, b gates.Finding, base []gates.Finding, steps []string) bool {
	has := func(ok func(o gates.Finding) bool) bool {
		return slices.ContainsFunc(base, func(o gates.Finding) bool { return o.Code == b.Code && ok(o) })
	}
	switch b.Code {
	case "baking_ratio":
		return has(func(o gates.Finding) bool {
			return o.Params["kind"] == b.Params["kind"] && o.Params["part"] == b.Params["part"] && beyond(b, "ratio") <= beyond(o, "ratio")
		})
	case "keep_days":
		return has(func(o gates.Finding) bool { return beyond(b, "days") <= beyond(o, "days") }) && !newHazard(r, kept, b.Code, base, steps)
	case "core_temp_low", "rare_unsafe", "kidney_beans_unboiled", "garlic_herbs_in_oil", "canning":
		return has(func(gates.Finding) bool { return true }) && !newHazard(r, kept, b.Code, base, steps)
	}
	return false
}

// beyond is how far a finding's value lies outside its limits.
func beyond(f gates.Finding, value string) float64 {
	num := func(key string, missing float64) float64 {
		if v, err := strconv.ParseFloat(f.Params[key], 64); err == nil {
			return v
		}
		return missing
	}
	if f.Params["max"] == "" { // a part the dough lacks altogether
		return math.Inf(1)
	}
	v := num(value, 0)
	return max(num("min", 0)-v, v-num("max", 0))
}

// newHazard reports that an ingredient or a step the base does not have causes
// code by itself. The gates name only the first cause they find, so each new one
// is checked alone: an ingredient with the steps and without, a step with all
// ingredients, as if the dish were stored.
func newHazard(r gates.Recipe, kept []int, code string, base []gates.Finding, baseSteps []string) bool {
	blocks := func(ings []gates.Ingredient, steps []string, days int) []gates.Finding {
		one := r
		one.Ingredients, one.Steps, one.KeepDays = ings, steps, days
		return slices.DeleteFunc(gates.Check(one, gates.Household{}).Blocks, func(f gates.Finding) bool { return f.Code != code })
	}
	for i, in := range r.Ingredients {
		if kept[i] >= 0 {
			continue
		}
		for _, steps := range [][]string{r.Steps, nil} {
			if len(blocks([]gates.Ingredient{in}, steps, r.KeepDays)) > 0 && len(blocks(nil, steps, r.KeepDays)) == 0 {
				return true
			}
		}
	}
	for _, st := range r.Steps {
		if slices.ContainsFunc(baseSteps, func(o string) bool { return sameText(st, o) }) {
			continue
		}
		for _, f := range blocks(r.Ingredients, []string{st}, 1) {
			if f.Step >= 0 && !hotter(st, f, base, baseSteps) {
				return true
			}
		}
	}
	return false
}

// hotter reports a step of the base with nothing but a higher core temperature.
func hotter(step string, f gates.Finding, base []gates.Finding, baseSteps []string) bool {
	return slices.ContainsFunc(base, func(o gates.Finding) bool {
		now, was := f.Params["stated"], o.Params["stated"]
		a, errA := strconv.Atoi(now)
		b, errB := strconv.Atoi(was)
		return errA == nil && errB == nil && o.Step >= 0 && a >= b &&
			sameText(strings.ReplaceAll(step, now, "#"), strings.ReplaceAll(baseSteps[o.Step], was, "#"))
	})
}

// freeName is name, or name with a short ending when a recipe has it already.
func (s *Service) freeName(ctx context.Context, name, lang string) (string, error) {
	res, err := s.foods.List(ctx, food.ListQuery{Kind: food.KindComposed, Archive: food.ArchiveAll, Limit: math.MaxInt32})
	if err != nil {
		return "", fmt.Errorf("recipe names: %w", err)
	}
	taken := make(map[string]bool, len(res.Items))
	for _, f := range res.Items {
		taken[diet.Fold(strings.TrimSpace(f.Name))] = true
	}
	word := "variant"
	if lang == "de" {
		word = "Variante"
	}
	free := name
	for n := 1; taken[diet.Fold(free)]; n++ {
		free = name + " (" + word + ")"
		if n > 1 {
			free = fmt.Sprintf("%s (%s %d)", name, word, n)
		}
	}
	return free, nil
}
