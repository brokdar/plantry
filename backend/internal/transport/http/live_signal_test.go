package http_test

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	nethttp "net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5/middleware"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/adapters/sqlite"
	"github.com/jaltszeimer/plantry/backend/internal/domain/food"
	"github.com/jaltszeimer/plantry/backend/internal/domain/live"
	"github.com/jaltszeimer/plantry/backend/internal/testhelper"
	transport "github.com/jaltszeimer/plantry/backend/internal/transport/http"
	"github.com/jaltszeimer/plantry/backend/internal/transport/http/handlers"
)

type liveApp struct {
	t  *testing.T
	h  nethttp.Handler
	db *sql.DB
}

func newLiveApp(t *testing.T, static nethttp.HandlerFunc) *liveApp {
	t.Helper()
	db := testhelper.NewTestDB(t)
	repo := sqlite.NewLiveRepo(db)
	plain := slog.New(slog.NewTextHandler(io.Discard, nil))
	rec := live.NewRecorder(repo, plain, "1.0+abc", time.Now)
	t.Cleanup(rec.Close)
	logs := live.NewLogHandler(plain.Handler(), middleware.GetReqID)
	logs.Attach(rec)
	foods := sqlite.NewFoodRepo(db)
	h := transport.NewRouter(slog.New(logs), static, transport.Handlers{
		Recorder: rec,
		Foods:    handlers.NewFoodHandler(food.NewService(foods), food.NewNutritionResolver(foods), nil),
		Live: handlers.NewLiveHandler(live.NewService(repo, rec, time.Now), handlers.Build{Version: "1.0", Commit: "abc"},
			func() (int64, error) { return 82, nil }, time.Now),
	})
	return &liveApp{t: t, h: h, db: db}
}

func (a *liveApp) do(method, path, body string) *httptest.ResponseRecorder {
	a.t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	a.h.ServeHTTP(rec, req)
	return rec
}

type diagnostics struct {
	Version       string             `json:"version"`
	Commit        string             `json:"commit"`
	SchemaVersion int                `json:"schema_version"`
	LogID         string             `json:"log_id"`
	LastEventID   int64              `json:"last_event_id"`
	Recorder      live.Status        `json:"recorder"`
	Events        []live.Event       `json:"events"`
	Reports       []live.Report      `json:"reports"`
	Requests      []live.RequestStat `json:"requests"`
	Counts        live.Counts        `json:"counts"`
}

func (a *liveApp) diagnostics(query string) diagnostics {
	a.t.Helper()
	res := a.do("GET", "/api/diagnostics"+query, "")
	require.Equal(a.t, 200, res.Code, res.Body.String())
	var d diagnostics
	require.NoError(a.t, json.Unmarshal(res.Body.Bytes(), &d))
	return d
}

// A 500 keeps its cause, the route pattern, the handler and the request id
// the browser got; the failure has a denominator.
func TestLive_ServerErrorKeepsItsCause(t *testing.T) {
	a := newLiveApp(t, nil)
	require.Equal(t, 200, a.do("GET", "/api/foods?limit=5", "").Code)
	_, err := a.db.Exec(`ALTER TABLE foods RENAME TO gone`)
	require.NoError(t, err)
	res := a.do("GET", "/api/foods/12", "")
	require.Equal(t, 500, res.Code)
	_, err = a.db.Exec(`ALTER TABLE gone RENAME TO foods`)
	require.NoError(t, err)

	d := a.diagnostics("")
	require.Len(t, d.Events, 1)
	e := d.Events[0]
	assert.Equal(t, "GET /api/foods/{id}", e.Step)
	assert.Equal(t, live.LevelError, e.Level)
	assert.Contains(t, e.Detail, "no such table")
	assert.Contains(t, e.Class, "no such table")
	assert.Equal(t, "handlers.(*FoodHandler).Get", e.Attrs["frame"])
	assert.Equal(t, res.Header().Get("X-Request-Id"), e.RequestID)
	assert.NotEmpty(t, e.RequestID)
	assert.Equal(t, "1.0+abc", e.Build)
	byClass := map[int]int64{}
	for _, s := range d.Requests {
		byClass[s.StatusClass] += s.Requests
	}
	assert.Equal(t, map[int]int64{2: 1, 5: 1}, byClass)
	assert.Equal(t, []any{"1.0", "abc", 82}, []any{d.Version, d.Commit, d.SchemaVersion})
}

