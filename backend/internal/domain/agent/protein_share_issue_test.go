package agent

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/domain/planning"
)

// A day issue of a protein goal given as a share of calories has the params of
// a g per kg goal (planning TestEvaluate_S3ProteinBelowTarget), so the readers
// state the minimum and see a worse day as worse, in both languages.
func TestProteinShareDayIssue_RendersAndWorsens(t *testing.T) {
	t.Parallel()
	issue := func(g float64) planning.Issue {
		return planning.Issue{
			Rule: "S3", Code: planning.CodeProteinLow, Severity: planning.SeveritySoft, Date: "2026-11-07",
			Params: map[string]any{"protein_g": g, "target_g": 150.0, "min_g": 135.0, "protein_pct": 14.0},
		}
	}
	en, de := issueSentence(issue(100), planning.State{})
	assert.Contains(t, en, "has 100 g protein; the minimum is 135 g.")
	assert.Contains(t, de, "hat 100 g Eiweiß; das Minimum sind 135 g.")

	b, ok := planning.Badness(issue(100))
	require.True(t, ok)
	assert.InDelta(t, 35, b, 1e-9)
	assert.True(t, planning.Worsened(issue(120), issue(90)), "30 g under is worse than 15 g under")
	assert.False(t, planning.Worsened(issue(90), issue(120)))
}
