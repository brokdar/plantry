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

// Accept accepts the break is names in the plan window starting on start. is
// is an issue as the plan API sent it and only names the break: what is
// stored is the plan's own open issue of that key, at the level it has now,
// so a stale or partial copy cannot accept more or less than the plan shows.
// The break must be open (ErrNotFound otherwise); start must be a shopping
// day (ErrInvalidPlanStart). Accepting twice is the same as once.
func (s *Service) Accept(ctx context.Context, start time.Time, is planning.Issue, today time.Time) error {
	return s.tx.InTx(ctx, func(ctx context.Context) error {
		open, err := s.open(ctx, start, today)
		if err != nil {
			return err
		}
		if open == nil {
			return fmt.Errorf("%w: %s", domain.ErrInvalidPlanStart, start.Format(time.DateOnly))
		}
		now, ok := open[planning.AcceptKey(is)]
		if !ok {
			return fmt.Errorf("%w: no open issue %s", domain.ErrNotFound, planning.AcceptKey(is))
		}
		return s.store.Put(ctx, start, planning.Accept(now))
	})
}

// Prune deletes every acceptance whose break is not open in its window: an
// acceptance lives as long as its break, so a break that closes and opens
// again asks again. Every path that changes the plan ends with it (the
// router after a write request, a plan run after its save). It costs one
// query while nothing is accepted, and one read of the board per window that
// holds an acceptance.
func (s *Service) Prune(ctx context.Context, today time.Time) error {
	return s.tx.InTx(ctx, func(ctx context.Context) error {
		windows, err := s.store.Windows(ctx)
		if err != nil {
			return err
		}
		for _, start := range windows {
			rows, err := s.store.List(ctx, start)
			if err != nil {
				return err
			}
			open, err := s.open(ctx, start, today)
			if err != nil {
				return err
			}
			// A start that is no shopping day any more has no window: its
			// acceptances can never be shown again.
			for key := range rows {
				if _, ok := open[key]; !ok {
					if err := s.store.Delete(ctx, start, key); err != nil {
						return err
					}
				}
			}
		}
		return nil
	})
}

// Unaccept takes the acceptance of is back; without one it does nothing.
func (s *Service) Unaccept(ctx context.Context, start time.Time, is planning.Issue) error {
	return s.store.Delete(ctx, start, planning.AcceptKey(is))
}

// Settle returns what is accepted in the window starting on start after a
// hand edit that took its issues from before to after, and deletes the
// acceptances the edit made stale (Prune for one window, with the issues the
// edit check already read). It joins the unit of work in ctx, so a dry run
// deletes nothing.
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

// open are the issues open in the window starting on start, by accept key;
// nil when no window starts that day.
func (s *Service) open(ctx context.Context, start, today time.Time) (map[string]planning.Issue, error) {
	byWindow, err := s.issues.WindowIssues(ctx, []time.Time{start}, today)
	if err != nil {
		return nil, err
	}
	for at, issues := range byWindow {
		if at.Equal(start) {
			m := make(map[string]planning.Issue, len(issues))
			for _, is := range issues {
				m[planning.AcceptKey(is)] = is
			}
			return m, nil
		}
	}
	return nil, nil
}

func keys(issues []planning.Issue) map[string]bool {
	m := make(map[string]bool, len(issues))
	for _, is := range issues {
		m[planning.AcceptKey(is)] = true
	}
	return m
}
