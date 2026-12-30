package recipechange

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"

	"github.com/jaltszeimer/plantry/backend/internal/domain"
	"github.com/jaltszeimer/plantry/backend/internal/domain/diet"
	"github.com/jaltszeimer/plantry/backend/internal/domain/food"
	"github.com/jaltszeimer/plantry/backend/internal/domain/gates"
	"github.com/jaltszeimer/plantry/backend/internal/domain/importer"
)

// What a changed recipe takes from its base: the foods of the lines it keeps,
// the number of portions, and the checks the base breaks already.

// ownFoods gives a line that names an ingredient of the base that very food,
// and a line whose match would be a new food with the name of a library
// ingredient that ingredient. The matcher may pick another food for either
// ("Naturreis" with the user's own kcal), which changed the numbers of a line
// nobody touched, or failed the save on the taken name. It returns per line the
// index of the base line it keeps, -1 for none.
func (s *Service) ownFoods(ctx context.Context, base *food.Food, nodes map[int64]*food.Food, drafts []importer.DraftIngredient, lines []food.LineMatch) ([]int, error) {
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
		c := m.Candidates[m.Pick]
		for _, name := range []string{c.Name, c.Names[food.LangDE], c.Names[food.LangEN]} {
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
			f, err := s.foods.Get(ctx, id)
			if err != nil {
				return nil, err
			}
			if f.Kcal100g == nil {
				m.Pick, m.Reason = -1, food.ReasonNutrition
			} else {
				useFood(m, id, f.Name, f.GateAllergens())
			}
			break
		}
	}
	return kept, nil
}

func useFood(m *food.LineMatch, id int64, name string, stored map[string]bool) {
	m.Pick = 0
	m.Candidates = []food.Candidate{{Name: name, Source: food.SourceLocal, ExistingID: &id, Stored: stored}}
}

// keptLine is the base line a proposed line keeps: the one it names, else the
// one whose food it was matched to; -1 when it keeps none that is not taken.
func keptLine(children []food.FoodComponent, taken []int, d importer.DraftIngredient, m food.LineMatch) int {
	for _, same := range []func(c food.FoodComponent) bool{
		func(c food.FoodComponent) bool { return names(d, c.ChildName) },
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
// than ref, the base's: usually one portion, as the food lookup shows them.
// mixed is a proposal that is neither the base's portions nor one other number.
//
// It looks only at the weighed lines the proposal keeps, never at the totals,
// so a real change is not taken for a slip. A real change ("less oil", "more
// tofu") leaves ingredients of the base at their amount, and one line at its old
// amount is enough to leave everything as it is. In a slip none is: all moved by
// one factor n/ref, but for the line the user wanted changed. So it takes at
// least three lines (both of a base of two), half of the base and two thirds of
// the kept lines at one such factor, and a factor of 2/3 or less or 3/2 or more:
// "a bit lighter" is never one.
func givenPortions(base []food.FoodComponent, kept []int, lines []food.LineMatch, ref float64) (given int, mixed bool) {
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
	if agree >= min(3, max(2, weighed)) && agree*2 >= weighed && agree*3 >= len(ps)*2 {
		old := at(1, float64(given)/ref)
		if old == 0 {
			return given, false
		}
		// All but one ingredient at one other number of portions.
		return 0, old == 1 && agree >= 4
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
		unit := d.OriginalUnit
		if unit == "" {
			unit = d.Unit
		}
		d.RawText = strings.Join(strings.Fields(formatAmount(d.Amount)+" "+unit+" "+name), " ")
	}
}

// baseKeeps are the safety blocks a changed recipe may share with its base.
// Never an allergen, a never item, the diet or a missing part.
var baseKeeps = []string{"keep_days", "core_temp_low", "rare_unsafe", "kidney_beans_unboiled", "garlic_herbs_in_oil", "canning", "baking_ratio"}

// againstBase turns each block the base breaks in the same way, with the same
// figures, into a flag: the user did not ask about it. One more or a worse one
// blocks.
func againstBase(res gates.Result, base []gates.Finding) gates.Result {
	left := slices.Clone(base)
	out := gates.Result{Flags: res.Flags}
	for _, b := range res.Blocks {
		i := slices.IndexFunc(left, func(o gates.Finding) bool { return o.Code == b.Code && maps.Equal(o.Params, b.Params) })
		if i < 0 || !slices.Contains(baseKeeps, b.Code) {
			out.Blocks = append(out.Blocks, b)
			continue
		}
		left = slices.Delete(left, i, i+1)
		out.Flags = append(out.Flags, b)
	}
	return out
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
