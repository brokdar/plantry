package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/xeipuuv/gojsonschema"

	"github.com/jaltszeimer/plantry/backend/internal/domain"
	"github.com/jaltszeimer/plantry/backend/internal/domain/actor"
	"github.com/jaltszeimer/plantry/backend/internal/domain/airun"
	"github.com/jaltszeimer/plantry/backend/internal/domain/diet"
	"github.com/jaltszeimer/plantry/backend/internal/domain/food"
	"github.com/jaltszeimer/plantry/backend/internal/domain/foodevent"
	"github.com/jaltszeimer/plantry/backend/internal/domain/llm"
	"github.com/jaltszeimer/plantry/backend/internal/domain/planning"
	"github.com/jaltszeimer/plantry/backend/internal/domain/plate"
	"github.com/jaltszeimer/plantry/backend/internal/domain/profile"
	"github.com/jaltszeimer/plantry/backend/internal/domain/settings"
	"github.com/jaltszeimer/plantry/backend/internal/domain/slot"
	"github.com/jaltszeimer/plantry/backend/internal/domain/taste"
	"github.com/jaltszeimer/plantry/backend/internal/domain/window"
)

// ToolEffect classifies what a tool's output means to the agent loop besides
// feeding the model. Plan writes are not an effect: a writing tool notes its
// change (noteChange) and Execute records it (D13).
type ToolEffect int

const (
	// ToolEffectNone: the output only goes back to the model.
	ToolEffectNone ToolEffect = iota
	// ToolEffectUnlockRequest means the call previewed an unlock: its output
	// holds the llm.UnlockRequestPayload rows the loop streams (D6).
	ToolEffectUnlockRequest
)

// ToolHandler executes a single tool against its raw JSON input and returns
// a raw JSON output to feed back to the model.
type ToolHandler func(ctx context.Context, input json.RawMessage) (output json.RawMessage, effect ToolEffect, err error)

// Tool is one callable capability exposed to the model.
type Tool struct {
	Name        string
	Description string
	Schema      json.RawMessage
	Handler     ToolHandler
	// CodeCallable: the model may also call the tool from code it runs
	// (programmatic tool calling). Only read and dry-run tools are.
	CodeCallable bool
	// Hint explains a schema refusal in the tool's own terms (optional).
	Hint func(input json.RawMessage) string
}

// codeCallableTools are the tools code may call: the reads and apply_changes,
// which from code must be a dry run.
var codeCallableTools = map[string]bool{"find_foods": true, "get_plan": true, applyChangesName: true, findAlternativesName: true}

// ErrCodeCallRefused is returned when code the model ran calls a tool it may
// not call (allowed_callers is guidance, not a security boundary).
var ErrCodeCallRefused = errors.New("tool cannot be called from code")

// ErrToolNotFound is returned when the model emits a tool call for a name the
// registry doesn't know.
var ErrToolNotFound = errors.New("tool not found")

// ToolSet holds the registered tools and their compiled input schemas.
type ToolSet struct {
	tools   []Tool
	byName  map[string]*Tool
	schemas map[string]*gojsonschema.Schema
	changes ChangeStore // nil: changes are not recorded
	undo    *Changes    // nil: a change carries no cells
	offered *offeredMemo
	steps   StepFactStore // nil: step facts are not kept
}

