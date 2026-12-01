package handlers_test

import (
	"context"
	"fmt"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/adapters/sqlite"
	"github.com/jaltszeimer/plantry/backend/internal/domain/profile"
)

// One taste store: plate feedback teaches the taste model only and never
// writes the profile (the old likes/dislikes tags are gone with 00081).
func TestFeedback_LeavesProfileAlone(t *testing.T) {
	a := newHistoryAPI(t)
	plates := a.chiliBatch()
	a.insert(fmt.Sprintf(`INSERT INTO food_tags (food_id, tag) VALUES (%d, 'spicy')`, a.chili))
	a.insert(`UPDATE user_profile SET updated_at = '2000-01-01 00:00:00' WHERE id = 1`)
	get := func() *profile.Profile {
		prof, err := profile.NewService(sqlite.NewProfileRepo(a.db)).Get(context.Background())
		require.NoError(t, err)
		return prof
	}
	before := get()

	code, body := a.feedback(plates["2026-10-25"], "loved")
	require.Equal(t, http.StatusOK, code, body)
	code, body = a.feedback(plates["2026-10-26"], "disliked")
	require.Equal(t, http.StatusOK, code, body)

	assert.Equal(t, before, get(), "feedback writes no profile field")
}
