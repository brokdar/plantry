package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/jaltszeimer/plantry/backend/internal/adapters/sqlite/sqlcgen"
	"github.com/jaltszeimer/plantry/backend/internal/domain/foodrule"
)

// FoodRuleRepo implements foodrule.Repository backed by SQLite.
type FoodRuleRepo struct {
	conn
}

// NewFoodRuleRepo creates a SQLite-backed food rule repository.
func NewFoodRuleRepo(db *sql.DB) *FoodRuleRepo {
	return &FoodRuleRepo{conn: newConn(db)}
}

var _ foodrule.Repository = (*FoodRuleRepo)(nil)

// List returns the rules in their order.
func (r *FoodRuleRepo) List(ctx context.Context) ([]foodrule.Rule, error) {
	rows, err := r.queriesFor(ctx).ListFoodRules(ctx)
	if err != nil {
		return nil, fmt.Errorf("list food rules: %w", err)
	}
	out := make([]foodrule.Rule, len(rows))
	for i, row := range rows {
		out[i] = foodrule.Rule{Weekdays: []string{}, SlotID: row.SlotID.Int64, Want: row.Want == 1, Food: row.Food}
		if row.Weekdays != "" {
			out[i].Weekdays = strings.Split(row.Weekdays, ",")
		}
	}
	return out, nil
}

// Replace stores rules in place of the stored ones; the caller's unit of work
// makes it one write.
func (r *FoodRuleRepo) Replace(ctx context.Context, rules []foodrule.Rule) error {
	q := r.queriesFor(ctx)
	if err := q.DeleteFoodRules(ctx); err != nil {
		return fmt.Errorf("delete food rules: %w", err)
	}
	for i, rule := range rules {
		if err := q.AddFoodRule(ctx, sqlcgen.AddFoodRuleParams{
			Position: int64(i), Weekdays: strings.Join(rule.Weekdays, ","),
			SlotID: sql.NullInt64{Int64: rule.SlotID, Valid: rule.SlotID != 0}, Want: boolToInt(rule.Want), Food: rule.Food,
		}); err != nil {
			return fmt.Errorf("add food rule: %w", err)
		}
	}
	return nil
}
