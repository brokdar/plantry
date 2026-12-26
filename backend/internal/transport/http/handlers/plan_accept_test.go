package handlers_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/testhelper/testsvc"
)

// The user may accept a break of a rule: it stays on the plan, marked
// accepted, and asks again only when it gets worse or opens anew. The week
// of the tests starts on Sat 2030-01-05; the household cooks once a day.

const week = "2030-01-05"

// twoCooksOnMonday plans Chili for Mon dinner and Curry for Mon lunch and
// returns the lunch plate and the H2 issue the second add reported.
func (a *editAPI) twoCooksOnMonday() (lunch int64, h2 map[string]any) {
	a.t.Helper()
	a.plateOn(mon, a.dinner, a.chili)
	code, body := a.do(http.MethodPost, "/api/plates",
		fmt.Sprintf(`{"date":%q,"slot_id":%d,"components":[{"food_id":%d,"portions":1}]}`, mon, a.lunch, a.curry))
	require.Equal(a.t, http.StatusCreated, code, body)
	fresh, _ := issuesOf(a.t, body)
	requireH2(a.t, fresh, mon, 2)
	return int64(body["id"].(float64)), fresh[0]
}

// accept posts issue to the accept or unaccept endpoint.
func (a *editAPI) accept(verb string, issue map[string]any) (int, map[string]any) {
	a.t.Helper()
	raw, err := json.Marshal(map[string]any{"start": week, "issue": issue})
	require.NoError(a.t, err)
	return a.do(http.MethodPost, "/api/plan/issues/"+verb, string(raw))
}

// mondayH2 is Monday's "too many cooking times" as GET /api/plan shows it.
func (a *editAPI) mondayH2() map[string]any {
	a.t.Helper()
	for _, it := range a.boardIssues() {
		is := it.(map[string]any)
		if is["code"] == "too_many_cook_occasions" && is["date"] == mon {
			return is
		}
	}
	a.t.Fatal("Monday has no H2")
	return nil
}

func (a *editAPI) acceptRows() int {
	a.t.Helper()
	var n int
	require.NoError(a.t, a.db.QueryRow(`SELECT count(*) FROM plan_issue_accepts`).Scan(&n))
	return n
}

func TestPlanAccept_StaysAcceptedUntilWorse(t *testing.T) {
	a := newEditAPI(t)
	_, h2 := a.twoCooksOnMonday()
	assert.Equal(t, false, a.mondayH2()["accepted"], "every board issue says whether it is accepted")

	code, body := a.accept("accept", h2)
	require.Equal(t, http.StatusOK, code, body)
	assert.Equal(t, map[string]any{"accepted": true}, body)
	code, body = a.accept("accept", h2)
	require.Equal(t, http.StatusOK, code, "accepting twice is the same as once: %v", body)
	assert.Equal(t, 1, a.acceptRows())
	got := a.mondayH2()
	assert.Equal(t, true, got["accepted"])
	assert.Equal(t, map[string]any{"count": float64(2), "max": float64(1)}, got["params"], "it stays visible as it is")

	// Edits that leave the break as it is do not report it again.
	tuePlate, _ := a.plateOn(tue, a.dinner, a.soup)
	code, body = a.do(http.MethodPut, fmt.Sprintf("/api/plates/%d", tuePlate), `{"note":"with bread"}`)
	require.Equal(t, http.StatusOK, code, body)
	fresh, worse := issuesOf(t, body)
	assert.Empty(t, fresh)
	assert.Empty(t, worse)
	assert.Equal(t, true, a.mondayH2()["accepted"], "still accepted after an unrelated edit")

	// A third cooking time on the day is worse than what was accepted.
	code, body = a.do(http.MethodPost, "/api/plates",
		fmt.Sprintf(`{"date":%q,"slot_id":%d,"components":[{"food_id":%d,"portions":1}]}`, mon, a.breakfast, a.soup))
	require.Equal(t, http.StatusCreated, code, body)
	fresh, worse = issuesOf(t, body)
	assert.Empty(t, fresh)
	requireH2(t, worse, mon, 3)
	assert.Equal(t, false, a.mondayH2()["accepted"], "the worse break asks again")

	// Back at what was accepted (the Undo of that add), it is accepted again.
	code, body = a.do(http.MethodDelete, fmt.Sprintf("/api/plates/%d", int64(body["id"].(float64))), "")
	require.Equal(t, http.StatusOK, code, body)
	assert.Equal(t, true, a.mondayH2()["accepted"])

	// Un-accept: the Undo of Keep. Twice is the same as once.
	for range 2 {
		code, body = a.accept("unaccept", h2)
		require.Equal(t, http.StatusOK, code, body)
		assert.Equal(t, map[string]any{"accepted": false}, body)
	}
	assert.Equal(t, false, a.mondayH2()["accepted"])
	assert.Zero(t, a.acceptRows())
}

