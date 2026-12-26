package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/jaltszeimer/plantry/backend/internal/adapters/sqlite/sqlcgen"
	"github.com/jaltszeimer/plantry/backend/internal/domain/planning"
)

// PlanAcceptRepo stores the breaks of a rule the user accepted, per plan
// window (planning.AcceptStore).
type PlanAcceptRepo struct {
	conn
}

// NewPlanAcceptRepo creates a SQLite-backed accept store.
func NewPlanAcceptRepo(db *sql.DB) *PlanAcceptRepo {
	return &PlanAcceptRepo{conn: newConn(db)}
}

var _ planning.AcceptStore = (*PlanAcceptRepo)(nil)

// List returns the acceptances of the window starting on start.
func (r *PlanAcceptRepo) List(ctx context.Context, start time.Time) (planning.Accepted, error) {
	rows, err := r.queriesFor(ctx).ListPlanIssueAccepts(ctx, start.Format(dateLayout))
	if err != nil {
		return nil, fmt.Errorf("list accepted issues: %w", err)
	}
	out := make(planning.Accepted, len(rows))
	for _, row := range rows {
		a := planning.Acceptance{Key: row.IssueKey}
		if row.Level.Valid {
			a.Level = &row.Level.Float64
		}
		out[a.Key] = a
	}
	return out, nil
}

// Put stores a, replacing the acceptance of the same key.
func (r *PlanAcceptRepo) Put(ctx context.Context, start time.Time, a planning.Acceptance) error {
	level := sql.NullFloat64{}
	if a.Level != nil {
		level = sql.NullFloat64{Float64: *a.Level, Valid: true}
	}
	if err := r.queriesFor(ctx).PutPlanIssueAccept(ctx, sqlcgen.PutPlanIssueAcceptParams{
		WindowStart: start.Format(dateLayout), IssueKey: a.Key, Level: level,
	}); err != nil {
		return fmt.Errorf("save accepted issue: %w", err)
	}
	return nil
}

// Delete removes the acceptance of key; none is no error.
func (r *PlanAcceptRepo) Delete(ctx context.Context, start time.Time, key string) error {
	if err := r.queriesFor(ctx).DeletePlanIssueAccept(ctx, sqlcgen.DeletePlanIssueAcceptParams{
		WindowStart: start.Format(dateLayout), IssueKey: key,
	}); err != nil {
		return fmt.Errorf("delete accepted issue: %w", err)
	}
	return nil
}

// Windows lists the starts of the windows that hold an acceptance.
func (r *PlanAcceptRepo) Windows(ctx context.Context) ([]time.Time, error) {
	rows, err := r.queriesFor(ctx).ListPlanIssueAcceptWindows(ctx)
	if err != nil {
		return nil, fmt.Errorf("list accepted windows: %w", err)
	}
	out := make([]time.Time, 0, len(rows))
	for _, s := range rows {
		d, err := time.Parse(dateLayout, s)
		if err != nil {
			return nil, fmt.Errorf("accepted window %q: %w", s, err)
		}
		out = append(out, d)
	}
	return out, nil
}
