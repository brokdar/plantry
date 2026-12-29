package gates

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// The user's word goes before what the names show, per group and in either
// direction; what they said about dairy is said about lactose too, and "holds
// lactose" is "holds dairy", unless they said something about the other one.
func TestAllergens(t *testing.T) {
	det := func(code string) Allergen { return Allergen{code, true, AllergenDetected} }
	user := func(code string, holds bool) Allergen { return Allergen{code, holds, AllergenUser} }
	for _, tc := range []struct {
		name  string
		names []string
		said  map[string]bool
		want  []Allergen
	}{
		{"nothing said, nothing in the name", []string{"Ketchup"}, nil, nil},
		{"nothing said, read from the name", []string{"Pesto Genovese"}, nil, []Allergen{det("nuts"), det("dairy"), det("lactose")}},
		{"read from any name", []string{"Aufstrich Nr. 3", "Peanut butter, smooth style"}, nil, []Allergen{det("peanut")}},
		{"holds a group no name shows", []string{"Ketchup"}, map[string]bool{"celery": true}, []Allergen{user("celery", true)}},
		{"does not hold what a name shows", []string{"Vegane Mayonnaise"}, map[string]bool{"mustard": false}, []Allergen{user("mustard", false)}},
		{"a denied group no name shows is listed", []string{"Ketchup"}, map[string]bool{"nuts": false}, []Allergen{user("nuts", false)}},
		{"a word leaves the other groups to the name", []string{"Pesto Genovese"}, map[string]bool{"nuts": false, "gluten": true}, []Allergen{user("nuts", false), det("dairy"), det("lactose"), user("gluten", true)}},
		{"a word the name agrees with is the user's", []string{"Pesto Genovese"}, map[string]bool{"nuts": true}, []Allergen{user("nuts", true), det("dairy"), det("lactose")}},
		{"holds dairy, so lactose", []string{"Aufstrich"}, map[string]bool{"dairy": true}, []Allergen{user("dairy", true), user("lactose", true)}},
		{"no dairy, so no lactose", []string{"Sahne"}, map[string]bool{"dairy": false}, []Allergen{user("dairy", false), user("lactose", false)}},
		{"holds dairy but no lactose", []string{"Sahne"}, map[string]bool{"dairy": true, "lactose": false}, []Allergen{user("dairy", true), user("lactose", false)}},
		{"no dairy but lactose", []string{"Aufstrich"}, map[string]bool{"dairy": false, "lactose": true}, []Allergen{user("dairy", false), user("lactose", true)}},
		{"holds lactose, so dairy", []string{"Wurst"}, map[string]bool{"lactose": true}, []Allergen{user("dairy", true), user("lactose", true)}},
		{"no lactose leaves the milk to the name", []string{"Sahne"}, map[string]bool{"lactose": false}, []Allergen{det("dairy"), user("lactose", false)}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, Allergens(tc.names, tc.said))
		})
	}
}

// A gate reads what the catalogue food holds before the line's name; a group
// it says nothing about is still read from the name.
func TestCheck_StoredAllergensGoBeforeTheName(t *testing.T) {
	blocks := func(name string, stored map[string]bool) bool {
		res := Check(Recipe{
			Name: "Dish", Portions: 1, Steps: []string{"Mix."},
			Ingredients: []Ingredient{{Name: name, Grams: 100, Matched: true, Stored: stored}},
		}, Household{Allergens: []string{"celery"}})
		for _, b := range res.Blocks {
			if b.Code == "allergen" {
				assert.Equal(t, 0, b.Ingredient)
				return true
			}
		}
		return false
	}
	assert.False(t, blocks("Ketchup", nil))
	assert.True(t, blocks("Ketchup", map[string]bool{"celery": true}))
	assert.True(t, blocks("Gemüsebrühe", nil))
	assert.False(t, blocks("Gemüsebrühe", map[string]bool{"celery": false}))
	assert.True(t, blocks("Gemüsebrühe", map[string]bool{"nuts": true}), "nothing said about celery")
}
