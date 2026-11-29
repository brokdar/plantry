package agent_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/adapters/fake"
	"github.com/jaltszeimer/plantry/backend/internal/adapters/sqlite"
	"github.com/jaltszeimer/plantry/backend/internal/domain/llm"
)

// A turn tells the client its run id once the run exists, sends every tool
// call's fact on tool_exec_end, keeps it in ai_step_facts and lists it with
// the conversation; the fact never reaches the tool result the model reads.
func TestChat_StepFactsStreamedStoredAndListed(t *testing.T) {
	t.Parallel()
	svc, db := newChatService(t, &fake.Script{Turns: []fake.Turn{
		toolUseTurn(fake.ScriptedUsage{}, "find_foods", "no_such_tool"),
		endTurn(fake.ScriptedUsage{}),
	}})

	evts, err := chat(context.Background(), svc, "plan my dinners", nil)
	require.NoError(t, err)

	var runID int64
	require.NoError(t, db.QueryRow(`SELECT id FROM ai_runs`).Scan(&runID))
	var ready []llm.ConversationReadyPayload
	var started []llm.RunStartedPayload
	steps := map[string]*llm.StepFact{}
	for _, e := range evts {
		switch p := e.Payload.(type) {
		case llm.ConversationReadyPayload:
			ready = append(ready, p)
		case llm.RunStartedPayload:
			started = append(started, p)
		case llm.ToolExecEndPayload:
			steps[p.ID] = p.Step
		case llm.ToolResultPayload:
			assert.NotContains(t, string(p.Output), "text_key", "facts are not model input")
		}
	}
	require.Len(t, ready, 1, "conversation_ready is sent once")
	require.Len(t, started, 1)
	assert.Equal(t, runID, started[0].RunID)

	find := steps["tu_find_foods"]
	require.NotNil(t, find)
	assert.Equal(t, llm.StepFact{
		RunID: runID, Seq: 3, ToolUseID: "tu_find_foods", Tool: "find_foods", Kind: llm.StepRead,
		TextKey: "find_foods", Params: map[string]any{"count": 0}, Status: llm.StepOK, DurationMs: find.DurationMs,
	}, *find)
	bad := steps["tu_no_such_tool"]
	require.NotNil(t, bad)
	assert.Equal(t, llm.StepOther, bad.Kind)
	assert.Equal(t, "other", bad.TextKey)
	assert.Equal(t, llm.StepError, bad.Status)
	assert.Equal(t, "error.ai.tool_not_found", bad.MessageKey)

	listed, err := svc.ConversationSteps(context.Background(), ready[0].ConversationID)
	require.NoError(t, err)
	require.Len(t, listed, 2)
	assert.Equal(t, "tu_find_foods", listed[0].ToolUseID)
	assert.Equal(t, "tu_no_such_tool", listed[1].ToolUseID)
	assert.Equal(t, 4, listed[1].Seq)
	assert.Equal(t, "error.ai.tool_not_found", listed[1].MessageKey)
	assert.Equal(t, map[string]any{"count": float64(0)}, listed[0].Params)

	// One corrupt row is skipped, not a failure of the whole read.
	_, err = db.Exec(`UPDATE ai_step_facts SET params_json = 'not json' WHERE tool_use_id = 'tu_find_foods'`)
	require.NoError(t, err)
	listed, err = sqlite.NewAIChangeRepo(db).ConversationSteps(context.Background(), ready[0].ConversationID)
	require.NoError(t, err)
	require.Len(t, listed, 1)
	assert.Equal(t, "tu_no_such_tool", listed[0].ToolUseID)

	// The step rows are removed with their run.
	_, err = db.Exec(`DELETE FROM ai_runs WHERE id = ?`, runID)
	require.NoError(t, err)
	listed, err = sqlite.NewAIChangeRepo(db).ConversationSteps(context.Background(), ready[0].ConversationID)
	require.NoError(t, err)
	assert.Empty(t, listed)
}
