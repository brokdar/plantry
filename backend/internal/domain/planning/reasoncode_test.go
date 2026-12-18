package planning_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/jaltszeimer/plantry/backend/internal/domain/planning"
)

func TestReasonCode(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		"New: never eaten yet":                          planning.ReasonNew,
		"Neu: noch nie gegessen":                        planning.ReasonNew,
		"A favorite you haven't had in a while":         planning.ReasonFavorite,
		"Ein Lieblingsgericht, das es länger nicht gab": planning.ReasonFavorite,
		"Am längsten nicht gegessen":                    planning.ReasonLongest,
		"Leftovers from Monday":                         planning.ReasonLeftovers,
		"Reste von Dienstag":                            planning.ReasonLeftovers,
		"Eine andere Beilage":                           planning.ReasonDifferentSide,
		"Cold plate, nothing to cook":                   planning.ReasonColdFill,
		"The day's dish again":                          planning.ReasonSameDish,
		"Reste von Dienstag, weil es so gut war.":       "",
		"Quick and light after a long Monday":           "",
		"":                                              "",
	} {
		assert.Equal(t, want, planning.ReasonCode(&in), in)
	}
	assert.Empty(t, planning.ReasonCode(nil))
}
