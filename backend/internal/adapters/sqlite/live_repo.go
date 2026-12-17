package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jaltszeimer/plantry/backend/internal/adapters/sqlite/sqlcgen"
	"github.com/jaltszeimer/plantry/backend/internal/domain/live"
)

// LiveRepo keeps the live signal.
type LiveRepo struct{ conn }

// NewLiveRepo creates a SQLite-backed live signal store.
func NewLiveRepo(db *sql.DB) *LiveRepo { return &LiveRepo{conn: newConn(db)} }

var (
	_ live.Store      = (*LiveRepo)(nil)
	_ live.ReportRepo = (*LiveRepo)(nil)
)

// InsertEvent stores one event.
func (r *LiveRepo) InsertEvent(ctx context.Context, e live.Event) error {
	attrs, err := json.Marshal(e.Attrs)
	if err != nil {
		return fmt.Errorf("encode live event: %w", err)
	}
	if e.Attrs == nil {
		attrs = []byte("{}")
	}
	if err := r.queriesFor(ctx).InsertLiveEvent(ctx, sqlcgen.InsertLiveEventParams{
		At: formatTime(e.At), Source: e.Source, Level: e.Level, Step: e.Step, Class: e.Class,
		FpVersion: int64(e.FPVersion), Fingerprint: e.Fingerprint, Build: e.Build, RequestID: e.RequestID,
		Status: int64(e.Status), DurationMs: e.DurationMS, Detail: e.Detail, AttrsJson: string(attrs),
	}); err != nil {
		return fmt.Errorf("insert live event: %w", err)
	}
	return nil
}

// AddRequestStats adds the counts to the stored ones, all or none.
func (r *LiveRepo) AddRequestStats(ctx context.Context, stats []live.RequestStat) error {
	return NewTxRunner(r.db).InTx(ctx, func(ctx context.Context) error {
		for _, s := range stats {
			if err := r.queriesFor(ctx).AddLiveRequestStat(ctx, sqlcgen.AddLiveRequestStatParams{
				Hour: formatTime(s.Hour), Build: s.Build, Method: s.Method, Route: s.Route,
				StatusClass: int64(s.StatusClass), Requests: s.Requests, SumMs: s.SumMS, MaxMs: s.MaxMS,
				Le100: s.LE100, Le300: s.LE300, Le1000: s.LE1000, Le3000: s.LE3000,
			}); err != nil {
				return fmt.Errorf("add request stats: %w", err)
			}
		}
		return nil
	})
}

// LastServerEvent is the class of the newest start or stop event.
func (r *LiveRepo) LastServerEvent(ctx context.Context) (string, error) {
	class, err := r.queriesFor(ctx).LastServerEvent(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("last server event: %w", err)
	}
	return class, nil
}

// Prune deletes events and counts older than before, and all but the newest
// keep events.
func (r *LiveRepo) Prune(ctx context.Context, before time.Time, keep int) error {
	q := r.queriesFor(ctx)
	if err := q.PruneLiveEvents(ctx, formatTime(before)); err != nil {
		return fmt.Errorf("prune live events: %w", err)
	}
	head, err := q.LiveLog(ctx)
	if err != nil {
		return fmt.Errorf("live log: %w", err)
	}
	if err := q.CapLiveEvents(ctx, sqlcgen.CapLiveEventsParams{Newest: head.LastEventID, Keep: int64(keep)}); err != nil {
		return fmt.Errorf("cap live events: %w", err)
	}
	if err := q.PruneLiveRequestStats(ctx, formatTime(before)); err != nil {
		return fmt.Errorf("prune request stats: %w", err)
	}
	return nil
}