// Services aggregates the domain services the default tool set depends on.
type Services struct {
	// Removed remembers the foods the user had removed in a conversation, so
	// no way, option or alternative adds one back (set by NewToolSet).
	Removed *removedMemo
	// Offered remembers the ops the tools offered, so an offer is not applied
	// in the turn that made it (set by NewToolSet).
	Offered           *offeredMemo
	Foods             *food.Service
	NutritionResolver *food.NutritionResolver
	Plates            *plate.Service
	Profile           *profile.Service
	Slots             *slot.Service
	Presets           PresetService
	// Availability may be nil: get_plates_range then lists no cells.
	Availability AvailabilityResolver
	// Settings resolves plan.default_keep_days for the foods' effective
	// keep_days.
	Settings plate.SettingsReader
	// PlanView may be nil: get_plan is then not registered.
	PlanView PlanReader
	// Planner may be nil: regenerate is then not registered.
	Planner Planner
	// Cells may be nil: set_availability is then not registered.
	Cells CellWriter
	// Changes may be nil: plan writes are then not recorded as changes.
	Changes ChangeStore
	// Steps may be nil: the facts of the tool calls are then not kept.
	Steps StepFactStore
	// State reads the planning state of a window (planning.Builder.Build over
	// the window) and Tx is the unit of work: apply_changes evaluates the
	// plan with them and rolls a dry run back.
	State func(ctx context.Context, w window.Window, today time.Time) (planning.State, error)
	// Light stores the light requests apply_changes was given; nil: they
	// apply to that call only.
	Light planning.LightStore
	Tx    domain.Transactor
	// Undo may be nil: undo_last_change is then not registered.
	Undo *Changes
	// Recipes are the recipe tools; a nil part is not registered.
	Recipes RecipeTools
	// Taste may be nil: record_preference then writes the profile only.
	Taste TasteStatements
	// Finds wire find_recipe; a nil Requester leaves it out.
	Finds FindTools
	// Themes wire set_week_theme; a nil Setter leaves it out.
	Themes ThemeTools
}

// TasteStatements records a confirmed taste statement (taste.Service.State).
type TasteStatements interface {
	State(ctx context.Context, ref taste.Ref, polarity taste.Polarity, scope taste.Scope, window time.Time) (taste.Item, foodevent.Undo, error)
}

// NewToolSet builds the default tool set wired to the given services.
func NewToolSet(svc Services) (*ToolSet, error) {
	if svc.Removed == nil {
		svc.Removed = &removedMemo{}
	}
	if svc.Offered == nil {
		svc.Offered = &offeredMemo{}
	}
	if svc.Plates != nil && svc.Offered.cell == nil {
		plates := svc.Plates
		svc.Offered.cell = func(ctx context.Context, id int64) (string, int64, bool) {
			p, err := plates.Get(ctx, id)
			if err != nil || p == nil {
				return "", 0, false
			}
			return p.Date.Format("2006-01-02"), p.SlotID, true
		}
	}
	if state := svc.State; state != nil {
		// The foods the user named are part of the state every check reads
		// (SF3); they come from the request text, never from a tool argument.
		svc.State = func(ctx context.Context, w window.Window, today time.Time) (planning.State, error) {
			st, err := state(ctx, w, today)
			if t, ok := turnFrom(ctx); ok && len(t.named) > 0 {
				st.Named = t.named
			}
			return st, err
		}
	}
	ts := &ToolSet{
		byName:  map[string]*Tool{},
		schemas: map[string]*gojsonschema.Schema{},
		changes: svc.Changes,
		undo:    svc.Undo,
		offered: svc.Offered,
		steps:   svc.Steps,
	}
	for _, t := range defaultTools(svc) {
		if err := ts.register(t); err != nil {
			return nil, fmt.Errorf("register %s: %w", t.Name, err)
		}
	}
	return ts, nil
}

func (s *ToolSet) register(t Tool) error {
	if _, exists := s.byName[t.Name]; exists {
		return fmt.Errorf("duplicate tool %q", t.Name)
	}
	t.Description = plainStatic(t.Description)
	t.Schema = json.RawMessage(plainStatic(string(t.Schema)))
	// The model reads the level "filling"; the stored word "hearty" stays valid.
	check := strings.ReplaceAll(string(t.Schema), `"enum":["light","filling"]`, `"enum":["light","filling","hearty"]`)
	schema, err := gojsonschema.NewSchema(gojsonschema.NewStringLoader(check))
	if err != nil {
		return fmt.Errorf("compile schema: %w", err)
	}
	s.tools = append(s.tools, t)
	s.byName[t.Name] = &s.tools[len(s.tools)-1]
	s.schemas[t.Name] = schema
	return nil
}

// Describe returns the tool metadata as the LLM port expects it.
func (s *ToolSet) Describe() []llm.Tool {
	out := make([]llm.Tool, len(s.tools))
	for i, t := range s.tools {
		out[i] = llm.Tool{Name: t.Name, Description: t.Description, Schema: t.Schema}
		if t.CodeCallable {
			out[i].AllowedCallers = []string{llm.CallerDirect, llm.CallerCodeExecution}
		}
	}
	return out
}

