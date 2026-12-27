package sqlite_test

import (
	"context"
	"database/sql"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/adapters/sqlite"
	"github.com/jaltszeimer/plantry/backend/internal/domain"
	"github.com/jaltszeimer/plantry/backend/internal/domain/airun"
	"github.com/jaltszeimer/plantry/backend/internal/domain/planning"
	"github.com/jaltszeimer/plantry/backend/internal/testhelper"
)

func TestAIRunRepo_RoundTrip(t *testing.T) {
	ctx := context.Background()
	db := testhelper.NewTestDB(t)
	repo := sqlite.NewAIRunRepo(db)

	started := time.Date(2026, 3, 2, 9, 30, 0, 0, time.UTC)
	ws := time.Date(2026, 3, 2, 0, 0, 0, 0, time.UTC)
	we := time.Date(2026, 3, 8, 0, 0, 0, 0, time.UTC)
	instr := "more fish"
	id, err := repo.CreateRun(ctx, airun.RunStart{
		Kind:          airun.KindGenerate,
		StartedAt:     started,
		PromptVersion: "v1",
		WindowStart:   &ws,
		WindowEnd:     &we,
		Instruction:   &instr,
	})
	require.NoError(t, err)
	assert.NotZero(t, id)

	require.NoError(t, repo.UpsertPrompt(ctx, "abc123", "system prompt"))
	require.NoError(t, repo.AddStep(ctx, airun.Step{
		RunID: id, Seq: 1, Type: airun.StepLLMCall, Name: "claude-x",
		DurationMs: 1200, InputTokens: 100, OutputTokens: 50, WebSearchRequests: 4,
	}))
	require.NoError(t, repo.AddStep(ctx, airun.Step{
		RunID: id, Seq: 2, Type: airun.StepToolCall, Name: "search_foods",
		ArgsJSON: `{"q":"fish"}`, ResultJSON: `{"error":"boom"}`, IsError: true, DurationMs: 5,
	}))

	var status string
	require.NoError(t, db.QueryRow(`SELECT status FROM ai_runs WHERE id = ?`, id).Scan(&status))
	assert.Equal(t, "running", status)

	finished := started.Add(3 * time.Second)
	require.NoError(t, repo.FinishRun(ctx, airun.RunEnd{
		ID: id, Status: airun.StatusOK, FinishedAt: finished,
		Provider: "anthropic", Model: "claude-x", PromptHash: "abc123",
		Iterations: 1, InputTokens: 100, OutputTokens: 50, CacheReadTokens: 7, CacheWriteTokens: 3, WebSearchRequests: 4,
	}))
	var runSearches, stepSearches int64
	require.NoError(t, db.QueryRow(`SELECT web_search_requests FROM ai_runs WHERE id = ?`, id).Scan(&runSearches))
	require.NoError(t, db.QueryRow(`SELECT web_search_requests FROM ai_run_steps WHERE run_id = ? AND seq = 1`, id).Scan(&stepSearches))
	assert.EqualValues(t, 4, runSearches)
	assert.EqualValues(t, 4, stepSearches)

	var (
		kind, startedAt, provider, model, promptVersion string
		finishedAt, promptHash, windowStart, windowEnd  sql.NullString
		instruction, errorKey                           sql.NullString
		iterations                                      int
		in, out, cr, cw                                 int64
	)
	require.NoError(t, db.QueryRow(`SELECT kind, started_at, finished_at, status, provider, model,
		prompt_version, prompt_hash, window_start, window_end, instruction, iterations,
		input_tokens, output_tokens, cache_read_tokens, cache_write_tokens, error_key
		FROM ai_runs WHERE id = ?`, id).Scan(&kind, &startedAt, &finishedAt, &status, &provider, &model,
		&promptVersion, &promptHash, &windowStart, &windowEnd, &instruction, &iterations,
		&in, &out, &cr, &cw, &errorKey))
	assert.Equal(t, "generate", kind)
	assert.Equal(t, "2026-03-02 09:30:00", startedAt)
	assert.Equal(t, "2026-03-02 09:30:03", finishedAt.String)
	assert.Equal(t, "ok", status)
	assert.Equal(t, "anthropic", provider)
	assert.Equal(t, "claude-x", model)
	assert.Equal(t, "v1", promptVersion)
	assert.Equal(t, "abc123", promptHash.String)
	assert.Equal(t, "2026-03-02", windowStart.String)
	assert.Equal(t, "2026-03-08", windowEnd.String)
	assert.Equal(t, "more fish", instruction.String)
	assert.Equal(t, 1, iterations)
	assert.Equal(t, []int64{100, 50, 7, 3}, []int64{in, out, cr, cw})
	assert.False(t, errorKey.Valid)

	rows, err := db.Query(`SELECT seq, type, name, args_json, result_json, is_error, duration_ms,
		input_tokens, output_tokens FROM ai_run_steps WHERE run_id = ? ORDER BY seq`, id)
	require.NoError(t, err)
	defer func() { _ = rows.Close() }()
	type stepRow struct {
		seq                int
		typ, name          string
		args, result       sql.NullString
		isErr              bool
		dur, inTok, outTok int64
	}
	var steps []stepRow
	for rows.Next() {
		var s stepRow
		require.NoError(t, rows.Scan(&s.seq, &s.typ, &s.name, &s.args, &s.result, &s.isErr, &s.dur, &s.inTok, &s.outTok))
		steps = append(steps, s)
	}
	require.NoError(t, rows.Err())
	require.Len(t, steps, 2)
	assert.Equal(t, stepRow{seq: 1, typ: "llm_call", name: "claude-x", dur: 1200, inTok: 100, outTok: 50}, steps[0])
	assert.Equal(t, "tool_call", steps[1].typ)
	assert.Equal(t, `{"q":"fish"}`, steps[1].args.String)
	assert.Equal(t, `{"error":"boom"}`, steps[1].result.String)
	assert.True(t, steps[1].isErr)
}