func TestLive_PanicIsOneEventWithItsFunction(t *testing.T) {
	a := newLiveApp(t, func(nethttp.ResponseWriter, *nethttp.Request) { panic(errors.New("kaboom")) })
	require.Equal(t, 500, a.do("GET", "/x", "").Code)
	d := a.diagnostics("")
	require.Len(t, d.Events, 1)
	assert.Equal(t, "panic: kaboom", d.Events[0].Class)
	assert.Contains(t, d.Events[0].Attrs["frame"], "TestLive_PanicIsOneEventWithItsFunction")
}

// A panic in the middle of a streamed reply keeps its 200, and is still an error.
func TestLive_PanicAfterTheReplyStartedIsRecorded(t *testing.T) {
	a := newLiveApp(t, func(w nethttp.ResponseWriter, _ *nethttp.Request) {
		_, _ = w.Write([]byte("partial"))
		panic("late")
	})
	require.Equal(t, 200, a.do("GET", "/x", "").Code)
	d := a.diagnostics("")
	require.Len(t, d.Events, 1)
	assert.Equal(t, "panic: late", d.Events[0].Class)
	assert.Equal(t, live.LevelError, d.Events[0].Level)
}

// Guide V7: what the user types never reaches an event; only the report
// table holds their note.
func TestLive_CanaryStaysOutOfEvents(t *testing.T) {
	const canary = "Zimtkanarienvogel"
	a := newLiveApp(t, nil)
	a.do("POST", "/api/foods", `{"name":"`+canary+`","kind":"leaf","kcal_100g":-5}`)
	a.do("POST", "/api/foods", `{"name":"`+canary+`","kind":"leaf","kcal_100g":5,"protein_100g":1,"fat_100g":1,"carbs_100g":1,"source":"manual"}`)
	a.do("POST", "/api/foods", `{"name":"`+canary+`","kind":"leaf","kcal_100g":5,"protein_100g":1,"fat_100g":1,"carbs_100g":1,"source":"manual"}`)
	a.do("POST", "/api/foods", `{"name":"`+canary)
	a.do("GET", "/api/foods/"+canary, "")
	require.Equal(t, 204, a.do("POST", "/api/client-events",
		`{"kind":"query","name":"SyntaxError","message":"Unexpected token, \"`+canary+`\" is not valid JSON","route":"/recipes/$id","frames":["index-a.js:1:2"],"bundle":"index-a.js"}`).Code)
	res := a.do("POST", "/api/problem-reports",
		`{"category":"wrong_data","note":"`+canary+` hat 9000 kcal","path":"/recipes/12","route":"/recipes/$id","viewport":"390x844","bundle":"index-a.js","errors":[{"at":"2026-12-17T10:00:00Z","method":"GET","path":"/foods/12","status":500,"message_key":"error.server","request_id":"r-1"}]}`)
	require.Equal(t, 201, res.Code, res.Body.String())

	d := a.diagnostics("")
	require.GreaterOrEqual(t, len(d.Events), 5)
	raw, err := json.Marshal(d.Events)
	require.NoError(t, err)
	assert.NotContains(t, string(raw), canary)
	require.Len(t, d.Reports, 1)
	assert.Contains(t, d.Reports[0].Note, canary)
	assert.Equal(t, "r-1", d.Reports[0].Errors[0].RequestID)
	assert.EqualValues(t, 1, d.Counts.Ingredients)

	// Reading on from the last id gives nothing new, and reading writes nothing.
	again := a.diagnostics("?since=999999&reports_since=1")
	assert.Empty(t, again.Events)
	assert.Empty(t, again.Reports)
	assert.Equal(t, d.LastEventID, again.LastEventID)
	assert.Equal(t, d.LogID, again.LogID)
}

func TestLive_RefusesBadInput(t *testing.T) {
	a := newLiveApp(t, nil)
	for path, body := range map[string]string{
		"/api/problem-reports": `{"category":"nonsense"}`,
		"/api/client-events":   `{"kind":"nonsense"}`,
	} {
		assert.Equal(t, 400, a.do("POST", path, body).Code, path)
		assert.Equal(t, 400, a.do("POST", path, `{`).Code, path)
	}
	assert.Equal(t, 400, a.do("POST", "/api/problem-reports", `{"category":"other","note":"`+strings.Repeat("x", 2001)+`"}`).Code)
	assert.Equal(t, 400, a.do("GET", "/api/diagnostics?since=x", "").Code)
}

// Streaming replies must still flush through the observing writer.
func TestLive_StreamingStillFlushes(t *testing.T) {
	a := newLiveApp(t, func(w nethttp.ResponseWriter, _ *nethttp.Request) {
		_, _ = w.Write([]byte("x"))
		assert.NoError(t, nethttp.NewResponseController(w).Flush())
	})
	res := a.do("GET", "/stream", "")
	assert.True(t, res.Flushed)
}
