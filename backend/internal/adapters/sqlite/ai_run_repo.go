package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jaltszeimer/plantry/backend/internal/adapters/sqlite/sqlcgen"
	"github.com/jaltszeimer/plantry/backend/internal/domain"
	"github.com/jaltszeimer/plantry/backend/internal/domain/airun"
	"github.com/jaltszeimer/plantry/backend/internal/domain/planning"
	"github.com/jaltszeimer/plantry/backend/internal/domain/planview"
	"github.com/jaltszeimer/plantry/backend/internal/domain/window"
)

// maxStepResultBytes caps the stored size of a step's args_json and result_json
// (256 KiB, the same cap as an llm_call's bodies).
const maxStepResultBytes = 256 << 10

const truncatedMarker = "…[truncated]"

// AIRunRepo implements airun.Store backed by SQLite.
type AIRunRepo struct {
	conn
}

// NewAIRunRepo creates a SQLite-backed AI run store.
func NewAIRunRepo(db *sql.DB) *AIRunRepo {
	return &AIRunRepo{conn: newConn(db)}
}

var (
	_ airun.Store      = (*AIRunRepo)(nil)
	_ planning.Runs    = (*AIRunRepo)(nil)
	_ planview.Notes   = (*AIRunRepo)(nil)
	_ airun.SpendStore = (*AIRunRepo)(nil)
)

// FailInterruptedRuns ends every run still 'running' as error/error.server
// and returns how many it ended. Call it at startup, before any run starts:
// such a row was cut off by a stop or a crash.
func (r *AIRunRepo) FailInterruptedRuns(ctx context.Context, at time.Time) (int64, error) {
	return r.queriesFor(ctx).FailInterruptedAIRuns(ctx, sql.NullString{String: formatTime(at), Valid: true})
}

// PlanRun returns a generate or regenerate run; another kind or a missing
// id is domain.ErrNotFound.
func (r *AIRunRepo) PlanRun(ctx context.Context, id int64) (planning.RunRecord, error) {
	row, err := r.queriesFor(ctx).GetPlanRun(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return planning.RunRecord{}, fmt.Errorf("%w: plan run %d", domain.ErrNotFound, id)
	}
	if err != nil {
		return planning.RunRecord{}, err
	}
	rec := planning.RunRecord{
		ID: row.ID, Kind: airun.Kind(row.Kind), Status: airun.Status(row.Status), Chooser: airun.Chooser(row.Chooser.String),
		Notes: row.Notes.String, ErrorKey: row.ErrorKey.String, ScopeJSON: row.ScopeJson.String, ViolationsJSON: row.ViolationsJson.String, ScoreJSON: row.ScoreJson.String,
	}
	if rec.WindowStart, err = time.Parse(time.DateOnly, row.WindowStart.String); err != nil {
		return planning.RunRecord{}, fmt.Errorf("plan run %d window_start: %w", id, err)
	}
	if rec.WindowEnd, err = time.Parse(time.DateOnly, row.WindowEnd.String); err != nil {
		return planning.RunRecord{}, fmt.Errorf("plan run %d window_end: %w", id, err)
	}
	return rec, nil
}

// WeekNote returns the note of the latest run that planned the window and
// still has meals on it; nil without one or when it noted nothing.
func (r *AIRunRepo) WeekNote(ctx context.Context, w window.Window) (*planning.WeekNote, error) {
	from, to := w.Start.Format(time.DateOnly), w.End.Format(time.DateOnly)
	row, err := r.queriesFor(ctx).GetWeekNoteRun(ctx, sqlcgen.GetWeekNoteRunParams{
		FromDate: from, ToDate: to, WindowStart: sql.NullString{String: from, Valid: true},
	})
	if errors.Is(err, sql.ErrNoRows) || (err == nil && row.Notes.String == "") {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read week note: %w", err)
	}
	at, err := time.Parse(timeLayout, row.FinishedAt.String)
	if err != nil {
		return nil, fmt.Errorf("ai run %d finished_at: %w", row.ID, err)
	}
	return &planning.WeekNote{RunID: row.ID, PlannedAt: at, WishLines: int(row.WishLines), Lines: strings.Split(row.Notes.String, "\n")}, nil
}

