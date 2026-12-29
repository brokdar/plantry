package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	sq "github.com/Masterminds/squirrel"

	"github.com/jaltszeimer/plantry/backend/internal/adapters/sqlite/sqlcgen"
	"github.com/jaltszeimer/plantry/backend/internal/domain"
	"github.com/jaltszeimer/plantry/backend/internal/domain/diet"
	"github.com/jaltszeimer/plantry/backend/internal/domain/food"
	"github.com/jaltszeimer/plantry/backend/internal/domain/kitchen"
)

var allowedFoodSortColumns = map[string]string{
	"name":       "name",
	"created":    "created_at",
	"created_at": "created_at",
	"updated_at": "updated_at",
	"role":       "role",
	"kcal_100g":  "kcal_100g",
}

// sortLastEaten orders by the derived last_eaten date (D16): never eaten
// first (NULL sorts first ascending), then the oldest.
const sortLastEaten = "last_eaten"

// lastEatenExpr is the derived last_eaten date of the outer foods row as of
// the bound date, NULL when never eaten. It mirrors the FoodHistory query
// (queries/foods.sql), which fills the response fields.
const lastEatenExpr = `(SELECT MAX(p.date) FROM plate_components pc
	JOIN plates p ON p.id = pc.plate_id
	WHERE (pc.food_id = foods.id OR pc.food_id IN (SELECT hv.food_id FROM hidden_variants hv WHERE hv.base_food_id = foods.id))
	  AND p.date <= ?)`

// foodCols enumerates every column of `foods` in CREATE TABLE order.
// Using an explicit list instead of SELECT * makes the scan resilient to
// future ALTER TABLE ADD COLUMN migrations.
var foodCols = []string{
	"id", "name", "kind", "role",
	"source", "barcode", "off_id", "fdc_id",
	"kcal_100g", "protein_100g", "fat_100g", "carbs_100g",
	"fiber_100g", "sodium_100g",
	"saturated_fat_100g", "trans_fat_100g", "cholesterol_100g", "sugar_100g",
	"potassium_100g", "calcium_100g", "iron_100g", "magnesium_100g",
	"phosphorus_100g", "zinc_100g",
	"vitamin_a_100g", "vitamin_c_100g", "vitamin_d_100g",
	"vitamin_b12_100g", "vitamin_b6_100g", "folate_100g",
	"variant_group_id", "reference_portions", "prep_minutes", "cook_minutes",
	"notes", "image_path", "favorite",
	"created_at", "updated_at",
	"source_url", "description", "keep_days", "freezable", "shop_section",
	"diet_class", "no_cook", "serving_g", "archived", "trial", "trial_seen",
}

// FoodRepo implements food.Repository backed by SQLite.
type FoodRepo struct {
	conn
}

// NewFoodRepo constructs a FoodRepo.
func NewFoodRepo(db *sql.DB) *FoodRepo {
	return &FoodRepo{conn: newConn(db)}
}

func (r *FoodRepo) Create(ctx context.Context, f *food.Food) error {
	return r.inTx(ctx, func(ctx context.Context) error {
		return r.createWith(ctx, r.queriesFor(ctx), f)
	})
}

func (r *FoodRepo) createWith(ctx context.Context, qtx *sqlcgen.Queries, f *food.Food) error {
	if f.Kind == food.KindLeaf {
		lang, err := nameLang(ctx, qtx)
		if err != nil {
			return err
		}
		f.SettleNewNames(lang)
	}
	row, err := qtx.CreateFood(ctx, foodCreateParams(f))
	if err != nil {
		if isLeafNameTaken(err) {
			return fmt.Errorf("%w: %q", domain.ErrDuplicateName, f.Name)
		}
		return err
	}
	mapFoodToDomain(&row, f)
	if err := r.saveNewNames(ctx, qtx, f); err != nil {
		return err
	}
	if f.Kind == food.KindLeaf {
		for code, holds := range f.AllergenWords {
			if err := putAllergen(ctx, qtx, f.ID, code, holds); err != nil {
				return err
			}
		}
	}

	// A new leaf named like a basic joins the basics at home (KIT-4).
	if f.Kind == food.KindLeaf && kitchen.IsBasicName(f.Name) {
		if err := qtx.MatchBasicAtHome(ctx, f.ID); err != nil {
			return fmt.Errorf("match basic at home: %w", err)
		}
	}

	return r.insertComposedChildren(ctx, qtx, f)
}

func (r *FoodRepo) Get(ctx context.Context, id int64) (*food.Food, error) {
	row, err := r.queriesFor(ctx).GetFood(ctx, id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("%w: id %d", domain.ErrNotFound, id)
		}
		return nil, err
	}
	var f food.Food
	mapFoodToDomain(&row, &f)
	if err := r.loadComposed(ctx, r.queriesFor(ctx), &f); err != nil {
		return nil, err
	}
	if err := r.loadLeaf(ctx, &f); err != nil {
		return nil, err
	}
	return &f, nil
}

func (r *FoodRepo) LeafIDByName(ctx context.Context, name string) (int64, error) {
	// The displayed name in the same case wins: older libraries may hold
	// "onion" and "Onion".
	var id int64
	err := r.dbtx(ctx).QueryRowContext(ctx, `SELECT id FROM (
		SELECT id, name <> ?1 AS ord FROM foods WHERE kind = 'leaf' AND `+foldName("name")+` = `+foldName("?1")+`
		UNION ALL
		SELECT food_id, 2 FROM food_names WHERE lang <> 'source' AND `+foldName("name")+` = `+foldName("?1")+`
	) ORDER BY ord LIMIT 1`, name).Scan(&id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return 0, fmt.Errorf("%w: leaf %q", domain.ErrNotFound, name)
		}
		return 0, err
	}
	return id, nil
}

