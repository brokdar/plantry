package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/jaltszeimer/plantry/backend/internal/domain"
	"github.com/jaltszeimer/plantry/backend/internal/domain/airun"
	"github.com/jaltszeimer/plantry/backend/internal/domain/availability"
	"github.com/jaltszeimer/plantry/backend/internal/domain/diet"
	"github.com/jaltszeimer/plantry/backend/internal/domain/food"
	"github.com/jaltszeimer/plantry/backend/internal/domain/llm"
	"github.com/jaltszeimer/plantry/backend/internal/domain/planning"
	"github.com/jaltszeimer/plantry/backend/internal/domain/planview"
	"github.com/jaltszeimer/plantry/backend/internal/domain/plate"
	"github.com/jaltszeimer/plantry/backend/internal/domain/profile"
	"github.com/jaltszeimer/plantry/backend/internal/domain/settings"
	"github.com/jaltszeimer/plantry/backend/internal/domain/window"
)

// chatMaxTokens is the output cap of a chat reply (thinking included); billing
// is per generated token, the cap only prevents cut-offs.
const chatMaxTokens = 16000

// chatProgrammatic is false (D4): the chat agent never gets the code
// execution tool or allowed callers, whatever ai.programmatic_tools says. The
// definitions cost about 21 % of every request and 0 of 30 audited chats used
// them; the planner keeps programmatic tool calling. The loop's plumbing stays
// for a chat use case that needs it.
const chatProgrammatic = false

// PromptVersion identifies the chat system prompt template. Bump it on every
// change to the prompt.
const PromptVersion = "v67"

// SettingsReader is the subset of settings.Service that the agent needs.
type SettingsReader interface {
	Get(ctx context.Context, key string) (settings.Value, error)
}

// AvailabilityResolver resolves the availability of every cell in an
// inclusive date range.
type AvailabilityResolver interface {
	Resolve(ctx context.Context, from, to time.Time) ([]availability.Cell, error)
}

// PlanContext reads the plan window the system prompt shows (D2): Build
// loads the planning state of a window (planning.Builder.Build) and Summary
// renders it with the window's issues (planning.RenderPlanSummary). Board is
// the plan page's read of the window (planview.Service.Plan): its verdict and
// the breaks the user keeps go into the prompt; nil: neither is stated.
type PlanContext struct {
	Build   func(ctx context.Context, w window.Window, today, from, to time.Time) (planning.State, error)
	Summary func(planning.State, []planning.Issue) string
	Board   func(ctx context.Context, start *time.Time, today time.Time) (*planview.Plan, error)
}

// Service is the facade over conversation persistence + the agent loop. The
// HTTP handler calls this exclusively.
type Service struct {
	repo     Repository
	resolver llm.Resolver
	tools    *ToolSet
	profile  *profile.Service
	settings SettingsReader
	plan     PlanContext
	now      func() time.Time
	recorder *airun.Recorder // may be nil: chat turns are then not recorded
	// taste reads the household's taste for the prompt; nil: none.
	taste func(ctx context.Context, window time.Time) (Taste, error)
	// turns numbers the Chat calls; unlocks holds the unlock previews (D6).
	turns   atomic.Uint64
	unlocks *pendingUnlocks
}

// NewService constructs the agent service. The resolver is consulted at the
// start of each Chat turn so that changes to the provider/model/API key take
// effect without a restart. now supplies today's date when a request has
// none.
func NewService(
	repo Repository,
	resolver llm.Resolver,
	tools *ToolSet,
	profileSvc *profile.Service,
	settingsSvc SettingsReader,
	plan PlanContext,
	now func() time.Time,
) *Service {
	return &Service{
		repo: repo, resolver: resolver, tools: tools,
		profile: profileSvc, settings: settingsSvc,
		plan: plan, now: now,
		unlocks: newPendingUnlocks(now),
	}
}

// WithRecorder records every Chat turn as a chat AI run.
func (s *Service) WithRecorder(rec *airun.Recorder) *Service {
	s.recorder = rec
	return s
}

// Taste is the household's taste as the chat prompt states it (the taste
// model and the kitchen's never foods; Settings -> Taste edits it): words,
// strongest first.
type Taste struct {
	Love, RatherNot, Never []string
}

