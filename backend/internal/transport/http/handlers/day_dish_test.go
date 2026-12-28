package handlers_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// With a dish on one meal a day (plan.max_dish_meals_per_day), a second meal
// of it is reported by the write and shown on the board as a hint; at the
// default nothing is.
func TestEditIssues_TheSameDishTwiceOnADay(t *testing.T) {
	a := newEditAPI(t)
	hints := func(issues []map[string]any) []map[string]any {
		var out []map[string]any
		for _, is := range issues {
			if is["code"] == "dish_repeats_in_day" {
				out = append(out, is)
			}
		}
		return out
	}
	a.placeOn(mon, a.lunch, a.chili)
	id, fresh := a.placeOn(mon, a.dinner, a.chili)
	assert.Empty(t, hints(fresh), "three meals a day are the default")

	a.exec(`INSERT INTO app_settings (key, value) VALUES ('plan.max_dish_meals_per_day', '1')`)
	var board []map[string]any
	for _, is := range a.boardSoft() {
		board = append(board, is.(map[string]any))
	}
	board = hints(board)
	require.Len(t, board, 1)
	assert.Equal(t, "S12", board[0]["rule"])
	assert.Equal(t, mon, board[0]["date"])
	assert.EqualValues(t, a.dinner, board[0]["slot_id"])
	assert.EqualValues(t, id, board[0]["plate_id"])
	assert.Equal(t, map[string]any{"food_id": float64(a.chili), "name": "Chili", "meals": 2.0, "max": 1.0}, board[0]["params"])

	a.placeOn(tue, a.lunch, a.curry)
	_, fresh = a.placeOn(tue, a.dinner, a.curry)
	require.Len(t, hints(fresh), 1, "the write names it")
	assert.Equal(t, tue, hints(fresh)[0]["date"])
}
