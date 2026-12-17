package diet_test

import (
	"testing"

	"github.com/jaltszeimer/plantry/backend/internal/domain/diet"
	"github.com/stretchr/testify/assert"
)

func TestClassifyNames(t *testing.T) {
	assert.Equal(t, omn, diet.ClassifyNames("Zorbelbrust", "Pork, cured, bacon, unprepared"))
	assert.Equal(t, vgt, diet.ClassifyNames("Quarbel", "Cheese, swiss"))
	assert.Equal(t, omn, diet.ClassifyNames("Linsen", "Lentils with bacon"), "the strictest known class wins")
	assert.Equal(t, unk, diet.ClassifyNames("Xyzzy", "", "Plugh"))
	assert.Equal(t, unk, diet.ClassifyNames(""))
	assert.Equal(t, omn, diet.ClassifyNames("Butter", "Lard"), "an animal name raises a known class")
}

// A plant spread or substitute keeps its class when its database name
// carries a dairy word ("cashew butter", "cream substitute, non-dairy").
func TestClassifyNames_PlantSpreadsStayVegan(t *testing.T) {
	for _, source := range []string{
		"Nuts, cashew butter, plain, without salt added",
		"Seeds, sunflower seed butter",
		"Seeds, sesame seed butter",
		"Cream substitute, non-dairy",
		"Nuts, mixed nut butter",
	} {
		assert.Equal(t, vgn, diet.ClassifyNames("Cashewmus", source), source)
		assert.Equal(t, vgn, diet.ClassifyNames("Sojasahne", source), source)
	}
	assert.Equal(t, vgt, diet.ClassifyNames("Butter", "Butter, salted"), "real butter stays")
}