func TestAIRunRepo_CreateRunNullableFields(t *testing.T) {
	ctx := context.Background()
	db := testhelper.NewTestDB(t)
	repo := sqlite.NewAIRunRepo(db)

	id, err := repo.CreateRun(ctx, airun.RunStart{Kind: airun.KindChat, StartedAt: time.Now()})
	require.NoError(t, err)

	var ws, we, instr, hash sql.NullString
	require.NoError(t, db.QueryRow(`SELECT window_start, window_end, instruction, prompt_hash FROM ai_runs WHERE id = ?`, id).
		Scan(&ws, &we, &instr, &hash))
	assert.False(t, ws.Valid)
	assert.False(t, we.Valid)
	assert.False(t, instr.Valid)
	assert.False(t, hash.Valid)
}

func TestAIRunRepo_FinishRunErrorKey(t *testing.T) {
	ctx := context.Background()
	db := testhelper.NewTestDB(t)
	repo := sqlite.NewAIRunRepo(db)

	id, err := repo.CreateRun(ctx, airun.RunStart{Kind: airun.KindLookup, StartedAt: time.Now()})
	require.NoError(t, err)
	require.NoError(t, repo.FinishRun(ctx, airun.RunEnd{
		ID: id, Status: airun.StatusError, FinishedAt: time.Now(), ErrorKey: "error.ai.timeout",
	}))

	var status string
	var errKey, hash sql.NullString
	require.NoError(t, db.QueryRow(`SELECT status, error_key, prompt_hash FROM ai_runs WHERE id = ?`, id).Scan(&status, &errKey, &hash))
	assert.Equal(t, "error", status)
	assert.Equal(t, "error.ai.timeout", errKey.String)
	assert.False(t, hash.Valid, "empty prompt hash is stored as NULL")
}

func TestAIRunRepo_FinishRunUnknownPromptHashStoresNull(t *testing.T) {
	ctx := context.Background()
	db := testhelper.NewTestDB(t)
	repo := sqlite.NewAIRunRepo(db)

	id, err := repo.CreateRun(ctx, airun.RunStart{Kind: airun.KindChat, StartedAt: time.Now()})
	require.NoError(t, err)
	require.NoError(t, repo.FinishRun(ctx, airun.RunEnd{
		ID: id, Status: airun.StatusOK, FinishedAt: time.Now(), PromptHash: "never-upserted",
		Iterations: 2, InputTokens: 10, OutputTokens: 20,
	}))

	var status string
	var hash sql.NullString
	var iterations int
	var in, out int64
	require.NoError(t, db.QueryRow(`SELECT status, prompt_hash, iterations, input_tokens, output_tokens FROM ai_runs WHERE id = ?`, id).
		Scan(&status, &hash, &iterations, &in, &out))
	assert.Equal(t, "ok", status)
	assert.False(t, hash.Valid, "unknown prompt hash is stored as NULL")
	assert.Equal(t, 2, iterations)
	assert.Equal(t, []int64{10, 20}, []int64{in, out})
}