// SaveReport stores a problem report and returns its id.
func (r *LiveRepo) SaveReport(ctx context.Context, p live.Report) (int64, error) {
	errs, err := json.Marshal(nonNil(p.Errors))
	if err != nil {
		return 0, fmt.Errorf("encode report errors: %w", err)
	}
	id, err := r.queriesFor(ctx).InsertProblemReport(ctx, sqlcgen.InsertProblemReportParams{
		At: formatTime(p.At), Build: p.Build, Category: p.Category, Note: p.Note, Path: p.Path,
		Route: p.Route, Viewport: p.Viewport, Bundle: p.Bundle, ErrorsJson: string(errs),
	})
	if err != nil {
		return 0, fmt.Errorf("insert problem report: %w", err)
	}
	return id, nil
}

// Read returns what was stored after the given ids, and the request counts
// from statsFrom on.
func (r *LiveRepo) Read(ctx context.Context, since, reportsSince int64, statsFrom time.Time, limit int) (*live.Page, error) {
	q := r.queriesFor(ctx)
	head, err := q.LiveLog(ctx)
	if err != nil {
		return nil, fmt.Errorf("live log: %w", err)
	}
	p := &live.Page{LogID: head.LogID, LastEventID: head.LastEventID}
	events, err := q.ListLiveEvents(ctx, sqlcgen.ListLiveEventsParams{Since: since, MaxRows: int64(limit)})
	if err != nil {
		return nil, fmt.Errorf("list live events: %w", err)
	}
	p.Events = make([]live.Event, len(events))
	for i, e := range events {
		at, err := time.Parse(timeLayout, e.At)
		if err != nil {
			return nil, fmt.Errorf("live event %d: %w", e.ID, err)
		}
		p.Events[i] = live.Event{
			ID: e.ID, At: at, Source: e.Source, Level: e.Level, Step: e.Step, Class: e.Class,
			FPVersion: int(e.FpVersion), Fingerprint: e.Fingerprint, Build: e.Build, RequestID: e.RequestID,
			Status: int(e.Status), DurationMS: e.DurationMs, Detail: e.Detail,
		}
		if err := json.Unmarshal([]byte(e.AttrsJson), &p.Events[i].Attrs); err != nil {
			return nil, fmt.Errorf("live event %d attrs: %w", e.ID, err)
		}
	}
	reports, err := q.ListProblemReports(ctx, reportsSince)
	if err != nil {
		return nil, fmt.Errorf("list problem reports: %w", err)
	}
	p.Reports = make([]live.Report, len(reports))
	for i, v := range reports {
		at, err := time.Parse(timeLayout, v.At)
		if err != nil {
			return nil, fmt.Errorf("problem report %d: %w", v.ID, err)
		}
		p.Reports[i] = live.Report{
			ID: v.ID, At: at, Build: v.Build, Category: v.Category, Note: v.Note, Path: v.Path,
			Route: v.Route, Viewport: v.Viewport, Bundle: v.Bundle,
		}
		if err := json.Unmarshal([]byte(v.ErrorsJson), &p.Reports[i].Errors); err != nil {
			return nil, fmt.Errorf("problem report %d errors: %w", v.ID, err)
		}
	}
	stats, err := q.ListLiveRequestStats(ctx, formatTime(statsFrom))
	if err != nil {
		return nil, fmt.Errorf("list request stats: %w", err)
	}
	p.Requests = make([]live.RequestStat, len(stats))
	for i, s := range stats {
		hour, err := time.Parse(timeLayout, s.Hour)
		if err != nil {
			return nil, fmt.Errorf("request stats: %w", err)
		}
		p.Requests[i] = live.RequestStat{
			Hour: hour, Build: s.Build, Method: s.Method, Route: s.Route, StatusClass: int(s.StatusClass),
			Requests: s.Requests, SumMS: s.SumMs, MaxMS: s.MaxMs,
			LE100: s.Le100, LE300: s.Le300, LE1000: s.Le1000, LE3000: s.Le3000,
		}
	}
	c, err := q.LiveCounts(ctx)
	if err != nil {
		return nil, fmt.Errorf("live counts: %w", err)
	}
	p.Counts = live.Counts{Ingredients: c.Ingredients, Recipes: c.Recipes, Plates: c.Plates, AIRuns: c.AiRuns, FailedJobs: c.FailedJobs}
	return p, nil
}