// The posted issue only names the break. What is accepted is the plan's own
// issue as it stands, so a copy without its numbers (or an old one) cannot
// store a level the plan does not have.
func TestPlanAccept_LevelComesFromThePlanNotTheBody(t *testing.T) {
	a := newEditAPI(t)
	a.twoCooksOnMonday()

	code, body := a.do(http.MethodPost, "/api/plan/issues/accept",
		`{"start":"2030-01-05","issue":{"rule":"H2","code":"too_many_cook_occasions","date":"2030-01-07"}}`)
	require.Equal(t, http.StatusOK, code, body)
	assert.Equal(t, true, a.mondayH2()["accepted"], "accepted: true is what the next read shows")

	// A copy claiming four cooking times accepts the two the day has.
	code, body = a.do(http.MethodPost, "/api/plan/issues/accept",
		`{"start":"2030-01-05","issue":{"rule":"H2","code":"too_many_cook_occasions","date":"2030-01-07","params":{"count":4,"max":1}}}`)
	require.Equal(t, http.StatusOK, code, body)
	code, body = a.do(http.MethodPost, "/api/plates",
		fmt.Sprintf(`{"date":%q,"slot_id":%d,"components":[{"food_id":%d,"portions":1}]}`, mon, a.breakfast, a.soup))
	require.Equal(t, http.StatusCreated, code, body)
	_, worse := issuesOf(t, body)
	requireH2(t, worse, mon, 3)
	assert.Equal(t, false, a.mondayH2()["accepted"])
}

// A break closed by a write that runs no edit check (here the Undo of the
// move that opened it; the assistant and a re-plan end the same way) loses
// its acceptance when that request ends. Opened again in the same way, it
// asks again.
func TestPlanAccept_ClosedByAnotherWritePathThenReopenedAsksAgain(t *testing.T) {
	a := newEditAPI(t)
	a.plateOn(mon, a.dinner, a.chili)
	curry, _ := a.plateOn(tue, a.lunch, a.curry)
	move := func() map[string]any {
		code, body := a.do(http.MethodPost, fmt.Sprintf("/api/plates/%d/move", curry),
			fmt.Sprintf(`{"date":%q,"slot_id":%d}`, mon, a.lunch))
		require.Equal(t, http.StatusOK, code, body)
		return body
	}
	moved := move()
	fresh, _ := issuesOf(t, moved)
	requireH2(t, fresh, mon, 2)
	code, body := a.accept("accept", fresh[0])
	require.Equal(t, http.StatusOK, code, body)
	require.Equal(t, 1, a.acceptRows())

	// A failed write and a dry run change nothing and prune nothing.
	code, _ = a.do(http.MethodPost, "/api/plan/revert", `{`)
	require.Equal(t, http.StatusBadRequest, code)
	assert.Equal(t, 1, a.acceptRows())

	undo, err := json.Marshal(moved["undo"])
	require.NoError(t, err)
	code, body = a.do(http.MethodPost, "/api/plan/revert", string(undo))
	require.Equal(t, http.StatusOK, code, body)
	assert.NotContains(t, body, "issues", "a revert runs no edit check")
	assert.Zero(t, a.acceptRows(), "the break is closed: its acceptance goes with it")

	fresh, _ = issuesOf(t, move())
	requireH2(t, fresh, mon, 2)
	assert.Equal(t, false, a.mondayH2()["accepted"], "reopened identically: it asks again")
}

