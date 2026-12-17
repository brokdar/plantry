package live_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/domain/live"
)

type memStore struct {
	mu     sync.Mutex
	events []live.Event
	stats  []live.RequestStat
	last   string
	fail   bool
}

func (m *memStore) InsertEvent(_ context.Context, e live.Event) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.fail {
		return errors.New("disk full")
	}
	m.events = append(m.events, e)
	return nil
}

func (m *memStore) AddRequestStats(_ context.Context, s []live.RequestStat) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.fail {
		return errors.New("disk full")
	}
	m.stats = append(m.stats, s...)
	return nil
}
func (m *memStore) LastServerEvent(context.Context) (string, error) { return m.last, nil }
func (m *memStore) Prune(context.Context, time.Time, int) error     { return nil }
func quiet() *slog.Logger                                           { return slog.New(slog.NewTextHandler(io.Discard, nil)) }
func noReq(context.Context) string                                  { return "" }
func at() time.Time                                                 { return time.Date(2026, 12, 17, 10, 5, 0, 0, time.UTC) }

func newRec(m *memStore) *live.Recorder { return live.NewRecorder(m, quiet(), "1+abc", at) }

func logged(m *memStore) (*slog.Logger, *live.Recorder) {
	rec := newRec(m)
	h := live.NewLogHandler(slog.NewTextHandler(io.Discard, &slog.HandlerOptions{Level: slog.LevelError}), noReq)
	h.Attach(rec)
	return slog.New(h), rec
}

func TestScrub(t *testing.T) {
	for in, want := range map[string]string{
		`Get "https://api.nal.usda.gov/fdc/v1/foods?api_key=SECRET&query=Omas+Kuchen": timeout`: `Get "…": timeout`,
		`fetch https://user:pw@example.com/rezept/oma?x=1 failed`:                               `fetch https://example.com/… failed`,
		`Unexpected token 'R', "Rezept von Oma" is not valid JSON`:                              `Unexpected token '…', "…" is not valid JSON`,
		`duplicate name „Omas Kuchen“`:                                                          `duplicate name "…"`,
		`couldn't read the reply, it didn't end`:                                                `couldn't read the reply, it didn't end`,
		`mail a.b@example.com key sk-ant-api03-xyz`:                                             `mail … key …`,
		`an "unfinished quote`:                                                                  `an "…"`,
	} {
		assert.Equal(t, want, live.Scrub(in))
	}
}

// Guide S7: three bugs give three fingerprints, one bug over varied data one.
func TestFingerprint_OnePerBug(t *testing.T) {
	m := &memStore{}
	log, rec := logged(m)
	for i := range 40 {
		log.Warn("match: fdc search failed", "query", fmt.Sprint("Rezept ", i), "error", fmt.Errorf(`search %q: status %d`, fmt.Sprint("Rezept ", i), 500+i))
	}
	log.Warn("match: off search failed", "error", errors.New("timeout"))
	log.Error("chef.jobs.failed", "kind", "chef_find", "error", errors.New("no site answered"))
	rec.Close()
	seen := map[string]int{}
	for _, e := range m.events {
		if e.Source == live.SourceLog {
			seen[e.Fingerprint]++
			assert.NotContains(t, fmt.Sprint(e.Detail, e.Class, e.Attrs), "Rezept")
		}
	}
	assert.Len(t, seen, 3)
}

func TestLogHandler(t *testing.T) {
	m := &memStore{}
	log, rec := logged(m)
	log.Info("fine", "kind", "x")
	log.Error("http.request", "status", 500) // the middleware's own line
	log.With("kind", "chef_find", "job", 7).Warn("job odd", "query", "geheim", "error_key", "error.ai.refused")
	rec.Close()
	var got []live.Event
	for _, e := range m.events {
		if e.Source == live.SourceLog {
			got = append(got, e)
		}
	}
	require.Len(t, got, 1, "a warning below the log level still counts, info and request lines do not")
	e := got[0]
	assert.Equal(t, "job odd", e.Step)
	assert.Equal(t, "chef_find: error.ai.refused", e.Class)
	assert.Equal(t, "1+abc", e.Build)
	assert.EqualValues(t, 7, e.Attrs["job"])
	assert.NotContains(t, e.Attrs, "query")
	assert.Contains(t, e.Attrs["frame"], "live_test.TestLogHandler")
}