func TestAIRunRepo_FinishRunMissingReturnsNotFound(t *testing.T) {
	repo := sqlite.NewAIRunRepo(testhelper.NewTestDB(t))

	err := repo.FinishRun(context.Background(), airun.RunEnd{ID: 999, Status: airun.StatusOK, FinishedAt: time.Now()})
	assert.ErrorIs(t, err, domain.ErrNotFound)
}

func TestAIRunRepo_AddStepUnknownRunIsInvalidInput(t *testing.T) {
	repo := sqlite.NewAIRunRepo(testhelper.NewTestDB(t))

	err := repo.AddStep(context.Background(), airun.Step{RunID: 999, Seq: 1, Type: airun.StepLLMCall, Name: "m"})
	assert.ErrorIs(t, err, domain.ErrInvalidInput)
}

func TestAIRunRepo_UpsertPromptIsIdempotent(t *testing.T) {
	ctx := context.Background()
	db := testhelper.NewTestDB(t)
	repo := sqlite.NewAIRunRepo(db)

	require.NoError(t, repo.UpsertPrompt(ctx, "h1", "prompt text"))
	require.NoError(t, repo.UpsertPrompt(ctx, "h1", "prompt text"))

	var n int
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM ai_prompts WHERE hash = 'h1'`).Scan(&n))
	assert.Equal(t, 1, n)
}

func TestAIRunRepo_ResultJSONTruncation(t *testing.T) {
	const limit = 256 << 10
	const marker = "…[truncated]"

	tests := []struct {
		name   string
		result string
		want   string
	}{
		{"short unchanged", `{"ok":true}`, `{"ok":true}`},
		{"exactly limit unchanged", strings.Repeat("a", limit), strings.Repeat("a", limit)},
		{"over limit ascii", strings.Repeat("a", limit+10), strings.Repeat("a", limit) + marker},
		// "é" is 2 bytes; an odd prefix pushes a rune across the 8192 boundary,
		// so the cut must back off one byte.
		{"over limit multibyte", "x" + strings.Repeat("é", limit), "x" + strings.Repeat("é", (limit-1)/2) + marker},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			db := testhelper.NewTestDB(t)
			repo := sqlite.NewAIRunRepo(db)

			id, err := repo.CreateRun(ctx, airun.RunStart{Kind: airun.KindChat, StartedAt: time.Now()})
			require.NoError(t, err)
			require.NoError(t, repo.AddStep(ctx, airun.Step{
				RunID: id, Seq: 1, Type: airun.StepToolCall, Name: "t", ResultJSON: tt.result,
			}))

			var got string
			require.NoError(t, db.QueryRow(`SELECT result_json FROM ai_run_steps WHERE run_id = ?`, id).Scan(&got))
			assert.Equal(t, tt.want, got)
			assert.True(t, utf8.ValidString(got))
			assert.LessOrEqual(t, len(strings.TrimSuffix(got, marker)), limit)
		})
	}
}

func TestAIRunRepo_ArgsJSONTruncation(t *testing.T) {
	const limit = 256 << 10
	ctx := context.Background()
	db := testhelper.NewTestDB(t)
	repo := sqlite.NewAIRunRepo(db)

	id, err := repo.CreateRun(ctx, airun.RunStart{Kind: airun.KindChat, StartedAt: time.Now()})
	require.NoError(t, err)
	require.NoError(t, repo.AddStep(ctx, airun.Step{
		RunID: id, Seq: 1, Type: airun.StepToolCall, Name: "t", ArgsJSON: strings.Repeat("a", limit+10),
	}))

	var got string
	require.NoError(t, db.QueryRow(`SELECT args_json FROM ai_run_steps WHERE run_id = ?`, id).Scan(&got))
	assert.Equal(t, strings.Repeat("a", limit)+"…[truncated]", got)
}

func TestAIRunRepo_GenerationFieldsRoundTrip(t *testing.T) {
	ctx := context.Background()
	db := testhelper.NewTestDB(t)
	repo := sqlite.NewAIRunRepo(db)

	gen, err := repo.CreateRun(ctx, airun.RunStart{
		Kind: airun.KindGenerate, StartedAt: time.Now(), Chooser: airun.ChooserHeuristic, ScopeJSON: `{"kind":"empty_cells"}`,
	})
	require.NoError(t, err)
	require.NoError(t, repo.FinishRun(ctx, airun.RunEnd{
		ID: gen, Status: airun.StatusOK, FinishedAt: time.Now(),
		RepairAttempts: 1, ViolationsJSON: `[]`, ScoreJSON: `{"coverage":1}`, Notes: "Two cook days.",
	}))
	chat, err := repo.CreateRun(ctx, airun.RunStart{Kind: airun.KindChat, StartedAt: time.Now()})
	require.NoError(t, err)
	require.NoError(t, repo.FinishRun(ctx, airun.RunEnd{ID: chat, Status: airun.StatusOK, FinishedAt: time.Now()}))

	var chooser, scope, violations, score, notes sql.NullString
	var repairs int
	q := `SELECT chooser, scope_json, repair_attempts, violations_json, score_json, notes FROM ai_runs WHERE id = ?`
	require.NoError(t, db.QueryRow(q, gen).Scan(&chooser, &scope, &repairs, &violations, &score, &notes))
	assert.Equal(t, "heuristic", chooser.String)
	assert.Equal(t, `{"kind":"empty_cells"}`, scope.String)
	assert.Equal(t, 1, repairs)
	assert.Equal(t, sql.NullString{String: "[]", Valid: true}, violations)
	assert.Equal(t, `{"coverage":1}`, score.String)
	assert.Equal(t, "Two cook days.", notes.String)

	require.NoError(t, db.QueryRow(q, chat).Scan(&chooser, &scope, &repairs, &violations, &score, &notes))
	for _, v := range []sql.NullString{chooser, scope, violations, score, notes} {
		assert.False(t, v.Valid, "empty fields are stored as NULL")
	}
	assert.Zero(t, repairs)
}

// B6: GET /api/plan/runs/{id} reads a generation run and what it wrote.
func TestAIRunRepo_PlanRun(t *testing.T) {
	ctx := context.Background()
	db := testhelper.NewTestDB(t)
	repo := sqlite.NewAIRunRepo(db)
	start, end := time.Date(2026, 11, 7, 0, 0, 0, 0, time.UTC), time.Date(2026, 11, 13, 0, 0, 0, 0, time.UTC)
	gen, err := repo.CreateRun(ctx, airun.RunStart{
		Kind: airun.KindRegenerate, StartedAt: time.Now(), Chooser: airun.ChooserHeuristic, ScopeJSON: `{"kind":"day"}`,
		WindowStart: &start, WindowEnd: &end,
	})
	require.NoError(t, err)
	require.NoError(t, repo.FinishRun(ctx, airun.RunEnd{
		ID: gen, Status: airun.StatusPartial, FinishedAt: time.Now(), ViolationsJSON: `[{"rule":"H2"}]`, ScoreJSON: `{}`, Notes: "n",
	}))
	slot, err := db.Exec(`INSERT INTO time_slots (name_key, icon, sort_order, active) VALUES ('slot.dinner', 'moon', 2, 1)`)
	require.NoError(t, err)
	slotID, err := slot.LastInsertId()
	require.NoError(t, err)
	food, err := db.Exec(`INSERT INTO foods (name, kind, role, reference_portions) VALUES ('Chili', 'composed', 'main', 4)`)
	require.NoError(t, err)
	foodID, err := food.LastInsertId()
	require.NoError(t, err)
	for _, d := range []string{"2026-11-07", "2026-11-07", "2026-11-08"} {
		_, err := db.Exec(`INSERT INTO cook_sessions (food_id, cook_date, cook_slot_id, portions, state, ai_run_id) VALUES (?, ?, ?, 2, 'draft', ?)`, foodID, d, slotID, gen)
		require.NoError(t, err)
	}
	_, err = db.Exec(`INSERT INTO plates (date, slot_id, eaters, state, ai_run_id) VALUES ('2026-11-07', ?, 1, 'draft', ?)`, slotID, gen)
	require.NoError(t, err)

	rec, err := repo.PlanRun(ctx, gen)
	require.NoError(t, err)
	assert.Equal(t, planning.RunRecord{
		ID: gen, Kind: airun.KindRegenerate, Status: airun.StatusPartial, Chooser: airun.ChooserHeuristic, Notes: "n",
		ScopeJSON: `{"kind":"day"}`, ViolationsJSON: `[{"rule":"H2"}]`, ScoreJSON: `{}`, WindowStart: start, WindowEnd: end,
	}, rec)
	counts, err := repo.PlanRunCounts(ctx, gen)
	require.NoError(t, err)
	assert.Equal(t, planning.RunCounts{Plates: 1, Sessions: 3, CookDays: 2}, counts)

	chat, err := repo.CreateRun(ctx, airun.RunStart{Kind: airun.KindChat, StartedAt: time.Now()})
	require.NoError(t, err)
	for _, id := range []int64{chat, 9999} {
		_, err := repo.PlanRun(ctx, id)
		assert.ErrorIs(t, err, domain.ErrNotFound, "chat runs and missing ids")
	}
}

// A recipe made without heat makes no cook day in a run's counts, as on the
// board: its "needs no cooking" choice wins, else a cooking time of 0 says so,
// and a recipe without a cooking time counts as cooked.
func TestAIRunRepo_PlanRunCountsLeaveOutCooksMadeWithoutHeat(t *testing.T) {
	ctx := context.Background()
	db := testhelper.NewTestDB(t)
	repo := sqlite.NewAIRunRepo(db)
	gen, err := repo.CreateRun(ctx, airun.RunStart{Kind: airun.KindGenerate, StartedAt: time.Now(), Chooser: airun.ChooserHeuristic})
	require.NoError(t, err)
	slot, err := db.Exec(`INSERT INTO time_slots (name_key, icon, sort_order, active) VALUES ('slot.dinner', 'moon', 2, 1)`)
	require.NoError(t, err)
	slotID, err := slot.LastInsertId()
	require.NoError(t, err)
	for _, tc := range []struct {
		date        string
		cook, noHot any
	}{
		{"2026-11-07", 20, nil},  // cooked
		{"2026-11-08", 0, nil},   // made without heat: cooking time 0
		{"2026-11-09", 20, 1},    // made without heat: the user said so
		{"2026-11-10", 0, 0},     // cooked: the user said so
		{"2026-11-11", nil, nil}, // cooked: no cooking time recorded
	} {
		food, err := db.Exec(`INSERT INTO foods (name, kind, role, reference_portions, cook_minutes, no_cook) VALUES (?, 'composed', 'standalone', 1, ?, ?)`,
			"Recipe "+tc.date, tc.cook, tc.noHot)
		require.NoError(t, err)
		foodID, err := food.LastInsertId()
		require.NoError(t, err)
		_, err = db.Exec(`INSERT INTO cook_sessions (food_id, cook_date, cook_slot_id, portions, state, ai_run_id) VALUES (?, ?, ?, 1, 'draft', ?)`, foodID, tc.date, slotID, gen)
		require.NoError(t, err)
	}
	counts, err := repo.PlanRunCounts(ctx, gen)
	require.NoError(t, err)
	assert.Equal(t, planning.RunCounts{Sessions: 5, CookDays: 3}, counts)
}

func TestAIRunRepo_FailInterruptedRuns(t *testing.T) {
	ctx := context.Background()
	db := testhelper.NewTestDB(t)
	repo := sqlite.NewAIRunRepo(db)
	running, err := repo.CreateRun(ctx, airun.RunStart{Kind: airun.KindGenerate, StartedAt: time.Now()})
	require.NoError(t, err)
	done, err := repo.CreateRun(ctx, airun.RunStart{Kind: airun.KindChat, StartedAt: time.Now()})
	require.NoError(t, err)
	require.NoError(t, repo.FinishRun(ctx, airun.RunEnd{ID: done, Status: airun.StatusOK, FinishedAt: time.Now()}))

	n, err := repo.FailInterruptedRuns(ctx, time.Now())
	require.NoError(t, err)
	assert.Equal(t, int64(1), n)

	var status, key string
	var finished sql.NullString
	require.NoError(t, db.QueryRow(`SELECT status, error_key, finished_at FROM ai_runs WHERE id = ?`, running).Scan(&status, &key, &finished))
	assert.Equal(t, []string{"error", "error.server"}, []string{status, key})
	assert.True(t, finished.Valid)
	require.NoError(t, db.QueryRow(`SELECT status FROM ai_runs WHERE id = ?`, done).Scan(&status))
	assert.Equal(t, "ok", status, "finished runs stay")
}

func TestAIRunRepo_RunIdentityRoundTrip(t *testing.T) {
	ctx := context.Background()
	db := testhelper.NewTestDB(t)
	repo := sqlite.NewAIRunRepo(db)

	conv := int64(42)
	withID, err := repo.CreateRun(ctx, airun.RunStart{Kind: airun.KindChat, StartedAt: time.Now(), ConversationID: &conv, RequestID: "host/abc-000001"})
	require.NoError(t, err)
	without, err := repo.CreateRun(ctx, airun.RunStart{Kind: airun.KindLookup, StartedAt: time.Now()})
	require.NoError(t, err)

	var convID sql.NullInt64
	var reqID sql.NullString
	require.NoError(t, db.QueryRow(`SELECT conversation_id, request_id FROM ai_runs WHERE id = ?`, withID).Scan(&convID, &reqID))
	assert.Equal(t, sql.NullInt64{Int64: 42, Valid: true}, convID)
	assert.Equal(t, sql.NullString{String: "host/abc-000001", Valid: true}, reqID)

	require.NoError(t, db.QueryRow(`SELECT conversation_id, request_id FROM ai_runs WHERE id = ?`, without).Scan(&convID, &reqID))
	assert.False(t, convID.Valid)
	assert.False(t, reqID.Valid)
}

func TestAIRunRepo_StepTraceRoundTrip(t *testing.T) {
	ctx := context.Background()
	db := testhelper.NewTestDB(t)
	repo := sqlite.NewAIRunRepo(db)

	id, err := repo.CreateRun(ctx, airun.RunStart{Kind: airun.KindChat, StartedAt: time.Now()})
	require.NoError(t, err)
	// Bodies are capped by the meter, not the repo: 20 KB passes unchanged.
	big := `{"messages":["` + strings.Repeat("a", 20000) + `"]}`
	require.NoError(t, repo.AddStep(ctx, airun.Step{
		RunID: id, Seq: 1, Type: airun.StepLLMCall, Name: "m",
		RequestJSON: big, ResponseJSON: `{"content":[]}`, StopReason: "end_turn",
	}))
	require.NoError(t, repo.AddStep(ctx, airun.Step{RunID: id, Seq: 2, Type: airun.StepToolCall, Name: "t"}))

	var req, resp, stop sql.NullString
	require.NoError(t, db.QueryRow(`SELECT request_json, response_json, stop_reason FROM ai_run_steps WHERE run_id = ? AND seq = 1`, id).
		Scan(&req, &resp, &stop))
	assert.Equal(t, big, req.String)
	assert.Equal(t, `{"content":[]}`, resp.String)
	assert.Equal(t, "end_turn", stop.String)

	require.NoError(t, db.QueryRow(`SELECT request_json, response_json, stop_reason FROM ai_run_steps WHERE run_id = ? AND seq = 2`, id).
		Scan(&req, &resp, &stop))
	assert.False(t, req.Valid)
	assert.False(t, resp.Valid)
	assert.False(t, stop.Valid)
}

func TestAIRunRepo_UpsertToolSchemaIsIdempotent(t *testing.T) {
	ctx := context.Background()
	db := testhelper.NewTestDB(t)
	repo := sqlite.NewAIRunRepo(db)

	require.NoError(t, repo.UpsertToolSchema(ctx, "t1", `[{"name":"a"}]`))
	require.NoError(t, repo.UpsertToolSchema(ctx, "t1", `[{"name":"a"}]`))

	var n int
	var js string
	require.NoError(t, db.QueryRow(`SELECT count(*), max(json) FROM ai_tool_schemas WHERE hash = 't1'`).Scan(&n, &js))
	assert.Equal(t, 1, n)
	assert.Equal(t, `[{"name":"a"}]`, js)
}

func TestAIRunRepo_PruneSteps(t *testing.T) {
	ctx := context.Background()
	db := testhelper.NewTestDB(t)
	repo := sqlite.NewAIRunRepo(db)

	now := time.Date(2026, 10, 26, 12, 0, 0, 0, time.UTC)
	addRun := func(age time.Duration) int64 {
		id, err := repo.CreateRun(ctx, airun.RunStart{Kind: airun.KindChat, StartedAt: now.Add(-age)})
		require.NoError(t, err)
		for seq := 1; seq <= 2; seq++ {
			require.NoError(t, repo.AddStep(ctx, airun.Step{RunID: id, Seq: seq, Type: airun.StepLLMCall, Name: "m", RequestJSON: `{}`}))
		}
		return id
	}
	old := addRun(200 * 24 * time.Hour)
	recent := addRun(10 * 24 * time.Hour)
	require.NoError(t, repo.UpsertPrompt(ctx, "p", "prompt"))

	n, err := repo.PruneSteps(ctx, now.Add(-180*24*time.Hour))
	require.NoError(t, err)
	assert.Equal(t, int64(2), n)

	countSteps := func(runID int64) int {
		var c int
		require.NoError(t, db.QueryRow(`SELECT count(*) FROM ai_run_steps WHERE run_id = ?`, runID).Scan(&c))
		return c
	}
	assert.Zero(t, countSteps(old))
	assert.Equal(t, 2, countSteps(recent))

	var runs, prompts int
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM ai_runs`).Scan(&runs))
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM ai_prompts`).Scan(&prompts))
	assert.Equal(t, 2, runs, "runs survive the prune")
	assert.Equal(t, 1, prompts)

	n, err = repo.PruneSteps(ctx, now.Add(-180*24*time.Hour))
	require.NoError(t, err)
	assert.Zero(t, n)
}

func TestAIRunRepo_PruneStepsDeletesInBatches(t *testing.T) {
	ctx := context.Background()
	db := testhelper.NewTestDB(t)
	repo := sqlite.NewAIRunRepo(db)

	now := time.Date(2026, 10, 26, 12, 0, 0, 0, time.UTC)
	const oldSteps = 1234 // more than two batches
	old, err := repo.CreateRun(ctx, airun.RunStart{Kind: airun.KindChat, StartedAt: now.Add(-200 * 24 * time.Hour)})
	require.NoError(t, err)
	for seq := 1; seq <= oldSteps; seq++ {
		require.NoError(t, repo.AddStep(ctx, airun.Step{RunID: old, Seq: seq, Type: airun.StepToolCall, Name: "t"}))
	}
	recent, err := repo.CreateRun(ctx, airun.RunStart{Kind: airun.KindChat, StartedAt: now.Add(-10 * 24 * time.Hour)})
	require.NoError(t, err)
	require.NoError(t, repo.AddStep(ctx, airun.Step{RunID: recent, Seq: 1, Type: airun.StepToolCall, Name: "t"}))

	n, err := repo.PruneSteps(ctx, now.Add(-180*24*time.Hour))
	require.NoError(t, err)
	assert.Equal(t, int64(oldSteps), n, "total across all batches")

	var left, kept int
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM ai_run_steps WHERE run_id = ?`, old).Scan(&left))
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM ai_run_steps WHERE run_id = ?`, recent).Scan(&kept))
	assert.Zero(t, left)
	assert.Equal(t, 1, kept)
}

// 00043: the run's app version and a step's provider request id are stored
// and read back by the run detail queries.
func TestAIRunRepo_AppVersionAndProviderRequestID(t *testing.T) {
	ctx := context.Background()
	db := testhelper.NewTestDB(t)
	repo := sqlite.NewAIRunRepo(db)

	id, err := repo.CreateRun(ctx, airun.RunStart{Kind: airun.KindChat, StartedAt: time.Now(), AppVersion: "v1.0.0+abc"})
	require.NoError(t, err)
	require.NoError(t, repo.AddStep(ctx, airun.Step{
		RunID: id, Seq: 1, Type: airun.StepLLMCall, Name: "m", ProviderRequestID: "req_011X",
	}))
	require.NoError(t, repo.AddStep(ctx, airun.Step{RunID: id, Seq: 2, Type: airun.StepToolCall, Name: "t"}))

	run, err := repo.GetRun(ctx, id)
	require.NoError(t, err)
	assert.Equal(t, "v1.0.0+abc", run.AppVersion)
	steps, err := repo.ListSteps(ctx, id)
	require.NoError(t, err)
	require.Len(t, steps, 2)
	assert.Equal(t, "req_011X", steps[0].ProviderRequestID)
	assert.Empty(t, steps[1].ProviderRequestID)

	// A run without a version reads back empty (NULL).
	id2, err := repo.CreateRun(ctx, airun.RunStart{Kind: airun.KindChat, StartedAt: time.Now()})
	require.NoError(t, err)
	run2, err := repo.GetRun(ctx, id2)
	require.NoError(t, err)
	assert.Empty(t, run2.AppVersion)
}