func (r *FoodRepo) Update(ctx context.Context, f *food.Food) error {
	return r.inTx(ctx, func(ctx context.Context) error {
		return r.updateWith(ctx, r.queriesFor(ctx), f)
	})
}

func (r *FoodRepo) updateWith(ctx context.Context, qtx *sqlcgen.Queries, f *food.Food) error {
	if f.Kind == food.KindLeaf {
		if err := r.settleNames(ctx, qtx, f); err != nil {
			return err
		}
	}
	row, err := qtx.UpdateFood(ctx, foodUpdateParams(f))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("%w: id %d", domain.ErrNotFound, f.ID)
		}
		if isLeafNameTaken(err) {
			return fmt.Errorf("%w: %q", domain.ErrDuplicateName, f.Name)
		}
		return err
	}
	mapFoodToDomain(&row, f)
	if err := saveNames(ctx, qtx, f); err != nil {
		return err
	}

	if err := qtx.DeleteFoodComponents(ctx, f.ID); err != nil {
		return err
	}
	if err := qtx.DeleteFoodInstructions(ctx, f.ID); err != nil {
		return err
	}
	if err := qtx.DeleteFoodTags(ctx, f.ID); err != nil {
		return err
	}
	return r.insertComposedChildren(ctx, qtx, f)
}

func (r *FoodRepo) Delete(ctx context.Context, id int64) error {
	res, err := r.queriesFor(ctx).DeleteFood(ctx, id)
	if err != nil {
		if isForeignKeyViolation(err) {
			return fmt.Errorf("%w: id %d", domain.ErrInUse, id)
		}
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("%w: id %d", domain.ErrNotFound, id)
	}
	return nil
}

func (r *FoodRepo) List(ctx context.Context, q food.ListQuery) (*food.ListResult, error) {
	dir := "ASC"
	if q.SortDesc {
		dir = "DESC"
	}
	today := q.Today.Format(time.DateOnly)

	builder := sq.Select(foodCols...).From("foods").
		Limit(uint64(q.Limit)).
		Offset(uint64(q.Offset))
	if q.SortBy == sortLastEaten {
		// Favorites do not float here: the point is to find what was
		// forgotten.
		builder = builder.OrderByClause(lastEatenExpr+" "+dir, today).OrderBy("name ASC")
	} else {
		col, ok := allowedFoodSortColumns[q.SortBy]
		if !ok {
			col = "name"
		}
		builder = builder.OrderBy("favorite DESC", col+" "+dir)
	}
	countBuilder := sq.Select("COUNT(*)").From("foods")

	switch q.Archive {
	case food.ArchiveActive:
		builder = builder.Where("archived = 0")
		countBuilder = countBuilder.Where("archived = 0")
	case food.ArchiveOnly:
		// A hidden variant of a batch substitution is archived but not listed.
		const archivedListed = "archived = 1 AND id NOT IN (SELECT food_id FROM hidden_variants)"
		builder = builder.Where(archivedListed)
		countBuilder = countBuilder.Where(archivedListed)
	}
	if q.Kind != "" {
		builder = builder.Where("kind = ?", string(q.Kind))
		countBuilder = countBuilder.Where("kind = ?", string(q.Kind))
	}
	if q.Search != "" {
		ftsClause := "id IN (SELECT rowid FROM foods_fts WHERE foods_fts MATCH ?)"
		tokens := strings.Fields(sanitizeFTS5(q.Search))
		searchTerm := strings.Join(tokens, "* ") + "*"
		// LIKE fallback catches substrings inside compound words.
		likeConds, named := sq.And{}, sq.And{}
		for _, t := range strings.Fields(q.Search) {
			likeConds = append(likeConds, sq.Expr(`name LIKE ? ESCAPE '\'`, "%"+escapeLike(t)+"%"))
			named = append(named, sq.Expr(foldName("n.name")+` LIKE `+foldName("?")+` ESCAPE '\'`, "%"+escapeLike(t)+"%"))
		}
		where := sq.Or{sq.Expr(ftsClause, searchTerm)}
		if len(likeConds) > 0 {
			// A leaf is found by its name in the other language and by its
			// original database name too.
			where = append(where, likeConds, sq.Expr("id IN (SELECT n.food_id FROM food_names n WHERE ?)", named))
		}
		builder = builder.Where(where)
		countBuilder = countBuilder.Where(where)
	}
	if q.Role != "" {
		builder = builder.Where("role = ?", q.Role)
		countBuilder = countBuilder.Where("role = ?", q.Role)
	}
	if q.Tag != "" {
		tagClause := "id IN (SELECT food_id FROM food_tags WHERE tag = ?)"
		builder = builder.Where(tagClause, q.Tag)
		countBuilder = countBuilder.Where(tagClause, q.Tag)
	}
	if q.FavoriteOnly {
		builder = builder.Where("favorite = 1")
		countBuilder = countBuilder.Where("favorite = 1")
	}
	if q.MaxMinutes > 0 {
		where := sq.Expr("COALESCE(prep_minutes, 0) + COALESCE(cook_minutes, 0) BETWEEN 1 AND ?", q.MaxMinutes)
		builder = builder.Where(where)
		countBuilder = countBuilder.Where(where)
	}
	if q.NotEatenWeeks > 0 {
		cutoff := q.Today.AddDate(0, 0, -7*q.NotEatenWeeks).Format(time.DateOnly)
		where := sq.Expr("COALESCE("+lastEatenExpr+", '') <= ?", today, cutoff)
		builder = builder.Where(where)
		countBuilder = countBuilder.Where(where)
	}
	if q.CreatedWithinDays > 0 {
		cutoff := q.Today.AddDate(0, 0, -q.CreatedWithinDays).Format(time.DateOnly)
		where := sq.Expr("date(created_at) >= ?", cutoff)
		builder = builder.Where(where)
		countBuilder = countBuilder.Where(where)
	}

	countSQL, countArgs, err := countBuilder.PlaceholderFormat(sq.Question).ToSql()
	if err != nil {
		return nil, err
	}
	var total int
	if err := r.dbtx(ctx).QueryRowContext(ctx, countSQL, countArgs...).Scan(&total); err != nil {
		return nil, err
	}

	listSQL, listArgs, err := builder.PlaceholderFormat(sq.Question).ToSql()
	if err != nil {
		return nil, err
	}
	rows, err := r.dbtx(ctx).QueryContext(ctx, listSQL, listArgs...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	items := make([]food.Food, 0)
	for rows.Next() {
		row, err := scanFoodRow(rows)
		if err != nil {
			return nil, err
		}
		var f food.Food
		mapFoodToDomain(row, &f)
		items = append(items, f)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}

	if err := r.attachLeafData(ctx, items); err != nil {
		return nil, err
	}

	// Attach tags for composed foods so list consumers can render tag chips,
	// with one query for the page.
	var composed []int64
	for i := range items {
		if items[i].Kind == food.KindComposed {
			items[i].Tags = []string{}
			composed = append(composed, items[i].ID)
		}
	}
	if len(composed) > 0 {
		tagRows, err := r.queriesFor(ctx).ListFoodTagsByFoodIDs(ctx, composed)
		if err != nil {
			return nil, err
		}
		tags := make(map[int64][]string, len(composed))
		for _, tr := range tagRows {
			tags[tr.FoodID] = append(tags[tr.FoodID], tr.Tag)
		}
		for i := range items {
			if t, ok := tags[items[i].ID]; ok {
				items[i].Tags = t
			}
		}
	}

	return &food.ListResult{Items: items, Total: total}, nil
}

// Reachable returns every food ID reachable from parentID via food_components
// edges (BFS). Used by the service for cycle detection before writing.
func (r *FoodRepo) Reachable(ctx context.Context, parentID int64) (map[int64]struct{}, error) {
	seen := map[int64]struct{}{parentID: {}}
	queue := []int64{parentID}
	for len(queue) > 0 {
		head := queue[0]
		queue = queue[1:]
		rows, err := r.dbtx(ctx).QueryContext(ctx,
			`SELECT child_id FROM food_components WHERE parent_id = ?`, head)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var cid int64
			if err := rows.Scan(&cid); err != nil {
				_ = rows.Close()
				return nil, err
			}
			if _, ok := seen[cid]; ok {
				continue
			}
			seen[cid] = struct{}{}
			queue = append(queue, cid)
		}
		if err := rows.Close(); err != nil {
			return nil, err
		}
	}
	return seen, nil
}

