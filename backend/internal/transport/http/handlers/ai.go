package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/jaltszeimer/plantry/backend/internal/domain"
	"github.com/jaltszeimer/plantry/backend/internal/domain/agent"
	"github.com/jaltszeimer/plantry/backend/internal/domain/llm"
	"github.com/jaltszeimer/plantry/backend/internal/transport/http/sse"
)

// AIHandler exposes /api/ai/* endpoints. Enabled state is derived per-request
// from the llm.Resolver, so endpoints reflect the current effective
// configuration (database override or env-var) rather than a snapshot taken
// at startup.
type AIHandler struct {
	svc       *agent.Service
	changes   *agent.Changes
	resolver  llm.Resolver
	heartbeat time.Duration
}

// NewAIHandler constructs an AIHandler. The resolver must be non-nil; it
// determines at request time whether a provider is configured. changes lists
// and undoes the agent's changes (D13).
func NewAIHandler(svc *agent.Service, changes *agent.Changes, resolver llm.Resolver) *AIHandler {
	return &AIHandler{svc: svc, changes: changes, resolver: resolver, heartbeat: 15 * time.Second}
}

// Enabled reports whether the AI backend currently has a provider configured.
// Called by route guards — an unconfigured deployment returns 503.
func (h *AIHandler) Enabled(ctx context.Context) bool {
	if h == nil || h.resolver == nil {
		return false
	}
	_, _, err := h.resolver.Current(ctx)
	return err == nil
}

// DebugSystemPrompt handles GET /api/ai/debug/system-prompt.
// Dev-only — the route must be gated by the router (guarded by DevMode). It
// returns the composed system prompt the agent would use for a chat turn,
// so e2e tests can assert that learned preferences are being injected.
func (h *AIHandler) DebugSystemPrompt(w http.ResponseWriter, r *http.Request) {
	if !h.Enabled(r.Context()) {
		writeError(w, http.StatusServiceUnavailable, "error.ai.provider_missing")
		return
	}
	q := r.URL.Query()
	dates, key := parseChatDates(q.Get("today"), q.Get("start"))
	if key != "" {
		writeError(w, http.StatusBadRequest, key)
		return
	}
	var fb *chatFocusBody
	if fd := q.Get("focus_date"); fd != "" {
		fb = &chatFocusBody{Date: fd}
		if fs := q.Get("focus_slot"); fs != "" {
			n, err := strconv.ParseInt(fs, 10, 64)
			if err != nil {
				writeError(w, http.StatusBadRequest, "error.invalid_body")
				return
			}
			fb.SlotID = n
		}
	}
	focus, key := parseFocus(fb)
	if key != "" {
		writeError(w, http.StatusBadRequest, key)
		return
	}
	prompt, err := h.svc.DebugSystemPrompt(r.Context(), agent.ChatRequest{
		Today: dates.today, Start: dates.start, Focus: focus,
	})
	if err != nil {
		status, key := toHTTPFor(w, err, "ai")
		writeError(w, status, key)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"system_prompt": prompt})
}

type chatRequestBody struct {
	ConversationID *int64 `json:"conversation_id,omitempty"`
	Message        string `json:"message"`
	Today          string `json:"today"` // YYYY-MM-DD the user's date, required (D25)
	Start          string `json:"start"` // YYYY-MM-DD window start (a shopping day), required
	// Focus is the meal (date and slot_id) or day (date only) the user
	// opened the assistant from (plan redesign D18); optional.
	Focus *chatFocusBody `json:"focus,omitempty"`
}

type chatFocusBody struct {
	Date   string `json:"date"`
	SlotID int64  `json:"slot_id,omitempty"`
}

// parseFocus parses an optional focus; on failure it returns the i18n key.
func parseFocus(f *chatFocusBody) (*agent.Focus, string) {
	if f == nil {
		return nil, ""
	}
	d, err := time.Parse(time.DateOnly, f.Date)
	if err != nil || f.SlotID < 0 {
		return nil, "error.ai.invalid_date"
	}
	return &agent.Focus{Date: d, SlotID: f.SlotID}, ""
}

type chatDates struct{ today, start time.Time }

// parseChatDates parses the chat's dates. today and start are both required.
// On failure it returns the i18n key. Whether start is a shopping day is the
// service's check.
func parseChatDates(todayStr, startStr string) (chatDates, string) {
	var d chatDates
	if startStr == "" || todayStr == "" {
		return d, "error.invalid_body"
	}
	var err error
	if d.start, err = time.Parse(time.DateOnly, startStr); err != nil {
		return d, "error.ai.invalid_date"
	}
	if d.today, err = time.Parse(time.DateOnly, todayStr); err != nil {
		return d, "error.ai.invalid_date"
	}
	return d, ""
}

