// Package live is the live signal: it turns what goes wrong while the app
// runs (failed requests, warnings, browser crashes, the user's own problem
// reports) into small scrubbed records a developer can read later, and
// counts the requests served so a failure has a rate.
//
// Recording never slows or fails the work it observes: events go through a
// buffered channel to one writer; a full buffer drops events and counts them.
package live

import (
	"context"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Where an event comes from.
const (
	SourceHTTP   = "http"
	SourceLog    = "log"
	SourceClient = "client"
	SourceReport = "report"
	SourceServer = "server"
)

// Event levels.
const (
	LevelInfo  = "info"
	LevelWarn  = "warn"
	LevelError = "error"
)

// Limits.
const (
	// EventsPerHour is how many events of one fingerprint are stored per hour;
	// the rest only count as suppressed.
	EventsPerHour = 50
	keepEvents    = 20_000
	keepFor       = 90 * 24 * time.Hour
	queueSize     = 1024
	flushEvery    = time.Minute
	closeWait     = 3 * time.Second
)

// Event is one normalised record.
type Event struct {
	ID          int64          `json:"id"`
	At          time.Time      `json:"at"`
	Source      string         `json:"source"`
	Level       string         `json:"level"`
	Step        string         `json:"step"`
	Class       string         `json:"class"`
	FPVersion   int            `json:"fp_version"`
	Fingerprint string         `json:"fingerprint"`
	Build       string         `json:"build"`
	RequestID   string         `json:"request_id"`
	Status      int            `json:"status"`
	DurationMS  int64          `json:"duration_ms"`
	Detail      string         `json:"detail"`
	Attrs       map[string]any `json:"attrs"`

	// Frame is the function the event came from; it is part of the
	// fingerprint and not stored on its own.
	Frame string `json:"-"`
}

// RequestStat counts the requests of one route in one hour.
type RequestStat struct {
	Hour        time.Time `json:"hour"`
	Build       string    `json:"build"`
	Method      string    `json:"method"`
	Route       string    `json:"route"`
	StatusClass int       `json:"status_class"` // 2 for 2xx
	Requests    int64     `json:"requests"`
	SumMS       int64     `json:"sum_ms"`
	MaxMS       int64     `json:"max_ms"`
	LE100       int64     `json:"le_100"`
	LE300       int64     `json:"le_300"`
	LE1000      int64     `json:"le_1000"`
	LE3000      int64     `json:"le_3000"`
}

// Store keeps events and request counts.
type Store interface {
	InsertEvent(ctx context.Context, e Event) error
	AddRequestStats(ctx context.Context, stats []RequestStat) error
	// LastServerEvent is the class of the newest start or stop event, "" when none.
	LastServerEvent(ctx context.Context) (string, error)
	Prune(ctx context.Context, before time.Time, keep int) error
}

type statKey struct {
	hour          time.Time
	method, route string
	class         int
}

type op struct {
	event   Event
	flushed chan struct{} // set: a flush request instead of an event
}

// Recorder records events. A nil *Recorder records nothing.
type Recorder struct {
	store Store
	log   *slog.Logger
	build string
	now   func() time.Time
	start time.Time

	queue chan op
	done  chan struct{}

	mu     sync.Mutex
	closed bool
	stats  map[statKey]*RequestStat
	hour   time.Time
	perFP  map[string]int

	dropped, suppressed atomic.Int64
}

// NewRecorder starts the writer. logger must not feed the recorder (see
// LogHandler), or a failing store would report itself for ever. build tags
// every record.
func NewRecorder(store Store, logger *slog.Logger, build string, now func() time.Time) *Recorder {
	r := &Recorder{
		store: store, log: logger, build: build, now: now, start: now(),
		queue: make(chan op, queueSize), done: make(chan struct{}),
		stats: map[statKey]*RequestStat{}, perFP: map[string]int{},
	}
	go r.write()
	return r
}

// Started records the server's start, and that the last run did not stop
// cleanly (a crash, a kill, a power cut) when it left no stop event.
func (r *Recorder) Started(ctx context.Context) error {
	last, err := r.store.LastServerEvent(ctx)
	if err != nil {
		return err
	}
	if last == "start" {
		r.Record(Event{Source: SourceServer, Level: LevelWarn, Step: "server", Class: "unclean_stop"})
	}
	r.Record(Event{Source: SourceServer, Level: LevelInfo, Step: "server", Class: "start"})
	return nil
}

// Record scrubs, fingerprints and queues e. It never blocks.
func (r *Recorder) Record(e Event) {
	if r == nil {
		return
	}
	e.At, e.Build = r.now().UTC(), r.build
	e.Detail, e.Step, e.Class = Scrub(e.Detail), clip(e.Step, 200), clip(e.Class, 200)
	e.RequestID = clip(e.RequestID, 100)
	e.FPVersion, e.Fingerprint = FPVersion, Fingerprint(e.Source, e.Step, e.Class, e.Frame)

	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return
	}
	if h := e.At.Truncate(time.Hour); !h.Equal(r.hour) {
		r.hour, r.perFP = h, map[string]int{}
	}
	if r.perFP[e.Fingerprint] >= EventsPerHour {
		r.suppressed.Add(1)
		return
	}
	select {
	case r.queue <- op{event: e}:
		r.perFP[e.Fingerprint]++
	default:
		r.dropped.Add(1)
	}
}

