package handlers_test

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A batch on four lunches in a row is over the weekly dish limit (S8, 3) until
// the lunch asks for four days of one dish: then neither the write nor the board
// reports it, and one lunch more counts again as every meal past the limit does.
func TestPlates_LunchesOfARunAreNoDishRepeats(t *testing.T) {
	a := newEditAPI(t)
	a.exec(`UPDATE foods SET keep_days = 5 WHERE id = ?`, a.chili)
	plate, _ := a.plateOn(tue, a.lunch, a.chili)
	copyTo := func(slot int64, dates ...string) []map[string]any {
		var fresh []map[string]any
		for _, d := range dates {
			code, body := a.do(http.MethodPost, fmt.Sprintf("/api/plates/%d/copy", plate),
				fmt.Sprintf(`{"cells":[{"date":%q,"slot_id":%d}],"as":"leftover"}`, d, slot))
			require.Equal(t, http.StatusCreated, code, body)
			news, _ := issuesOf(t, body)
			fresh = append(fresh, news...)
		}
		return repeats(fresh)
	}
	board := func() []map[string]any {
		var out []map[string]any
		for _, is := range a.boardSoft() {
			out = append(out, is.(map[string]any))
		}
		return repeats(out)
	}
	a.exec(`UPDATE time_slots SET same_dish_days = 4 WHERE id = ?`, a.lunch)
	assert.Empty(t, copyTo(a.lunch, wedDay, "2030-01-10", "2030-01-11"), "four lunches of a run")
	assert.Empty(t, board())

	a.exec(`UPDATE time_slots SET same_dish_days = 0 WHERE id = ?`, a.lunch)
	require.Len(t, board(), 1)
	assert.EqualValues(t, 4, board()[0]["params"].(map[string]any)["meals"])

	a.exec(`UPDATE time_slots SET same_dish_days = 4 WHERE id = ?`, a.lunch)
	assert.Empty(t, copyTo(a.dinner, tue, wedDay, "2030-01-10"), "three dinners count and are within the limit")
	fresh := copyTo(a.dinner, "2030-01-11")
	require.Len(t, fresh, 1)
	assert.EqualValues(t, 4, fresh[0]["params"].(map[string]any)["meals"], "only the dinners")
}

func repeats(issues []map[string]any) []map[string]any {
	var out []map[string]any
	for _, is := range issues {
		if is["code"] == "dish_repeats_exceeded" {
			out = append(out, is)
		}
	}
	return out
}
