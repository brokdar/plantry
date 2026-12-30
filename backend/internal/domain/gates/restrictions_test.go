package gates

import (
	"slices"
	"testing"
)

// TestRestrictionAllergens: a chip names an allergen group in English or in
// German, as a group, a common member or a phrase ("no nuts", "keine
// Milchprodukte", "nut allergy (severe)"); a word that only holds a group's
// letters (Eis, Eisen, Eintopf, Reis, coconut, nutmeg) names none, and a chip
// naming no group gives nothing. A lactose chip is lactose, not all dairy.
func TestRestrictionAllergens(t *testing.T) {
	cases := map[string][]string{
		"peanuts":                {"peanut"},
		"Erdnüsse":               {"peanut"},
		"Erdnussallergie":        {"peanut"},
		"groundnuts":             {"peanut"},
		"nuts":                   {"nuts"},
		"no nuts":                {"nuts"},
		"tree nuts":              {"nuts"},
		"nut allergy (severe)":   {"nuts"},
		"Nüsse":                  {"nuts"},
		"Nussallergie":           {"nuts"},
		"Schalenfrüchte":         {"nuts"},
		"Haselnuss":              {"nuts"},
		"Walnüsse":               {"nuts"},
		"Pekannüsse":             {"nuts"},
		"almonds":                {"nuts"},
		"cashews":                {"nuts"},
		"Marzipan":               {"nuts"},
		"Milch":                  {"dairy"},
		"milk":                   {"dairy"},
		"dairy-free":             {"dairy"},
		"keine Milchprodukte":    {"dairy"},
		"Milcheiweiß":            {"dairy"},
		"Milcheiweißallergie":    {"dairy"},
		"Casein":                 {"dairy"},
		"Kasein":                 {"dairy"},
		"whey":                   {"dairy"},
		"Käse":                   {"dairy"},
		"Kuhmilch":               {"dairy"},
		"lactose intolerance":    {"lactose"},
		"Laktoseintoleranz":      {"lactose"},
		"Laktose":                {"lactose"},
		"laktosefrei":            {"lactose"},
		"lactose-free":           {"lactose"},
		"Milchzucker":            {"lactose"},
		"egg":                    {"egg"},
		"eggs":                   {"egg"},
		"egg allergy":            {"egg"},
		"Ei":                     {"egg"},
		"Eier":                   {"egg"},
		"Eiallergie":             {"egg"},
		"Eiprodukte":             {"egg"},
		"Eiweiß":                 {"egg"},
		"Eigelb":                 {"egg"},
		"Hühnerei":               {"egg"},
		"gluten":                 {"gluten"},
		"glutenfrei":             {"gluten"},
		"gluten-free":            {"gluten"},
		"wheat":                  {"gluten"},
		"Weizen":                 {"gluten"},
		"coeliac":                {"gluten"},
		"celiac disease":         {"gluten"},
		"Zöliakie":               {"gluten"},
		"Hafer":                  {"gluten"},
		"oats":                   {"gluten"},
		"Roggen":                 {"gluten"},
		"rye":                    {"gluten"},
		"Dinkel":                 {"gluten"},
		"fish":                   {"fish"},
		"Fisch":                  {"fish"},
		"Fischallergie":          {"fish"},
		"shellfish":              {"shellfish"},
		"crustaceans":            {"shellfish"},
		"Krebstiere":             {"shellfish"},
		"Krustentiere":           {"shellfish"},
		"Schalentiere":           {"shellfish"},
		"Muscheln":               {"shellfish"},
		"Krabben":                {"shellfish"},
		"Garnelen":               {"shellfish"},
		"molluscs":               {"shellfish"},
		"Weichtiere":             {"shellfish"},
		"Meeresfrüchte":          {"shellfish"},
		"seafood":                {"shellfish"},
		"Tintenfisch":            {"shellfish"},
		"soy":                    {"soy"},
		"Soja":                   {"soy"},
		"celery":                 {"celery"},
		"Sellerie":               {"celery"},
		"mustard":                {"mustard"},
		"Senf":                   {"mustard"},
		"sesame":                 {"sesame"},
		"Sesam":                  {"sesame"},
		"lupin":                  {"lupin"},
		"Lupine":                 {"lupin"},
		"peanuts and milk":       {"peanut", "dairy"},
		"Milch, Eier und Weizen": {"dairy", "egg", "gluten"},
		"Laktose und Fisch":      {"lactose", "fish"},
		"peanut butter":          {"peanut"},
		// A plant milk names no milk, but oats are gluten.
		"Hafermilch": {"gluten"},
		"oat milk":   {"gluten"},
		// Traps: the letters of a group inside another word.
		"Eis":        nil,
		"Eisen":      nil,
		"Eintopf":    nil,
		"Reis":       nil,
		"Wein":       nil,
		"Brei":       nil,
		"coconut":    nil,
		"Kokosnuss":  nil,
		"nutmeg":     nil,
		"Muskatnuss": nil,
		"butternut":  nil,
		"buckwheat":  nil,
		"Buchweizen": nil,
		"eggplant":   nil,
		"goat":       nil,
		"Lachs":      nil, // one food: a never item, not a group
		// No group named: free text for the assistant.
		"no pork":    nil,
		"spicy":      nil,
		"vegetarian": nil,
		"Koriander":  nil,
		"":           nil,
	}
	for chip, want := range cases {
		if got := RestrictionAllergens(chip); !slices.Equal(got, want) {
			t.Errorf("%q: got %v, want %v", chip, got, want)
		}
	}
}