// Chat handles POST /api/ai/chat (SSE).
func (h *AIHandler) Chat(w http.ResponseWriter, r *http.Request) {
	if !h.Enabled(r.Context()) {
		writeError(w, http.StatusServiceUnavailable, "error.ai.provider_missing")
		return
	}

	var body chatRequestBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "error.invalid_body")
		return
	}
	if body.Message == "" {
		writeError(w, http.StatusBadRequest, "error.invalid_body")
		return
	}
	dates, key := parseChatDates(body.Today, body.Start)
	if key != "" {
		writeError(w, http.StatusBadRequest, key)
		return
	}
	focus, key := parseFocus(body.Focus)
	if key != "" {
		writeError(w, http.StatusBadRequest, key)
		return
	}
	// Reject a start that is no shopping day before the stream opens.
	if err := h.svc.CheckStart(r.Context(), dates.start, focus); err != nil {
		status, key := toHTTPFor(w, err, "ai")
		writeError(w, status, key)
		return
	}

	writer := sse.New(w)
	ctx := r.Context()

	events := make(chan llm.Event, 32)
	chatErr := make(chan error, 1)
	go func() {
		defer close(events)
		chatErr <- h.svc.Chat(ctx, agent.ChatRequest{
			ConversationID: body.ConversationID,
			UserText:       body.Message,
			Today:          dates.today,
			Start:          dates.start,
			Focus:          focus,
		}, events)
	}()

	heartbeat := time.NewTicker(h.heartbeat)
	defer heartbeat.Stop()

	logger := slog.Default()

	// Drain events first. The service goroutine closes `events` when Chat
	// returns, so the channel-close is the authoritative completion signal;
	// chatErr just carries the return value.
	for {
		select {
		case <-ctx.Done():
			return
		case <-heartbeat.C:
			if err := writer.Comment("ping"); err != nil {
				logger.Debug("ai.chat.sse.heartbeat_failed", "error", err)
				return
			}
		case evt, ok := <-events:
			if !ok {
				// Loop finished — read the return value and maybe emit error.
				err := <-chatErr
				if err != nil && !errors.Is(err, context.Canceled) && !errors.Is(err, agent.ErrIterationsExceeded) && !agent.ErrorEmitted(err) {
					// Iterations exceeded already emits its own error event from Run.
					// Other errors may not have — surface them here. The client
					// gets a general message, so the cause goes to the log.
					logger.ErrorContext(ctx, "ai.chat.failed", "error", err)
					_ = writer.Send(string(llm.EventError), llm.StreamErrorPayload{
						MessageKey: "error.ai.stream_interrupted",
						Message:    agent.PlainMessage("error.ai.stream_interrupted"),
					})
				}
				return
			}
			if err := writer.Send(string(evt.Type), evt.Payload); err != nil {
				logger.Warn("ai.chat.sse.send_failed", "error", err)
				return
			}
		}
	}
}

// ---------------------------------------------------------------------------
// Conversation CRUD
// ---------------------------------------------------------------------------

type conversationResponse struct {
	ID        int64             `json:"id"`
	Title     *string           `json:"title,omitempty"`
	Messages  []messageResponse `json:"messages,omitempty"`
	CreatedAt string            `json:"created_at"`
	UpdatedAt string            `json:"updated_at"`
}

// conversationDetailResponse is a conversation with its messages and its
// changes (D13), each with undone_at.
type conversationDetailResponse struct {
	conversationResponse
	Changes []changeResponse `json:"changes"`
	// Steps are the facts of the conversation's tool calls, by run then seq.
	Steps []llm.StepFact `json:"steps"`
}

type changeResponse struct {
	llm.ChangePayload
	UndoneAt *string `json:"undone_at"`
}

type messageResponse struct {
	ID        int64           `json:"id"`
	Role      string          `json:"role"`
	Content   json.RawMessage `json:"content"`
	CreatedAt string          `json:"created_at"`
}

type conversationListResponse struct {
	Items []conversationResponse `json:"items"`
	Total int64                  `json:"total"`
}

func toConversationSummary(c *agent.Conversation) conversationResponse {
	return conversationResponse{
		ID: c.ID, Title: c.Title,
		CreatedAt: c.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt: c.UpdatedAt.UTC().Format(time.RFC3339),
	}
}