// WithTaste sets the taste reader of the chat prompt (window: the chat's
// plan window, whose window items count).
func (s *Service) WithTaste(t func(ctx context.Context, window time.Time) (Taste, error)) *Service {
	s.taste = t
	return s
}

// tasteFacts is the prompt's taste section; "" without a reader or taste.
func (s *Service) tasteFacts(ctx context.Context, window time.Time) (string, error) {
	if s.taste == nil {
		return "", nil
	}
	t, err := s.taste(ctx, window)
	if err != nil {
		return "", fmt.Errorf("taste: %w", err)
	}
	return renderTaste(t), nil
}

// renderTaste writes the taste lines that have words.
func renderTaste(t Taste) string {
	var b strings.Builder
	for _, l := range []struct {
		label string
		words []string
	}{{"loves", t.Love}, {"would rather not have", t.RatherNot}, {"never eats", t.Never}} {
		words := make([]string, len(l.words))
		for i, w := range l.words {
			words[i] = food.Data(w)
		}
		if len(words) > 0 {
			fmt.Fprintf(&b, "- %s: %s\n", l.label, strings.Join(words, ", "))
		}
	}
	if b.Len() == 0 {
		return ""
	}
	return "\nHousehold taste (the user edits it in Settings, Taste; never plan a never food):\n" + b.String()
}

// ChatRequest is what the HTTP handler receives.
type ChatRequest struct {
	ConversationID *int64
	UserText       string
	// Today is the user's current date (required, D25).
	Today time.Time
	// Start is the planning window's first day (required); it must be a
	// shopping day (D1).
	Start time.Time
	// Focus is the meal or day the user opened the assistant from (plan
	// redesign D18); nil when none.
	Focus *Focus
}

// Focus names a meal (Date and SlotID) or a whole day (SlotID 0) of the
// chat's window.
type Focus struct {
	Date   time.Time
	SlotID int64
}

