package agent

import (
	"context"
	"encoding/json"
	"log/slog"

	"github.com/jaltszeimer/plantry/backend/internal/domain/airun"
	"github.com/jaltszeimer/plantry/backend/internal/domain/llm"
)

// StepFactStore keeps the facts of the chat tool calls (ai_step_facts).
type StepFactStore interface {
	// CreateStepFact inserts one fact.
	CreateStepFact(ctx context.Context, f llm.StepFact) error
	// ConversationSteps lists the facts of a conversation's chat runs, by run
	// then seq, in one read.
	ConversationSteps(ctx context.Context, conversationID int64) ([]llm.StepFact, error)
}

// stepHolder carries one call's fact from Execute (which sees the raw tool
// output, rule codes still in it) back to the loop, which knows the tool_use
// id and the duration and persists and sends it. Facts never enter a tool
// result: they are for people, not the model. (A ctx holder rather than a new
// return value: Execute's results are (output, ToolEffect, *Change, error),
// ToolEffect is a bare enum with nothing to extend, and a fifth result would
// change its ~100 callers.)
type stepHolder struct {
	fact *llm.StepFact
	seq  int
}

type stepHolderKey struct{}

// withStepHolder returns ctx carrying a holder for the next Execute call.
func withStepHolder(ctx context.Context) (context.Context, *stepHolder) {
	h := &stepHolder{}
	return context.WithValue(ctx, stepHolderKey{}, h), h
}

func stepHolderFrom(ctx context.Context) *stepHolder {
	h, _ := ctx.Value(stepHolderKey{}).(*stepHolder)
	return h
}

// describer turns one tool call (its input, its raw output, its error) into
// the key and params of its fact.
type describer func(in, out map[string]any) stepDesc

// stepDesc is what a describer says; the rest of the fact is common.
type stepDesc struct {
	kind   llm.StepKind
	key    string
	params map[string]any
	status llm.StepStatus
	// issues are the plan checks of a write, from its result.
	issues *llm.StepIssues
	// failKey is the error.* key of a refusal the tool reported in its result
	// (an error returned by the handler carries its own).
	failKey string
}

// describers has one entry per chat tool. The facts come from the tool's own
// input and result, whitelisted field by field: ids, notes and model prose
// never reach a fact (params hold dates, counts and the user's own query).
var describers = map[string]describer{
	"get_plan":                  descPlan,
	"find_foods":                descFindFoods,
	"find_recipe":               descFindRecipe,
	"find_alternatives":         countOf("find_alternatives", "alternatives"),
	"find_ways":                 countOf("find_ways", "ways"),
	findWeekWaysName:            countOf("find_ways", "levers"),
	"list_presets":              fixed(llm.StepRead, "read_settings"),
	"get_preset":                fixed(llm.StepRead, "read_settings"),
	"apply_changes":             descApply,
	"regenerate":                descRegenerate,
	"confirm":                   fixed(llm.StepWrite, "confirm"),
	"unlock":                    fixed(llm.StepWrite, "unlock"),
	"record_preference":         fixed(llm.StepWrite, "record_preference"),
	offerFoodRuleName:           fixed(llm.StepRead, offerFoodRuleName),
	"create_variant":            descRecipeWrite,
	"edit_recipe":               descRecipeWrite,
	"set_recipe_attributes":     descRecipeWrite,
	"create_preset_from_plates": fixed(llm.StepWrite, "preset"),
	"update_preset":             fixed(llm.StepWrite, "preset"),
	"delete_preset":             fixed(llm.StepWrite, "preset"),
	"apply_preset":              descPreset,
	"set_week_theme":            fixed(llm.StepWrite, "set_week_theme"),
	"undo_last_change":          fixed(llm.StepWrite, "undo_last_change"),
}

// describe builds the fact of a finished call from its input and its raw
// output (before plainRules), err being what the handler returned. An unknown
// tool is the generic "other" step.
func describe(tool string, input, rawOut json.RawMessage, err error) llm.StepFact {
	in, out := object(input), object(rawOut)
	d := stepDesc{kind: llm.StepOther, key: "other", status: llm.StepOK}
	if f, ok := describers[tool]; ok {
		d = f(in, out)
	}
	if d.params == nil {
		d.params = map[string]any{}
	}
	f := llm.StepFact{Tool: tool, Kind: d.kind, TextKey: d.key, Params: d.params, Status: d.status, Issues: d.issues}
	switch {
	case err != nil:
		f.Status, f.MessageKey = llm.StepError, errorMessageKey(err)
	case d.failKey != "":
		f.Status, f.MessageKey = llm.StepError, d.failKey
	}
	return f
}

func object(raw json.RawMessage) map[string]any {
	var m map[string]any
	if len(raw) == 0 || json.Unmarshal(raw, &m) != nil {
		return map[string]any{}
	}
	return m
}

func fixed(kind llm.StepKind, key string) describer {
	return func(_, _ map[string]any) stepDesc { return stepDesc{kind: kind, key: key, status: llm.StepOK} }
}

// descPreset: the guard can refuse a routine without an error, the result
// then says saved:false.
func descPreset(_, out map[string]any) stepDesc {
	d := stepDesc{kind: llm.StepWrite, key: "preset", status: llm.StepOK}
	if out["saved"] == false {
		d.status, d.failKey = llm.StepError, "error.ai.refused"
	}
	return d
}