// PlanRunCounts counts the plates and sessions a run wrote that still exist
// and their distinct cook dates.
func (r *AIRunRepo) PlanRunCounts(ctx context.Context, id int64) (planning.RunCounts, error) {
	row, err := r.queriesFor(ctx).CountPlanRunRows(ctx, sql.NullInt64{Int64: id, Valid: true})
	if err != nil {
		return planning.RunCounts{}, err
	}
	return planning.RunCounts{Plates: int(row.Plates), Sessions: int(row.Sessions), CookDays: int(row.CookDays)}, nil
}

func (r *AIRunRepo) CreateRun(ctx context.Context, start airun.RunStart) (int64, error) {
	if !start.Kind.Valid() {
		return 0, fmt.Errorf("%w: ai run kind %q", domain.ErrInvalidInput, start.Kind)
	}
	id, err := r.queriesFor(ctx).CreateAIRun(ctx, sqlcgen.CreateAIRunParams{
		Kind:           string(start.Kind),
		StartedAt:      formatTime(start.StartedAt),
		PromptVersion:  start.PromptVersion,
		WindowStart:    toNullDate(start.WindowStart),
		WindowEnd:      toNullDate(start.WindowEnd),
		Instruction:    toNullString(start.Instruction),
		ConversationID: toNullInt64(start.ConversationID),
		RequestID:      toNullStringEmpty(start.RequestID),
		Chooser:        toNullStringEmpty(string(start.Chooser)),
		ScopeJson:      toNullStringEmpty(start.ScopeJSON),
		AppVersion:     toNullStringEmpty(start.AppVersion),
	})
	if err != nil {
		return 0, fmt.Errorf("create ai run: %w", err)
	}
	return id, nil
}