// Chat drives a single turn-taking interaction with the model, starting with
// the user's new message. Events stream on out; the caller must read them
// until the channel closes.
func (s *Service) Chat(ctx context.Context, req ChatRequest, out chan<- llm.Event) (err error) {
	if req.UserText == "" {
		return fmt.Errorf("%w: user_text required", domain.ErrInvalidInput)
	}
	if req.Today.IsZero() {
		return fmt.Errorf("%w: today required", domain.ErrInvalidInput)
	}
	w, err := s.window(ctx, req)
	if err != nil {
		return err
	}

	client, model, err := s.resolver.Current(ctx)
	if err != nil {
		return err
	}

	// Resolve conversation.
	conv, err := s.resolveConversation(ctx, req)
	if err != nil {
		return err
	}

	// Publish the conversation id immediately so the client can capture it
	// before any model output arrives.
	out <- llm.Event{
		Type:    llm.EventConversationReady,
		Payload: llm.ConversationReadyPayload{ConversationID: conv.ID},
	}

	// Load history + persist the new user message.
	history, err := s.loadHistory(ctx, conv.ID)
	if err != nil {
		return err
	}
	userBlocks := []llm.ContentBlock{{Type: llm.ContentTypeText, Text: req.UserText}}
	userContent, err := json.Marshal(userBlocks)
	if err != nil {
		return err
	}
	if err := s.repo.AppendMessage(ctx, &Message{
		ConversationID: conv.ID,
		Role:           RoleUser,
		Content:        userContent,
	}); err != nil {
		return err
	}
	history = append(history, llm.Message{Role: llm.RoleUser, Content: userBlocks})

	// Compose system prompt.
	prompt, cut, st, board, err := s.buildSystemPrompt(ctx, req, w, earlierUserTexts(history))
	if err != nil {
		if ctx.Err() != nil {
			return err
		}
		// No run holds this failure, and the stored message needs an answer.
		slog.ErrorContext(ctx, "agent.prompt.build", "conversation_id", conv.ID, "error", err)
		return emitAndPersistError(ctx, out, s.repo, conv.ID, "error.server", err)
	}

	// Record the turn from here on, so setup failures leave no run behind.
	if s.recorder != nil {
		var run *airun.Run
		ctx, run = s.recorder.Start(ctx, airun.Start{
			Kind:           airun.KindChat,
			PromptVersion:  PromptVersion,
			WindowStart:    &w.Start,
			WindowEnd:      &w.End,
			Instruction:    &req.UserText,
			ConversationID: &conv.ID,
		})
		// The plan before the turn is the state the prompt was built from;
		// the plan after is read again when the turn ends, also on error or
		// cancel (detached from ctx).
		planning.RecordEvaluation(ctx, planning.PhaseBefore, func() planning.Evaluation { return evaluateAsSeen(st) })
		defer func() {
			dctx := context.WithoutCancel(ctx)
			if after, berr := s.plan.Build(dctx, w, req.Today, w.Start, w.End); berr != nil {
				planning.RecordEvaluationError(dctx, planning.PhaseAfter, berr)
			} else {
				planning.RecordEvaluation(dctx, planning.PhaseAfter, func() planning.Evaluation { return evaluateAsSeen(after) })
			}
			status, errKey := chatOutcome(ctx, err)
			run.Finish(ctx, status, errKey)
		}()
		// The run exists now: tell the client its id (conversation_ready came
		// before the run could start and is sent once only).
		if !send(ctx, out, llm.Event{
			Type:    llm.EventRunStarted,
			Payload: llm.RunStartedPayload{RunID: run.ID()},
		}) {
			err = ctx.Err()
			return err
		}
	}

	if cut > 0 {
		// Never cut silently: the model works with a damaged prompt then.
		slog.WarnContext(ctx, "agent.prompt.truncated", append(airun.FromContext(ctx).LogAttrs(), "conversation_id", conv.ID,
			"prompt_chars", len(prompt), "cut_chars", cut, "budget_chars", promptCharBudget)...)
	}

	// Drive the loop. Tools read today (D25), the window and the turn from
	// ctx.
	ctx = withWindow(withToday(ctx, req.Today), w)
	cells, unmet := unmetOfTurn(history, req.UserText, w, st.SlotNames, st)
	dayKcal := namedDayKcal(req.UserText, w, req.Today)
	ctx = withTurn(ctx, chatTurn{conversationID: conv.ID, seq: s.turns.Add(1), unlocks: s.unlocks, named: namedFoods(req.UserText, st.Foods), cells: cells, dayKcal: dayKcal, away: awayStated.MatchString(diet.Fold(req.UserText)), said: append([]string{req.UserText}, earlierUserTexts(history)...)})
	runReq := RunRequest{
		ConversationID: conv.ID,
		Model:          model,
		SystemPrompt:   prompt,
		UserText:       req.UserText,
		Locale:         st.Profile.Locale,
		FoodNames:      foodNamesOf(st),
		openNames:      openNames(st),
		History:        history,
		Tools:          s.tools.Describe(),
		Effort:         s.effort(ctx),
		MaxTokens:      chatMaxTokens,
		unmet:          unmet,
		underFloor:     underFloorBlock(dayKcal, st),
		plan:           planNumbersOf(board),
	}
	runReq.ruleOpen, runReq.ruleOpenLast = openOffer(history, st)
	if chatProgrammatic {
		runReq.CodeExecution = true
		switch {
		case conv.ContainerID == "":
		case conv.ContainerExpiresAt.After(s.now()):
			runReq.Container = conv.ContainerID
		default:
			slog.InfoContext(ctx, "agent.container.expired", "conversation_id", conv.ID,
				"container_id", conv.ContainerID, "expired_at", conv.ContainerExpiresAt)
		}
		runReq.SaveContainer = func(ctx context.Context, id string, expires time.Time) {
			if err := s.repo.SetContainer(context.WithoutCancel(ctx), conv.ID, id, expires); err != nil {
				slog.WarnContext(ctx, "agent.container.save", "conversation_id", conv.ID, "container_id", id, "error", err)
			}
		}
	} else {
		runReq.Tools = withoutCallers(runReq.Tools)
	}
	return Run(ctx, runReq, client, s.tools, s.repo, out)
}

// ConversationSteps lists the facts of a conversation's chat tool calls.
func (s *Service) ConversationSteps(ctx context.Context, conversationID int64) ([]llm.StepFact, error) {
	if s.tools.steps == nil {
		return []llm.StepFact{}, nil
	}
	return s.tools.steps.ConversationSteps(ctx, conversationID)
}

// effort reads ai.reasoning_effort.chat; an unreadable setting means the
// provider default.
func (s *Service) effort(ctx context.Context) string {
	v, err := s.settings.Get(ctx, settings.KeyAIReasoningEffortChat)
	if err != nil {
		slog.WarnContext(ctx, "agent.effort.setting", "error", err)
		return ""
	}
	return v.Raw
}

