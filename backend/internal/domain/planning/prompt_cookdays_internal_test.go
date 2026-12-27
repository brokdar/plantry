package planning

import (
	"flag"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/domain/profile"
)

var updatePrompt = flag.Bool("update-prompt", false, "rewrite testdata/prompt_default.golden")

// The golden is the pw week's planner prompt as it was before cooking days
// (`go test ./internal/domain/planning -run TestRenderPrompt_DefaultHouseholdIsUnchanged -update-prompt`):
// a household that cooks every day, with or without the setting stored, gets
// it byte for byte.
func TestRenderPrompt_DefaultHouseholdIsUnchanged(t *testing.T) {
	in := pwInput(pwLibrary)
	path := "testdata/prompt_default.golden"
	if *updatePrompt {
		require.NoError(t, os.MkdirAll("testdata", 0o755))
		require.NoError(t, os.WriteFile(path, []byte(RenderPrompt(in)), 0o600))
	}
	want, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, string(want), RenderPrompt(in))
	in.State.Profile.CookDays = profile.EveryDay
	assert.Equal(t, string(want), RenderPrompt(in), "all seven days is the prompt without the setting")
}

// A household that cooks on some days only is told which, in the rule the
// checker holds it to and in the settings.
func TestRenderPrompt_NamesTheCookingDays(t *testing.T) {
	in := pwInput(pwLibrary)
	in.State.Profile.CookDays = pwSunWed
	p := RenderPrompt(in)
	assert.Contains(t, p, "H2 at most 1 cooking time(s) per day")
	assert.Contains(t, p, "H2 cook only on Wednesday and Sunday (no_cooking_day)")
	assert.Equal(t, 1, strings.Count(p, "Wednesday and Sunday"), "named once, in the H2 rule")
}
