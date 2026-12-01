package fake

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/domain/llm"
)

func endTurnScript(usage ScriptedUsage) *Script {
	return &Script{Turns: []Turn{{
		StopReason: "end_turn",
		Message:    ScriptedMessage{Content: []ScriptedBlock{{Type: "text", Text: "ok"}}},
		Usage:      usage,
	}}}
}

func stream(t *testing.T, c *Client, req llm.Request) *llm.Response {
	t.Helper()
	out := make(chan llm.Event, 16)
	resp, err := c.Stream(context.Background(), req, out)
	require.NoError(t, err)
	return resp
}

// The existing script format already carries tool_use turns with JSON input,
// so a forced submit_plan call and its repair are scripted without changes.
func TestClient_ScriptedForcedToolCalls(t *testing.T) {
	raw := `{"turns":[
		{"stop_reason":"tool_use","message":{"content":[{"type":"tool_use","tool_use_id":"tu_1","tool_name":"submit_plan","tool_input":{"plates":[],"notes":"first"}}]}},
		{"stop_reason":"tool_use","message":{"content":[{"type":"tool_use","tool_use_id":"tu_2","tool_name":"submit_plan","tool_input":{"plates":[],"notes":"repaired"}}]}}
	]}`
	var s Script
	require.NoError(t, json.Unmarshal([]byte(raw), &s))
	c := NewFromScript(&s)

	tools := []llm.Tool{{Name: "submit_plan", Schema: json.RawMessage(`{"type":"object"}`)}}
	choice := &llm.ToolChoice{Name: "submit_plan"}
	user := llm.Message{Role: llm.RoleUser, Content: []llm.ContentBlock{{Type: llm.ContentTypeText, Text: "plan"}}}

	first := stream(t, c, llm.Request{Messages: []llm.Message{user}, Tools: tools, ToolChoice: choice, Temperature: 0.4})
	assert.Equal(t, llm.StopReasonToolUse, first.StopReason)
	require.Len(t, first.Message.Content, 1)
	assert.Equal(t, "submit_plan", first.Message.Content[0].ToolUseName)
	assert.JSONEq(t, `{"plates":[],"notes":"first"}`, string(first.Message.Content[0].ToolUseInput))

	repair := llm.Message{Role: llm.RoleUser, Content: []llm.ContentBlock{{
		Type: llm.ContentTypeToolResult, ToolResultID: "tu_1", ToolResultContent: json.RawMessage(`"violations: H1"`), ToolResultIsError: true,
	}}}
	second := stream(t, c, llm.Request{Messages: []llm.Message{user, first.Message, repair}, Tools: tools, ToolChoice: choice})
	assert.JSONEq(t, `{"plates":[],"notes":"repaired"}`, string(second.Message.Content[0].ToolUseInput))

	reqs := c.Requests()
	require.Len(t, reqs, 2)
	for _, r := range reqs {
		require.NotNil(t, r.ToolChoice)
		assert.Equal(t, "submit_plan", r.ToolChoice.Name)
	}
	assert.InDelta(t, 0.4, reqs[0].Temperature, 1e-9)
}

func textTurn(matchUser, forTool, text string) Turn {
	return Turn{
		MatchUser: matchUser, ForTool: forTool, StopReason: "end_turn",
		Message: ScriptedMessage{Content: []ScriptedBlock{{Type: "text", Text: text}}},
	}
}

func userReq(text string, tools []llm.Tool, choice *llm.ToolChoice) llm.Request {
	return llm.Request{
		Messages:   []llm.Message{{Role: llm.RoleUser, Content: []llm.ContentBlock{{Type: llm.ContentTypeText, Text: text}}}},
		Tools:      tools,
		ToolChoice: choice,
	}
}

func replyText(r *llm.Response) string { return r.Message.Content[0].Text }

// B1-AC1: match_user sequences replay in either order within one conversation.
func TestClient_MatchUserSequences(t *testing.T) {
	s := &Script{Turns: []Turn{
		textTurn("make the chili", "", "chili"),
		textTurn("different side", "", "side"),
		textTurn("", "", "default"),
	}}
	tools := []llm.Tool{{Name: "x", Schema: json.RawMessage(`{}`)}}
	prompts := map[string]string{"chili": "Please Make the chili spicier", "side": "I want a different side"}
	for _, order := range [][]string{{"chili", "side"}, {"side", "chili"}} {
		c := NewFromScript(s)
		for _, want := range order {
			assert.Equal(t, want, replyText(stream(t, c, userReq(prompts[want], tools, nil))))
		}
		assert.Equal(t, "default", replyText(stream(t, c, userReq("hello", tools, nil))))
	}
}

