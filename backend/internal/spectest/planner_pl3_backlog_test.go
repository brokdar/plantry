//go:build spectest && backlog_pl3

// Backlog: #283. The planner does not meet this rule yet, so it builds only
// with -tags spectest,backlog_pl3 (scripts/check-spec-backlog.sh): remove the tag
// and this line in the PR that makes it pass.

package spectest

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// PL3: at least 6 of 7 days inside the day band (gated on feasible weeks; the
// feasibility pre-check PL6 is not implemented, so every week is counted).
func TestPL3_PlannerMatrixDaysInBand(t *testing.T) {
	for _, c := range allPlans(t) {
		t.Run(c.HH+"/"+c.Start, func(t *testing.T) {
			assert.GreaterOrEqual(t, c.InBand, 6, "%d of %d days in band", c.InBand, c.Days)
		})
	}
}