// CountRequest adds one served request to the denominator.
func (r *Recorder) CountRequest(method, route string, status int, d time.Duration) {
	if r == nil {
		return
	}
	k := statKey{hour: r.now().UTC().Truncate(time.Hour), method: method, route: route, class: status / 100}
	ms := d.Milliseconds()
	r.mu.Lock()
	defer r.mu.Unlock()
	s := r.stats[k]
	if s == nil {
		s = &RequestStat{Hour: k.hour, Build: r.build, Method: method, Route: route, StatusClass: k.class}
		r.stats[k] = s
	}
	s.Requests++
	s.SumMS += ms
	s.MaxMS = max(s.MaxMS, ms)
	for _, b := range []struct {
		le int64
		n  *int64
	}{{100, &s.LE100}, {300, &s.LE300}, {1000, &s.LE1000}, {3000, &s.LE3000}} {
		if ms <= b.le {
			*b.n++
		}
	}
}

// Flush waits until everything recorded before the call is stored.
func (r *Recorder) Flush(ctx context.Context) error {
	o := op{flushed: make(chan struct{})}
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return nil
	}
	select {
	case r.queue <- o:
		r.mu.Unlock()
	default:
		// A full queue is being written; what is in it counts as stored soon.
		r.mu.Unlock()
		return nil
	}
	select {
	case <-o.flushed:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Close records a clean stop, stores what is queued and ends the writer.
func (r *Recorder) Close() {
	r.Record(Event{Source: SourceServer, Level: LevelInfo, Step: "server", Class: "stop"})
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return
	}
	r.closed = true
	close(r.queue)
	r.mu.Unlock()
	select {
	case <-r.done:
	case <-time.After(closeWait): // a stuck database must not stop the stop
		r.log.Error("live.close gave up", "queued", len(r.queue))
	}
}

// Status is the recorder's own health.
type Status struct {
	Build      string    `json:"build"`
	StartedAt  time.Time `json:"started_at"`
	Dropped    int64     `json:"dropped"`
	Suppressed int64     `json:"suppressed"`
}

// Status reports since when this process records and what it did not store.
func (r *Recorder) Status() Status {
	return Status{Build: r.build, StartedAt: r.start.UTC(), Dropped: r.dropped.Load(), Suppressed: r.suppressed.Load()}
}

func (r *Recorder) write() {
	defer close(r.done)
	ctx := context.Background()
	tick := time.NewTicker(flushEvery)
	defer tick.Stop()
	r.prune(ctx)
	pruned := r.now()
	for {
		select {
		case o, ok := <-r.queue:
			if !ok {
				r.flushStats(ctx)
				return
			}
			if o.flushed != nil {
				r.flushStats(ctx)
				close(o.flushed)
				continue
			}
			if err := r.store.InsertEvent(ctx, o.event); err != nil {
				r.dropped.Add(1)
				r.log.ErrorContext(ctx, "live.event not stored", "fingerprint", o.event.Fingerprint, "error", err)
			}
		case <-tick.C:
			r.flushStats(ctx)
			if r.now().Sub(pruned) > time.Hour {
				r.prune(ctx)
				pruned = r.now()
			}
		}
	}
}

func (r *Recorder) prune(ctx context.Context) {
	if err := r.store.Prune(ctx, r.now().Add(-keepFor), keepEvents); err != nil {
		r.log.ErrorContext(ctx, "live.prune failed", "error", err)
	}
}

func (r *Recorder) flushStats(ctx context.Context) {
	r.mu.Lock()
	stats := make([]RequestStat, 0, len(r.stats))
	for _, s := range r.stats {
		stats = append(stats, *s)
	}
	r.stats = map[statKey]*RequestStat{}
	r.mu.Unlock()
	if len(stats) == 0 {
		return
	}
	if err := r.store.AddRequestStats(ctx, stats); err != nil {
		r.restoreStats(stats)
		r.log.ErrorContext(ctx, "live.stats not stored", "rows", len(stats), "error", err)
	}
}

// restoreStats puts counts that could not be stored back for the next try.
func (r *Recorder) restoreStats(stats []RequestStat) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, s := range stats {
		k := statKey{hour: s.Hour, method: s.Method, route: s.Route, class: s.StatusClass}
		if n := r.stats[k]; n != nil {
			s.Requests += n.Requests
			s.SumMS += n.SumMS
			s.MaxMS = max(s.MaxMS, n.MaxMS)
			s.LE100 += n.LE100
			s.LE300 += n.LE300
			s.LE1000 += n.LE1000
			s.LE3000 += n.LE3000
		}
		r.stats[k] = &s
	}
}

func clip(s string, n int) string {
	s = strings.ToValidUTF8(s, "")
	if rs := []rune(s); len(rs) > n {
		return string(rs[:n])
	}
	return s
}
