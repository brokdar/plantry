package importer

import (
	"context"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestKeepFirstVariant(t *testing.T) {
	pancakes := []string{"2 Eier", "1 EL Zucker", "250 ml Milch", "1 Prise Salz", "200 g Mehl", "1 TL Backpulver", "2 EL Öl"}
	variants := append(append(append([]string{}, pancakes...),
		"1 Ei", "100 g Mehl", "1 EL Zucker", "1 Prise Salz", "150 ml Milch", "1 EL Öl"),
		"3 Eier", "1 EL Zucker", "300 ml Milch", "1 Prise Salz", "250 g Mehl", "2 TL Backpulver", "3 EL Öl")

	tests := []struct {
		name     string
		lines    []string
		wantRows int
		wantWarn bool
	}{
		{"three variants keep the first", variants, 7, true},
		{"dough and streusel repeat three ingredients", []string{
			"250 g Mehl", "80 g Zucker", "125 g Butter", "1 Ei", "1 Prise Salz",
			"100 g Mehl", "50 g Zucker", "50 g Butter",
		}, 8, false},
		{"ordinary list", pancakes, 7, false},
		{"headed variants keep no heading", append(append(append([]string{"Pfannkuchen:"}, pancakes...),
			"Crêpes:"), "1 Ei", "100 g Mehl", "1 EL Zucker", "1 Prise Salz", "150 ml Milch", "1 EL Öl"), 7, true},
		{"two short repeats", []string{
			"250 g Mehl", "80 g Zucker", "125 g Butter", "1 Ei", "200 g Äpfel",
			"1 EL Mehl", "1 EL Zucker",
		}, 7, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rec := &RawRecipe{Name: "Batter", RecipeYieldNumber: 2, RecipeIngredient: tc.lines}
			d := (&Service{}).recipeToDraft(context.Background(), rec, "https://example.test/r", "jsonld", nil)
			assert.Equal(t, tc.wantWarn, slices.Contains(d.Warnings, "variants_kept_first"))
			assert.Len(t, d.Ingredients, tc.wantRows)
		})
	}
}