// Accepted within a level: after one cooking time less and more again the
// edit made the day worse than it was, but no worse than accepted.
func TestPlanAccept_WorseWithinTheAcceptedLevelIsNotReported(t *testing.T) {
	a := newEditAPI(t)
	a.twoCooksOnMonday()
	code, body := a.do(http.MethodPost, "/api/plates",
		fmt.Sprintf(`{"date":%q,"slot_id":%d,"components":[{"food_id":%d,"portions":1}]}`, mon, a.breakfast, a.soup))
	require.Equal(t, http.StatusCreated, code, body)
	breakfast := int64(body["id"].(float64))
	code, body = a.accept("accept", a.mondayH2()) // accepted at three cooking times
	require.Equal(t, http.StatusOK, code, body)

	code, body = a.do(http.MethodDelete, fmt.Sprintf("/api/plates/%d", breakfast), "")
	require.Equal(t, http.StatusOK, code, body)
	code, body = a.do(http.MethodPost, "/api/plates",
		fmt.Sprintf(`{"date":%q,"slot_id":%d,"components":[{"food_id":%d,"portions":1}]}`, mon, a.breakfast, a.soup))
	require.Equal(t, http.StatusCreated, code, body)
	fresh, worse := issuesOf(t, body)
	assert.Empty(t, fresh)
	assert.Empty(t, worse, "two to three cooking times, accepted at three")
	assert.Equal(t, true, a.mondayH2()["accepted"])
}

func TestPlanAccept_OtherBreaksAskAsBefore(t *testing.T) {
	a := newEditAPI(t)
	_, h2 := a.twoCooksOnMonday()
	code, body := a.accept("accept", h2)
	require.Equal(t, http.StatusOK, code, body)

	// The same rule on another day is another break.
	a.plateOn(tue, a.dinner, a.chili)
	code, body = a.do(http.MethodPost, "/api/plates",
		fmt.Sprintf(`{"date":%q,"slot_id":%d,"components":[{"food_id":%d,"portions":1}]}`, tue, a.lunch, a.soup))
	require.Equal(t, http.StatusCreated, code, body)
	fresh, _ := issuesOf(t, body)
	requireH2(t, fresh, tue, 2)
	for _, it := range a.boardIssues() {
		is := it.(map[string]any)
		assert.Equal(t, is["date"] == mon, is["accepted"], "%v", is)
	}
}

// An acceptance lives as long as its break: an edit that closes the break
// deletes it, so the next break on that day asks again.
func TestPlanAccept_ClosedBreakIsForgotten(t *testing.T) {
	a := newEditAPI(t)
	lunch, h2 := a.twoCooksOnMonday()
	code, body := a.accept("accept", h2)
	require.Equal(t, http.StatusOK, code, body)

	// A dry run closes nothing.
	code, body = a.do(http.MethodPost, fmt.Sprintf("/api/plates/%d/move?dry_run=1", lunch),
		fmt.Sprintf(`{"date":%q,"slot_id":%d}`, tue, a.lunch))
	require.Equal(t, http.StatusOK, code, body)
	assert.Equal(t, 1, a.acceptRows(), "a dry run deletes no acceptance")
	assert.Equal(t, true, a.mondayH2()["accepted"])

	code, body = a.do(http.MethodDelete, fmt.Sprintf("/api/plates/%d", lunch), "")
	require.Equal(t, http.StatusOK, code, body)
	assert.Zero(t, a.acceptRows(), "the break is closed: its acceptance goes")

	code, body = a.do(http.MethodPost, "/api/plates",
		fmt.Sprintf(`{"date":%q,"slot_id":%d,"components":[{"food_id":%d,"portions":1}]}`, mon, a.lunch, a.curry))
	require.Equal(t, http.StatusCreated, code, body)
	fresh, _ := issuesOf(t, body)
	requireH2(t, fresh, mon, 2)
	assert.Equal(t, false, a.mondayH2()["accepted"])
}

