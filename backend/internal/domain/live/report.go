package live

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/jaltszeimer/plantry/backend/internal/domain"
)

// Categories of a problem report.
var Categories = []string{"wrong_data", "wrong_plan", "not_working", "confusing", "other"}

// Limits of a problem report.
const (
	maxNote   = 2000
	maxErrors = 10
)

// FailedCall is an API call that failed in the reporter's browser tab.
type FailedCall struct {
	At         string `json:"at"`
	Method     string `json:"method"`
	Path       string `json:"path"`
	Status     int    `json:"status"`
	MessageKey string `json:"message_key"`
	RequestID  string `json:"request_id"`
}

// Report is one "Something's wrong" from the user.
type Report struct {
	ID       int64        `json:"id"`
	At       time.Time    `json:"at"`
	Build    string       `json:"build"`
	Category string       `json:"category"`
	Note     string       `json:"note"`
	Path     string       `json:"path"`
	Route    string       `json:"route"`
	Viewport string       `json:"viewport"`
	Bundle   string       `json:"bundle"`
	Errors   []FailedCall `json:"errors"`
}

// Counts is how much data the app holds.
type Counts struct {
	Ingredients int64 `json:"ingredients"`
	Recipes     int64 `json:"recipes"`
	Plates      int64 `json:"plates"`
	AIRuns      int64 `json:"ai_runs"`
	FailedJobs  int64 `json:"failed_jobs"`
}

// Page is one read of the live signal.
type Page struct {
	LogID       string        `json:"log_id"`
	LastEventID int64         `json:"last_event_id"`
	Events      []Event       `json:"events"`
	Reports     []Report      `json:"reports"`
	Requests    []RequestStat `json:"requests"`
	Counts      Counts        `json:"counts"`
}

// ReportRepo keeps problem reports and reads the signal.
type ReportRepo interface {
	SaveReport(ctx context.Context, r Report) (int64, error)
	Read(ctx context.Context, since, reportsSince int64, statsFrom time.Time, limit int) (*Page, error)
}

// Service takes problem reports and serves the signal.
type Service struct {
	repo ReportRepo
	rec  *Recorder
	now  func() time.Time
}

// NewService returns a Service over repo that records through rec.
func NewService(repo ReportRepo, rec *Recorder, now func() time.Time) *Service {
	return &Service{repo: repo, rec: rec, now: now}
}

// Submit stores a problem report and records an event for it, without the
// note.
func (s *Service) Submit(ctx context.Context, r Report) (int64, error) {
	if !slices.Contains(Categories, r.Category) || len([]rune(r.Note)) > maxNote || len(r.Errors) > maxErrors {
		return 0, fmt.Errorf("%w: problem report", domain.ErrInvalidInput)
	}
	r.At, r.Build = s.now().UTC(), s.rec.build
	r.Path, r.Route, r.Viewport, r.Bundle = clip(r.Path, 500), clip(r.Route, 200), clip(r.Viewport, 20), clip(r.Bundle, 100)
	for i := range r.Errors {
		e := &r.Errors[i]
		e.At, e.Method, e.Path = clip(e.At, 40), clip(e.Method, 10), clip(e.Path, 300)
		e.MessageKey, e.RequestID = clip(e.MessageKey, 100), clip(e.RequestID, 100)
	}
	id, err := s.repo.SaveReport(ctx, r)
	if err != nil {
		return 0, err
	}
	s.rec.Record(Event{
		Source: SourceReport, Level: LevelWarn, Step: r.Route, Class: r.Category,
		Attrs: map[string]any{"report_id": id},
	})
	return id, nil
}

// ClientEvent is a failure in the browser.
type ClientEvent struct {
	Kind    string   `json:"kind"`
	Name    string   `json:"name"`
	Message string   `json:"message"`
	Route   string   `json:"route"`
	Frames  []string `json:"frames"`
	Bundle  string   `json:"bundle"`
}

var clientKinds = []string{"crash", "route_error", "unhandled", "query"}

// Client records a failure in the browser. Minified frames change with every
// build, so they stay out of the fingerprint.
func (s *Service) Client(e ClientEvent) error {
	if !slices.Contains(clientKinds, e.Kind) {
		return fmt.Errorf("%w: client event kind", domain.ErrInvalidInput)
	}
	frames := e.Frames[:min(len(e.Frames), 5)]
	for i := range frames {
		frames[i] = clip(frames[i], 120)
	}
	s.rec.Record(Event{
		Source: SourceClient, Level: LevelError, Step: e.Route,
		Class:  e.Kind + ": " + clip(e.Name, 60) + ": " + Template(e.Message),
		Detail: e.Message,
		Attrs:  map[string]any{"frames": frames, "bundle": clip(e.Bundle, 100)},
	})
	return nil
}

// Read flushes the recorder and returns a page of the signal.
func (s *Service) Read(ctx context.Context, since, reportsSince int64, statsFrom time.Time, limit int) (*Page, Status, error) {
	if err := s.rec.Flush(ctx); err != nil {
		return nil, Status{}, err
	}
	p, err := s.repo.Read(ctx, since, reportsSince, statsFrom, limit)
	return p, s.rec.Status(), err
}