// TestHouseholdAllergens: the chips' groups together, each once, in
// AllergenCodes order.
func TestHouseholdAllergens(t *testing.T) {
	got := HouseholdAllergens([]string{"Milch", "peanuts", "no pork", "Erdnüsse"})
	if want := []string{"peanut", "dairy"}; !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	if got := HouseholdAllergens([]string{"spicy"}); got != nil {
		t.Errorf("a chip naming no group: got %v", got)
	}
}

// Short names of the expected code lists.
var (
	dl   = []string{"dairy", "lactose"}
	none []string
)

// TestIngredientAllergens: the ingredient side the chips are matched
// against, English and German. A compound ingredient brings its parts (pesto:
// nuts and dairy); every dairy product holds lactose unless it says it is
// lactose-free; a "free" word clears its group. Traps: a plant milk, plant
// butter or butternut holds no dairy (oat milk holds oats, so gluten), avocado
// no cod, buckwheat no gluten, a coconut or nutmeg no tree nut, Eisbergsalat
// and Reis no egg, squid is shellfish not fish.
func TestIngredientAllergens(t *testing.T) {
	cases := map[string][]string{
		// dairy
		"Vollmilch": dl, "Milch 3,5 %": dl, "Semi-skimmed milk, 1.5% fat": dl, "Buttermilch": dl, "Kondensmilch": dl,
		"Sahne": dl, "Schlagsahne 30 % Fett": dl, "Rahm": dl, "Sauerrahm": dl, "Schmand": dl, "Crème fraîche": dl, "heavy cream": dl,
		"sour cream": dl, "Butter": dl, "Butterschmalz": dl, "Ghee": dl, "Joghurt": dl, "Greek yoghurt, 2% fat": dl, "plain yogurt": dl,
		"Quark": dl, "Magerquark": dl, "Skyr": dl, "Kefir": dl, "Molke": dl, "whey protein": dl, "casein": dl,
		"Käse": dl, "Frischkäse": dl, "cream cheese": dl, "Mozzarella": dl, "Burrata": dl, "Parmesan": dl, "Parmigiano Reggiano": dl,
		"Pecorino": dl, "Grana Padano": dl, "Gouda": dl, "Edamer": dl, "Emmentaler": dl, "Gruyère": {"dairy", "lactose"},
		"Cheddar": dl, "Cheddar cheese": dl, "Feta": dl, "Halloumi": dl, "Paneer": dl, "Gorgonzola": dl, "Camembert": dl, "Brie": dl,
		"Ricotta": dl, "Mascarpone": dl, "goat cheese": dl, "Hüttenkäse": dl, "Butter oil, anhydrous": dl,
		"laktosefreie Milch": {"dairy"}, "lactose-free milk": {"dairy"}, "Laktosefreier Joghurt": {"dairy"},
		// not dairy
		"Hafermilch": {"gluten"}, "oat milk": {"gluten"}, "Oat drink": {"gluten"}, "Oat-based cooking cream": {"gluten"},
		"Mandelmilch": {"nuts"}, "Sojamilch": {"soy"}, "Soy drink, unsweetened": {"soy"}, "Soy yoghurt, plain": {"soy"},
		"Kokosmilch": none, "coconut milk": none, "Coconut milk, canned": none, "Kokos-Sahne": none, "coconut yogurt": none,
		"Haferjoghurt": {"gluten"}, "Reismilch": none, "Erdnussbutter": {"peanut"}, "peanut butter": {"peanut"},
		"Kakaobutter": none, "cocoa butter": none, "nut butter": {"nuts"}, "cashew butter": {"nuts"}, "almond butter": {"nuts"},
		"Butternut squash": none, "Butternut-Kürbis": none, "butter beans": none, "Vegan margarine": none, "veganer Käse": none,
		"Dark chocolate 70 % cocoa, vegan": none, "cream of tartar": none,
		// Nussbutter: browned butter, or a nut butter: both.
		"Nussbutter": {"nuts", "dairy", "lactose"},
		// egg
		"Ei": {"egg"}, "Eier": {"egg"}, "Eggs": {"egg"}, "egg": {"egg"}, "Hühnerei": {"egg"}, "Hühnereier": {"egg"},
		"Freilandeier": {"egg"}, "Bio-Eier": {"egg"}, "Eigelb": {"egg"}, "Eiklar": {"egg"}, "Eiweiß": {"egg"}, "egg yolk": {"egg"},
		"egg whites": {"egg"}, "Rührei": {"egg"}, "Spiegelei": {"egg"}, "Wachteleier": {"egg"}, "Volleipulver": {"egg"},
		"Eiernudeln": {"egg", "gluten"}, "egg noodles": {"egg", "gluten"}, "Spätzle": {"egg", "gluten"}, "Tortellini": {"dairy", "lactose", "egg", "gluten"},
		"Mayonnaise": {"egg", "mustard"}, "Eiweißbrot": {"egg", "gluten"}, "Baiser": {"egg"}, "meringue": {"egg"},
		// not egg
		"Eis": none, "Eisbergsalat": none, "Reis": none, "Basmatireis, trocken": none, "Salbei": none, "Brei": none, "Eiswürfel": none,
		"Kartoffelbrei": dl, "Kartoffelstampf": dl,
		"eggplant": none, "Veggie-Bratlinge": none, "Leipziger Allerlei": none,
		// gluten
		"Weizenmehl": {"gluten"}, "Mehl": {"gluten"}, "Dinkelmehl": {"gluten"}, "Roggenmehl": {"gluten"}, "flour": {"gluten"},
		"all-purpose flour": {"gluten"}, "Haferflocken": {"gluten"}, "Rolled oats": {"gluten"}, "oatmeal": {"gluten"},
		"Grieß": {"gluten"}, "Hartweizengrieß": {"gluten"}, "semolina": {"gluten"}, "Couscous": {"gluten"}, "Couscous, dry": {"gluten"},
		"Bulgur": {"gluten"}, "Graupen": {"gluten"}, "Seitan": {"gluten"}, "Brot": {"gluten"}, "Vollkornbrot": {"gluten"},
		"Brötchen": {"gluten"}, "Baguette": {"gluten"}, "Toast": {"gluten"}, "Whole grain bread": {"gluten"}, "Wheat tortillas": {"gluten"},
		"Tortilla": {"gluten"}, "Wraps": {"gluten"}, "Pita": {"gluten"}, "Nudeln": {"gluten"}, "Spaghetti": {"gluten"},
		"Durum wheat pasta, dry": {"gluten"}, "Penne": {"gluten"}, "Gnocchi": {"egg", "gluten"}, "Panko": {"gluten"},
		"Paniermehl": {"gluten"}, "Semmelbrösel": {"gluten"}, "breadcrumbs": {"gluten"}, "Blätterteig": {"dairy", "lactose", "gluten"},
		"puff pastry": {"dairy", "lactose", "gluten"}, "Bier": {"gluten"}, "beer": {"gluten"}, "Malzbier": {"gluten"},
		"Sojasauce": {"gluten", "soy"}, "soy sauce": {"gluten", "soy"}, "Udon": {"gluten"}, "Ramen-Nudeln": {"gluten"},
		"Kekse": {"gluten"}, "Knödel": {"gluten"}, "Pizzateig": {"gluten"}, "Croissant": {"dairy", "lactose", "gluten"},
		"Pfannkuchen": {"dairy", "lactose", "egg", "gluten"},
		// not gluten
		"Buchweizen": none, "Buchweizenmehl": none, "buckwheat flour": none, "Reisnudeln": none, "Rice noodles, dry": none,
		"Glasnudeln": none, "Reismehl": none, "Maismehl": none, "Kichererbsenmehl": none, "Rice cakes": none, "Polenta": none,
		"Quinoa": none, "Hirse": none, "glutenfreie Nudeln": none, "gluten-free pasta": none, "glutenfreies Brot": none,
		"Erdbeeren": none, "Johannisbeeren": none, "Heidelbeeren": none, "Johannisbrotkernmehl": none, "Mais-Tortillas": none,
		"Pastinake": none, "Vollkornreis": none,
		// nuts and peanuts
		"Mandeln": {"nuts"}, "Almonds": {"nuts"}, "Walnüsse": {"nuts"}, "Walnuts": {"nuts"}, "Haselnüsse": {"nuts"}, "Cashews": {"nuts"},
		"Pistazien": {"nuts"}, "Pekannüsse": {"nuts"}, "Paranüsse": {"nuts"}, "Macadamia": {"nuts"}, "Pinienkerne": {"nuts"},
		"gemischte Nüsse": {"nuts"}, "mixed nuts": {"nuts"}, "Nussmus": {"nuts"}, "Krokant": {"nuts"}, "Marzipan": {"nuts"},
		"Nougat": {"nuts"}, "Pesto Genovese": {"nuts", "dairy", "lactose"}, "Erdnüsse": {"peanut"}, "Peanuts": {"peanut"},
		"Studentenfutter": {"nuts", "peanut"},
		"Kokosnuss":       none, "Kokosraspeln": none, "coconut": none, "Muskatnuss": none, "nutmeg": none, "Erdmandel": none,
		"Maronen": none, "Nussschinken": none,
		// fish
		"Lachs": {"fish"}, "Salmon fillet, raw": {"fish"}, "Thunfisch": {"fish"}, "tuna": {"fish"}, "Kabeljau": {"fish"},
		"Kabeljaufilet": {"fish"}, "cod fillet": {"fish"}, "Forelle": {"fish"}, "trout": {"fish"}, "Makrele": {"fish"},
		"mackerel": {"fish"}, "Hering": {"fish"}, "herring": {"fish"}, "haddock": {"fish"}, "Zander": {"fish"},
		"Pangasius": {"fish"}, "Seehecht": {"fish"}, "Matjes": {"fish"}, "Rotbarsch": {"fish"}, "Sardellen": {"fish"},
		"anchovies": {"fish"}, "Sardinen": {"fish"}, "Fischsauce": {"fish"}, "fish sauce": {"fish"}, "Seelachs": {"fish"},
		"Dorade": {"fish"}, "Fischstäbchen": {"gluten", "fish"}, "fish fingers": {"gluten", "fish"}, "fish sticks": {"gluten", "fish"},
		"Fish and chips": {"gluten", "fish"},
		"Avocado":        none, "Lachsschinken": none,
		// shellfish
		"Garnelen": {"shellfish"}, "shrimp": {"shellfish"}, "prawns": {"shellfish"}, "Scampi": {"shellfish"},
		"Krabben": {"shellfish"}, "crab": {"shellfish"}, "Hummer": {"shellfish"}, "lobster": {"shellfish"},
		"Muscheln": {"shellfish"}, "Miesmuscheln": {"shellfish"}, "mussels": {"shellfish"}, "Jakobsmuscheln": {"shellfish"},
		"scallops": {"shellfish"}, "Oktopus": {"shellfish"}, "octopus": {"shellfish"}, "squid": {"shellfish"},
		"Calamari": {"shellfish"}, "Tintenfisch": {"shellfish"}, "Austern": {"shellfish"}, "Austernsauce": {"shellfish"},
		"Austernpilze": none,
		// soy, celery, mustard, sesame, lupin
		"Tofu": {"soy"}, "Tofu, firm": {"soy"}, "Tempeh": {"soy"}, "Edamame, shelled, frozen": {"soy"}, "Miso": {"soy"},
		"Sellerie": {"celery"}, "Staudensellerie": {"celery"}, "celery": {"celery"}, "Gemüsebrühe": {"gluten", "celery"},
		"Gemüsefond": {"celery"}, "vegetable stock": {"celery"}, "Suppengrün": {"celery"},
		"Hühnerbrühe Würfel": {"gluten", "celery"}, "Senf": {"mustard"}, "Dijon mustard": {"mustard"}, "Dijon": {"mustard"},
		"Sesam": {"sesame"}, "sesame seeds": {"sesame"}, "Tahini": {"sesame"}, "Hummus": {"sesame"}, "Lupinenmehl": {"lupin"},
		// none of the groups
		"Zwiebeln": none, "Onions": none, "Kartoffeln": none, "Potatoes": none, "Tomaten": none, "Olive oil": none,
		"Rapeseed oil": none, "Chickpeas, canned, drained": none, "Kidneybohnen": none, "Hähnchenbrust": none, "Rinderhack": none,
		"Banane": none, "Apple": none, "Maple syrup": none, "Honig": none,
		// A free word speaks for its part of the name: "ohne A, mit B" still
		// holds B, and "ohne Milchzucker" clears lactose at most.
		"Joghurt ohne Milchzucker": {"dairy"}, "Quark ohne Milchzucker": {"dairy"}, "Brot ohne Milch, mit Butter": {"dairy", "lactose", "gluten"},
		"Brot ohne Milch": {"gluten"}, "Käse mit pflanzlichem Lab": dl, "Hartkäse, pflanzliches Lab": dl,
		"pflanzliche Margarine mit Buttermilch": dl, "Kuchen ohne Eier": {"dairy", "lactose", "gluten"},
		"Kuchen ohne Ei, mit Eischnee": {"dairy", "lactose", "egg", "gluten"}, "glutenfreie Nudeln mit Weizenbrot-Croutons": {"gluten"},
		"Vegane Lasagne mit Käse": {"dairy", "lactose", "gluten"}, "vegane Pfannkuchen": {"gluten"},
		"Laktosefreie Milch mit Sahne": dl, "nussfreies Müsli mit Mandeln": {"nuts", "gluten"}, "Müsli ohne Nüsse": {"gluten"},
		// Sweet nut spreads hold milk; a nut milk does not.
		"Haselnuss-Creme": {"nuts", "dairy", "lactose"}, "Haselnusscreme": {"nuts", "dairy", "lactose"},
		"Haselnuss Creme": {"nuts", "dairy", "lactose"}, "hazelnut cream": {"nuts", "dairy", "lactose"},
		"hazelnut spread": {"nuts", "dairy", "lactose"}, "Nuss-Nougat-Creme": {"nuts", "dairy", "lactose"}, "Haselnussmilch": {"nuts"},
		// Dishes named without their flour, egg or milk.
		"Schnitzel": {"egg", "gluten"}, "Wiener Schnitzel": {"egg", "gluten"}, "Putenschnitzel": none, "Chicken Nuggets": {"egg", "gluten"},
		"Cordon bleu": {"dairy", "lactose", "egg", "gluten"}, "Frühlingsrollen": {"gluten"}, "Kroketten": {"egg", "gluten"},
		"Pizza Margherita": {"dairy", "lactose", "gluten"}, "vegane Pizza": {"gluten"}, "Burger buns": {"gluten"},
		"Veggie-Burger": {"gluten"}, "Lasagne": {"dairy", "lactose", "egg", "gluten"}, "Maultaschen": {"egg", "gluten"},
		"Semmelknödel": {"dairy", "lactose", "egg", "gluten"}, "Pierogi": {"egg", "gluten"}, "Gyoza": {"gluten"}, "Wontons": {"gluten"},
		"Udon noodles": {"gluten"}, "Hot Dog": {"gluten"}, "Brownies": {"dairy", "lactose", "egg", "gluten"},
		"Waffeln": {"dairy", "lactose", "egg", "gluten"}, "Kuchen": {"dairy", "lactose", "egg", "gluten"}, "Keks": {"gluten"},
		"Kartoffelgratin": dl, "Rahmspinat": dl, "Béchamelsauce": {"dairy", "lactose", "gluten"}, "Risotto": dl,
		"Vanillepudding": dl, "Milchschokolade": dl, "Vanilleeis": {"dairy", "lactose", "egg"}, "ice cream": {"dairy", "lactose", "egg"},
		"Lasagneplatten, trocken": {"gluten"}, "lasagne sheets, dry": {"gluten"}, "Risottoreis": none,
		"Cheesecake": {"dairy", "lactose", "egg", "gluten"}, "Chicken katsu bowl": {"egg", "gluten"}, "Chicken tikka masala": dl,
		"Vegetable korma": {"nuts", "dairy", "lactose"}, "Shakshuka": {"egg"}, "Kartoffelsalat": {"egg", "mustard"},
		"Falafel": {"gluten"}, "Chicken fried rice": {"egg"}, "Red curry paste, vegan": none, "Fischfrikadellen": {"egg", "gluten", "fish"},
		// A free word clears its own part, and a part of free words only the
		// part it qualifies: never a later "mit/with/und" part.
		"vegane Wurst mit Käse": dl, "Brot (glutenfrei) mit Weizenkleie": {"gluten"},
		"Haferflocken (glutenfrei), Weizenkleie": {"gluten"}, "Kuchen (glutenfrei) mit Dinkelmehl": {"dairy", "lactose", "egg", "gluten"},
		"Pizza (vegan) mit Mozzarella": {"dairy", "lactose", "gluten"}, "Pesto, vegan, mit Parmesan": {"nuts", "dairy", "lactose"},
		"Brötchen (vegan) mit Butter": {"dairy", "lactose", "gluten"}, "Eis (vegan) mit Sahne": dl, "Gelato, vegan, with egg": {"egg"},
		"Brot, vegan, und Ei": {"egg", "gluten"}, "Schokolade, vegan, with milk": dl, "Käse, vegan, mit Kuhmilch": dl,
		"Milch, vegan": none, "Vegan, Milch": none, "Käse (vegan)": none, "Pesto vegan": {"nuts"}, "veganer Käse aus Cashew": {"nuts"},
		"Schokolade vegan mit Haselnüssen": {"nuts"}, "Brot ohne Ei und Milch": {"dairy", "lactose", "gluten"},
		"Nudeln, glutenfrei, mit Ei": {"egg"}, "Bread, gluten-free, made with egg": {"egg"},
		"Kuchen ohne Gluten und Nüsse": {"nuts", "dairy", "lactose", "egg"}, "Brot ohne Gluten (Weizen)": {"gluten"},
		"Joghurt, laktosefrei": {"dairy"}, "Sahne, laktosefrei": {"dairy"}, "Milk, lactose free, with added calcium": {"dairy"},
		"Joghurt laktosefrei": {"dairy"}, "Laktosefrei": none,
		"Aioli": {"egg", "mustard"}, "Biskuitboden": {"egg", "gluten"}, "Frische Pasta": {"egg", "gluten"},
	}
	if len(cases) < 150 {
		t.Fatalf("table too small: %d", len(cases))
	}
	for name, want := range cases {
		if got := IngredientAllergens(name); !slices.Equal(got, want) {
			t.Errorf("%q: got %v, want %v", name, got, want)
		}
	}
}

func TestNamesIllness(t *testing.T) {
	for text, want := range map[string]bool{
		"Lena hat eine Nussallergie":   true,
		"Tom ist Allergiker":           true,
		"Milchunverträglichkeiten":     true,
		"two nut allergies":            true,
		"Opa hat Zöliakie":             true,
		"kein Gluten bitte":            true,
		"lactose intolerant":           true,
		"Tom verträgt keine Milch":     true,
		"Eier nicht vertragen":         true,
		"Tom doesn't tolerate milk":    true,
		"Gefahr einer Anaphylaxie":     true,
		"Freitags kein Fisch":          false,
		"alle essen gern Milchreis":    false,
		"we are free on Fridays, Frei": false,
	} {
		if got := NamesIllness(text); got != want {
			t.Errorf("NamesIllness(%q) = %v", text, got)
		}
	}
}