func TestRecorder_FloodIsCappedPerFingerprint(t *testing.T) {
	m := &memStore{}
	rec := newRec(m)
	for range live.EventsPerHour + 20 {
		rec.Record(live.Event{Source: live.SourceHTTP, Level: live.LevelError, Step: "GET /a", Class: "x"})
	}
	rec.Record(live.Event{Source: live.SourceHTTP, Level: live.LevelError, Step: "GET /b", Class: "x"})
	require.NoError(t, rec.Flush(t.Context()))
	assert.Len(t, m.events, live.EventsPerHour+1)
	assert.EqualValues(t, 20, rec.Status().Suppressed)
	rec.Close()
	rec.Close() // twice is fine
	rec.Record(live.Event{Step: "late"})
}

// A store that fails must not feed its own failure back or block.
func TestRecorder_FailingStoreCountsDropped(t *testing.T) {
	m := &memStore{fail: true}
	rec := newRec(m)
	rec.Record(live.Event{Step: "a"})
	require.NoError(t, rec.Flush(t.Context()))
	assert.EqualValues(t, 1, rec.Status().Dropped)
	rec.Close()
}

func TestRecorder_CountsRequests(t *testing.T) {
	m := &memStore{}
	rec := newRec(m)
	for _, ms := range []int{50, 250, 900, 5000} {
		rec.CountRequest("GET", "/api/foods", 200, time.Duration(ms)*time.Millisecond)
	}
	rec.CountRequest("GET", "/api/foods", 503, time.Millisecond)
	rec.Close()
	require.Len(t, m.stats, 2)
	for _, s := range m.stats {
		if s.StatusClass == 5 {
			assert.EqualValues(t, 1, s.Requests)
			continue
		}
		assert.Equal(t, live.RequestStat{
			Hour: at().Truncate(time.Hour), Build: "1+abc", Method: "GET", Route: "/api/foods", StatusClass: 2,
			Requests: 4, SumMS: 6200, MaxMS: 5000, LE100: 1, LE300: 2, LE1000: 3, LE3000: 3,
		}, s)
	}
}

// Counts that could not be stored are added to the next try.
func TestRecorder_KeepsCountsWhenTheStoreFails(t *testing.T) {
	m := &memStore{fail: true}
	rec := newRec(m)
	rec.CountRequest("GET", "/a", 200, time.Millisecond)
	require.NoError(t, rec.Flush(t.Context()))
	m.mu.Lock()
	m.fail = false
	m.mu.Unlock()
	rec.CountRequest("GET", "/a", 200, 200*time.Millisecond)
	rec.Close()
	require.Len(t, m.stats, 1)
	assert.Equal(t, []int64{2, 201, 200, 1, 2}, []int64{m.stats[0].Requests, m.stats[0].SumMS, m.stats[0].MaxMS, m.stats[0].LE100, m.stats[0].LE300})
}

func TestRecorder_StartedNamesAnUncleanStop(t *testing.T) {
	for last, want := range map[string][]string{
		"":      {"start", "stop"},
		"stop":  {"start", "stop"},
		"start": {"unclean_stop", "start", "stop"},
	} {
		m := &memStore{last: last}
		rec := newRec(m)
		require.NoError(t, rec.Started(t.Context()))
		rec.Close()
		var got []string
		for _, e := range m.events {
			got = append(got, e.Class)
		}
		assert.Equal(t, want, got, "after %q", last)
	}
}

func TestNilRecorder(t *testing.T) {
	var rec *live.Recorder
	rec.Record(live.Event{Step: strings.Repeat("x", 9)})
	rec.CountRequest("GET", "/", 200, 0)
}