// withoutCallers returns tools without their allowed callers (programmatic
// tool calling is off).
func withoutCallers(tools []llm.Tool) []llm.Tool {
	out := make([]llm.Tool, len(tools))
	for i, t := range tools {
		t.AllowedCallers = nil
		out[i] = t
	}
	return out
}

// Execute validates input against the tool's schema then dispatches to its
// handler. Schema violations surface as domain.ErrInvalidInput so the model
// sees a structured tool_result and can retry with corrected arguments.
// Each call is recorded as a tool_call step of the AI run in ctx, if any, and
// its plan changes are made as the agent of that run (D20). A plan-writing
// call of a run is recorded as a change (D13), which Execute returns; nil for
// any other call. A failed call can record one too (a regenerate whose caller
// went away while its run rewrote the plan), returned together with the
// error. A successful call's result object carries "change_id" (recorded) or
// "warning": "change_not_recorded"; the loop adds the same to a failed
// call's result through withChange.
func (s *ToolSet) Execute(ctx context.Context, name string, input json.RawMessage) (json.RawMessage, ToolEffect, *Change, error) {
	start := time.Now()
	run := airun.FromContext(ctx)
	ctx = actor.With(ctx, actor.Agent, run.ID())
	ctx, note := withChangeNote(ctx)
	mark := s.watermark(ctx, run.ID())
	output, effect, err := s.execute(ctx, name, input)
	if err == nil {
		s.offered.record(ctx, name, output)
	}
	result := output
	if err != nil {
		result = mustMarshal(map[string]string{"error": err.Error()})
	}
	seq := run.ToolStep(ctx, name, input, result, err != nil, time.Since(start))
	if h := stepHolderFrom(ctx); h != nil {
		h.seq = seq
		if h.fact == nil {
			// Refused before the handler ran (unknown tool, bad input).
			openStep(ctx, name, input, nil, err)
		}
	}
	if !note.set {
		return output, effect, nil, err
	}
	if mark < 0 {
		if s.changes != nil && run.ID() != 0 {
			// The watermark failed (logged there): the write has no change.
			change := unrecordedChange(run.ID(), seq, name, note)
			return withChange(output, change), effect, change, err
		}
		return output, effect, nil, err
	}
	// A call that failed after writing (regenerate whose caller went away)
	// notes its change anyway. Record on a ctx that outlives the caller.
	change := s.recordChange(context.WithoutCancel(ctx), run.ID(), seq, name, note, mark)
	return withChange(output, change), effect, change, err
}

// notRecordedWarning is the key tool results carry when the call's change
// could not be saved.
const notRecordedWarning = "change_not_recorded"

// withChange adds the call's change to a JSON object result: "change_id" when
// it was recorded, {"warning": "change_not_recorded"} when it was made but
// not saved. The frontend matches persisted changes to tool results by
// change_id. Anything else (no change, no object) is returned as it was.
func withChange(output json.RawMessage, c *Change) json.RawMessage {
	if c == nil {
		return output
	}
	var m map[string]json.RawMessage
	if json.Unmarshal(output, &m) != nil || m == nil {
		return output
	}
	if c.Unrecorded {
		m["warning"] = mustMarshal(notRecordedWarning)
	} else {
		m["change_id"] = mustMarshal(c.ID)
	}
	return mustMarshal(m)
}

func (s *ToolSet) execute(ctx context.Context, name string, input json.RawMessage) (json.RawMessage, ToolEffect, error) {
	t, ok := s.byName[name]
	if !ok {
		return nil, ToolEffectNone, fmt.Errorf("%w: %s", ErrToolNotFound, name)
	}
	if llm.CallerFrom(ctx).FromCode() && !t.CodeCallable {
		return nil, ToolEffectNone, fmt.Errorf("%w: %s (it changes the plan or the conversation: call it directly)", ErrCodeCallRefused, name)
	}
	if len(input) == 0 {
		input = json.RawMessage("{}")
	}
	input = unwrapParams(input)
	if name == findWaysName {
		input = flattenGoal(input)
	}
	result, err := s.schemas[name].Validate(gojsonschema.NewBytesLoader(input))
	if err != nil {
		return nil, ToolEffectNone, fmt.Errorf("%w: schema validation: %v", domain.ErrInvalidInput, err)
	}
	if !result.Valid() {
		msg := schemaErrors(result)
		if t.Hint != nil {
			if h := t.Hint(input); h != "" {
				msg = h + " (" + msg + ")"
			}
		}
		return nil, ToolEffectNone, fmt.Errorf("%w: %s", domain.ErrInvalidInput, msg)
	}
	input = fillingToHearty(input)
	out, effect, err := t.Handler(ctx, input)
	openStep(ctx, name, input, out, err) // before plainRules: rule codes survive
	if err != nil {
		err = plainError{err}
	}
	return dropAfterWeek(addDerived(name, plainRules(out))), effect, err
}