// chatOutcome maps the result of a Chat turn to the run status and, for
// failures, the i18n key the client was shown.
func chatOutcome(ctx context.Context, err error) (airun.Status, string) {
	var keyed *keyedError
	switch {
	case err == nil:
		return airun.StatusOK, ""
	case errors.Is(err, ErrIterationsExceeded):
		return airun.StatusIterationsExceeded, ""
	case errors.Is(err, context.Canceled) || ctx.Err() != nil:
		return airun.StatusCancelled, ""
	case errors.As(err, &keyed):
		return airun.StatusError, keyed.key
	default:
		// Errors outside the loop are surfaced by the chat handler under
		// this key.
		return airun.StatusError, "error.ai.stream_interrupted"
	}
}

// ListConversations returns a page of conversations.
func (s *Service) ListConversations(ctx context.Context, q ListQuery) (*ListResult, error) {
	return s.repo.ListConversations(ctx, q)
}

// GetConversation returns a conversation with its full message history.
func (s *Service) GetConversation(ctx context.Context, id int64) (*Conversation, error) {
	return s.repo.GetConversation(ctx, id)
}

// DeleteConversation removes a conversation and cascades to its messages.
func (s *Service) DeleteConversation(ctx context.Context, id int64) error {
	return s.repo.DeleteConversation(ctx, id)
}

// ---------------------------------------------------------------------------

func (s *Service) resolveConversation(ctx context.Context, req ChatRequest) (*Conversation, error) {
	if req.ConversationID != nil {
		return s.repo.GetConversation(ctx, *req.ConversationID)
	}
	return s.repo.CreateConversation(ctx, nil)
}

// loadHistory translates persisted agent.Message rows back into llm.Message
// values suitable for the provider. system / error rows are skipped — the
// system prompt is recomposed fresh every turn, and error rows are only for
// the transcript UI.
func (s *Service) loadHistory(ctx context.Context, convID int64) ([]llm.Message, error) {
	rows, err := s.repo.ListMessages(ctx, convID)
	if err != nil {
		return nil, err
	}
	out := make([]llm.Message, 0, len(rows))
	for _, m := range rows {
		var blocks []llm.ContentBlock
		if len(m.Content) > 0 {
			if err := json.Unmarshal(m.Content, &blocks); err != nil {
				// Skip unreadable rows rather than fail the entire chat.
				continue
			}
		}
		switch m.Role {
		case RoleUser:
			out = append(out, llm.Message{Role: llm.RoleUser, Content: blocks})
		case RoleAssistant:
			out = append(out, llm.Message{Role: llm.RoleAssistant, Content: blocks})
		case RoleTool:
			// Provider protocols expect tool results inside a user-role message.
			out = append(out, llm.Message{Role: llm.RoleUser, Content: blocks})
		case RoleSystem, RoleError:
			continue
		}
	}
	return out, nil
}

// window derives the planning window from the request's start (D1): it must
// be a shopping day, else domain.ErrInvalidPlanStart.
func (s *Service) window(ctx context.Context, req ChatRequest) (window.Window, error) {
	if req.Start.IsZero() {
		return window.Window{}, fmt.Errorf("%w: start required", domain.ErrInvalidInput)
	}
	sd, err := plate.IntSetting(ctx, s.settings, settings.KeyPlanShoppingDay)
	if err != nil {
		return window.Window{}, err
	}
	if !window.IsStart(req.Start, sd) {
		return window.Window{}, fmt.Errorf("%w: %s", domain.ErrInvalidPlanStart, req.Start.Format(time.DateOnly))
	}
	w := window.Containing(req.Start, sd)
	if req.Focus != nil && !w.Contains(req.Focus.Date) {
		return window.Window{}, fmt.Errorf("%w: focus %s is outside the window", domain.ErrInvalidInput, req.Focus.Date.Format(time.DateOnly))
	}
	if req.Focus != nil && req.Focus.SlotID != 0 {
		// The slot must be an active one, checked before a stream opens.
		st, err := s.plan.Build(ctx, w, w.Start, w.Start, w.End)
		if err != nil {
			return window.Window{}, err
		}
		if _, ok := st.SlotBand[req.Focus.SlotID]; !ok {
			return window.Window{}, fmt.Errorf("%w: focus slot %d is not an active slot", domain.ErrInvalidInput, req.Focus.SlotID)
		}
	}
	return w, nil
}

