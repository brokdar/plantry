package sqlite_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/adapters/sqlite"
	"github.com/jaltszeimer/plantry/backend/internal/domain/live"
	"github.com/jaltszeimer/plantry/backend/internal/testhelper"
)

func TestLiveRepo_StatsAddUpAndPruneKeepsTheNewest(t *testing.T) {
	repo := sqlite.NewLiveRepo(testhelper.NewTestDB(t))
	ctx := t.Context()
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	s := live.RequestStat{Hour: now, Build: "b", Method: "GET", Route: "/api/foods", StatusClass: 2, Requests: 2, SumMS: 30, MaxMS: 20, LE100: 2, LE300: 2, LE1000: 2, LE3000: 2}
	require.NoError(t, repo.AddRequestStats(ctx, []live.RequestStat{s}))
	s.MaxMS = 10
	require.NoError(t, repo.AddRequestStats(ctx, []live.RequestStat{s}))
	last, err := repo.LastServerEvent(ctx)
	require.NoError(t, err)
	assert.Empty(t, last)
	for i, e := range []live.Event{
		{At: now.AddDate(0, 0, -100), Source: "server", Class: "stop"},
		{At: now, Source: "log", Class: "a"},
		{At: now, Source: "server", Class: "start"},
		{At: now, Source: "log", Class: "b"},
	} {
		e.Level, e.Step = "info", "s"
		require.NoError(t, repo.InsertEvent(ctx, e), i)
	}
	last, err = repo.LastServerEvent(ctx)
	require.NoError(t, err)
	assert.Equal(t, "start", last)

	require.NoError(t, repo.Prune(ctx, now.AddDate(0, 0, -90), 2))
	p, err := repo.Read(ctx, 0, 0, now, 10)
	require.NoError(t, err)
	require.Len(t, p.Events, 2)
	assert.Equal(t, "start", p.Events[0].Class)
	assert.EqualValues(t, 4, p.LastEventID)
	require.Len(t, p.Requests, 1)
	assert.EqualValues(t, 4, p.Requests[0].Requests)
	assert.EqualValues(t, 20, p.Requests[0].MaxMS)
}