// B1-AC2: a forced-tool request gets the for_tool turn and leaves the chat cursor alone.
func TestClient_ForToolKeepsChatCursor(t *testing.T) {
	toolTurn := Turn{StopReason: "tool_use", Message: ScriptedMessage{Content: []ScriptedBlock{
		{Type: "tool_use", ToolUseID: "tu_1", ToolName: "get_plan", ToolInput: json.RawMessage(`{}`)},
	}}}
	s := &Script{Turns: []Turn{toolTurn, textTurn("", "", "chat done"), textTurn("", "submit_plan", "forced")}}
	c := NewFromScript(s)
	tools := []llm.Tool{{Name: "get_plan", Schema: json.RawMessage(`{}`)}}

	user := userReq("go", tools, nil)
	first := stream(t, c, user)
	assert.Equal(t, llm.StopReasonToolUse, first.StopReason)

	forced := stream(t, c, userReq("plan", tools, &llm.ToolChoice{Name: "submit_plan"}))
	assert.Equal(t, "forced", replyText(forced))

	result := llm.Message{Role: llm.RoleUser, Content: []llm.ContentBlock{{
		Type: llm.ContentTypeToolResult, ToolResultID: "tu_1", ToolResultContent: json.RawMessage(`"ok"`),
	}}}
	second := stream(t, c, llm.Request{Messages: append(user.Messages, first.Message, result), Tools: tools})
	assert.Equal(t, "chat done", replyText(second))
}

func TestClient_RecordsRequests(t *testing.T) {
	t.Parallel()

	c := NewFromScript(endTurnScript(ScriptedUsage{}))

	stream(t, c, llm.Request{Model: "m1", System: "sys one"})
	_, err := c.Complete(context.Background(), llm.Request{Model: "m2", System: "sys two"})
	require.NoError(t, err)

	reqs := c.Requests()
	require.Len(t, reqs, 2)
	assert.Equal(t, "m1", reqs[0].Model)
	assert.Equal(t, "sys one", reqs[0].System)
	assert.Equal(t, "m2", reqs[1].Model)
	assert.Equal(t, "sys two", reqs[1].System)

	// The returned slice is a copy: mutating it must not affect the client.
	reqs[0].Model = "mutated"
	assert.Equal(t, "m1", c.Requests()[0].Model)
}

func TestClient_RecordsConcurrentRequests(t *testing.T) {
	t.Parallel()

	c := NewFromScript(endTurnScript(ScriptedUsage{}))

	const n = 20
	var wg sync.WaitGroup
	for range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := c.Complete(context.Background(), llm.Request{Model: "m"})
			assert.NoError(t, err)
			_ = c.Requests()
		}()
	}
	wg.Wait()

	assert.Len(t, c.Requests(), n)
}

func TestClient_UsageIncludesCacheTokens(t *testing.T) {
	t.Parallel()

	var s Script
	require.NoError(t, json.Unmarshal([]byte(`{"turns":[{
		"stop_reason":"end_turn",
		"message":{"content":[{"type":"text","text":"ok"}]},
		"usage":{"input_tokens":10,"output_tokens":20,"cache_read_tokens":30,"cache_write_tokens":40}
	}]}`), &s))
	c := NewFromScript(&s)

	resp := stream(t, c, llm.Request{})

	assert.Equal(t, llm.Usage{
		InputTokens: 10, OutputTokens: 20, CacheReadTokens: 30, CacheWriteTokens: 40,
	}, resp.Usage)
}

func TestClient_AbandonedSessionDoesNotLeakIntoNewSession(t *testing.T) {
	c := NewFromScript(&Script{Turns: []Turn{
		{StopReason: "tool_use", Message: ScriptedMessage{Content: []ScriptedBlock{{Type: "tool_use", ToolUseID: "t1", ToolName: "x"}}}},
		{StopReason: "end_turn", Message: ScriptedMessage{Content: []ScriptedBlock{{Type: "text", Text: "done"}}}},
	}})
	tools := []llm.Tool{{Name: "x"}}
	user := llm.Message{Role: llm.RoleUser, Content: []llm.ContentBlock{{Type: llm.ContentTypeText, Text: "hi"}}}

	// Session 1 takes the tool_use turn and is abandoned before the tool result.
	assert.Equal(t, llm.StopReasonToolUse, stream(t, c, llm.Request{Tools: tools, Messages: []llm.Message{user}}).StopReason)

	// Session 2 starts with a fresh user message and must get turn 0 again.
	resp := stream(t, c, llm.Request{Tools: tools, Messages: []llm.Message{user}})
	assert.Equal(t, llm.StopReasonToolUse, resp.StopReason)

	// Its tool-result round trip advances to the end turn.
	result := llm.Message{Role: llm.RoleUser, Content: []llm.ContentBlock{{Type: llm.ContentTypeToolResult, ToolResultID: "t1"}}}
	resp = stream(t, c, llm.Request{Tools: tools, Messages: []llm.Message{user, resp.Message, result}})
	assert.Equal(t, llm.StopReasonEndTurn, resp.StopReason)
}

