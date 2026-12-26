package planning

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// The meat guard never buys less meat with one more dish that repeats the
// weeks before, also where a small library relaxes the rule to a warning.
func TestGuardKeepsVarietyRepeats(t *testing.T) {
	ev := func(meat float64, repeats int) Evaluation {
		e := Evaluation{Week: &WeekEval{MeatG: meat}}
		for range repeats {
			e.Issues = append(e.Issues, issue("H8", CodeVarietyRelaxed, SeverityWarning))
		}
		return e
	}
	assert.False(t, guardKeeps(ev(400, 1), ev(300, 2), nil, nil, swapMeat), "one more repeat")
	assert.True(t, guardKeeps(ev(400, 1), ev(300, 1), nil, nil, swapMeat), "a repeat swapped for another")
	assert.True(t, guardKeeps(ev(400, 2), ev(300, 1), nil, nil, swapMeat), "one repeat less")
}
