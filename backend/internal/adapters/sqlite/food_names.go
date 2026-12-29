package sqlite

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/jaltszeimer/plantry/backend/internal/adapters/sqlite/sqlcgen"
	"github.com/jaltszeimer/plantry/backend/internal/domain"
	"github.com/jaltszeimer/plantry/backend/internal/domain/food"
)

// foldName is the SQL that folds a name's case. It must stay the expression
// of migration 00083, whose indexes it uses: lower() folds ASCII only.
func foldName(expr string) string {
	return "lower(replace(replace(replace(replace(" + expr + ", 'Ä', 'ä'), 'Ö', 'ö'), 'Ü', 'ü'), 'É', 'é'))"
}

// nameLang is the language the user reads food names in.
func nameLang(ctx context.Context, q *sqlcgen.Queries) (string, error) {
	p, err := q.GetProfile(ctx)
	if err != nil {
		return "", fmt.Errorf("profile locale: %w", err)
	}
	return food.NameLang(p.Locale), nil
}

// namesOf returns the stored names of the given leaves, in one query.
func namesOf(ctx context.Context, q *sqlcgen.Queries, ids ...int64) (map[int64]food.Names, error) {
	rows, err := q.ListFoodNames(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("food names: %w", err)
	}
	out := make(map[int64]food.Names, len(ids))
	for _, row := range rows {
		if out[row.FoodID] == nil {
			out[row.FoodID] = food.Names{}
		}
		out[row.FoodID][row.Lang] = row.Name
	}
	return out, nil
}

// attachLeafData loads the names and the user's allergen words of the leaves
// in items.
func (r *FoodRepo) attachLeafData(ctx context.Context, items []food.Food) error {
	var leaves []int64
	for i := range items {
		if items[i].Kind == food.KindLeaf {
			leaves = append(leaves, items[i].ID)
		}
	}
	if len(leaves) == 0 {
		return nil
	}
	names, err := namesOf(ctx, r.queriesFor(ctx), leaves...)
	if err != nil {
		return err
	}
	words, err := allergenWordsOf(ctx, r.queriesFor(ctx), leaves...)
	if err != nil {
		return err
	}
	for i := range items {
		items[i].Names, items[i].AllergenWords = names[items[i].ID], words[items[i].ID]
	}
	return nil
}

// saveNewNames stores the names of the leaf just created. Its name in the
// language it is not displayed in came along from the matcher: when another
// leaf has it ("Paprika" is a vegetable in German and a spice in English),
// the new leaf does without.
func (r *FoodRepo) saveNewNames(ctx context.Context, q *sqlcgen.Queries, f *food.Food) error {
	for _, l := range []string{food.LangDE, food.LangEN} {
		n := f.Names[l]
		if n == "" || n == f.Name {
			continue
		}
		id, err := r.LeafIDByName(ctx, n)
		if err != nil && !errors.Is(err, domain.ErrNotFound) {
			return err
		}
		if err == nil && id != f.ID {
			slog.InfoContext(ctx, "food name left out: another food has it", "food_id", f.ID, "lang", l, "other_id", id)
			delete(f.Names, l)
		}
	}
	return saveNames(ctx, q, f)
}

// settleNames merges the stored names into the edited leaf f and gives it the
// stored allergen words, which an edit does not change.
func (r *FoodRepo) settleNames(ctx context.Context, q *sqlcgen.Queries, f *food.Food) error {
	old, err := r.Get(ctx, f.ID)
	if err != nil {
		return err
	}
	lang, err := nameLang(ctx, q)
	if err != nil {
		return err
	}
	f.SettleNames(old, lang)
	f.AllergenWords = old.AllergenWords
	return nil
}

// saveNames makes the stored names of leaf f those of f.Names.
func saveNames(ctx context.Context, q *sqlcgen.Queries, f *food.Food) error {
	if f.Kind != food.KindLeaf {
		return nil
	}
	// Removals first: a name may move from one language to the other.
	if err := q.DeleteFoodNames(ctx, f.ID); err != nil {
		return fmt.Errorf("food %d names: %w", f.ID, err)
	}
	for l, n := range f.Names {
		if err := q.CreateFoodName(ctx, sqlcgen.CreateFoodNameParams{FoodID: f.ID, Lang: l, Name: n}); err != nil {
			if isLeafNameTaken(err) {
				return fmt.Errorf("%w: %q", domain.ErrDuplicateName, n)
			}
			return fmt.Errorf("food %d name %s: %w", f.ID, l, err)
		}
	}
	return nil
}
