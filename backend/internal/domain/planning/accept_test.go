package planning_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/domain/planning"
)

func idPtr(v int64) *int64 { return &v }

func h2(date string, count int) planning.Issue {
	return planning.Issue{
		Rule: "H2", Code: planning.CodeTooManyCookOccasions, Severity: planning.SeverityViolation,
		Date: date, Params: map[string]any{"count": count, "max": 1},
	}
}

func h8(date string, slot, food, session int64) planning.Issue {
	return planning.Issue{
		Rule: "H8", Code: planning.CodeVarietyRepeat, Severity: planning.SeverityViolation,
		Date: date, SlotID: idPtr(slot), SessionID: idPtr(session), Params: map[string]any{"food_id": food, "last_eaten": "2030-01-01"},
	}
}

func belowBand(date string, kcal float64) planning.Issue {
	return planning.Issue{
		Rule: "S2", Code: planning.CodeKcalBelowBand, Severity: planning.SeveritySoft,
		Date: date, Params: map[string]any{"kcal": kcal, "band_low_kcal": 1800.0},
	}
}

func accepted(issues ...planning.Issue) planning.Accepted {
	acc := planning.Accepted{}
	for _, is := range issues {
		a := planning.Accept(is)
		acc[a.Key] = a
	}
	return acc
}

// The key names the rule and its cause, never a row id, and reads the same
// from the checker's issue and from the JSON the plan API sent.
func TestAcceptKey_CauseWithoutRowIDs(t *testing.T) {
	is := h8("2030-01-07", 3, 12, 40)
	assert.Equal(t, "H8|variety_repeat|2030-01-07|3|12", planning.AcceptKey(is))

	moved := h8("2030-01-07", 3, 12, 41)
	moved.PlateID = idPtr(9)
	assert.Equal(t, planning.AcceptKey(is), planning.AcceptKey(moved), "a new batch or plate id is the same break")
	assert.NotEqual(t, planning.IssueKey(is), planning.IssueKey(moved), "IssueKey tells them apart")

	assert.NotEqual(t, planning.AcceptKey(is), planning.AcceptKey(h8("2030-01-07", 3, 13, 40)), "another dish")
	assert.NotEqual(t, planning.AcceptKey(is), planning.AcceptKey(h8("2030-01-08", 3, 12, 40)), "another day")
	assert.NotEqual(t, planning.AcceptKey(is), planning.AcceptKey(h8("2030-01-07", 2, 12, 40)), "another meal")

	raw, err := json.Marshal(is)
	require.NoError(t, err)
	var sent planning.Issue
	require.NoError(t, json.Unmarshal(raw, &sent))
	assert.Equal(t, planning.AcceptKey(is), planning.AcceptKey(sent), "as the API sent it")

	assert.Equal(t, "H2|too_many_cook_occasions|2030-01-07|0", planning.AcceptKey(h2("2030-01-07", 2)), "the count is the level, not the key")
	s8 := planning.Issue{Rule: "S8", Code: planning.CodeDishRepeats, Params: map[string]any{"food_id": int64(12), "meals": 4, "max": 3}}
	assert.Equal(t, planning.IssueKey(s8), planning.AcceptKey(s8), "a week rule about a dish: the dish")
}

func TestAccepted_CoversUntilWorseByAStep(t *testing.T) {
	acc := accepted(h2("2030-01-07", 2), belowBand("2030-01-08", 1500), h8("2030-01-07", 3, 12, 40))

	assert.True(t, acc.Covers(h2("2030-01-07", 2)), "the same break")
	assert.False(t, acc.Covers(h2("2030-01-07", 3)), "a third cooking time asks again")
	assert.False(t, acc.Covers(h2("2030-01-08", 2)), "another day was never accepted")

	assert.True(t, acc.Covers(belowBand("2030-01-08", 1500)))
	assert.True(t, acc.Covers(belowBand("2030-01-08", 1470)), "30 kcal further under is the same break")
	assert.True(t, acc.Covers(belowBand("2030-01-08", 1700)), "less bad than accepted")
	assert.False(t, acc.Covers(belowBand("2030-01-08", 1450)), "a real step worse (50 kcal) asks again")

	assert.True(t, acc.Covers(h8("2030-01-07", 3, 12, 99)), "a rule without a measure: the same cause")
	assert.False(t, acc.Covers(h8("2030-01-07", 3, 13, 40)), "another dish asks again")
	assert.False(t, planning.Accepted(nil).Covers(h2("2030-01-07", 2)), "nothing accepted")
}

func TestAccepted_DiffLeavesOutWhatWasAccepted(t *testing.T) {
	day := "2030-01-07"
	acc := accepted(h2(day, 3), h8(day, 3, 12, 40))

	// Worse than before, but within what was accepted (3 cooking times).
	d := acc.Diff([]planning.Issue{h2(day, 2)}, []planning.Issue{h2(day, 3)})
	assert.Empty(t, d.Worsened)
	assert.Len(t, planning.DiffIssues([]planning.Issue{h2(day, 2)}, []planning.Issue{h2(day, 3)}).Worsened, 1, "without the acceptance it is reported")
	// Past what was accepted.
	d = acc.Diff([]planning.Issue{h2(day, 3)}, []planning.Issue{h2(day, 4)})
	require.Len(t, d.Worsened, 1)
	assert.Equal(t, 4, d.Worsened[0].After.Params["count"])

	// The same break under a new batch id is not new.
	d = acc.Diff([]planning.Issue{h8(day, 3, 12, 40)}, []planning.Issue{h8(day, 3, 12, 41)})
	assert.Empty(t, d.New)
	// A break that was not open before is new: the acceptance is an older one's.
	d = acc.Diff(nil, []planning.Issue{h8(day, 3, 12, 41)})
	assert.Len(t, d.New, 1)
	// Another cause is new.
	d = acc.Diff([]planning.Issue{h8(day, 3, 12, 40)}, []planning.Issue{h8(day, 3, 12, 40), h8(day, 3, 13, 42)})
	require.Len(t, d.New, 1)
	assert.EqualValues(t, 13, d.New[0].Params["food_id"])
}