func (r *FoodRepo) LookupByIDs(ctx context.Context, ids []int64) (map[int64]*food.Food, error) {
	if len(ids) == 0 {
		return map[int64]*food.Food{}, nil
	}
	builder := sq.Select(foodCols...).From("foods").Where(sq.Eq{"id": ids})
	query, args, err := builder.PlaceholderFormat(sq.Question).ToSql()
	if err != nil {
		return nil, err
	}
	rows, err := r.dbtx(ctx).QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	result := make(map[int64]*food.Food, len(ids))
	for rows.Next() {
		row, err := scanFoodRow(rows)
		if err != nil {
			return nil, err
		}
		var f food.Food
		mapFoodToDomain(row, &f)
		result[f.ID] = &f
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	bases, err := r.queriesFor(ctx).ListHiddenVariantBases(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, b := range bases {
		if f, ok := result[b.FoodID]; ok && b.BaseFoodID.Valid {
			f.HiddenBaseID = b.BaseFoodID.Int64
		}
	}
	// A leaf's diet class and allergens read all its names
	// (food.SetDietClasses, food.Food.AllergenGroups).
	var leaves []int64
	for id, f := range result {
		if f.Kind == food.KindLeaf {
			leaves = append(leaves, id)
		}
	}
	if len(leaves) > 0 {
		names, err := namesOf(ctx, r.queriesFor(ctx), leaves...)
		if err != nil {
			return nil, err
		}
		words, err := allergenWordsOf(ctx, r.queriesFor(ctx), leaves...)
		if err != nil {
			return nil, err
		}
		for _, id := range leaves {
			result[id].Names, result[id].AllergenWords = names[id], words[id]
		}
	}
	return result, nil
}

func (r *FoodRepo) ListChildrenByParents(ctx context.Context, parentIDs []int64) (map[int64][]food.FoodComponent, error) {
	rows, err := r.queriesFor(ctx).ListChildrenByParents(ctx, parentIDs)
	if err != nil {
		return nil, err
	}
	out := make(map[int64][]food.FoodComponent, len(parentIDs))
	for _, row := range rows {
		out[row.ParentID] = append(out[row.ParentID], food.FoodComponent{
			ID:        row.ID,
			ParentID:  row.ParentID,
			ChildID:   row.ChildID,
			ChildName: row.ChildName,
			ChildKind: food.Kind(row.ChildKind),
			Amount:    row.Amount,
			Unit:      row.Unit,
			Grams:     row.Grams,
			SortOrder: int(row.SortOrder),
			ToTaste:   row.ToTaste != 0,
		})
	}
	return out, nil
}

// ── Portions ──────────────────────────────────────────────────────────

func (r *FoodRepo) ListPortions(ctx context.Context, foodID int64) ([]food.Portion, error) {
	rows, err := r.queriesFor(ctx).ListFoodPortions(ctx, foodID)
	if err != nil {
		return nil, err
	}
	out := make([]food.Portion, len(rows))
	for i, row := range rows {
		out[i] = food.Portion{
			FoodID: row.FoodID,
			Unit:   row.Unit,
			Grams:  row.Grams,
		}
	}
	return out, nil
}

func (r *FoodRepo) UpsertPortion(ctx context.Context, p *food.Portion) error {
	return r.queriesFor(ctx).UpsertFoodPortion(ctx, sqlcgen.UpsertFoodPortionParams{
		FoodID: p.FoodID,
		Unit:   p.Unit,
		Grams:  p.Grams,
	})
}

func (r *FoodRepo) DeletePortion(ctx context.Context, foodID int64, unit string) error {
	res, err := r.queriesFor(ctx).DeleteFoodPortion(ctx, sqlcgen.DeleteFoodPortionParams{
		FoodID: foodID,
		Unit:   unit,
	})
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("%w: portion (food_id=%d, unit=%s)", domain.ErrNotFound, foodID, unit)
	}
	return nil
}

// ── Variants ──────────────────────────────────────────────────────────

func (r *FoodRepo) CreateVariantGroup(ctx context.Context, name string) (int64, error) {
	g, err := r.queriesFor(ctx).CreateVariantGroup(ctx, name)
	if err != nil {
		return 0, err
	}
	return g.ID, nil
}

func (r *FoodRepo) Siblings(ctx context.Context, variantGroupID int64, excludeID int64) ([]food.Food, error) {
	rows, err := r.queriesFor(ctx).ListSiblingFoods(ctx, sqlcgen.ListSiblingFoodsParams{
		VariantGroupID: sql.NullInt64{Int64: variantGroupID, Valid: true},
		ID:             excludeID,
	})
	if err != nil {
		return nil, err
	}
	items := make([]food.Food, len(rows))
	for i := range rows {
		mapFoodToDomain(&rows[i], &items[i])
		if err := r.loadComposed(ctx, r.queriesFor(ctx), &items[i]); err != nil {
			return nil, err
		}
	}
	return items, nil
}

// ── Derived read data ─────────────────────────────────────────────────

// CountComposedFoods returns the number of composed foods (recipes).
func (r *FoodRepo) CountComposedFoods(ctx context.Context) (int64, error) {
	return r.queriesFor(ctx).CountComposedFoods(ctx)
}

// HasCookHistory reports whether any plate was ever planned.
func (r *FoodRepo) HasCookHistory(ctx context.Context) (bool, error) {
	return r.queriesFor(ctx).HasAnyPlate(ctx)
}

// UneatenRecipes returns the recipes not eaten in [since, today] (as
// History counts eating), by id.
func (r *FoodRepo) UneatenRecipes(ctx context.Context, since, today time.Time) ([]food.RecipeRole, error) {
	rows, err := r.queriesFor(ctx).ListUneatenRecipes(ctx, sqlcgen.ListUneatenRecipesParams{
		Since: since.Format(time.DateOnly), Today: today.Format(time.DateOnly),
	})
	if err != nil {
		return nil, err
	}
	out := make([]food.RecipeRole, len(rows))
	for i, row := range rows {
		out[i] = food.RecipeRole{ID: row.ID, NoHeat: row.NoHeat}
		if row.Role.Valid {
			role := food.Role(row.Role.String)
			out[i].Role = &role
		}
	}
	return out, nil
}

// History returns the derived eating history (D16) of the given foods as of
// today, in one query.
func (r *FoodRepo) History(ctx context.Context, ids []int64, today time.Time) (map[int64]food.History, error) {
	rows, err := r.queriesFor(ctx).FoodHistory(ctx, sqlcgen.FoodHistoryParams{
		Today: today.Format(time.DateOnly),
		Ids:   ids,
	})
	if err != nil {
		return nil, err
	}
	out := make(map[int64]food.History, len(rows))
	for _, row := range rows {
		h := food.History{TimesCooked: int(row.TimesCooked), TrialDone: row.TrialDone != 0}
		if row.LastEaten != "" {
			d, err := time.Parse(time.DateOnly, row.LastEaten)
			if err != nil {
				return nil, fmt.Errorf("food %d last_eaten %q: %w", row.FoodID, row.LastEaten, err)
			}
			h.LastEaten = &d
		}
		out[row.FoodID] = h
	}
	return out, nil
}

// ListTags returns the food's tags.
func (r *FoodRepo) ListTags(ctx context.Context, foodID int64) ([]string, error) {
	rows, err := r.queriesFor(ctx).ListFoodTags(ctx, foodID)
	if err != nil {
		return nil, err
	}
	out := make([]string, len(rows))
	for i, row := range rows {
		out[i] = row.Tag
	}
	return out, nil
}

// UsedInCounts returns how many recipes use each given leaf, in one query.
func (r *FoodRepo) UsedInCounts(ctx context.Context, ids []int64) (map[int64]int, error) {
	rows, err := r.queriesFor(ctx).UsedInCount(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make(map[int64]int, len(rows))
	for _, row := range rows {
		out[row.ChildID] = int(row.UsedIn)
	}
	return out, nil
}

// LeafIDsUsedInRecipes returns which of the given leaves at least one
// composed food uses, in one query.
func (r *FoodRepo) LeafIDsUsedInRecipes(ctx context.Context, ids []int64) (map[int64]bool, error) {
	if len(ids) == 0 {
		return map[int64]bool{}, nil
	}
	rows, err := r.queriesFor(ctx).LeafIDsUsedInRecipes(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make(map[int64]bool, len(rows))
	for _, id := range rows {
		out[id] = true
	}
	return out, nil
}

// RecipeNames returns up to limit recipe names, newest first.
func (r *FoodRepo) RecipeNames(ctx context.Context, limit int) ([]string, error) {
	return r.queriesFor(ctx).ListRecipeNames(ctx, int64(limit))
}

// LeafNamesByRecipeUse returns up to limit names of leaves used in
// recipes, most used first.
func (r *FoodRepo) LeafNamesByRecipeUse(ctx context.Context, limit int) ([]string, error) {
	return r.queriesFor(ctx).ListLeafNamesByRecipeUse(ctx, int64(limit))
}

func (r *FoodRepo) SetFavorite(ctx context.Context, id int64, favorite bool) (*food.Food, error) {
	fav := int64(0)
	if favorite {
		fav = 1
	}
	row, err := r.queriesFor(ctx).SetFoodFavorite(ctx, sqlcgen.SetFoodFavoriteParams{
		ID:       id,
		Favorite: fav,
	})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("%w: id %d", domain.ErrNotFound, id)
		}
		return nil, err
	}
	var f food.Food
	mapFoodToDomain(&row, &f)
	if err := r.loadComposed(ctx, r.queriesFor(ctx), &f); err != nil {
		return nil, err
	}
	return &f, nil
}

// StartTrial puts a recipe on trial with its To try badge (NEW-1).
func (r *FoodRepo) StartTrial(ctx context.Context, id int64) error {
	return r.queriesFor(ctx).StartFoodTrial(ctx, id)
}

// SetTrialSeen clears a trial recipe's To try badge (NEW-3).
func (r *FoodRepo) SetTrialSeen(ctx context.Context, id int64) error {
	return r.queriesFor(ctx).SetFoodTrialSeen(ctx, id)
}

// SetArchived hides a recipe from planning and lists, or restores it.
func (r *FoodRepo) SetArchived(ctx context.Context, id int64, archived bool) (*food.Food, error) {
	v := int64(0)
	if archived {
		v = 1
	}
	row, err := r.queriesFor(ctx).SetFoodArchived(ctx, sqlcgen.SetFoodArchivedParams{ID: id, Archived: v})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("%w: recipe id %d", domain.ErrNotFound, id)
		}
		return nil, err
	}
	var f food.Food
	mapFoodToDomain(&row, &f)
	if err := r.loadComposed(ctx, r.queriesFor(ctx), &f); err != nil {
		return nil, err
	}
	return &f, nil
}