// CheckStart reports whether start is a valid chat window start and focus,
// when set, a day of its window, so a handler can reject a request before it
// opens a stream.
func (s *Service) CheckStart(ctx context.Context, start time.Time, focus *Focus) error {
	_, err := s.window(ctx, ChatRequest{Start: start, Focus: focus})
	return err
}

// buildSystemPrompt renders the system prompt and returns the bytes its
// budget cut off (0: none) and the window's state it was built from.
func (s *Service) buildSystemPrompt(ctx context.Context, req ChatRequest, w window.Window, earlier []string) (string, int, planning.State, *planview.Plan, error) {
	p, err := s.profile.Get(ctx)
	if err != nil {
		return "", 0, planning.State{}, nil, err
	}
	today := req.Today
	st, err := s.plan.Build(ctx, w, today, w.Start, w.End)
	if err != nil {
		return "", 0, planning.State{}, nil, err
	}
	tf, err := s.tasteFacts(ctx, w.Start)
	if err != nil {
		return "", 0, planning.State{}, nil, err
	}
	// The summary counts what is open: a break the user keeps is not, and the
	// week is judged as the plan page judges it.
	issues, verdict := chatIssues(st), ""
	var board *planview.Plan
	if s.plan.Board != nil {
		if board, err = s.plan.Board(ctx, &w.Start, today); err != nil {
			return "", 0, planning.State{}, nil, err
		}
		var kept int
		issues, kept = openIssues(issues, board.Accepted)
		verdict = verdictLine(board.Verdict, kept)
	}
	prompt, cut := ComposePrompt(p, chatFacts(st)+tf, s.plan.Summary(st, issues)+verdict, today)
	if req.Focus != nil {
		line, err := focusLine(st, *req.Focus)
		if err != nil {
			return "", 0, planning.State{}, nil, err
		}
		prompt += line
	}
	// A language nothing says is not asserted (round 8 P1): no line.
	if lg, ok := messageLang(append([]string{req.UserText}, earlier...), foodNamesOf(st), st.Profile.Locale); ok {
		prompt += languageLine(lg)
	}
	return prompt, cut, st, board, nil
}

type windowKey struct{}

// withWindow carries the chat turn's planning window to the tools.
func withWindow(ctx context.Context, w window.Window) context.Context {
	return context.WithValue(ctx, windowKey{}, w)
}

// windowFrom returns the window set by withWindow.
func windowFrom(ctx context.Context) (window.Window, bool) {
	w, ok := ctx.Value(windowKey{}).(window.Window)
	return w, ok
}

// withToday carries the user's date to the tools of a chat turn and to the
// plate service they write through (plate.WithToday), so the turn's guards,
// plan state and write path share one today.
func withToday(ctx context.Context, today time.Time) context.Context {
	return plate.WithToday(ctx, today)
}

// todayFrom returns the date set by withToday; the zero time when a chat
// turn did not set one (Chat rejects such a request).
func todayFrom(ctx context.Context) time.Time {
	return plate.TodayFrom(ctx)
}

// DebugSystemPrompt composes and returns the system prompt that would be sent
// to the LLM for a chat turn with req's dates. It goes through the
// same path as Chat, so end-to-end tests can assert on what the agent
// actually sees. Never call this from the Chat path.
func (s *Service) DebugSystemPrompt(ctx context.Context, req ChatRequest) (string, error) {
	if req.Today.IsZero() {
		return "", fmt.Errorf("%w: today required", domain.ErrInvalidInput)
	}
	w, err := s.window(ctx, req)
	if err != nil {
		return "", err
	}
	prompt, _, _, _, err := s.buildSystemPrompt(ctx, req, w, nil)
	return prompt, err
}

// foodNamesOf are the names of the plan's foods, for the reply lint.
func foodNamesOf(st planning.State) []string {
	out := make([]string, 0, len(st.Foods))
	for _, f := range st.Foods {
		if f.Name != "" {
			out = append(out, f.Name)
		}
	}
	slices.Sort(out) // one order per plan: the lint and the language read them in turn
	return out
}
