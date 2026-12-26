// Package planaccept lets the user accept a break of a rule on the plan: the
// break stays visible, marked as accepted, and asks again only when it gets
// worse or a different one opens (planning.AcceptKey, Accepted.Covers).
package planaccept

import (
	"context"
	"fmt"
	"time"

	"github.com/jaltszeimer/plantry/backend/internal/domain"
	"github.com/jaltszeimer/plantry/backend/internal/domain/planning"
)

// keepDays is how long the acceptances of a plan window are kept after its
// start: eight weeks, the longest stretch the planner reads back. Older
// weeks are not edited any more.
const keepDays = 56

// Issues reads the issues the board shows per plan window
// (planview.Service.WindowIssues).
type Issues interface {
	WindowIssues(ctx context.Context, dates []time.Time, today time.Time) (map[time.Time][]planning.Issue, error)
}

// Service accepts and un-accepts breaks and keeps the store free of
// acceptances whose break is gone.
type Service struct {
	store  planning.AcceptStore
	issues Issues
	tx     domain.Transactor
}

// NewService creates the service over the store and the board's issues.
func NewService(store planning.AcceptStore, issues Issues, tx domain.Transactor) *Service {
	return &Service{store: store, issues: issues, tx: tx}
}

// Accept accepts is, an issue of the plan window starting on start as the
// plan API sent it, at the level it shows: a worse break asks again. The
// break must be open (ErrNotFound otherwise); start must be a shopping day
// (ErrInvalidPlanStart). Accepting twice is the same as once. It also drops
// the window's acceptances whose break is gone and those of weeks long past.
func (s *Service) Accept(ctx context.Context, start time.Time, is planning.Issue, today time.Time) error {
	return s.tx.InTx(ctx, func(ctx context.Context) error {
		open, err := s.open(ctx, start, today)
		if err != nil {
			return err
		}
		a := planning.Accept(is)
		if !open[a.Key] {
			return fmt.Errorf("%w: no open issue %s", domain.ErrNotFound, a.Key)
		}
		if err := s.store.Put(ctx, start, a); err != nil {
			return err
		}
		rows, err := s.store.List(ctx, start)
		if err != nil {
			return err
		}
		for key := range rows {
			if !open[key] {
				if err := s.store.Delete(ctx, start, key); err != nil {
					return err
				}
			}
		}
		return s.store.DeleteBefore(ctx, today.AddDate(0, 0, -keepDays))
	})
}

// Unaccept takes the acceptance of is back; without one it does nothing.
func (s *Service) Unaccept(ctx context.Context, start time.Time, is planning.Issue) error {
	return s.store.Delete(ctx, start, planning.AcceptKey(is))
}

// Settle returns what is accepted in the window starting on start after a
// hand edit that took its issues from before to after, and deletes the
// acceptances the edit made stale: those whose break is closed, and those
// whose break was closed before and is open again (it asks again). It joins
// the unit of work in ctx, so a dry run deletes nothing.
func (s *Service) Settle(ctx context.Context, start time.Time, before, after []planning.Issue) (planning.Accepted, error) {
	rows, err := s.store.List(ctx, start)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	was, is := keys(before), keys(after)
	for key := range rows {
		if was[key] && is[key] {
			continue
		}
		if err := s.store.Delete(ctx, start, key); err != nil {
			return nil, err
		}
		delete(rows, key)
	}
	return rows, nil
}

// open are the accept keys of the issues open in the window starting on start.
func (s *Service) open(ctx context.Context, start, today time.Time) (map[string]bool, error) {
	byWindow, err := s.issues.WindowIssues(ctx, []time.Time{start}, today)
	if err != nil {
		return nil, err
	}
	for at, issues := range byWindow {
		if at.Equal(start) {
			return keys(issues), nil
		}
	}
	return nil, fmt.Errorf("%w: %s", domain.ErrInvalidPlanStart, start.Format(time.DateOnly))
}

func keys(issues []planning.Issue) map[string]bool {
	m := make(map[string]bool, len(issues))
	for _, is := range issues {
		m[planning.AcceptKey(is)] = true
	}
	return m
}