// unwrapParams returns the object inside a sole {"params": {...}} input: a
// model sometimes wraps its arguments that way (audit B7). No tool has a
// `params` field of its own, so any other input is returned as it is.
func unwrapParams(input json.RawMessage) json.RawMessage {
	var m map[string]json.RawMessage
	if json.Unmarshal(input, &m) != nil || len(m) != 1 {
		return input
	}
	inner, ok := m["params"]
	if !ok || len(inner) == 0 || inner[0] != '{' {
		return input
	}
	return inner
}

// flattenGoal turns a find_ways goal sent as the object apply_changes takes
// ({"kind": "lighter", "plate_id": 5}, or that object as a string) into the
// kind string, keeping its plate_id and date unless the call has its own. The
// model sent the object in 13 of 145 calls, which the schema refused.
func flattenGoal(input json.RawMessage) json.RawMessage {
	var m map[string]json.RawMessage
	if json.Unmarshal(input, &m) != nil || m == nil {
		return input
	}
	raw := m["goal"]
	if len(raw) == 0 {
		return input
	}
	if raw[0] == '"' {
		var str string
		if json.Unmarshal(raw, &str) != nil || !strings.HasPrefix(strings.TrimSpace(str), "{") {
			return input
		}
		raw = json.RawMessage(str)
	}
	var g struct {
		Kind    string          `json:"kind"`
		PlateID json.RawMessage `json:"plate_id"`
		Date    json.RawMessage `json:"date"`
	}
	if !strings.HasPrefix(strings.TrimSpace(string(raw)), "{") || json.Unmarshal(raw, &g) != nil || g.Kind == "" {
		return input
	}
	kind, _ := json.Marshal(g.Kind)
	m["goal"] = kind
	for k, v := range map[string]json.RawMessage{"plate_id": g.PlateID, "date": g.Date} {
		if _, has := m[k]; !has && len(v) > 0 && string(v) != "null" {
			m[k] = v
		}
	}
	out, err := json.Marshal(m)
	if err != nil {
		return input
	}
	return out
}

func schemaErrors(r *gojsonschema.Result) string {
	msgs := make([]string, 0, len(r.Errors()))
	for _, e := range r.Errors() {
		msgs = append(msgs, e.String())
	}
	return strings.Join(msgs, "; ")
}

// ---------------------------------------------------------------------------
// default tool definitions
// ---------------------------------------------------------------------------

func defaultTools(svc Services) []Tool {
	tools := []Tool{
		toolFindFoods(svc),
		toolApplyChanges(svc),
		toolFindAlternatives(svc),
		toolFindWays(svc),
		toolConfirm(svc),
		toolUnlock(svc),
		toolRecordPreference(svc),
	}
	if svc.Presets != nil {
		tools = append(tools, presetTools(svc)...)
	}
	if svc.PlanView != nil {
		tools = append(tools, toolGetPlan(svc))
	}
	if svc.Planner != nil {
		tools = append(tools, toolRegenerate(svc))
	}
	if svc.Undo != nil {
		tools = append(tools, toolUndoLastChange(svc))
	}
	tools = append(tools, recipeTools(svc)...)
	if svc.Finds.Requester != nil {
		tools = append(tools, toolFindRecipe(svc.Finds))
	}
	if svc.Themes.Setter != nil {
		tools = append(tools, toolSetWeekTheme(svc.Themes))
	}
	for i := range tools {
		tools[i].CodeCallable = codeCallableTools[tools[i].Name]
		if tools[i].Name == "undo_last_change" || tools[i].Name == "regenerate" {
			tools[i].Handler = withReport(svc, tools[i].Handler, tools[i].Name == "undo_last_change")
		}
		if tools[i].Name == applyChangesName || tools[i].Name == "undo_last_change" || tools[i].Name == "regenerate" {
			tools[i].Description += reportNote
		}
		if tools[i].Name == "find_ways" || tools[i].Name == "find_alternatives" {
			tools[i].Handler = withIssueSentences(svc, tools[i].Handler)
		}
		if effectTools[tools[i].Name] {
			tools[i].Handler = withIssueBaseline(svc, tools[i].Handler)
		}
	}
	return tools
}

