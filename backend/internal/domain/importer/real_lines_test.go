package importer_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/adapters/fdclocal"
	"github.com/jaltszeimer/plantry/backend/internal/adapters/sqlite"
	"github.com/jaltszeimer/plantry/backend/internal/domain/food"
	"github.com/jaltszeimer/plantry/backend/internal/domain/importer"
	"github.com/jaltszeimer/plantry/backend/internal/testhelper"
)

// TestParseAndMatch_GermanRecipeLines: lines as German recipe pages write
// them match the right food without a provider, weigh what they say, and a
// food new to the library gets a German name.
func TestParseAndMatch_GermanRecipeLines(t *testing.T) {
	m := food.NewMatcher(sqlite.NewFoodRepo(testhelper.NewTestDB(t)), fdclocal.New(), nil)
	tests := []struct {
		line   string
		name   string // the new food's name
		source string // the database food contains
		grams  float64
	}{
		{"100 g Feta-Käse", "Feta", "Cheese, feta", 100},
		{"40 g Haferflocken, blütenzarte", "Haferflocken", "Cereals, oats", 40},
		{"50 g kernige Haferflocken", "Haferflocken", "Cereals, oats", 50},
		{"100 ml Sojamilch (Sojadrink)", "Sojamilch", "Soymilk", 103},
		{"300 g Kichererbsen (getrocknete)", "Getrocknete Kichererbsen", "mature seeds, raw", 300},
		{"1 Gemüsezwiebel(n)", "Zwiebel", "Onions, raw", 110},
		{"1 m.-große Zwiebel(n)", "Zwiebel", "Onions, raw", 110},
		{"1 TL, gehäuft Paprikapulver, edelsüßes", "Paprikapulver", "Spices, paprika", 2.5},
		{"3 EL, gestr. Mehl", "Mehl", "Wheat flour", 25},
		{"2 gestrichene EL Mehl", "Mehl", "Wheat flour", 16},
		{"2 Paar Frankfurter Würstchen (oder Wienerle)", "Frankfurter Würstchen", "Frankfurter", 200},
		{"2 Kochwürste", "Kochwürste", "Frankfurter", 100},
		{"0.5 Kopf Römersalat(e)", "Römersalat", "romaine", 250},
		{"1 Bund Suppengrün (klein gewürfelt)", "Suppengrün", "Carrots", 400},
		{"1 getrocknete rote Chilischote", "Getrocknete Chilischote", "sun-dried", 1},
		{"3 Stück(e) Zartbitterschokolade (mind. 70% Kakaoanteil)", "Zartbitterschokolade", "Chocolate, dark", 24},
		{"200 g Gruyère (fein gerieben)", "Gruyère", "Cheese, swiss", 200},
		{"1 EL Kokosblütenzucker", "Kokosblütenzucker", "Sugars", 13},
		{"2 EL Erdnussbutter", "Erdnussbutter", "Peanut butter", 32},
		{"2 Fleischtomate(n) (400 g)", "Tomate", "Tomatoes, red", 400},
		{"n. B. Olivenöl (kräftiges)", "Olivenöl", "Oil, olive", 13.65},
	}
	for _, tt := range tests {
		t.Run(tt.line, func(t *testing.T) {
			t.Parallel()
			rows := importer.ParseLine(tt.line, "de")
			require.Len(t, rows, 1)
			res, err := m.Match(context.Background(), food.MatchRequest{Lang: "de", Lines: []food.MatchLine{importer.MatchLineOf(rows[0])}})
			require.NoError(t, err)
			l := res.Lines[0]
			require.Equal(t, food.MatchMatched, l.Status, "%+v reason %s tried %v", rows[0], l.Reason, l.Tried)
			got := l.Candidates[l.Pick]
			assert.Equal(t, tt.name, got.Name)
			assert.Contains(t, got.SourceName, tt.source)
			require.NotNil(t, l.Grams)
			assert.InDelta(t, tt.grams, *l.Grams, tt.grams*0.1)
		})
	}
}