// SetShopSection writes a leaf's store section override; nil clears it.
func (r *FoodRepo) SetShopSection(ctx context.Context, id int64, section *food.ShopSection) (*food.Food, error) {
	var ns sql.NullString
	if section != nil {
		ns = sql.NullString{String: string(*section), Valid: true}
	}
	row, err := r.queriesFor(ctx).SetFoodShopSection(ctx, sqlcgen.SetFoodShopSectionParams{ID: id, ShopSection: ns})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("%w: id %d", domain.ErrNotFound, id)
		}
		return nil, err
	}
	var f food.Food
	mapFoodToDomain(&row, &f)
	if err := r.loadLeaf(ctx, &f); err != nil {
		return nil, err
	}
	return &f, nil
}

// SetNoCook writes a food's "needs no cooking" override (nil clears it) and
// its serving size in grams (nil clears it).
func (r *FoodRepo) SetNoCook(ctx context.Context, id int64, value *bool, servingG *float64) (*food.Food, error) {
	var ni sql.NullInt64
	if value != nil {
		ni.Valid = true
		if *value {
			ni.Int64 = 1
		}
	}
	var sg sql.NullFloat64
	if servingG != nil {
		sg = sql.NullFloat64{Float64: *servingG, Valid: true}
	}
	row, err := r.queriesFor(ctx).SetFoodNoCook(ctx, sqlcgen.SetFoodNoCookParams{ID: id, NoCook: ni, ServingG: sg})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("%w: id %d", domain.ErrNotFound, id)
		}
		return nil, err
	}
	var f food.Food
	mapFoodToDomain(&row, &f)
	if err := r.loadComposed(ctx, r.queriesFor(ctx), &f); err != nil {
		return nil, err
	}
	if err := r.loadLeaf(ctx, &f); err != nil {
		return nil, err
	}
	return &f, nil
}