// B2-AC1: a scripted search turn surfaces results, the billed count and the
// pause_turn stop reason through Stream; the capability comes from the script.
func TestClient_SearchAndPauseTurn(t *testing.T) {
	t.Parallel()

	var s Script
	require.NoError(t, json.Unmarshal([]byte(`{
		"capabilities":{"web_search":true},
		"turns":[
		{"stop_reason":"pause_turn","web_search_requests":2,
		 "search_results":[{"url":"https://a.test/x","title":"A"}],
		 "message":{"content":[{"type":"text","text":"searching"}]},
		 "usage":{"input_tokens":5,"output_tokens":6}},
		{"stop_reason":"end_turn","message":{"content":[{"type":"text","text":"done"}]}}
	]}`), &s))
	c := NewFromScript(&s)

	ok, err := c.WebSearch(context.Background(), "any")
	require.NoError(t, err)
	assert.True(t, ok)

	paused := stream(t, c, llm.Request{})
	assert.Equal(t, llm.StopReasonPauseTurn, paused.StopReason)
	assert.Equal(t, 2, paused.Usage.WebSearchRequests)
	assert.Equal(t, []llm.SearchResult{{URL: "https://a.test/x", Title: "A"}}, paused.SearchResults)

	// The paused turn does not reset the sequence: the continuation is next.
	last := stream(t, c, llm.Request{})
	assert.Equal(t, llm.StopReasonEndTurn, last.StopReason)
	assert.Zero(t, last.Usage.WebSearchRequests)
	assert.Empty(t, last.SearchResults)
}

func TestClient_WebSearchCapabilityDefaultsOff(t *testing.T) {
	t.Parallel()
	ok, err := NewFromScript(endTurnScript(ScriptedUsage{})).WebSearch(context.Background(), "m")
	require.NoError(t, err)
	assert.False(t, ok)
}

// A scripted server block (web search call or result) reaches the caller as
// an opaque llm server block with its raw JSON, so a pause_turn
// continuation can replay it (D2).
func TestClient_ServerBlocks(t *testing.T) {
	t.Parallel()
	var s Script
	require.NoError(t, json.Unmarshal([]byte(`{"turns":[{"stop_reason":"pause_turn","message":{"content":[
		{"type":"server","raw":{"type":"server_tool_use","id":"srv_1","name":"web_search","input":{"query":"fesenjan"}}},
		{"type":"text","text":"x"}]}}]}`), &s))

	resp := stream(t, NewFromScript(&s), llm.Request{})
	require.Len(t, resp.Message.Content, 2)
	b := resp.Message.Content[0]
	assert.Equal(t, llm.ContentTypeServer, b.Type)
	assert.JSONEq(t, `{"type":"server_tool_use","id":"srv_1","name":"web_search","input":{"query":"fesenjan"}}`, string(b.Raw))
}

func TestClient_RecordsAllowedDomains(t *testing.T) {
	t.Parallel()

	c := NewFromScript(endTurnScript(ScriptedUsage{}))
	stream(t, c, llm.Request{WebSearch: &llm.WebSearch{MaxUses: 2, AllowedDomains: []string{"chefkoch.de"}}})

	reqs := c.Requests()
	require.Len(t, reqs, 1)
	assert.Equal(t, []string{"chefkoch.de"}, reqs[0].WebSearch.AllowedDomains)
}

func holdScript(path string) *Script {
	return &Script{Turns: []Turn{{
		Events:     []ScriptedEvent{{HoldUntilFile: path, Type: "message_start", Payload: json.RawMessage(`{"model":"m"}`)}},
		StopReason: "end_turn",
		Message:    ScriptedMessage{Content: []ScriptedBlock{{Type: "text", Text: "ok"}}},
	}}}
}

func TestClient_HoldUntilFileReleases(t *testing.T) {
	gate := filepath.Join(t.TempDir(), "release")
	c := NewFromScript(holdScript(gate))
	done := make(chan error, 1)
	go func() {
		_, err := c.Complete(context.Background(), llm.Request{})
		done <- err
	}()
	select {
	case <-done:
		t.Fatal("turn finished while held")
	case <-time.After(150 * time.Millisecond):
	}
	require.NoError(t, os.WriteFile(gate, nil, 0o600))
	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(5 * time.Second):
		t.Fatal("turn not released")
	}
}

func TestClient_HoldEndsOnCancelAndCap(t *testing.T) {
	gate := filepath.Join(t.TempDir(), "never")
	c := NewFromScript(holdScript(gate))
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(50*time.Millisecond, cancel)
	_, err := c.Complete(ctx, llm.Request{})
	require.ErrorIs(t, err, context.Canceled)

	old := maxHold
	maxHold = 100 * time.Millisecond
	t.Cleanup(func() { maxHold = old })
	_, err = NewFromScript(holdScript(gate)).Complete(context.Background(), llm.Request{})
	require.ErrorContains(t, err, "not released")
}
