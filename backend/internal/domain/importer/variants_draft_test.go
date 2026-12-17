package importer

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
)

// A page that lists the same recipe in several variants imports one variant.
func TestRecipeToDraftKeepsOneVariant(t *testing.T) {
	rec := &RawRecipe{Name: "Basic batter", RecipeYieldNumber: 3, RecipeIngredient: []string{
		"2 Eier", "1 EL Zucker", "250 ml Milch", "1 Prise Salz", "200 g Mehl", "2 EL Öl",
		"1 Ei", "100 g Mehl", "1 EL Zucker", "1 Prise Salz", "150 ml Milch", "1 EL Öl",
	}}
	d := (&Service{}).recipeToDraft(context.Background(), rec, "https://example.test/r", "jsonld", nil)
	assert.Len(t, d.Ingredients, 6)
	assert.Contains(t, d.Warnings, "variants_kept_first")
}
