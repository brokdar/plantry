package gates

import (
	"slices"
	"sync"
)

// AllergenSource says how it is known that an ingredient holds an allergen
// group, or does not.
type AllergenSource string

// The sources.
const (
	AllergenUser     AllergenSource = "user"     // the user said so
	AllergenDetected AllergenSource = "detected" // read from a name
)

// Allergen is one allergen group of an ingredient. Holds is false only by the
// user's word: a group no name shows is not listed.
type Allergen struct {
	Code   string
	Holds  bool
	Source AllergenSource
}

// Allergens is the one answer to what an ingredient holds, in AllergenCodes
// order. names are all its names; said is the user's word per group (true:
// holds it). A group the user said something about is that, whatever the names
// show; the others are held when any name shows them (IngredientAllergens).
//
// Milk sugar comes with milk: what the user said about dairy is said about
// lactose too, and "holds lactose" is "holds dairy", unless they said
// something about the other one itself. "No lactose" says nothing about dairy.
func Allergens(names []string, said map[string]bool) []Allergen {
	var held []string
	for _, n := range names {
		held = appendUnique(held, detected(n)...)
	}
	var out []Allergen
	for _, code := range AllergenCodes {
		holds, ok := said[code]
		switch {
		case ok:
		case code == "lactose":
			holds, ok = said["dairy"]
		case code == "dairy" && said["lactose"]:
			holds, ok = true, true
		}
		switch {
		case ok:
			out = append(out, Allergen{code, holds, AllergenUser})
		case slices.Contains(held, code):
			out = append(out, Allergen{code, true, AllergenDetected})
		}
	}
	return out
}

// detectedByName memoises IngredientAllergens by name: every plan read looks
// at the library's ingredients, and their names repeat.
var detectedByName sync.Map

func detected(name string) []string {
	if v, ok := detectedByName.Load(name); ok {
		return v.([]string)
	}
	a := IngredientAllergens(name)
	detectedByName.Store(name, a)
	return a
}
