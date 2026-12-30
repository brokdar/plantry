package diet

import (
	"encoding/json"
	"os"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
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
			[]string{"Spaghetti Bolognese", "Penne, roh", "Tagliatelle, dry", "Gemüselasagne", "Lasagneplatten", "Käsespätzle", "Gnocchi", "Rice noodles, dry", "Schinken-Nudelauflauf", "Orecchiette", "Bucatini", "Spirelli", "Conchiglie", "Capellini", "Tagliolini", "Kritharaki", "Orzo", "Tortiglioni", "Hühnernudelsuppe", "Mac and cheese", "Glasnudeln", "Vollkornnudeln", "Pasta bake"},
			[]string{"Garlic prawns with courgette noodles", "Pasta sauce", "Couscous", "Mushroom risotto", "Pastinake", "Zucchini-Nudeln", "Zucchininudeln", "Courgette noodles", "Nudelsauce", "Pastasauce", "Nudelwasser"},
		},
		{
			[]string{"nuts", "nut", "Nüsse", "Nuss"},
			[]string{"Walnusskerne", "walnut halves", "Pecans", "Mandelblättchen", "Ground almonds", "Cashewkerne", "Pinienkerne", "Pine nuts", "Erdnussmus", "Peanut butter", "Nusskuchen", "Mixed nuts", "Hazelnuts", "Haselnüsse, gemahlen", "Brazil nuts", "Pistazien", "Macadamias", "Nougat", "Mandelmus"},
			[]string{"Coconut milk", "Kokosnüsse", "Nutmeg", "Muskatnuss, gerieben", "Butternut squash", "Butternusskürbis", "Doughnut", "Chestnut mushrooms", "Nutritional yeast", "Sonnenblumenkerne", "Coconuts", "Grated coconuts", "Doughnuts", "Donuts", "Butternuts", "Chestnuts", "Water chestnuts", "Minutes steak", "5-Minuten-Eier"},
		},
		{
			[]string{"bread", "Brot"},
			[]string{"Flatbread", "Fladenbrot", "Weizenbrötchen", "Baguette", "Ciabatta", "Burger buns", "Scrambled eggs on wholemeal toast", "Open turkey and cheddar sandwich", "Brothappen mit Frischkäse", "Belegte Brothälften", "Vollkornbrotscheiben", "Crispbread", "Knäckebrot", "Wholemeal rolls", "Pitas", "Buttertoast", "Naan", "Sourdough loaf", "Laugenstange", "Brioche", "Bagels", "Croutons", "Laugenbrezeln", "English muffins"},
			[]string{"Beef broth", "Bread crumbs", "Breadcrumbs", "Paniermehl", "Semmelbrösel", "Toasted sesame seeds", "Wheat tortillas", "Vegetable broths", "Getoastete Mandeln", "Brotaufstrich", "White rolled oats", "Spring rolls"},
		},
		{
			[]string{"rice", "Reis"},
			[]string{"Pilzrisotto", "Risottoreis", "Basmati rice, dry", "Hähnchen-Reis-Pfanne", "Sushi", "Paella", "Basmati", "Milchreis", "Wild rice", "Chicken pilaf", "Sushireis", "Reispfanne", "Reis-Hack-Pfanne"},
			[]string{"Rice noodles, dry", "Reisnudeln", "Reisessig", "Rice vinegar", "Preiselbeeren", "Reis-Nudeln", "Gerstenrisotto", "Bulgur pilaf", "Sushi nori", "Cauliflower risotto", "Graupen-Risotto", "Cauliflower rice", "Reiswein"},
		},
		{
			[]string{"potatoes", "Kartoffeln"},
			[]string{"Schnitzel mit Pommes", "Pommes frites, tiefgekühlt", "Kartoffelpuffer", "Rösti", "Oven chips", "Fish and chips", "Süßkartoffel-Pommes", "Steak frites", "Sweet potato fries", "Hash browns", "Potato wedges", "Kroketten", "Bratkartoffeln", "Erdäpfelsalat", "Kartoffelchips"},
			[]string{"Kartoffelstärke", "Potato starch", "Vegetable stir-fries", "Tortilla chips", "Tortillachips", "Banana chips", "Chocolate chips", "Gemüsechips", "Kale chips", "Vegetable crisps", "Parsnip fries", "Halloumi fries", "Stir fries", "Lemon wedges"},
		},
		{[]string{"mushrooms", "Pilze"}, []string{"Shiitake", "Pfifferlinge", "Portobello caps", "Champignons", "Steinpilzrisotto", "Mushrooms", "Kräuterseitlinge", "Austernpilze", "Waldpilzsuppe", "Enoki", "Morcheln", "Porcini, dried", "Chanterelles"}, []string{"Pilaw", "Pistazien"}},
		{
			[]string{"cheese", "Käse"},
			[]string{"Feta", "Mozzarella", "Gouda, jung", "Parmesan", "Halloumi", "Hüttenkäse", "Käsespätzle", "Grana Padano", "Appenzeller", "Provolone", "Stilton", "Cheeseburger", "Cream cheese", "Frischkäsetaler", "Bergkäse", "Camembert", "Brie", "Ricotta", "Gruyère", "Cottage cheese"},
			[]string{"Leberkäse", "Magerquark", "Fettuccine", "Edamame", "Fleischkäse", "Quark"},
		},
		{
			[]string{"berries", "Beeren"},
			[]string{"Blueberry Smoothie", "Heidelbeeren", "Erdbeerkonfitüre", "Mixed berries", "Preiselbeeren", "Strawberries", "Himbeeren", "Johannisbeeren", "Gooseberries", "Brombeere", "Cranberries, dried", "Stachelbeeren"},
			[]string{"Beer", "Lorbeer", "Lorbeerblätter", "Wacholderbeeren", "Juniper berries", "Beers", "Wheat berries", "Wacholderbeere"},
		},
		{[]string{"cabbage", "Kohl"}, []string{"Sauerkraut", "Wirsing", "Rotkohl", "Red cabbage", "Grünkohl", "Weißkohl", "Spitzkohl", "Weißkraut", "Coleslaw", "Kohlrouladen", "Rotkohlsalat", "Wirsingkohl", "Kimchi"}, []string{"Kohlrabi", "Bohnenkraut", "Holzkohle", "Mineralwasser mit Kohlensäure", "Kohlenhydratarmes Eis"}},
		{[]string{"legumes", "Hülsenfrüchte"}, []string{"Kichererbsen", "Red lentils", "White beans", "Tofu", "Black bean chili", "Split pea soup", "Dal", "Kidney beans", "Erbsensuppe", "Linsen", "Chickpeas", "Edamame", "Hummus"}, []string{"Green beans", "Linseed", "Erdnüsse", "Bohnenkaffee", "Green bean salad", "French beans", "Pea protein"}},
		{[]string{"beans", "Bohnen"}, []string{"Kidneybohnen", "Green beans", "Black bean chili", "Weiße Bohnen", "Gartenbohnensuppe", "Butter beans"}, []string{"Vanilla bean", "Bohnenkraut", "Kaffeebohnen", "Bohnenkaffee", "Coffee beans", "Jelly beans"}},
		{[]string{"peas", "Erbsen"}, []string{"Frozen peas", "Butterreis mit Erbsen", "Split pea soup", "Erbsensuppe", "Markerbsen"}, []string{"Chickpeas", "Kichererbsen-Curry", "Chick peas", "Erbsenprotein"}},
		{[]string{"lentils", "Linsen"}, []string{"Red lentils", "Tellerlinsen", "Berglinsensalat", "Dal"}, []string{"Linseed", "Kidney beans"}},
		{[]string{"beef", "Rind"}, []string{"Rinderhack", "Ground beef", "Rindersteak"}, []string{"Tamarind", "Tamarinde", "Lemon rind", "Rinde"}},
		{[]string{"salmon", "Lachs"}, []string{"Ofenlachs", "Smoked salmon", "Gravlax", "Lachsfilet"}, []string{"Seelachs", "Lachsschinken"}},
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
		// More words than one are found as they are written, in both languages.
		{"Reis-Nudeln", "Reisnudeln", true},
		{"Reis-Nudeln", "Rice noodles", true},
		{"rice noodles", "Reisnudeln", true},
		{"pasta sauce", "Nudelsauce", true},
		{"pasta sauce", "Pastasauce", true},
		{"cream cheese", "Tagliatelle with parmesan cream sauce", false},
		{"cream cheese", "Cream cheese", true},
		{"French bread", "French toast", false},
		{"nut butter", "Butter chicken with cashews", false},
		{"nut butter", "Hazelnut butter", true},
		{"pine nuts", "Pineapple cake with almonds", false},
		{"pine nuts", "Pine nuts", true},
		{"", "Pasta (dry)", false},
	} {
		assert.Equal(t, c.want, NamesFood(Fold(c.name), c.word), "%s: %s", c.word, c.name)
	}
}

