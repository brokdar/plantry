package gates

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

// What only the label of a product can tell, over all groups. The left side is
// worth reading a label for; everything under it must never be asked about: a
// household that finds rice or a tomato on the list stops reading it.
func TestOpenAllergens_KindsOfProduct(t *testing.T) {
	for name, want := range map[string]string{
		"Bratwurst":              "dairy gluten soy celery mustard",
		"Wiener Würstchen":       "dairy gluten soy celery mustard",
		"Salami":                 "dairy gluten soy celery mustard",
		"Chorizo":                "dairy gluten soy celery mustard",
		"Smoked sausage":         "dairy gluten soy celery mustard",
		"Vegane Bratwurst":       "gluten soy celery mustard",
		"Vegetarische Würstchen": "dairy egg gluten soy celery mustard",
		"Frikadellen":            "dairy soy celery mustard", // egg and gluten are assumed
		"Falafel":                "egg soy celery mustard sesame",
		"Veggie patties":         "egg gluten soy celery mustard sesame",
		"Veganes Hack":           "gluten soy celery mustard sesame",
		"Plant-based mince":      "egg gluten soy celery mustard sesame",
		"Fischstäbchen":          "dairy soy celery mustard",
		"Mariniertes Hähnchen":   "gluten soy celery mustard",
		"Ketchup":                "celery",
		"Tomatensauce":           "celery",
		"Suppengemüse, TK":       "celery",
		"Salatdressing":          "dairy egg gluten fish celery mustard",
		"Kräuter-Dip":            "dairy egg gluten fish celery mustard",
		"Mayonnaise":             "dairy soy", // egg and mustard are assumed
		"Vegane Mayonnaise":      "soy",
		"Barbecue-Sauce":         "gluten fish soy celery mustard",
		"Bratensoße":             "dairy gluten soy celery mustard",
		"Grüne Currypaste":       "fish mustard", // shellfish is assumed
		"Kimchi":                 "fish shellfish",
		"Veganes Kimchi":         "",
		"Hoisin sauce":           "gluten soy sesame",
		"Gewürzgurken":           "celery mustard",
		"Currypulver":            "celery mustard",
		"Kräutersalz":            "celery mustard",
		"Gewürzmischung":         "dairy gluten soy celery mustard",
		"Taco seasoning":         "dairy gluten soy celery mustard",
		"Gemüsebrühe":            "dairy soy", // celery and gluten are assumed
		"Rinderfond":             "dairy gluten soy",
		"Tomatensuppe":           "dairy gluten soy celery mustard",
		"Fertiggericht":          "dairy gluten soy celery mustard",
		"Vollkornbrot":           "dairy soy sesame lupin",
		"Glutenfreies Brot":      "dairy soy sesame lupin",
		"Paniermehl":             "dairy soy sesame lupin",
		"Burger buns":            "dairy egg soy sesame",
		"Nudeln":                 "egg",
		"Lasagneplatten":         "egg",
		"Maistortillas":          "gluten",
		"Backpulver":             "gluten",
		"Zartbitterschokolade":   "nuts peanut gluten soy", // dairy is assumed
		"Kuvertüre":              "nuts peanut dairy gluten soy",
		"Butterkekse":            "nuts egg soy lupin",
		"Früchtemüsli":           "nuts peanut dairy soy sesame",
		"Proteinriegel":          "nuts peanut dairy gluten soy sesame",
		"Nussmischung":           "peanut",
		"Brotaufstrich":          "nuts dairy soy celery mustard sesame",
		"Veganer Käse":           "nuts gluten soy",
		"Vegan cream":            "nuts gluten soy",
		// The adjective behind the noun.
		"Hack, vegan":                  "gluten soy celery mustard sesame",
		"Hack (vegan, glutenfrei)":     "soy celery mustard sesame",
		"Burger patties, vegan":        "soy celery mustard sesame",
		"Burger patties, plant-based":  "egg soy celery mustard sesame",
		"Schnitzel vegetarisch":        "soy celery mustard sesame",
		"Hähnchenfilet, fleischlos":    "egg gluten soy celery mustard sesame",
		"Bratwurst (vegetarisch)":      "dairy egg gluten soy celery mustard",
		"Käse (vegan)":                 "nuts gluten soy",
		"Reibekäse, vegan":             "nuts gluten soy",
		"Vegan, Joghurt":               "nuts gluten soy",
		"Brot, vegan":                  "soy sesame lupin",
		"Vegane Bolognese mit Zwiebel": "gluten celery",
		// Ready-made.
		"Lyoner":              "dairy gluten soy celery mustard",
		"Hot dogs":            "dairy soy celery mustard",
		"Hot dog buns":        "dairy egg soy sesame",
		"Pepperoni":           "dairy gluten soy celery mustard",
		"Pizza":               "soy celery mustard", // dairy and gluten are assumed
		"Pizza Margherita":    "soy celery mustard",
		"Steinofenpizza, TK":  "soy celery mustard",
		"Pizzagewürz":         "dairy soy celery mustard", // as any seasoning; gluten is assumed
		"Curry":               "celery mustard",
		"Curry, mild":         "celery mustard",
		"Instantnudeln":       "dairy soy celery mustard",
		"Instant noodles":     "dairy egg soy celery mustard",
		"Ramen":               "dairy soy celery mustard",
		"Paniertes Schnitzel": "dairy soy celery mustard",
	} {
		assert.Equal(t, want, strings.Join(OpenAllergens([]string{name}, nil, AllergenCodes), " "), name)
	}

	for _, name := range []string{
		// Plain food.
		"Tomaten", "Stückige Tomaten", "Passierte Tomaten", "Tomatenmark", "Tomato paste", "Paprika", "Peperoni", "Zwiebeln", "Karotten", "Mixed salad", "Kopfsalat",
		"Reis", "Risottoreis", "Basmati rice", "Reisnudeln", "Rice noodles", "Reiswaffeln", "Quinoa", "Kartoffeln", "Haferflocken", "Rolled oats", "Mehl", "Bread flour",
		"Spaghetti", "Couscous", "Linsen", "Kidneybohnen", "Hähnchenbrust", "Rinderhackfleisch", "Ground beef, patty, cooked", "Schweineschnitzel", "Suppenfleisch",
		"Suppenhuhn", "Lachs", "Garnelen", "Eier", "Milch", "Butter", "Gouda", "Hafermilch", "Kokosmilch", "Mandeln", "Erdnüsse", "Pfannkuchen", "Johannisbrotkernmehl",
		// Condiments and spices of one thing.
		"Salz", "Olivenöl", "Rapsöl", "Zucker", "Honig", "Essig", "Senf", "Sojasauce", "Sambal Oelek", "Paprikapulver", "Kreuzkümmel", "Gewürznelken", "Curryblätter",
		"Curry leaves, dried", "Pepperoni peppers", "Pepperoni (Chili)", "Pepperoni, eingelegt", "Wiener Schnitzel", "Wiener Schnitzel (Kalb), roh", "Pizzateig", "Pizza dough",
		"Mozzarella für Pizza", "Kartoffeln Lyoner Art", "Coconut milk, vegan", "Hafermilch, vegan", "Tofu, vegan", "Hartkäse (vegetarisch)",
		"Lebkuchengewürz", "Italienische Kräuter", "Italian seasoning", "Cream of tartar", "Hefe", "Kakao", "Speisestärke", "Apfelmus",
	} {
		assert.Empty(t, OpenAllergens([]string{name}, nil, AllergenCodes), name)
	}
}