// descRecipeWrite: a recipe check can block the save without an error, the
// result then says saved:false.
func descRecipeWrite(_, out map[string]any) stepDesc {
	d := stepDesc{kind: llm.StepWrite, key: "recipe", status: llm.StepOK}
	if out["saved"] == false {
		d.status, d.failKey = llm.StepError, "error.ai.refused"
	}
	return d
}

func countOf(key, field string) describer {
	return func(_, out map[string]any) stepDesc {
		list, _ := out[field].([]any)
		return stepDesc{kind: llm.StepRead, key: key, status: llm.StepOK, params: map[string]any{"count": len(list)}}
	}
}

func str(m map[string]any, k string) string {
	s, _ := m[k].(string)
	return s
}

func descPlan(in, out map[string]any) stepDesc {
	from, to := str(in, "from"), str(in, "to")
	if w, ok := out["window"].(map[string]any); ok {
		if from == "" {
			from = str(w, "start")
		}
		if to == "" {
			to = str(w, "end")
		}
	}
	return stepDesc{kind: llm.StepRead, key: "read_plan", status: llm.StepOK, params: map[string]any{"from": from, "to": to}}
}

func descFindFoods(in, out map[string]any) stepDesc {
	count := 0
	if n, ok := out["total"].(float64); ok {
		count = int(n)
	}
	p := map[string]any{"count": count}
	if q := str(in, "search"); q != "" {
		p["query"] = q
	}
	return stepDesc{kind: llm.StepRead, key: "find_foods", status: llm.StepOK, params: p}
}

func descFindRecipe(in, _ map[string]any) stepDesc {
	return stepDesc{kind: llm.StepRead, key: "find_recipe", status: llm.StepOK, params: map[string]any{"query": str(in, "dish")}}
}

// descApply: a dry run is a check (nothing saved), a refusal a failed write,
// a saved call a write with its plan-check delta.
func descApply(in, out map[string]any) stepDesc {
	ops, _ := in["ops"].([]any)
	d := stepDesc{kind: llm.StepWrite, key: "apply_changes", status: llm.StepOK, params: map[string]any{"count": len(ops)}}
	switch {
	case out["dry_run"] == true:
		d.kind, d.key, d.status = llm.StepCheck, "apply_changes_preview", llm.StepPreview
		if out["refused"] != nil {
			d.status, d.failKey = llm.StepError, "error.ai.refused"
		}
	case out["saved"] == false:
		d.status, d.failKey = llm.StepError, "error.ai.refused"
	}
	if after, ok := out["after"].(map[string]any); ok {
		if is, ok := after["issues"].(map[string]any); ok {
			d.issues = &llm.StepIssues{New: issueList(is["new"]), Resolved: issueList(is["resolved"])}
		}
	}
	return d
}

// issueList keeps the checker's issues without their fix options, which are
// advice for the model and can be large.
func issueList(v any) []json.RawMessage {
	list, _ := v.([]any)
	out := make([]json.RawMessage, 0, len(list))
	for _, it := range list {
		m, ok := it.(map[string]any)
		if !ok {
			continue
		}
		delete(m, "options")
		b, err := json.Marshal(m)
		if err != nil {
			continue
		}
		out = append(out, b)
	}
	return out
}

func descRegenerate(in, out map[string]any) stepDesc {
	d := stepDesc{kind: llm.StepWrite, key: "regenerate", status: llm.StepOK, params: map[string]any{"scope": str(in, "kind")}}
	if date := str(in, "date"); date != "" {
		d.params["date"] = date
	}
	switch str(out, "status") {
	case "ok", "":
	case "partial":
		d.status = llm.StepPartial
	default:
		d.status = llm.StepError
		d.failKey = str(out, "error_key")
		if d.failKey == "" {
			d.failKey = "error.ai.refused"
		}
	}
	return d
}

// openStep notes the fact of the call being executed, from the raw handler
// output; Execute reads it back for the loop. No holder, no work.
func openStep(ctx context.Context, tool string, input, rawOut json.RawMessage, err error) {
	if h := stepHolderFrom(ctx); h != nil {
		f := describe(tool, input, rawOut, err)
		h.fact = &f
	}
}

// finish completes the fact once the call is done: run, step and tool_use
// ids, the duration and the change the call recorded.
func (h *stepHolder) finish(ctx context.Context, toolUseID string, durMs int64, change *Change) *llm.StepFact {
	if h == nil || h.fact == nil {
		return nil
	}
	f := h.fact
	f.RunID, f.Seq, f.ToolUseID, f.DurationMs = airun.FromContext(ctx).ID(), h.seq, toolUseID, durMs
	if change != nil && !change.Unrecorded {
		f.ChangeID = change.ID
	}
	return f
}

// saveStep stores a fact. A failure is logged and never fails the turn: the
// step list is a convenience, the change itself is saved already.
func (s *ToolSet) saveStep(ctx context.Context, f *llm.StepFact) {
	if f == nil || s.steps == nil || f.RunID == 0 {
		return
	}
	if err := s.steps.CreateStepFact(context.WithoutCancel(ctx), *f); err != nil {
		slog.ErrorContext(ctx, "ai.step_fact.create failed", "run_id", f.RunID, "tool", f.Tool, "error", err)
	}
}