// Every name a word alone finds and its kind does not is a look-alike on
// purpose. The names are those of the foods the matcher knows and, per kind,
// ones a word alone was wrong about.
func TestNamesFood_OnlyLookAlikesAreLeftOut(t *testing.T) {
	t.Parallel()
	b, err := os.ReadFile("../food/matchdata/synonyms.json")
	require.NoError(t, err)
	var foods []struct{ EN, DE []string }
	require.NoError(t, json.Unmarshal(b, &foods))
	require.NotEmpty(t, foods)
	for _, k := range []struct {
		words, lookAlikes []string
	}{
		{[]string{"pasta", "Nudeln", "noodles"}, []string{"pasta sauce", "pastasauce", "Garlic prawns with courgette noodles", "Zucchini-Nudeln", "Zucchininudeln", "Nudelwasser", "Dampfnudeln"}},
		{[]string{"nuts", "nut", "Nüsse", "Nuss"}, []string{"nutmeg", "ground nutmeg", "grated nutmeg", "chestnut mushrooms", "Nutritional yeast", "5-Minuten-Eier"}},
		{[]string{"bread", "Brot"}, []string{"vegetable broth", "chicken broth", "chicken stock broth", "beef broth", "dashi broth", "Bread crumbs", "Brotaufstrich"}},
		{[]string{"rice", "Reis"}, []string{
			"shaoxing rice wine", "chinese rice wine", "sweet rice wine", "reiswein", "süßer reiswein", "rice noodles", "reisnudeln", "Reis-Nudeln",
			"rice vinegar", "reisessig", "Cauliflower rice", "Blumenkohlreis",
		}},
		{[]string{"potatoes", "Kartoffeln"}, []string{"kartoffelstärke", "Kartoffelmehl", "Potato starch"}},
		{[]string{"mushrooms", "Pilze"}, nil},
		{[]string{"cheese", "Käse"}, nil},
		{[]string{"berries", "Beeren"}, []string{"beer", "juniper berries", "wacholderbeeren", "Lorbeer", "Wheat berries"}},
		{[]string{"cabbage", "Kohl"}, []string{"kohlrabi", "Holzkohle", "Mineralwasser mit Kohlensäure"}},
		{[]string{"legumes", "Hülsenfrüchte"}, nil},
		{[]string{"beans", "Bohnen"}, []string{"bohnenkraut", "vanilla bean", "Bohnenkaffee", "Coffee beans"}},
		{[]string{"peas", "Erbsen"}, []string{"kichererbsen", "getrocknete kichererbsen", "kichererbsen getrocknet", "kichererbsen trocken", "Chick peas"}},
		{[]string{"lentils", "Linsen"}, []string{"linseed"}},
		{[]string{"beef", "Rind"}, []string{"Lemon rind"}},
		{[]string{"salmon", "Lachs"}, []string{"seelachs", "Lachsschinken"}},
	} {
		names := slices.Clone(k.lookAlikes)
		for _, f := range foods {
			names = slices.Concat(names, f.EN, f.DE)
		}
		var out []string
		for _, n := range names {
			if slices.ContainsFunc(k.words, func(w string) bool { return NamesWord(Fold(n), Fold(w)) && !NamesFood(Fold(n), w) }) && !slices.Contains(out, n) {
				out = append(out, n)
			}
		}
		assert.ElementsMatch(t, k.lookAlikes, out, "%v", k.words)
	}
}
