package agent

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/domain"
	"github.com/jaltszeimer/plantry/backend/internal/domain/llm"
	"github.com/jaltszeimer/plantry/backend/internal/domain/theme"
)

type themeSetter struct{}

func (themeSetter) Set(context.Context, time.Time, theme.Theme) (theme.Result, error) {
	return theme.Result{}, nil
}

// Every tool the chat can register has a describer: a new tool without one
// would show as the generic step by accident.
func TestDescribers_CoverEveryRegisteredTool(t *testing.T) {
	t.Parallel()
	tools := defaultTools(Services{
		FoodRules: struct{ FoodRuleOffers }{},
		Presets:   struct{ PresetService }{},
		PlanView:  struct{ PlanReader }{},
		Planner:   struct{ Planner }{},
		Undo:      &Changes{},
		Recipes:   RecipeTools{Changes: struct{ RecipeChanger }{}, Attributes: struct{ AttributeSetter }{}},
		Finds:     FindTools{Requester: struct{ FindRequester }{}},
		Themes:    ThemeTools{Setter: themeSetter{}},
	})
	require.NotEmpty(t, tools)
	for _, tool := range tools {
		_, ok := describers[tool.Name]
		assert.True(t, ok, "tool %s has no step describer", tool.Name)
	}
	for name := range describers {
		found := false
		for _, tool := range tools {
			found = found || tool.Name == name
		}
		assert.True(t, found, "describer %s names no registered tool", name)
	}
}

