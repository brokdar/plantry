package diet

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// A word for a kind of food means what a person means by it, in both languages:
// its members, not what only looks like one.
func TestNamesFood_AKindMeansItsMembers(t *testing.T) {
	t.Parallel()
	for _, k := range []struct {
		words    []string
		yes, not []string
	}{
		{
			[]string{"pasta", "Nudeln", "noodles"},
			[]string{"Spaghetti Bolognese", "Penne, roh", "Tagliatelle, dry", "Gemüselasagne", "Lasagneplatten", "Käsespätzle", "Gnocchi", "Rice noodles, dry", "Schinken-Nudelauflauf"},
			[]string{"Garlic prawns with courgette noodles", "Pasta sauce", "Couscous", "Mushroom risotto", "Pastinake"},
		},
		{
			[]string{"nuts", "nut", "Nüsse", "Nuss"},
			[]string{"Walnusskerne", "walnut halves", "Pecans", "Mandelblättchen", "Ground almonds", "Cashewkerne", "Pinienkerne", "Pine nuts", "Erdnussmus", "Peanut butter", "Nusskuchen"},
			[]string{"Coconut milk", "Kokosnüsse", "Nutmeg", "Muskatnuss, gerieben", "Butternut squash", "Butternusskürbis", "Doughnut", "Chestnut mushrooms", "Nutritional yeast", "Sonnenblumenkerne"},
		},
		{
			[]string{"bread", "Brot"},
			[]string{"Flatbread", "Fladenbrot", "Weizenbrötchen", "Baguette", "Ciabatta", "Burger buns", "Scrambled eggs on wholemeal toast", "Open turkey and cheddar sandwich"},
			[]string{"Beef broth", "Bread crumbs", "Breadcrumbs", "Paniermehl", "Semmelbrösel", "Toasted sesame seeds", "Wheat tortillas"},
		},
		{
			[]string{"rice", "Reis"},
			[]string{"Pilzrisotto", "Risottoreis", "Basmati rice, dry", "Hähnchen-Reis-Pfanne"},
			[]string{"Rice noodles, dry", "Reisnudeln", "Reisessig", "Rice vinegar", "Preiselbeeren"},
		},
		{
			[]string{"potatoes", "Kartoffeln"},
			[]string{"Schnitzel mit Pommes", "Pommes frites, tiefgekühlt", "Kartoffelpuffer", "Rösti"},
			[]string{"Kartoffelstärke", "Potato starch", "Vegetable stir-fries"},
		},
		{[]string{"mushrooms", "Pilze"}, []string{"Shiitake", "Pfifferlinge", "Portobello caps", "Champignons"}, []string{"Pilaw"}},
		{
			[]string{"cheese", "Käse"},
			[]string{"Feta", "Mozzarella", "Gouda, jung", "Parmesan", "Halloumi", "Hüttenkäse", "Käsespätzle"},
			[]string{"Leberkäse", "Magerquark", "Fettuccine", "Edamame"},
		},
		{
			[]string{"berries", "Beeren"},
			[]string{"Blueberry Smoothie", "Heidelbeeren", "Erdbeerkonfitüre", "Mixed berries", "Preiselbeeren"},
			[]string{"Beer", "Lorbeer", "Lorbeerblätter", "Wacholderbeeren", "Juniper berries"},
		},
		{[]string{"cabbage", "Kohl"}, []string{"Sauerkraut", "Wirsing", "Rotkohl", "Red cabbage"}, []string{"Kohlrabi", "Bohnenkraut"}},
		{[]string{"legumes", "Hülsenfrüchte"}, []string{"Kichererbsen", "Red lentils", "White beans", "Tofu"}, []string{"Green beans", "Linseed", "Erdnüsse"}},
		{[]string{"beans", "Bohnen"}, []string{"Kidneybohnen", "Green beans"}, []string{"Vanilla bean", "Bohnenkraut", "Kaffeebohnen"}},
		{[]string{"peas", "Erbsen"}, []string{"Frozen peas", "Butterreis mit Erbsen"}, []string{"Chickpeas", "Kichererbsen-Curry"}},
		{[]string{"salmon", "Lachs"}, []string{"Ofenlachs", "Smoked salmon"}, []string{"Seelachs"}},
	} {
		for _, w := range k.words {
			for _, n := range k.yes {
				assert.True(t, NamesFood(Fold(n), w), "%s: %s", w, n)
			}
			for _, n := range k.not {
				assert.False(t, NamesFood(Fold(n), w), "%s: %s", w, n)
			}
		}
	}
}

// One direction only, and a look-alike is found by its own name.
func TestNamesFood_AMemberIsNotItsKind(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		word, name string
		want       bool
	}{
		{"spaghetti", "Penne", false},
		{"spaghetti", "Pasta (dry)", false},
		{"Spaghetti", "Vollkornspaghetti", true},
		{"walnuts", "Almonds", false},
		{"Walnüsse", "Haselnüsse", false},
		{"baguette", "Vollkornbrot", false},
		{"feta", "Gouda", false},
		{"Reisnudeln", "Reisnudeln", true},
		{"rice noodles", "Rice noodles, dry", true},
		{"rice noodles", "Basmati rice, dry", false},
		{"rice noodles", "Egg noodles, dry", false},
		{"Kohlrabi", "Kohlrabi", true},
		{"nutmeg", "Nutmeg", true},
		{"pasta salad", "Pasta (dry)", false},
		{"", "Pasta (dry)", false},
	} {
		assert.Equal(t, c.want, NamesFood(Fold(c.name), c.word), "%s: %s", c.word, c.name)
	}
}