// A break closed by something other than a hand edit (the assistant, a run)
// leaves its acceptance behind. The hand edit that opens the break again
// reports it and drops the stale acceptance.
func TestPlanAccept_StaleAcceptanceDoesNotHideAReopenedBreak(t *testing.T) {
	a := newEditAPI(t)
	lunch, h2 := a.twoCooksOnMonday()
	code, body := a.accept("accept", h2)
	require.Equal(t, http.StatusOK, code, body)
	_, err := testsvc.Plates(a.db).Delete(context.Background(), lunch) // no edit check
	require.NoError(t, err)
	require.Equal(t, 1, a.acceptRows())

	code, body = a.do(http.MethodPost, "/api/plates",
		fmt.Sprintf(`{"date":%q,"slot_id":%d,"components":[{"food_id":%d,"portions":1}]}`, mon, a.lunch, a.curry))
	require.Equal(t, http.StatusCreated, code, body)
	fresh, _ := issuesOf(t, body)
	requireH2(t, fresh, mon, 2)
	assert.Zero(t, a.acceptRows())
	assert.Equal(t, false, a.mondayH2()["accepted"])
}

// Every write ends with the prune: an acceptance without an open break goes,
// in whatever week; one whose break is open stays however old its week is.
func TestPlanAccept_WritesPruneOnlyClosedBreaks(t *testing.T) {
	a := newEditAPI(t)
	// A week three months back that still cooks twice on a day, accepted.
	a.plateOn("2029-10-08", a.dinner, a.chili)
	a.plateOn("2029-10-08", a.lunch, a.curry)
	a.insert(`INSERT INTO plan_issue_accepts (window_start, issue_key, level) VALUES ('2029-10-06', 'H2|too_many_cook_occasions|2029-10-08|0', 1)`)
	a.insert(`INSERT INTO plan_issue_accepts (window_start, issue_key) VALUES ('2029-12-29', 'H2|too_many_cook_occasions|2029-12-31|0')`)
	a.insert(`INSERT INTO plan_issue_accepts (window_start, issue_key) VALUES ('2030-01-05', 'H2|too_many_cook_occasions|2030-01-09|0')`)
	_, h2 := a.twoCooksOnMonday()

	code, body := a.accept("accept", h2)
	require.Equal(t, http.StatusOK, code, body)

	rows, err := a.db.Query(`SELECT window_start, issue_key FROM plan_issue_accepts ORDER BY window_start`)
	require.NoError(t, err)
	defer func() { _ = rows.Close() }()
	var got []string
	for rows.Next() {
		var start, key string
		require.NoError(t, rows.Scan(&start, &key))
		got = append(got, start+" "+key)
	}
	require.NoError(t, rows.Err())
	assert.Equal(t, []string{
		"2029-10-06 H2|too_many_cook_occasions|2029-10-08|0", // old, but still open
		"2030-01-05 H2|too_many_cook_occasions|2030-01-07|0", // the accepted break
	}, got)
}

func TestPlanAccept_Refusals(t *testing.T) {
	a := newEditAPI(t)
	_, h2 := a.twoCooksOnMonday()

	for name, tc := range map[string]struct {
		body string
		code int
		key  string
	}{
		"malformed":          {`{`, http.StatusBadRequest, "error.invalid_body"},
		"no issue":           {`{"start":"2030-01-05"}`, http.StatusBadRequest, "error.invalid_body"},
		"bad start":          {`{"start":"soon","issue":{"rule":"H2","code":"too_many_cook_occasions"}}`, http.StatusBadRequest, "error.plan.invalid_start"},
		"not a shopping day": {`{"start":"2030-01-06","issue":{"rule":"H2","code":"too_many_cook_occasions","date":"2030-01-07"}}`, http.StatusBadRequest, "error.plan.invalid_start"},
		"not open":           {`{"start":"2030-01-05","issue":{"rule":"H2","code":"too_many_cook_occasions","date":"2030-01-08"}}`, http.StatusNotFound, "error.not_found"},
	} {
		code, body := a.do(http.MethodPost, "/api/plan/issues/accept", tc.body)
		assert.Equal(t, tc.code, code, "%s: %v", name, body)
		assert.Equal(t, tc.key, body["message_key"], name)
	}
	assert.Zero(t, a.acceptRows())

	code, body := a.do(http.MethodPost, "/api/plan/issues/unaccept", `{`)
	assert.Equal(t, http.StatusBadRequest, code, body)
	// Un-accepting what was never accepted is no error.
	code, body = a.accept("unaccept", h2)
	assert.Equal(t, http.StatusOK, code, body)
}