func (r *AIRunRepo) FinishRun(ctx context.Context, end airun.RunEnd) error {
	res, err := r.queriesFor(ctx).FinishAIRun(ctx, sqlcgen.FinishAIRunParams{
		Status:            string(end.Status),
		FinishedAt:        sql.NullString{String: formatTime(end.FinishedAt), Valid: true},
		Provider:          end.Provider,
		Model:             end.Model,
		Hash:              end.PromptHash,
		Iterations:        int64(end.Iterations),
		InputTokens:       end.InputTokens,
		OutputTokens:      end.OutputTokens,
		CacheReadTokens:   end.CacheReadTokens,
		CacheWriteTokens:  end.CacheWriteTokens,
		WebSearchRequests: end.WebSearchRequests,
		ReasoningTokens:   end.ReasoningTokens,
		DurationMs:        sql.NullInt64{Int64: end.DurationMs, Valid: true},
		ErrorKey:          toNullStringEmpty(end.ErrorKey),
		RepairAttempts:    int64(end.RepairAttempts),
		ViolationsJson:    toNullStringEmpty(end.ViolationsJSON),
		ScoreJson:         toNullStringEmpty(end.ScoreJSON),
		Notes:             toNullStringEmpty(end.Notes),
		ContainerID:       toNullStringEmpty(end.ContainerID),
		CostUsd:           toNullFloat(end.CostUSD),
		ScopeJson:         toNullStringEmpty(end.ScopeJSON),
		ID:                end.ID,
	})
	if err != nil {
		return fmt.Errorf("finish ai run %d: %w", end.ID, err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("finish ai run %d: %w", end.ID, err)
	}
	if n == 0 {
		return fmt.Errorf("%w: ai run %d", domain.ErrNotFound, end.ID)
	}
	return nil
}

func (r *AIRunRepo) AddStep(ctx context.Context, step airun.Step) error {
	var isErr int64
	if step.IsError {
		isErr = 1
	}
	err := r.queriesFor(ctx).CreateAIRunStep(ctx, sqlcgen.CreateAIRunStepParams{
		RunID:             step.RunID,
		Seq:               int64(step.Seq),
		Type:              string(step.Type),
		Name:              step.Name,
		ArgsJson:          toNullStringEmpty(truncateUTF8(step.ArgsJSON, maxStepResultBytes)),
		ResultJson:        toNullStringEmpty(truncateUTF8(step.ResultJSON, maxStepResultBytes)),
		IsError:           isErr,
		DurationMs:        step.DurationMs,
		InputTokens:       step.InputTokens,
		OutputTokens:      step.OutputTokens,
		RequestJson:       toNullStringEmpty(step.RequestJSON),
		ResponseJson:      toNullStringEmpty(step.ResponseJSON),
		StopReason:        toNullStringEmpty(step.StopReason),
		WebSearchRequests: step.WebSearchRequests,
		StartedAt:         startedAtNull(step.StartedAt),
		TtftMs:            toNullInt64(step.TTFTMs),
		CacheReadTokens:   step.CacheReadTokens,
		CacheWriteTokens:  step.CacheWriteTokens,
		ReasoningTokens:   step.ReasoningTokens,
		ThinkingChars:     step.ThinkingChars,
		ServedModel:       toNullStringEmpty(step.ServedModel),
		ProviderRequestID: toNullStringEmpty(step.ProviderRequestID),
		Caller:            toNullStringEmpty(step.Caller),
		CallerToolID:      toNullStringEmpty(step.CallerToolID),
	})
	if err != nil {
		if isForeignKeyViolation(err) {
			return fmt.Errorf("add ai run step: %w: ai run %d", domain.ErrInvalidInput, step.RunID)
		}
		return fmt.Errorf("add ai run step %d/%d: %w", step.RunID, step.Seq, err)
	}
	return nil
}

func (r *AIRunRepo) UpsertPrompt(ctx context.Context, hash, text string) error {
	if err := r.queriesFor(ctx).UpsertAIPrompt(ctx, sqlcgen.UpsertAIPromptParams{Hash: hash, Text: text}); err != nil {
		return fmt.Errorf("upsert ai prompt: %w", err)
	}
	return nil
}

func (r *AIRunRepo) UpsertToolSchema(ctx context.Context, hash, json string) error {
	if err := r.queriesFor(ctx).UpsertAIToolSchema(ctx, sqlcgen.UpsertAIToolSchemaParams{Hash: hash, Json: json}); err != nil {
		return fmt.Errorf("upsert ai tool schema: %w", err)
	}
	return nil
}

// PruneSteps deletes the steps of runs started before the cutoff in batches
// and returns how many were deleted in total.
// UpdateStepResult implements airun.Store.
func (r *AIRunRepo) UpdateStepResult(ctx context.Context, runID int64, seq int, result string, isErr bool, durationMs int64) error {
	var e int64
	if isErr {
		e = 1
	}
	return r.queriesFor(ctx).UpdateAIRunStepResult(ctx, sqlcgen.UpdateAIRunStepResultParams{
		ResultJson: toNullStringEmpty(truncateUTF8(result, maxStepResultBytes)),
		IsError:    e, DurationMs: durationMs, RunID: runID, Seq: int64(seq),
	})
}

func (r *AIRunRepo) PruneSteps(ctx context.Context, before time.Time) (int64, error) {
	var total int64
	for {
		res, err := r.queriesFor(ctx).PruneAIRunSteps(ctx, formatTime(before))
		if err != nil {
			return total, fmt.Errorf("prune ai run steps: %w", err)
		}
		n, err := res.RowsAffected()
		if err != nil {
			return total, fmt.Errorf("prune ai run steps: %w", err)
		}
		if n == 0 {
			return total, nil
		}
		total += n
	}
}

// stepTimeLayout is a step's started_at: UTC with millisecond precision.
const stepTimeLayout = "2006-01-02 15:04:05.000"

func startedAtNull(t time.Time) sql.NullString {
	if t.IsZero() {
		return sql.NullString{}
	}
	return sql.NullString{String: t.UTC().Format(stepTimeLayout), Valid: true}
}

func formatTime(t time.Time) string {
	return t.UTC().Format(timeLayout)
}

func toNullDate(t *time.Time) sql.NullString {
	if t == nil {
		return sql.NullString{}
	}
	return sql.NullString{String: t.Format(dateLayout), Valid: true}
}

func toNullStringEmpty(s string) sql.NullString {
	return sql.NullString{String: s, Valid: s != ""}
}

// truncateUTF8 cuts s to at most limit bytes on a rune boundary and appends
// truncatedMarker. Strings within the limit are returned unchanged.
func truncateUTF8(s string, limit int) string {
	if len(s) <= limit {
		return s
	}
	cut := limit
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut] + truncatedMarker
}