// reportNote documents the report a plan-changing tool returns.
const reportNote = " Also returns report, the computed facts of the change in plain words: tell (the facts the program puts after your text: do not repeat them), and for follow-up questions changed, days, cooking, earlier_warnings_unaffected (a count: do not list them), not_covered."

// --- read tools ---

// --- write tools ---

// quantityInput is the per-eater quantity the plate tools accept.
type quantityInput struct {
	Portions *float64 `json:"portions"`
	Amount   *float64 `json:"amount"`
	Unit     *string  `json:"unit"`
}

func (q quantityInput) empty() bool { return q.Portions == nil && q.Amount == nil && q.Unit == nil }

// component turns the quantity into a plate component. The plate service
// checks it against the food's kind.
func (q quantityInput) component(foodID int64) plate.PlateComponent {
	return plate.PlateComponent{FoodID: foodID, Portions: q.Portions, Amount: q.Amount, Unit: q.Unit}
}

func toolRecordPreference(svc Services) Tool {
	schema := json.RawMessage(`{
      "type":"object",
      "required":["key","value"],
      "properties":{
        "key":{"type":"string","minLength":1,"maxLength":64,"pattern":"^[a-zA-Z0-9_.-]+$"},
        "value":{}
      },
      "additionalProperties":false
    }`)
	return Tool{
		Name:        "record_preference",
		Description: "Persist a single preference key/value into the user's profile (e.g. 'prefers_quick_meals'=true). Overwrites existing key. Returns JSON {recorded:true, key}. A taste statement (likes_thai, hates_coriander = true) applies to this week only and a health statement (allergic_peanuts, celiac, intolerant_lactose = true) is not stored: the user's tap on the chip the app shows makes either permanent. Say it is noted and that the chip lets them keep it.",
		Schema:      schema,
		Handler: func(ctx context.Context, input json.RawMessage) (json.RawMessage, ToolEffect, error) {
			var in struct {
				Key   string          `json:"key"`
				Value json.RawMessage `json:"value"`
			}
			if err := json.Unmarshal(input, &in); err != nil {
				return nil, ToolEffectNone, fmt.Errorf("%w: %v", domain.ErrInvalidInput, err)
			}
			if reservedPreference(in.Key) {
				return nil, ToolEffectNone, fmt.Errorf("%w: %s is kept by plate feedback", domain.ErrAIPreferenceReserved, in.Key)
			}
			var v any
			if err := json.Unmarshal(in.Value, &v); err != nil {
				return nil, ToolEffectNone, fmt.Errorf("%w: value: %v", domain.ErrInvalidInput, err)
			}
			// A health statement is stored only with the user's tap, as a
			// never item (TASTE-8); the chip carries it.
			if word, ok := taste.HealthStatement(in.Key, v); ok {
				return mustJSON(map[string]any{
					"recorded": false, "key": in.Key, "waiting_for_tap": true,
					"statement": map[string]any{"kind": "health", "word": word},
				}), ToolEffectNone, nil
			}
			// A taste statement applies to the current window until the
			// user taps [Always] (TASTE-8, TASTE-10).
			if ref, polarity, ok := taste.PreferenceStatement(in.Key, v); ok && svc.Taste != nil {
				start := todayFrom(ctx)
				if w, found := windowFrom(ctx); found {
					start = w.Start
				}
				if _, _, err := svc.Taste.State(ctx, ref, polarity, taste.ScopeWindow, start); err != nil {
					return nil, ToolEffectNone, err
				}
				return mustJSON(map[string]any{
					"recorded": true, "key": in.Key, "this_window_only": true,
					"statement": map[string]any{"kind": "taste", "level": ref.Level, "key": ref.Key, "polarity": polarity, "window_start": start.Format(time.DateOnly)},
				}), ToolEffectNone, nil
			}
			p, err := svc.Profile.Get(ctx)
			if err != nil {
				return nil, ToolEffectNone, err
			}
			if p.Preferences == nil {
				p.Preferences = map[string]any{}
			}
			p.Preferences[in.Key] = v
			write := func(ctx context.Context) error {
				_, err := svc.Profile.Update(ctx, p)
				return err
			}
			if svc.Tx != nil {
				err = svc.Tx.InTx(ctx, write)
			} else {
				err = write(ctx)
			}
			if err != nil {
				return nil, ToolEffectNone, err
			}
			return mustJSON(map[string]any{"recorded": true, "key": in.Key}), ToolEffectNone, nil
		},
	}
}