// A group is open only while nothing answers it: the household lists it, no
// name shows it or says the product is free of it, and the user said nothing.
func TestOpenAllergens_WhatCloses(t *testing.T) {
	for _, tc := range []struct {
		name   string
		names  []string
		said   map[string]bool
		listed []string
		want   []string
	}{
		{"the household's groups only", []string{"Bratwurst"}, nil, []string{"nuts", "celery"}, []string{"celery"}},
		{"a household without allergies", []string{"Bratwurst"}, nil, nil, nil},
		{"any name says what it is", []string{"Nürnberger", "Pork sausage"}, nil, []string{"celery"}, []string{"celery"}},
		{"any name shows the group", []string{"Bratwurst", "Sausage with mustard"}, nil, []string{"celery", "mustard"}, []string{"celery"}},
		{"any name says free of it", []string{"Vegane Wurst", "Sausage"}, nil, []string{"dairy", "celery"}, []string{"celery"}},
		{"dashi by its catalogue names", []string{"Dashi", "Soup, stock, fish, home-prepared"}, nil, []string{"dairy", "gluten"}, nil},
		{"free of one part only", []string{"Glutenfreie Bratwurst"}, nil, []string{"gluten", "celery"}, []string{"celery"}},
		{"said to hold it", []string{"Ketchup"}, map[string]bool{"celery": true}, []string{"celery"}, nil},
		{"said not to hold it", []string{"Ketchup"}, map[string]bool{"celery": false}, []string{"celery"}, nil},
		{"a word about another group", []string{"Bratwurst"}, map[string]bool{"celery": false}, []string{"celery", "mustard"}, []string{"mustard"}},
		{"milk sugar alone", []string{"Bratwurst"}, nil, []string{"lactose"}, []string{"lactose"}},
		{"milk and milk sugar are one question", []string{"Bratwurst"}, nil, []string{"dairy", "lactose"}, []string{"dairy"}},
		{"no milk, so no milk sugar", []string{"Bratwurst"}, map[string]bool{"dairy": false}, []string{"dairy", "lactose"}, nil},
		{"milk sugar, so milk", []string{"Bratwurst"}, map[string]bool{"lactose": true}, []string{"dairy", "lactose"}, nil},
		{"no milk sugar leaves the milk open", []string{"Bratwurst"}, map[string]bool{"lactose": false}, []string{"dairy", "lactose"}, []string{"dairy"}},
		{"lactose-free leaves the milk open", []string{"Laktosefreie Wurst"}, nil, []string{"dairy", "lactose"}, []string{"dairy"}},
		{"another name says nothing about milk sugar", []string{"Nürnberger", "Pork sausage"}, nil, []string{"lactose"}, []string{"lactose"}},
		{"a kind without milk says nothing about it", []string{"Ketchup", "Tomato soup"}, nil, []string{"lactose"}, []string{"lactose"}},
		{"any name says lactose-free", []string{"Laktosefreie Wurst", "Pork sausage"}, nil, []string{"lactose"}, nil},
		{"any name says vegan", []string{"Hack, vegan", "Veggie mince"}, nil, []string{"egg", "soy"}, []string{"soy"}},
		{"a vegan sauce beside real cheese", []string{"Vegane Bolognese mit Käse"}, nil, []string{"nuts", "celery"}, []string{"celery"}},
		{"lactose-free closes the milk sugar", []string{"Laktosefreie Wurst"}, nil, []string{"lactose"}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, OpenAllergens(tc.names, tc.said, tc.listed))
		})
	}
}