func toConversationDetail(c *agent.Conversation, changes []agent.Change, steps []llm.StepFact) conversationDetailResponse {
	out := conversationDetailResponse{conversationResponse: toConversationSummary(c), Changes: make([]changeResponse, len(changes)), Steps: steps}
	if out.Steps == nil {
		out.Steps = []llm.StepFact{}
	}
	out.Messages = make([]messageResponse, len(c.Messages))
	for i, m := range c.Messages {
		out.Messages[i] = messageResponse{
			ID: m.ID, Role: string(m.Role), Content: m.Content,
			CreatedAt: m.CreatedAt.UTC().Format(time.RFC3339),
		}
	}
	for i, ch := range changes {
		out.Changes[i] = changeResponse{ChangePayload: ch.Payload()}
		if ch.UndoneAt != nil {
			at := ch.UndoneAt.UTC().Format(time.RFC3339)
			out.Changes[i].UndoneAt = &at
		}
	}
	return out
}

// ListConversations handles GET /api/ai/conversations.
func (h *AIHandler) ListConversations(w http.ResponseWriter, r *http.Request) {
	if !h.Enabled(r.Context()) {
		writeError(w, http.StatusServiceUnavailable, "error.ai.provider_missing")
		return
	}
	q := agent.ListQuery{}
	if v := r.URL.Query().Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			q.Limit = n
		}
	}
	if v := r.URL.Query().Get("offset"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			q.Offset = n
		}
	}

	res, err := h.svc.ListConversations(r.Context(), q)
	if err != nil {
		writeServerError(w, err)
		return
	}
	items := make([]conversationResponse, len(res.Items))
	for i := range res.Items {
		items[i] = toConversationSummary(&res.Items[i])
	}
	writeJSON(w, http.StatusOK, conversationListResponse{Items: items, Total: res.Total})
}

// GetConversation handles GET /api/ai/conversations/{id}.
func (h *AIHandler) GetConversation(w http.ResponseWriter, r *http.Request) {
	if !h.Enabled(r.Context()) {
		writeError(w, http.StatusServiceUnavailable, "error.ai.provider_missing")
		return
	}
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "error.invalid_id")
		return
	}
	conv, err := h.svc.GetConversation(r.Context(), id)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			writeError(w, http.StatusNotFound, "error.not_found")
			return
		}
		writeServerError(w, err)
		return
	}
	changes, err := h.changes.List(r.Context(), id)
	if err != nil {
		writeServerError(w, err)
		return
	}
	steps, err := h.svc.ConversationSteps(r.Context(), id)
	if err != nil {
		writeServerError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toConversationDetail(conv, changes, steps))
}

type undoChangeResponse struct {
	PlateIDs   []int64 `json:"plate_ids"`
	SessionIDs []int64 `json:"session_ids"`
	// Cells are the keys of the cells the call undid.
	Cells []string `json:"cells"`
}

// undoChangeRequest is the optional body of an undo: the cells whose groups
// to undo; absent or null, the whole change; an empty list is a 400.
type undoChangeRequest struct {
	Cells *[]string `json:"cells"`
}

// UndoChange handles POST /api/ai/changes/{id}/undo (D13): 200 with the rows
// written back; 409 error.ai.change_stale when a row of the change was
// written afterwards, error.ai.change_undone when undone already; 404 for an
// unknown id. A body {"cells": [...]} undoes only the groups of those cells
// (400 error.ai.cells_empty for an empty list, 400 error.ai.cell_not_in_change for a key the change has no cell for,
// 409 error.ai.change_undone for a group undone already). It needs no
// provider.
func (h *AIHandler) UndoChange(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "error.invalid_id")
		return
	}
	var body undoChangeRequest
	if r.ContentLength != 0 {
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil && !errors.Is(err, io.EOF) {
			writeError(w, http.StatusBadRequest, "error.invalid_body")
			return
		}
	}
	var keys []string
	if body.Cells != nil {
		if len(*body.Cells) == 0 {
			writeError(w, http.StatusBadRequest, "error.ai.cells_empty")
			return
		}
		keys = *body.Cells
	}
	rows, cells, err := h.changes.UndoGroups(r.Context(), id, keys)
	if err != nil {
		status, key := toHTTPFor(w, err, "ai")
		writeError(w, status, key)
		return
	}
	writeJSON(w, http.StatusOK, undoChangeResponse{PlateIDs: rows.PlateIDs, SessionIDs: rows.SessionIDs, Cells: cells})
}

// DeleteConversation handles DELETE /api/ai/conversations/{id}.
func (h *AIHandler) DeleteConversation(w http.ResponseWriter, r *http.Request) {
	if !h.Enabled(r.Context()) {
		writeError(w, http.StatusServiceUnavailable, "error.ai.provider_missing")
		return
	}
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "error.invalid_id")
		return
	}
	if err := h.svc.DeleteConversation(r.Context(), id); err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			writeError(w, http.StatusNotFound, "error.not_found")
			return
		}
		writeServerError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