// reservedPreference reports whether key is likes or dislikes (or below
// them), which plate feedback owns (D9).
func reservedPreference(key string) bool {
	for _, r := range []string{"likes", "dislikes"} {
		if key == r || strings.HasPrefix(key, r+".") {
			return true
		}
	}
	return false
}

// ---------------------------------------------------------------------------
// helpers shared by handlers
// ---------------------------------------------------------------------------

// guardDate fails with domain.ErrAIPastDate when d is before the chat's
// today: past days are read-only for the agent (D7). Every plan-writing
// tool checks the dates it writes.
func guardDate(ctx context.Context, d time.Time) error {
	today := todayFrom(ctx)
	if d.Before(today) {
		return fmt.Errorf("%w: %s is before today (%s)", domain.ErrAIPastDate, d.Format(time.DateOnly), today.Format(time.DateOnly))
	}
	return nil
}

// guardPlateDate is guardDate on the date of plate id.
func guardPlateDate(ctx context.Context, svc Services, id int64) error {
	p, err := svc.Plates.Get(ctx, id)
	if err != nil {
		return err
	}
	return guardDate(ctx, p.Date)
}

// componentOnPlate returns the component id with its plate (food names
// filled) after guardDate on the plate's date.
func componentOnPlate(ctx context.Context, svc Services, id int64) (*plate.Plate, *plate.PlateComponent, error) {
	c, err := svc.Plates.GetComponent(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	p, err := svc.Plates.Get(ctx, c.PlateID)
	if err != nil {
		return nil, nil, err
	}
	if err := guardDate(ctx, p.Date); err != nil {
		return nil, nil, err
	}
	pc, err := componentByID(p, id)
	return p, pc, err
}

// slotName is the slot's i18n name key, the slot's display name in a change
// line.
func slotName(ctx context.Context, svc Services, id int64) (string, error) {
	t, err := svc.Slots.Get(ctx, id)
	if err != nil {
		return "", err
	}
	return t.NameKey, nil
}

// guardComponentDate is guardDate on the date of the component's plate.
func guardComponentDate(ctx context.Context, svc Services, id int64) error {
	pc, err := svc.Plates.GetComponent(ctx, id)
	if err != nil {
		return err
	}
	return guardPlateDate(ctx, svc, pc.PlateID)
}

// defaultKeepDays reads plan.default_keep_days.
func defaultKeepDays(ctx context.Context, svc Services) (int, error) {
	return plate.IntSetting(ctx, svc.Settings, settings.KeyPlanDefaultKeepDays)
}

func round1(v float64) float64 {
	return math.Round(v*10) / 10
}

// plateComponentMap renders a component. Quantities are per eater.
func plateComponentMap(pc *plate.PlateComponent) map[string]any {
	out := map[string]any{
		"id": pc.ID, "plate_id": pc.PlateID, "food_id": pc.FoodID,
		"sort_order": pc.SortOrder, "name": food.Data(pc.FoodName),
	}
	if pc.FoodRole != nil && *pc.FoodRole != "" {
		out["role"] = *pc.FoodRole
	}
	if pc.Portions != nil {
		out["portions"] = *pc.Portions
	}
	if pc.Amount != nil {
		out["amount"] = *pc.Amount
	}
	if pc.Unit != nil {
		out["unit"] = *pc.Unit
	}
	if pc.Grams != nil {
		out["grams"] = *pc.Grams
	}
	if pc.GramsSource != nil {
		out["grams_source"] = *pc.GramsSource
	}
	if pc.CookSessionID != nil {
		out["session_id"] = *pc.CookSessionID
	}
	return out
}

// lastComponent returns the plate's component with the highest sort order:
// the one AddComponent appended.
func lastComponent(p *plate.Plate) *plate.PlateComponent {
	var last *plate.PlateComponent
	for i := range p.Components {
		if last == nil || p.Components[i].SortOrder >= last.SortOrder {
			last = &p.Components[i]
		}
	}
	return last
}

// componentByID returns the plate's component id, or an error wrapping
// domain.ErrNotFound when the plate does not hold it.
func componentByID(p *plate.Plate, id int64) (*plate.PlateComponent, error) {
	for i := range p.Components {
		if p.Components[i].ID == id {
			return &p.Components[i], nil
		}
	}
	return nil, fmt.Errorf("%w: plate_component %d on plate %d", domain.ErrNotFound, id, p.ID)
}

func mustJSON(v any) json.RawMessage {
	b, err := json.Marshal(v)
	if err != nil {
		panic(fmt.Sprintf("agent tools: json.Marshal: %v", err))
	}
	return b
}

// searchPage keeps the foods of res whose name or tags match every word of
// search (folded, synonyms expanded: diet.SearchAlternatives) and cuts the
// page. The order of res is kept.
func searchPage(res *food.ListResult, search string, limit, offset int) *food.ListResult {
	var words [][]diet.Alt
	for _, w := range strings.Fields(search) {
		words = append(words, diet.SearchAlternatives(w))
	}
	var hits []food.Food
	for _, f := range res.Items {
		hay := diet.Fold(f.Name + " " + strings.Join(f.Tags, " "))
		ok := true
		for _, alts := range words {
			if !diet.MatchesWord(hay, alts) {
				ok = false
				break
			}
		}
		if ok {
			hits = append(hits, f)
		}
	}
	total := len(hits)
	if limit <= 0 {
		limit = 50
	}
	if offset > len(hits) {
		offset = len(hits)
	}
	hits = hits[offset:]
	if len(hits) > limit {
		hits = hits[:limit]
	}
	return &food.ListResult{Items: hits, Total: total}
}

// sessionIDOf lists the cook session a component eats from (none for a leaf).
func sessionIDOf(pc *plate.PlateComponent) []int64 {
	if pc == nil || pc.CookSessionID == nil {
		return nil
	}
	return []int64{*pc.CookSessionID}
}

// effectTools are the tools whose result carries an `after` block; they get
// the window's issues snapshotted before they run.
var effectTools = map[string]bool{
	"confirm": true, "unlock": true, "regenerate": true, "apply_preset": true,
}

// withIssueSentences gives every new_issues entry of a find_ways or
// find_alternatives result a ready sentence ("said") that names the dish and
// the meals, so the reply need not work out which days a warning is about.
func withIssueSentences(svc Services, h ToolHandler) ToolHandler {
	return func(ctx context.Context, in json.RawMessage) (json.RawMessage, ToolEffect, error) {
		out, eff, err := h(ctx, in)
		w, ok := windowFrom(ctx)
		if err != nil || !ok || svc.State == nil {
			return out, eff, err
		}
		var obj map[string]any
		if json.Unmarshal(out, &obj) != nil {
			return out, eff, err
		}
		st, serr := svc.State(ctx, w, todayFrom(ctx))
		if serr != nil {
			return out, eff, err
		}
		changed := false
		for _, key := range []string{"ways", "offer", "alternatives"} {
			list, _ := obj[key].([]any)
			for _, e := range list {
				m, _ := e.(map[string]any)
				issues, _ := m["new_issues"].([]any)
				for _, x := range issues {
					im, _ := x.(map[string]any)
					raw, merr := json.Marshal(im)
					var is planning.Issue
					if merr != nil || json.Unmarshal(raw, &is) != nil || is.Code == "" {
						continue
					}
					im["said"], _ = issueSentence(is, st)
					changed = true
				}
			}
		}
		if !changed {
			return out, eff, err
		}
		if b, merr := json.Marshal(obj); merr == nil {
			return b, eff, err
		}
		return out, eff, err
	}
}