func TestDescribe(t *testing.T) {
	t.Parallel()
	issue := `{"rule":"S2","code":"day_energy","severity":"soft","date":"2026-11-24","params":{"kcal":1500},"options":[{"op":"x"}]}`
	cases := []struct {
		name         string
		tool         string
		in, out      string
		err          error
		kind         llm.StepKind
		key          string
		status       llm.StepStatus
		params       map[string]any
		messageKey   string
		newIssues    int
		resolvedLeft int
	}{
		{
			name: "plan window default", tool: "get_plan", in: `{}`, out: `{"window":{"start":"2026-11-23","end":"2026-11-29"},"cells":[]}`,
			kind: llm.StepRead, key: "read_plan", status: llm.StepOK, params: map[string]any{"from": "2026-11-23", "to": "2026-11-29"},
		},
		{
			name: "plan range", tool: "get_plan", in: `{"from":"2026-11-24","to":"2026-11-25"}`, out: `{"window":{"start":"2026-11-23","end":"2026-11-29"}}`,
			kind: llm.StepRead, key: "read_plan", status: llm.StepOK, params: map[string]any{"from": "2026-11-24", "to": "2026-11-25"},
		},
		{
			name: "find foods with query", tool: "find_foods", in: `{"search":"chili"}`, out: `{"items":[],"total":4}`,
			kind: llm.StepRead, key: "find_foods", status: llm.StepOK, params: map[string]any{"query": "chili", "count": 4},
		},
		{
			name: "find foods without query", tool: "find_foods", in: `{"roles":["main"]}`, out: `{"items":[],"total":12}`,
			kind: llm.StepRead, key: "find_foods", status: llm.StepOK, params: map[string]any{"count": 12},
		},
		{
			name: "find recipe", tool: "find_recipe", in: `{"dish":"Lasagne"}`, out: `{"started":true}`,
			kind: llm.StepRead, key: "find_recipe", status: llm.StepOK, params: map[string]any{"query": "Lasagne"},
		},
		{
			name: "alternatives", tool: "find_alternatives", in: `{}`, out: `{"alternatives":[{},{},{}]}`,
			kind: llm.StepRead, key: "find_alternatives", status: llm.StepOK, params: map[string]any{"count": 3},
		},
		{
			name: "ways", tool: "find_ways", in: `{}`, out: `{"ways":[{}]}`,
			kind: llm.StepRead, key: "find_ways", status: llm.StepOK, params: map[string]any{"count": 1},
		},
		{name: "settings", tool: "list_presets", in: `{}`, out: `{}`, kind: llm.StepRead, key: "read_settings", status: llm.StepOK},
		{
			name: "apply saved keeps rule codes", tool: "apply_changes", in: `{"ops":[{"op":"add"},{"op":"remove"}]}`,
			out:  `{"dry_run":false,"saved":true,"after":{"issues":{"new":[` + issue + `],"resolved":[` + issue + `]}}}`,
			kind: llm.StepWrite, key: "apply_changes", status: llm.StepOK, params: map[string]any{"count": 2}, newIssues: 1, resolvedLeft: 1,
		},
		{
			name: "apply dry run is a check", tool: "apply_changes", in: `{"ops":[{}],"dry_run":true}`, out: `{"dry_run":true,"saved":false}`,
			kind: llm.StepCheck, key: "apply_changes_preview", status: llm.StepPreview, params: map[string]any{"count": 1},
		},
		{
			name: "apply refused", tool: "apply_changes", in: `{"ops":[{}]}`, out: `{"dry_run":false,"saved":false,"refused":"x"}`,
			kind: llm.StepWrite, key: "apply_changes", status: llm.StepError, params: map[string]any{"count": 1}, messageKey: "error.ai.refused",
		},
		{
			name: "apply error", tool: "apply_changes", in: `{"ops":[{}]}`, err: domain.ErrInvalidInput,
			kind: llm.StepWrite, key: "apply_changes", status: llm.StepError, params: map[string]any{"count": 1}, messageKey: errorMessageKey(domain.ErrInvalidInput),
		},
		{
			name: "regenerate week", tool: "regenerate", in: `{"kind":"window"}`, out: `{"status":"ok"}`,
			kind: llm.StepWrite, key: "regenerate", status: llm.StepOK, params: map[string]any{"scope": "window"},
		},
		{
			name: "regenerate day partial", tool: "regenerate", in: `{"kind":"day","date":"2026-11-24"}`, out: `{"status":"partial"}`,
			kind: llm.StepWrite, key: "regenerate", status: llm.StepPartial, params: map[string]any{"scope": "day", "date": "2026-11-24"},
		},
		{
			name: "regenerate failed", tool: "regenerate", in: `{"kind":"window"}`, out: `{"status":"error","error_key":"error.ai.timeout"}`,
			kind: llm.StepWrite, key: "regenerate", status: llm.StepError, params: map[string]any{"scope": "window"}, messageKey: "error.ai.timeout",
		},
		{name: "confirm", tool: "confirm", in: `{}`, out: `{}`, kind: llm.StepWrite, key: "confirm", status: llm.StepOK},
		{name: "recipe", tool: "edit_recipe", in: `{}`, out: `{}`, kind: llm.StepWrite, key: "recipe", status: llm.StepOK},
		{
			name: "recipe save blocked", tool: "edit_recipe", in: `{}`, out: `{"saved":false}`,
			kind: llm.StepWrite, key: "recipe", status: llm.StepError, messageKey: "error.ai.refused",
		},
		{
			name: "recipe variant saved", tool: "create_variant", in: `{}`, out: `{"saved":true}`,
			kind: llm.StepWrite, key: "recipe", status: llm.StepOK,
		},
		{
			name: "attributes blocked", tool: "set_recipe_attributes", in: `{}`, out: `{"saved":false}`,
			kind: llm.StepWrite, key: "recipe", status: llm.StepError, messageKey: "error.ai.refused",
		},
		{
			name: "apply refused dry run", tool: "apply_changes", in: `{"ops":[{}],"dry_run":true}`, out: `{"dry_run":true,"saved":false,"refused":"x"}`,
			kind: llm.StepCheck, key: "apply_changes_preview", status: llm.StepError, params: map[string]any{"count": 1}, messageKey: "error.ai.refused",
		},
		{
			name: "cut off", tool: "edit_recipe", in: `{}`, err: ErrCutOff,
			kind: llm.StepWrite, key: "recipe", status: llm.StepError, messageKey: "error.ai.cut_off",
		},
		{name: "unknown tool", tool: "brand_new_tool", in: `{}`, out: `{}`, kind: llm.StepOther, key: "other", status: llm.StepOK},
		{
			name: "unknown tool error", tool: "brand_new_tool", in: `{}`, err: ErrToolNotFound,
			kind: llm.StepOther, key: "other", status: llm.StepError, messageKey: "error.ai.tool_not_found",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			f := describe(c.tool, json.RawMessage(c.in), json.RawMessage(c.out), c.err)
			assert.Equal(t, c.tool, f.Tool)
			assert.Equal(t, c.kind, f.Kind)
			assert.Equal(t, c.key, f.TextKey)
			assert.Equal(t, c.status, f.Status)
			assert.Equal(t, c.messageKey, f.MessageKey)
			want := c.params
			if want == nil {
				want = map[string]any{}
			}
			assert.Equal(t, want, f.Params)
			if c.newIssues == 0 && c.resolvedLeft == 0 {
				assert.Nil(t, f.Issues)
				return
			}
			require.NotNil(t, f.Issues)
			require.Len(t, f.Issues.New, c.newIssues)
			require.Len(t, f.Issues.Resolved, c.resolvedLeft)
			// Rule and code survive for the client's wording; options do not.
			var is map[string]any
			require.NoError(t, json.Unmarshal(f.Issues.New[0], &is))
			assert.Equal(t, "S2", is["rule"])
			assert.Equal(t, "day_energy", is["code"])
			assert.NotContains(t, is, "options")
		})
	}
}

// The describer runs on the raw result, so the rule codes the model never
// sees (plainRules) are still in the fact.
func TestDescribe_RunsBeforePlainRules(t *testing.T) {
	t.Parallel()
	raw := json.RawMessage(`{"dry_run":false,"after":{"issues":{"new":[{"rule":"H5","code":"meat_days","severity":"violation","params":{}}],"resolved":[]}}}`)
	assert.NotContains(t, string(plainRules(raw)), `"code"`)
	f := describe("apply_changes", json.RawMessage(`{"ops":[{}]}`), raw, nil)
	require.NotNil(t, f.Issues)
	assert.Contains(t, string(f.Issues.New[0]), `"code":"meat_days"`)
}

func TestDescribe_ErrorWithoutKnownKey(t *testing.T) {
	t.Parallel()
	f := describe("get_plan", nil, nil, errors.New("boom"))
	assert.Equal(t, llm.StepError, f.Status)
	assert.Equal(t, "error.server", f.MessageKey)
	assert.Equal(t, "read_plan", f.TextKey)
}