// SetDietClass writes a food's diet class override; nil clears it.
func (r *FoodRepo) SetDietClass(ctx context.Context, id int64, class *diet.Class) (*food.Food, error) {
	var ns sql.NullString
	if class != nil {
		ns = sql.NullString{String: string(*class), Valid: true}
	}
	row, err := r.queriesFor(ctx).SetFoodDietClass(ctx, sqlcgen.SetFoodDietClassParams{ID: id, DietClass: ns})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("%w: id %d", domain.ErrNotFound, id)
		}
		return nil, err
	}
	var f food.Food
	mapFoodToDomain(&row, &f)
	if err := r.loadComposed(ctx, r.queriesFor(ctx), &f); err != nil {
		return nil, err
	}
	if err := r.loadLeaf(ctx, &f); err != nil {
		return nil, err
	}
	return &f, nil
}

// SetAllergens writes the user's word on allergen groups of leaf id: true or
// false per group, nil clears it.
func (r *FoodRepo) SetAllergens(ctx context.Context, id int64, words map[string]*bool) (*food.Food, error) {
	var out *food.Food
	err := r.inTx(ctx, func(ctx context.Context) error {
		q := r.queriesFor(ctx)
		for code, holds := range words {
			var err error
			if holds == nil {
				err = q.DeleteFoodAllergen(ctx, sqlcgen.DeleteFoodAllergenParams{FoodID: id, Code: code})
			} else {
				err = putAllergen(ctx, q, id, code, *holds)
			}
			if isForeignKeyViolation(err) {
				return fmt.Errorf("%w: id %d", domain.ErrNotFound, id)
			}
			if err != nil {
				return fmt.Errorf("food %d allergen %s: %w", id, code, err)
			}
		}
		var err error
		out, err = r.Get(ctx, id)
		return err
	})
	return out, err
}

func putAllergen(ctx context.Context, q *sqlcgen.Queries, id int64, code string, holds bool) error {
	return q.PutFoodAllergen(ctx, sqlcgen.PutFoodAllergenParams{FoodID: id, Code: code, Holds: boolToInt(holds)})
}

