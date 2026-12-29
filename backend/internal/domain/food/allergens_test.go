package food

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// A recipe used as an ingredient holds what its ingredients hold. Its own name
// still counts, unless the user denied the group on the ingredient that shows
// it.
func TestGateAllergensOf_Recipe(t *testing.T) {
	leaf := func(name string, words map[string]bool) *Food {
		return &Food{Kind: KindLeaf, Name: name, AllergenWords: words}
	}
	no := map[string]bool{"peanut": false}
	for _, tc := range []struct {
		name   string
		leaves []*Food
		want   map[string]bool
	}{
		{"nothing known: the recipe's name decides", []*Food{leaf("Skippy", nil)}, map[string]bool{}},
		{"an ingredient shows it", []*Food{leaf("Peanut butter", nil)}, map[string]bool{"peanut": true}},
		{"denied where the name shows it", []*Food{leaf("Peanut butter", no)}, map[string]bool{"peanut": false}},
		{"denied, but another one holds it", []*Food{leaf("Peanut butter", no), leaf("Peanuts", nil)}, map[string]bool{"peanut": true}},
		{"another one holds it, then denied", []*Food{leaf("Peanuts", nil), leaf("Peanut butter", no)}, map[string]bool{"peanut": true}},
		{"a denial where no name shows it says nothing about the rest", []*Food{leaf("Salt", no), leaf("Skippy", nil)}, map[string]bool{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sauce := &Food{ID: 1, Kind: KindComposed, Name: "Peanut sauce"}
			nodes := map[int64]*Food{1: sauce}
			for i, l := range tc.leaves {
				l.ID = int64(i + 2)
				nodes[l.ID] = l
				sauce.Children = append(sauce.Children, FoodComponent{ChildID: l.ID, ChildKind: KindLeaf, ChildName: l.Name, Grams: 10})
			}
			assert.Equal(t, tc.want, GateAllergensOf(nodes, 1))
		})
	}
}
