package planning

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// A run keeps an accepted break only when it leaves it no worse than it was
// at the start and no worse than what the user accepted.
func TestKeptAccepted_NoWorseThanStartNorThanAccepted(t *testing.T) {
	cooks := func(n int) Issue {
		return Issue{Rule: "H2", Code: CodeTooManyCookOccasions, Date: "2030-01-07", Params: map[string]any{"count": n, "max": 1}}
	}
	at := func(n int) Accepted {
		a := Accept(cooks(n))
		return Accepted{a.Key: a}
	}

	assert.True(t, keptAccepted(at(2), []Issue{cooks(2)}, cooks(2)), "as it was")
	assert.True(t, keptAccepted(at(3), []Issue{cooks(3)}, cooks(2)), "better than it was")
	assert.False(t, keptAccepted(at(3), []Issue{cooks(2)}, cooks(3)),
		"accepted at three, but the day had two: the run added the third")
	assert.False(t, keptAccepted(at(2), []Issue{cooks(3)}, cooks(3)), "worse than accepted")
	assert.False(t, keptAccepted(at(2), nil, cooks(2)), "not open before the run: the run opened it")
	assert.False(t, keptAccepted(nil, []Issue{cooks(2)}, cooks(2)), "not accepted")
}