// allergenWordsOf returns the user's words on the given leaves
// (food.Food.AllergenWords), in one query.
func allergenWordsOf(ctx context.Context, q *sqlcgen.Queries, ids ...int64) (map[int64]map[string]bool, error) {
	rows, err := q.ListFoodAllergens(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("food allergens: %w", err)
	}
	out := map[int64]map[string]bool{}
	for _, row := range rows {
		if out[row.FoodID] == nil {
			out[row.FoodID] = map[string]bool{}
		}
		out[row.FoodID][row.Code] = row.Holds != 0
	}
	return out, nil
}

// Exists reports whether a food with the given ID exists. Implements
// food.ChildExistsChecker (used by plate + template services).
func (r *FoodRepo) Exists(ctx context.Context, id int64) (bool, error) {
	_, err := r.queriesFor(ctx).GetFood(ctx, id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

// KindOf returns the food's kind ("leaf" or "composed"). Used by callers that
// need to discriminate quantity shape without paying the cost of a full Get.
func (r *FoodRepo) KindOf(ctx context.Context, id int64) (string, error) {
	kind, err := r.queriesFor(ctx).GetFoodKind(ctx, id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", fmt.Errorf("%w: food %d", domain.ErrNotFound, id)
		}
		return "", err
	}
	return kind, nil
}

// ── Internal ──────────────────────────────────────────────────────────

func (r *FoodRepo) insertComposedChildren(ctx context.Context, qtx *sqlcgen.Queries, f *food.Food) error {
	if f.Kind != food.KindComposed {
		return nil
	}
	for _, ch := range f.Children {
		if err := qtx.CreateFoodComponent(ctx, sqlcgen.CreateFoodComponentParams{
			ParentID:  f.ID,
			ChildID:   ch.ChildID,
			Amount:    ch.Amount,
			Unit:      ch.Unit,
			Grams:     ch.Grams,
			SortOrder: int64(ch.SortOrder),
			ToTaste:   boolToInt(ch.ToTaste),
		}); err != nil {
			return err
		}
	}
	for _, inst := range f.Instructions {
		if err := qtx.CreateFoodInstruction(ctx, sqlcgen.CreateFoodInstructionParams{
			FoodID:     f.ID,
			StepNumber: int64(inst.StepNumber),
			Text:       inst.Text,
		}); err != nil {
			return err
		}
	}
	for _, tag := range f.Tags {
		if err := qtx.CreateFoodTag(ctx, sqlcgen.CreateFoodTagParams{
			FoodID: f.ID,
			Tag:    tag,
		}); err != nil {
			return err
		}
	}
	return nil
}

// loadLeaf loads a leaf's portions, names and the user's allergen words; a
// recipe is left alone.
func (r *FoodRepo) loadLeaf(ctx context.Context, f *food.Food) error {
	if f.Kind != food.KindLeaf {
		return nil
	}
	portions, err := r.ListPortions(ctx, f.ID)
	if err != nil {
		return err
	}
	f.Portions = portions
	names, err := namesOf(ctx, r.queriesFor(ctx), f.ID)
	if err != nil {
		return err
	}
	f.Names = names[f.ID]
	words, err := allergenWordsOf(ctx, r.queriesFor(ctx), f.ID)
	if err != nil {
		return err
	}
	f.AllergenWords = words[f.ID]
	return nil
}

func (r *FoodRepo) loadComposed(ctx context.Context, q *sqlcgen.Queries, f *food.Food) error {
	if f.Kind != food.KindComposed {
		return nil
	}
	childRows, err := q.ListFoodComponents(ctx, f.ID)
	if err != nil {
		return err
	}
	f.Children = make([]food.FoodComponent, len(childRows))
	for i, row := range childRows {
		f.Children[i] = food.FoodComponent{
			ID:        row.ID,
			ParentID:  row.ParentID,
			ChildID:   row.ChildID,
			ChildName: row.ChildName,
			ChildKind: food.Kind(row.ChildKind),
			Amount:    row.Amount,
			Unit:      row.Unit,
			Grams:     row.Grams,
			SortOrder: int(row.SortOrder),
			ToTaste:   row.ToTaste != 0,
		}
	}
	instRows, err := q.ListFoodInstructions(ctx, f.ID)
	if err != nil {
		return err
	}
	f.Instructions = make([]food.Instruction, len(instRows))
	for i, row := range instRows {
		f.Instructions[i] = food.Instruction{
			ID:         row.ID,
			FoodID:     row.FoodID,
			StepNumber: int(row.StepNumber),
			Text:       row.Text,
		}
	}
	tagRows, err := q.ListFoodTags(ctx, f.ID)
	if err != nil {
		return err
	}
	f.Tags = make([]string, len(tagRows))
	for i, row := range tagRows {
		f.Tags[i] = row.Tag
	}
	return nil
}

// ── Mapping ───────────────────────────────────────────────────────────

func foodCreateParams(f *food.Food) sqlcgen.CreateFoodParams {
	fav := int64(0)
	if f.Favorite {
		fav = 1
	}
	return sqlcgen.CreateFoodParams{
		Name:              f.Name,
		Kind:              string(f.Kind),
		Role:              roleToNullString(f.Role),
		Source:            sourceToNullString(f.Source),
		Barcode:           toNullString(f.Barcode),
		OffID:             toNullString(f.OffID),
		FdcID:             toNullString(f.FdcID),
		ImagePath:         toNullString(f.ImagePath),
		Kcal100g:          toNullFloat(f.Kcal100g),
		Protein100g:       toNullFloat(f.Protein100g),
		Fat100g:           toNullFloat(f.Fat100g),
		Carbs100g:         toNullFloat(f.Carbs100g),
		Fiber100g:         toNullFloat(f.Fiber100g),
		Sodium100g:        toNullFloat(f.Sodium100g),
		SaturatedFat100g:  toNullFloat(f.SaturatedFat100g),
		TransFat100g:      toNullFloat(f.TransFat100g),
		Cholesterol100g:   toNullFloat(f.Cholesterol100g),
		Sugar100g:         toNullFloat(f.Sugar100g),
		Potassium100g:     toNullFloat(f.Potassium100g),
		Calcium100g:       toNullFloat(f.Calcium100g),
		Iron100g:          toNullFloat(f.Iron100g),
		Magnesium100g:     toNullFloat(f.Magnesium100g),
		Phosphorus100g:    toNullFloat(f.Phosphorus100g),
		Zinc100g:          toNullFloat(f.Zinc100g),
		VitaminA100g:      toNullFloat(f.VitaminA100g),
		VitaminC100g:      toNullFloat(f.VitaminC100g),
		VitaminD100g:      toNullFloat(f.VitaminD100g),
		VitaminB12100g:    toNullFloat(f.VitaminB12100g),
		VitaminB6100g:     toNullFloat(f.VitaminB6100g),
		Folate100g:        toNullFloat(f.Folate100g),
		VariantGroupID:    toNullInt64(f.VariantGroupID),
		ReferencePortions: toNullFloat(f.ReferencePortions),
		PrepMinutes:       toNullInt64FromIntPtr(f.PrepMinutes),
		CookMinutes:       toNullInt64FromIntPtr(f.CookMinutes),
		Notes:             toNullString(f.Notes),
		Favorite:          fav,
		SourceUrl:         toNullStringEmpty(derefString(f.SourceURL)),
		Description:       toNullStringEmpty(derefString(f.Description)),
		KeepDays:          toNullInt64FromIntPtr(f.KeepDays),
		Freezable:         boolPtrToNullInt64(f.Freezable),
	}
}

func foodUpdateParams(f *food.Food) sqlcgen.UpdateFoodParams {
	fav := int64(0)
	if f.Favorite {
		fav = 1
	}
	return sqlcgen.UpdateFoodParams{
		ID:                f.ID,
		Name:              f.Name,
		Role:              roleToNullString(f.Role),
		Source:            sourceToNullString(f.Source),
		Barcode:           toNullString(f.Barcode),
		OffID:             toNullString(f.OffID),
		FdcID:             toNullString(f.FdcID),
		ImagePath:         toNullString(f.ImagePath),
		Kcal100g:          toNullFloat(f.Kcal100g),
		Protein100g:       toNullFloat(f.Protein100g),
		Fat100g:           toNullFloat(f.Fat100g),
		Carbs100g:         toNullFloat(f.Carbs100g),
		Fiber100g:         toNullFloat(f.Fiber100g),
		Sodium100g:        toNullFloat(f.Sodium100g),
		SaturatedFat100g:  toNullFloat(f.SaturatedFat100g),
		TransFat100g:      toNullFloat(f.TransFat100g),
		Cholesterol100g:   toNullFloat(f.Cholesterol100g),
		Sugar100g:         toNullFloat(f.Sugar100g),
		Potassium100g:     toNullFloat(f.Potassium100g),
		Calcium100g:       toNullFloat(f.Calcium100g),
		Iron100g:          toNullFloat(f.Iron100g),
		Magnesium100g:     toNullFloat(f.Magnesium100g),
		Phosphorus100g:    toNullFloat(f.Phosphorus100g),
		Zinc100g:          toNullFloat(f.Zinc100g),
		VitaminA100g:      toNullFloat(f.VitaminA100g),
		VitaminC100g:      toNullFloat(f.VitaminC100g),
		VitaminD100g:      toNullFloat(f.VitaminD100g),
		VitaminB12100g:    toNullFloat(f.VitaminB12100g),
		VitaminB6100g:     toNullFloat(f.VitaminB6100g),
		Folate100g:        toNullFloat(f.Folate100g),
		VariantGroupID:    toNullInt64(f.VariantGroupID),
		ReferencePortions: toNullFloat(f.ReferencePortions),
		PrepMinutes:       toNullInt64FromIntPtr(f.PrepMinutes),
		CookMinutes:       toNullInt64FromIntPtr(f.CookMinutes),
		Notes:             toNullString(f.Notes),
		Favorite:          fav,
		SourceUrl:         toNullStringEmpty(derefString(f.SourceURL)),
		Description:       toNullStringEmpty(derefString(f.Description)),
		KeepDays:          toNullInt64FromIntPtr(f.KeepDays),
		Freezable:         boolPtrToNullInt64(f.Freezable),
	}
}

func boolPtrToNullInt64(b *bool) sql.NullInt64 {
	if b == nil {
		return sql.NullInt64{}
	}
	return sql.NullInt64{Int64: boolToInt(*b), Valid: true}
}

// derefString returns *s, or "" for nil. Paired with toNullStringEmpty so
// both nil and "" are stored as NULL.
func derefString(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func mapFoodToDomain(row *sqlcgen.Food, f *food.Food) {
	f.ID = row.ID
	f.Name = row.Name
	f.Kind = food.Kind(row.Kind)
	f.Role = nullStringToRole(row.Role)
	f.Source = nullStringToSource(row.Source)
	f.Barcode = fromNullString(row.Barcode)
	f.OffID = fromNullString(row.OffID)
	f.FdcID = fromNullString(row.FdcID)
	f.Kcal100g = fromNullFloat(row.Kcal100g)
	f.Protein100g = fromNullFloat(row.Protein100g)
	f.Fat100g = fromNullFloat(row.Fat100g)
	f.Carbs100g = fromNullFloat(row.Carbs100g)
	f.Fiber100g = fromNullFloat(row.Fiber100g)
	f.Sodium100g = fromNullFloat(row.Sodium100g)
	f.SaturatedFat100g = fromNullFloat(row.SaturatedFat100g)
	f.TransFat100g = fromNullFloat(row.TransFat100g)
	f.Cholesterol100g = fromNullFloat(row.Cholesterol100g)
	f.Sugar100g = fromNullFloat(row.Sugar100g)
	f.Potassium100g = fromNullFloat(row.Potassium100g)
	f.Calcium100g = fromNullFloat(row.Calcium100g)
	f.Iron100g = fromNullFloat(row.Iron100g)
	f.Magnesium100g = fromNullFloat(row.Magnesium100g)
	f.Phosphorus100g = fromNullFloat(row.Phosphorus100g)
	f.Zinc100g = fromNullFloat(row.Zinc100g)
	f.VitaminA100g = fromNullFloat(row.VitaminA100g)
	f.VitaminC100g = fromNullFloat(row.VitaminC100g)
	f.VitaminD100g = fromNullFloat(row.VitaminD100g)
	f.VitaminB12100g = fromNullFloat(row.VitaminB12100g)
	f.VitaminB6100g = fromNullFloat(row.VitaminB6100g)
	f.Folate100g = fromNullFloat(row.Folate100g)
	f.VariantGroupID = fromNullInt64(row.VariantGroupID)
	f.ReferencePortions = fromNullFloat(row.ReferencePortions)
	f.PrepMinutes = fromNullInt64ToIntPtr(row.PrepMinutes)
	f.CookMinutes = fromNullInt64ToIntPtr(row.CookMinutes)
	f.Notes = fromNullString(row.Notes)
	f.SourceURL = fromNullString(row.SourceUrl)
	f.Description = fromNullString(row.Description)
	f.ImagePath = fromNullString(row.ImagePath)
	f.Favorite = row.Favorite != 0
	f.Archived = row.Archived != 0
	f.Trial, f.TrialSeen = row.Trial != 0, row.TrialSeen != 0
	f.KeepDays = fromNullInt64ToIntPtr(row.KeepDays)
	if row.Freezable.Valid {
		v := row.Freezable.Int64 == 1
		f.Freezable = &v
	} else {
		f.Freezable = nil
	}
	f.ShopSection = nil
	if row.ShopSection.Valid {
		v := food.ShopSection(row.ShopSection.String)
		f.ShopSection = &v
	}
	f.DietOverride = nil
	if row.DietClass.Valid {
		v := diet.Class(row.DietClass.String)
		f.DietOverride = &v
	}
	f.NoCookOverride = nil
	if row.NoCook.Valid {
		v := row.NoCook.Int64 == 1
		f.NoCookOverride = &v
	}
	f.ServingG = nil
	if row.ServingG.Valid {
		v := row.ServingG.Float64
		f.ServingG = &v
	}
	f.CreatedAt, _ = time.Parse(timeLayout, row.CreatedAt)
	f.UpdatedAt, _ = time.Parse(timeLayout, row.UpdatedAt)
}

func roleToNullString(r *food.Role) sql.NullString {
	if r == nil {
		return sql.NullString{}
	}
	return sql.NullString{String: string(*r), Valid: true}
}

func nullStringToRole(ns sql.NullString) *food.Role {
	if !ns.Valid {
		return nil
	}
	r := food.Role(ns.String)
	return &r
}

func sourceToNullString(s *food.Source) sql.NullString {
	if s == nil {
		return sql.NullString{}
	}
	return sql.NullString{String: *s, Valid: true}
}

func nullStringToSource(ns sql.NullString) *food.Source {
	if !ns.Valid {
		return nil
	}
	v := food.Source(ns.String)
	return &v
}

// scanFoodRow scans one row from a `SELECT * FROM foods` into a sqlcgen.Food
// in the column order declared by the foods CREATE TABLE.
func scanFoodRow(rows *sql.Rows) (*sqlcgen.Food, error) {
	var row sqlcgen.Food
	if err := rows.Scan(
		&row.ID, &row.Name, &row.Kind, &row.Role,
		&row.Source, &row.Barcode, &row.OffID, &row.FdcID,
		&row.Kcal100g, &row.Protein100g, &row.Fat100g, &row.Carbs100g,
		&row.Fiber100g, &row.Sodium100g,
		&row.SaturatedFat100g, &row.TransFat100g, &row.Cholesterol100g, &row.Sugar100g,
		&row.Potassium100g, &row.Calcium100g, &row.Iron100g, &row.Magnesium100g,
		&row.Phosphorus100g, &row.Zinc100g,
		&row.VitaminA100g, &row.VitaminC100g, &row.VitaminD100g,
		&row.VitaminB12100g, &row.VitaminB6100g, &row.Folate100g,
		&row.VariantGroupID, &row.ReferencePortions, &row.PrepMinutes, &row.CookMinutes,
		&row.Notes, &row.ImagePath, &row.Favorite,
		&row.CreatedAt, &row.UpdatedAt,
		&row.SourceUrl, &row.Description, &row.KeepDays, &row.Freezable, &row.ShopSection,
		&row.DietClass, &row.NoCook, &row.ServingG, &row.Archived, &row.Trial, &row.TrialSeen,
	); err != nil {
		return nil, err
	}
	return &row, nil
}

// NeedsCheckLines returns the recipe lines whose leaf has no core nutrition.
func (r *FoodRepo) NeedsCheckLines(ctx context.Context) ([]food.NeedsCheckLine, error) {
	rows, err := r.queriesFor(ctx).ListNeedsCheckLines(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]food.NeedsCheckLine, len(rows))
	for i, row := range rows {
		out[i] = food.NeedsCheckLine{
			RecipeID: row.RecipeID, RecipeName: row.RecipeName,
			LeafID: row.LeafID, LeafName: row.LeafName,
			Amount: row.Amount, Unit: row.Unit,
		}
	}
	return out, nil
}
