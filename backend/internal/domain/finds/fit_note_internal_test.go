package finds

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// The planner's note of a find it did not place is in the household's language.
func TestFindNotes_German(t *testing.T) {
	t.Parallel()
	for why, want := range map[string]string{
		unfitNotMain: "es ist kein Hauptgericht",
		unfitTooLong: "es dauert länger, als jede Mahlzeit dieser Woche Zeit hat",
		unfitRefused: "es ließ sich nicht als Rezept anlegen",
	} {
		assert.Equal(t, "Das neue Gericht Dal wartet auf eine spätere Woche: "+want+".", passNote("Dal", why, "de"))
		assert.Equal(t, "The ready new dish Dal waits for a later week: "+why+".", passNote("Dal", why, "en"))
	}
	assert.Equal(t, "Das neue Gericht Dal ließ sich nicht als Rezept anlegen.", refusedNote("Dal", "de"))
}
