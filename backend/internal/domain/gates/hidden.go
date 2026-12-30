package gates

import (
	"slices"
	"strings"

	"github.com/jaltszeimer/plantry/backend/internal/domain/diet"
)

// AllergenCodes are the allergen codes a Household may list (the EU's main
// allergen groups that matter for a home kitchen). lactose is the milk sugar:
// every dairy product holds it unless its name says it is lactose-free, so a
// lactose-intolerance chip lets lactose-free milk through and a milk chip
// does not.
var AllergenCodes = []string{"nuts", "peanut", "dairy", "lactose", "egg", "gluten", "fish", "shellfish", "soy", "celery", "mustard", "sesame", "lupin"}

// allergenGroup is how an ingredient name shows one allergen group. Keywords
// are folded (diet.Fold): "=x" an exact word, "-x" a word's ending, "^x" a
// word's start, otherwise a part of a word; a keyword with a space or a
// hyphen is looked for in the whole name. not lists names that hold a
// keyword but none of the group ("Kokosnuss", "Hafermilch"), cut out before
// matching; free lists words saying the product is free of the group
// ("glutenfrei", "vegan"), which clear the group, compound ingredients
// included. Where a word is ambiguous the group is assumed: a missed allergen
// is worse than a dish left out.
type allergenGroup struct {
	code     string
	keywords []string
	not      *strings.Replacer
	free     []string
}

// plantPrefixes and dairyWords name the plant products sold under a dairy
// word ("Hafermilch", "soy yoghurt", "Kokos-Sahne", "cashew cheese").
var (
	plantPrefixes = []string{
		"soja", "soya", "soy", "hafer", "oat", "kokosnuss", "kokos", "coconut", "mandel", "almond", "cashew", "reis", "rice",
		"erbsen", "pea", "hanf", "hemp", "dinkel", "spelt", "pflanzen", "plant", "macadamia", "haselnuss", "hazelnut", "lupinen", "lupin", "erdnuss", "peanut",
	}
	dairyWords = []string{"milch", "milk", "joghurt", "jogurt", "yoghurt", "yogurt", "sahne", "kochsahne", "cream", "creme", "cuisine", "kaese", "cheese", "quark", "kefir", "butter"}
	// plantButters are spreads named butter that hold no milk. "Nussbutter"
	// is not among them: it is also browned butter.
	plantButters = []string{
		"erdnuss", "peanut", "mandel", "almond", "cashew", "kakao", "cocoa", "kokos", "coconut", "shea", "apfel", "apple",
		"sonnenblumenkern", "sunflower", "seed", "kuerbiskern", "pumpkin seed", "haselnuss", "hazelnut", "pistazien", "pistachio", "macadamia",
		"walnuss", "walnut", "sesam", "sesame", "soja", "soy", "nut",
	}
)

// plantDairyCuts cuts the plant products named after dairy, each only from
// the start of a word ("goat cheese" holds no "oat cheese"); the name is in
// words (normal).
func plantDairyCuts(extra ...string) *strings.Replacer {
	var pairs []string
	cut := func(s string) { pairs = append(pairs, " "+s, " ") }
	for _, p := range plantPrefixes {
		for _, d := range dairyWords {
			cut(p + d)
			cut(p + " " + d)
		}
	}
	for _, p := range plantButters {
		cut(p + "butter")
		cut(p + " butter")
	}
	for _, s := range append([]string{
		"oat based cooking cream", "butternut", "butterbohne", "butter bean", "butterhead", "buttercup",
		"buttersalat", "butterpilz", "cream of tartar", "bean curd", "veganer kaese", "vegan cheese", "fischsauce",
	}, extra...) {
		cut(s)
	}
	return strings.NewReplacer(pairs...)
}

var allergenGroups = []allergenGroup{
	{
		code: "nuts", keywords: append([]string{
			"brazil nut", "pine nut", "pignoli", "krokant", "praline", "gianduja", "frangipane",
			"amarett", "nuss", "nuesse", "=nut", "=nuts", "-nut", "-nuts", "studentenfutter", "trail mix",
		}, diet.TreeNuts...),
		not: strings.NewReplacer("kokosnuss", " ", "kokosnuesse", " ", "coconut", " ", "muskatnuss", " ", "muskatnuesse", " ", "nutmeg", " ",
			"erdnuss", " ", "erdnuesse", " ", "peanut", " ", "groundnut", " ", "butternut", " ", "erdmandel", " ", "tiger nut", " ", "chestnut", " ",
			"doughnut", " ", "donut", " ", "nussschinken", " "),
		free: []string{"nussfrei", "nut-free", "nut free", "ohne nuss ", "ohne nuesse "},
	},
	{
		code: "peanut", keywords: []string{"erdnuss", "erdnuesse", "peanut", "groundnut", "arachis", "satay", "=sate", "studentenfutter", "trail mix"},
		free: []string{"erdnussfrei", "peanut-free", "peanut free"},
	},
	{
		code: "dairy", keywords: []string{
			"milch", "milk", "kaese", "cheese", "butter", "sahne", "rahm", "creme", "cream", "joghurt", "jogurt", "yogurt", "yoghurt", "quark", "kefir",
			"molke", "whey", "schmand", "ghee", "mascarpone", "ricotta", "mozzarella", "burrata", "parmesan", "parmigiano", "pecorino", "=grana",
			"gouda", "edamer", "=edam", "emmentaler", "emmental", "gruyere", "greyerzer", "appenzeller", "tilsiter", "cheddar", "feta", "halloumi",
			"paneer", "gorgonzola", "roquefort", "camembert", "=brie", "manchego", "raclette", "provolone", "scamorza", "taleggio", "fontina",
			"skyr", "labneh", "labne", "ayran", "casein", "kasein", "laktose", "lactose", "pudding", "custard", "=latte", "dulce de leche", "curd",
			"tortellini", "tortelloni", "=lassi", "=kulfi", "margarine", "schokolade", "schoko", "chocolate", "gratin", "auflauf",
			"kartoffelpueree", "kartoffelbrei", "kartoffelstampf", "mashed potato", "white sauce", "proteinpulver", "protein powder", "protein shake", "proteinshake",
		},
		not:  plantDairyCuts(),
		free: dairyFree,
	},
	{
		code: "egg", keywords: []string{
			"=ei", "=eier", "=eiern", "-ei", "-eier", "^eier", "eigelb", "eiklar", "eidotter", "eiweiss", "eipulver", "eiprodukt", "eischnee",
			"egg", "omelet", "frittata", "meringue", "baiser", "custard", "spaetzle", "knoepfle", "schupfnudel", "tortellini", "tortelloni",
			"ravioli", "maultasche", "tagliatelle", "pappardelle", "fettuccine", "bandnudel", "=mie", "gnocchi", "biskuit", "zabaione",
		},
		not: strings.NewReplacer("freier", " ", "frei", " ", "eggplant", " ", "veggie", " ", "reggiano", " ", "salbei", " ", "brei", " ", "allerlei", " ", "polei", " ",
			"eierschwammerl", " "),
		free: []string{"eifrei", "egg-free", "egg free", "ohne ei ", "ohne eier ", "vegan"},
	},
	{
		code: "gluten", keywords: []string{
			"weizen", "wheat", "dinkel", "^spelt", "roggen", "=rye", "gerste", "barley", "graupen", "gruenkern", "=emmer", "einkorn", "kamut",
			"triticale", "hafer", "^oat", "nudel", "noodle", "pasta", "spaghetti", "penne", "tagliatelle", "pappardelle", "fettuccine", "fusilli",
			"lasagne", "lasagna", "rigatoni", "farfalle", "linguine", "maccheroni", "macaroni", "makkaroni", "orecchiette", "tortellini",
			"tortelloni", "ravioli", "maultasche", "gnocchi", "spaetzle", "knoepfle", "schupfnudel", "orzo", "kritharaki", "couscous", "bulgur",
			"freekeh", "seitan", "semmel", "broetchen", "brot", "bread", "=toast", "baguette", "ciabatta", "focaccia", "bagel", "brezel", "breze",
			"pretzel", "croissant", "tortilla", "wrap", "=pita", "pitta", "=naan", "chapati", "=roti", "zwieback", "keks", "cookie", "biscuit",
			"biskuit", "cracker", "kuchen", "muffin", "waffel", "waffle", "crepe", "paniermehl", "broesel", "breadcrumb", "panko", "griess",
			"semolina", "durum", "vollkorn", "=mehl", "-mehl", "flour", "teig", "dough", "pastry", "=bier", "-bier", "^bier", "=beer", "=beers",
			"malz", "=malt", "malted", "malt extract", "muesli", "granola", "paniert", "breaded", "knoedel", "dumpling", "pizza", "=bun", "=buns",
			"strudel", "crouton", "tempura", "udon", "ramen", "soba", "=mie", "pumpernickel", "maggi", "gebaeck", "saucenbinder", "sossenbinder",
			"sauce thickener", "roestzwiebel", "fried onion", "fried shallot", "fried asian shallot", "crispy onion", "shaoxing", "chinese cooking wine", "gyoza",
			"tabouleh", "tabbouleh", "taboule", "burrito", "quesadilla", "enchilada", "white sauce", "fischstaebchen", "fish finger",
			"fish stick", "fish and chips", "fruehlingsrolle", "spring roll", "burger", "wonton", "dim sum", "sandwich", "hot dog", "hotdog",
		},
		// A compound flour is cut whole before its grain: "Buchweizenmehl"
		// must not leave "mehl" behind.
		not: strings.NewReplacer("buchweizenmehl", " ", "buckwheat flour", " ", "johannisbrotkernmehl", " ", "buchweizen", " ", "buckwheat", " ", "reisnudel", " ", "rice noodle", " ", "glasnudel", " ", "glass noodle", " ",
			"konjak", " ", "konjac", " ", "shirataki", " ", "zucchininudel", " ", "zoodle", " ", "zucchini noodle", " ", "courgette noodle", " ", "broth", " ", "reismehl", " ", "rice flour", " ", "maismehl", " ",
			"corn flour", " ", "cornflour", " ", "kichererbsenmehl", " ", "chickpea flour", " ", "gram flour", " ", "kartoffelmehl", " ",
			"potato flour", " ", "mandelmehl", " ", "almond flour", " ", "kokosmehl", " ", "coconut flour", " ", "linsenmehl", " ",
			"lentil flour", " ", "johannisbrot", " ", "tapioka", " ", "tapioca", " ", "hirsemehl", " ", "millet flour", " ", "quinoamehl", " ",
			"amaranthmehl", " ", "teffmehl", " ", "sojamehl", " ", "soy flour", " ", "lupinenmehl", " ", "lupin flour", " ", "erdmandelmehl", " ",
			"maistortilla", " ", "mais-tortilla", " ", "mais tortilla", " ", "corn tortilla", " ", "corn-tortilla", " ", "schmalz", " ", "tortilla chip", " ", "tortillachip", " ", "reiscracker", " ", "rice cracker", " ",
			"reiswaffel", " ", "rice cake", " ", "maltodextrin", " ", "vollkornreis", " "),
		free: []string{"glutenfrei", "gluten-free", "gluten free", "ohne gluten ", "senza glutine"},
	},
	{
		code: "fish", keywords: []string{
			"fisch", "fish", "lachs", "salmon", "tuna", "forelle", "trout", "kabeljau", "=cod", "dorsch", "dorade", "seelachs", "hering", "herring",
			"matjes", "rollmops", "sardine", "sardelle", "anchov", "makrele", "mackerel", "haddock", "zander", "pangasius", "seehecht", "=hake",
			"barsch", "=perch", "tilapia", "scholle", "plaice", "flunder", "flounder", "steinbutt", "turbot", "heilbutt", "halibut", "seezunge",
			"=sole", "sea bass", "seabass", "branzino", "karpfen", "=carp", "hecht", "=pike", "-aal", "=eel", "surimi", "kaviar", "caviar",
			"=rogen", "-rogen", "=roe", "saibling", "sprotte", "sprat", "=wels", "catfish", "waller", "mahi", "swordfish", "goldbrasse", "bonito", "dashi",
			"garum", "bacalao", "bacalhau",
		},
		not: strings.NewReplacer("tintenfisch", " ", "shellfish", " ", "crayfish", " ", "cuttlefish", " ", "starfish", " ", "jellyfish", " ",
			"lachsschinken", " "),
		free: []string{"vegan", "vegetari"},
	},
	{
		code: "shellfish", keywords: []string{
			"garnele", "shrimp", "prawn", "krabbe", "crab", "hummer", "lobster", "langust", "scampi", "krebs", "crayfish", "muschel", "mussel",
			"scallop", "auster", "oyster", "=clam", "=clams", "vongole", "tintenfisch", "kalmar", "calamar", "squid", "octopus", "oktopus",
			"=krake", "sepia", "cuttlefish", "escargot", "weinbergschnecke", "meeresfruecht", "seafood", "frutti di mare", "krustentier",
			"schalentier", "weichtier", "abalone", "seeigel", "sea urchin",
		},
		not: strings.NewReplacer("austernpilz", " ", "austernseitling", " ", "oyster mushroom", " ", "crab apple", " ", "crabapple", " ",
			"muschelnudel", " "),
		free: []string{"vegan", "vegetari"},
	},
	{code: "soy", keywords: []string{"soja", "soy", "tofu", "tempeh", "edamame", "miso", "natto", "yuba", "shoyu", "tamari"}},
	{code: "celery", keywords: []string{"sellerie", "celery", "celeriac", "suppengruen", "soup green", "mirepoix"}},
	{code: "mustard", keywords: []string{"senf", "mustard", "dijon"}},
	{code: "sesame", keywords: []string{"sesam", "tahini", "tahin", "halva", "halwa", "helva", "gomasio", "zaatar", "za atar"}},
	{code: "lupin", keywords: []string{"lupin"}},
}

// Free words say the whole product, or the part of its name they stand in,
// is free of a group; an "ohne X" ends at a word ("ohne Milchzucker" is no
// "ohne Milch"). "pflanzlich" is none: "Käse mit pflanzlichem Lab".
var (
	dairyFree   = []string{"milchfrei", "dairy-free", "dairy free", "ohne milch ", "ohne milchprodukte ", "vegan", "plant-based", "plant based"}
	lactoseFree = []string{
		"laktosefrei", "lactosefrei", "lactose-free", "lactose free", "ohne laktose ", "ohne lactose ", "ohne milchzucker ",
		"milchzuckerfrei",
	}
)

// phrases returns the keywords looked for in the whole name: those with a
// space or a hyphen.
func phrases(kws []string) []string {
	var out []string
	for _, k := range kws {
		if strings.ContainsAny(k, " -'") && !strings.HasPrefix(k, "-") {
			out = append(out, k)
		}
	}
	return out
}

// normal is a folded name as its words between single spaces, with a space
// at either end: what the cut lists and phrases are matched against.
func normal(folded string) string { return " " + strings.Join(words(folded), " ") + " " }

// matches reports whether the folded name s holds a keyword.
func matches(s string, kws []string) bool {
	return anyWord(words(s), kws) || containsAny(s, phrases(kws))
}

// allergensOf lists the allergen groups an ingredient name states plainly.
func allergensOf(folded string) []string {
	var out []string
	n := normal(folded)
	for _, g := range allergenGroups {
		s := n
		if g.not != nil {
			s = g.not.Replace(s)
		}
		if matches(s, g.keywords) {
			out = append(out, g.code)
		}
	}
	return out
}

// expand is what an ingredient name holds: the allergens it states plainly
// and those of the compound ingredients it names (hidden, dishes), less
// those its name says it is free of (heldIn); the least strict diet class such
// a compound forces and the terms it implies for a never item. folded is the
// folded name.
func expand(folded string) (allergens []string, class diet.Class, implied []string) {
	vegan := containsAny(folded, veganWords)
	compounds(func(h compound, dish bool) {
		if matches(notHidden.Replace(" "+folded+" "), h.keywords) {
			if !dish || !vegan {
				class = lessStrict(class, h.class)
			}
			implied = append(implied, h.implies...)
		}
	})
	return heldIn(folded, func(s string) []string { return statedIn(stripFree(s)) }), class, implied
}

// heldIn is what in reads from the folded name, less the groups the name says
// it is free of, in AllergenCodes order; with dairy comes lactose.
//
// Free words speak for one part of the name (nameParts): a group is held
// when a part that is not cleared of it holds it. A part is cleared of a
// group by a free word of the group in itself or in its qualifier: a part
// that is nothing but free words ("vegan", "(glutenfrei)", "lactose free")
// qualifies the part just before it, or the part after it when it comes
// first ("Vegan, Milch"). "Brot ohne Milch, mit Butter" holds dairy,
// "Joghurt, laktosefrei" no lactose, "Brot, vegan, und Ei" egg. A group only
// a phrase across parts names stays held.
func heldIn(folded string, in func(s string) []string) []string {
	parts := nameParts(folded)
	partHeld := make([][]string, len(parts))
	qualifier := make([]int, len(parts))
	for i := range qualifier {
		qualifier[i] = -1
	}
	for i, p := range parts {
		partHeld[i] = in(p)
		if onlyFreeWords(p) {
			switch {
			case i > 0:
				qualifier[i-1] = i
			case len(parts) > 1:
				qualifier[1] = i
			}
		}
	}
	cleared := func(i int, free []string) bool {
		if containsAny(parts[i]+" ", free) {
			return true
		}
		q := qualifier[i]
		return q >= 0 && containsAny(parts[q]+" ", free)
	}
	// heldBy: an uncleared part holds code, or no part holds it alone.
	heldBy := func(code string, free []string) bool {
		inPart := false
		for i := range parts {
			if slices.Contains(partHeld[i], code) {
				inPart = true
				if !cleared(i, free) {
					return true
				}
			}
		}
		return !inPart
	}
	var held []string
	for _, code := range in(folded) {
		free := []string(nil)
		if g := slices.IndexFunc(allergenGroups, func(g allergenGroup) bool { return g.code == code }); g >= 0 {
			free = allergenGroups[g].free
		}
		if heldBy(code, free) {
			held = append(held, code)
		}
	}
	if slices.Contains(held, "dairy") && heldBy("dairy", append(slices.Clone(lactoseFree), dairyFree...)) {
		held = append(held, "lactose")
	}
	var out []string
	for _, code := range AllergenCodes {
		if slices.Contains(held, code) {
			out = append(out, code)
		}
	}
	return out
}

// veganWords mark a product as plant-based: a dish row's diet class does
// not apply to it ("vegane Pfannkuchen").
var veganWords = []string{"vegan", "plant-based", "plant based"}

// freeWords are every group's free words and lactoseFree; they are no
// keywords ("laktosefrei" holds no "laktose").
var freeWords = func() *strings.Replacer {
	var pairs []string
	add := func(ws []string) {
		for _, w := range ws {
			pairs = append(pairs, w, " ")
		}
	}
	for _, g := range allergenGroups {
		add(g.free)
	}
	add(lactoseFree)
	return strings.NewReplacer(pairs...)
}()

// stripFree is a folded part without its free words.
func stripFree(part string) string { return freeWords.Replace(" " + part + " ") }

// endings are what a free word leaves of an inflected adjective
// ("glutenfreie", "vegetarisch").
var endings = []string{"e", "er", "es", "en", "em", "n", "s", "sch", "sche", "scher", "sches", "schen", "schem"}

// onlyFreeWords reports whether a part is nothing but free words.
func onlyFreeWords(part string) bool {
	if stripFree(part) == " "+part+" " {
		return false
	}
	for _, w := range words(stripFree(part)) {
		if !slices.Contains(endings, w) {
			return false
		}
	}
	return true
}

// FreeClaims lists the allergen groups a dish's name claims to be free of: by a
// free word ("vegan", "glutenfrei"), by a group's name with the ending of a
// restriction chip ("selleriefrei"), or by one after "ohne" or before "free".
// It is for names of dishes only; an ingredient's name is read by heldIn.
func FreeClaims(name string) []string {
	folded := diet.Fold(name)
	var out []string
	for _, p := range nameParts(folded) {
		for _, g := range allergenGroups {
			if containsAny(p+" ", g.free) {
				out = appendUnique(out, g.code)
			}
		}
		if containsAny(p+" ", lactoseFree) {
			out = appendUnique(out, "lactose")
		}
	}
	for _, w := range words(strings.ReplaceAll(folded, "-", "")) {
		for _, end := range append([]string{""}, endings...) {
			stem := strings.TrimSuffix(w, end)
			if slices.ContainsFunc(chipSuffixes, func(suf string) bool { return strings.HasSuffix(stem, suf) }) {
				out = appendUnique(out, RestrictionAllergens(stem)...)
			}
		}
	}
	for _, free := range []string{" ohne ", " without ", " free of ", " frei von "} {
		for _, after := range strings.Split(normal(folded), free)[1:] {
			after, _, _ = strings.Cut(" "+after, " mit ")
			after, _, _ = strings.Cut(after, " with ")
			out = appendUnique(out, RestrictionAllergens(after)...)
		}
	}
	ws := words(folded)
	for i, w := range ws {
		if i > 0 && (w == "free" || w == "frei") {
			out = appendUnique(out, RestrictionAllergens(ws[i-1])...)
		}
	}
	return out
}

// notHidden cuts the raw ingredients named after a dish of hidden before it
// is looked for: lasagne sheets are pasta, risotto rice is rice.
var notHidden = strings.NewReplacer("lasagneplatte", " ", "lasagne sheet", " ", "lasagna sheet", " ", "lasagne noodle", " ",
	"lasagna noodle", " ", "risottoreis", " ", "risotto rice", " ", "rice cake", " ", "fish cake", " ")

// partBreaks split a name into the parts a free word can speak for.
var partBreaks = strings.NewReplacer(",", "|", ";", "|", "(", "|", ")", "|", " mit ", "|", " with ", "|", " und ", "|", " and ", "|",
	" & ", "|", " plus ", "|", " sowie ", "|")

// nameParts are the folded name's parts ("brot ohne milch", "butter").
func nameParts(folded string) []string {
	var out []string
	for _, p := range strings.Split(partBreaks.Replace(" "+folded+" "), "|") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// statedIn is what a folded name or part holds, stated or as a compound.
func statedIn(s string) []string {
	held := allergensOf(s)
	compounds(func(h compound, _ bool) {
		if matches(notHidden.Replace(" "+s+" "), h.keywords) {
			held = appendUnique(held, h.allergens...)
		}
	})
	return held
}

// IngredientAllergens lists the allergen codes an ingredient name holds, in
// AllergenCodes order, compound ingredients' included ("Pesto": nuts, dairy,
// lactose). It reads the name only: traces, "may contain", a product outside
// the hidden table and a generic name on no keyword list are not seen.
func IngredientAllergens(name string) []string {
	a, _, _ := expand(diet.Fold(name))
	return a
}

// compound is an ingredient whose parts are not in its name. Keywords as in
// allergenGroup. class is the least restrictive diet class the product
// forces; implies are extra folded terms a never item can hit.
type compound struct {
	keywords  []string
	allergens []string
	class     diet.Class
	implies   []string
}

// hidden lists composite ingredients (spec §5.10 "hidden ones";
// recipe-pipeline §7 block 2). Sources: EU 1169/2011 Annex II, common
// recipes.
var hidden = []compound{
	{[]string{"pesto"}, []string{"nuts", "dairy"}, diet.Vegetarian, []string{"pinienkern", "nuss", "kaese", "parmesan", "cheese"}},
	{[]string{"worcester"}, []string{"fish", "celery"}, diet.Pescetarian, []string{"fisch", "sardelle", "anchov"}},
	{[]string{"fischsauce", "fish sauce", "nam pla"}, []string{"fish"}, diet.Pescetarian, []string{"fisch"}},
	{[]string{"austernsauce", "oyster sauce"}, []string{"shellfish"}, diet.Pescetarian, []string{"auster", "muschel"}},
	{[]string{"gelatine", "gelatin"}, nil, diet.Omnivore, []string{"schwein", "rind", "tier"}},
	{[]string{"bruehwuerfel", "bruehe", "bouillon", "stock cube", "brueh", "gemuesebruehe"}, []string{"celery", "gluten"}, diet.Unknown, nil},
	{[]string{"mayonnaise", "mayo", "remoulade", "aioli"}, []string{"egg", "mustard"}, diet.Vegetarian, []string{"ei"}},
	{[]string{"caesar"}, []string{"fish", "egg", "dairy"}, diet.Pescetarian, []string{"fisch", "sardelle", "anchov", "ei"}},
	{[]string{"sojasauce", "soy sauce", "shoyu", "tamari"}, []string{"soy", "gluten"}, diet.Vegan, nil},
	{[]string{"nutella", "nuss-nougat", "nusscreme"}, []string{"nuts", "dairy"}, diet.Vegetarian, []string{"haselnuss", "nuss"}},
	{[]string{"tzatziki", "raita"}, []string{"dairy"}, diet.Vegetarian, []string{"joghurt"}},
	{[]string{"hummus"}, []string{"sesame"}, diet.Vegan, []string{"sesam"}},
	{[]string{"tiramisu"}, []string{"egg", "dairy", "gluten"}, diet.Vegetarian, nil},
}

// dishes are dishes and products named without their flour, egg, milk or
// nuts, each decided on the safe side. Their class does not apply to a name
// marked vegan (veganWords): "vegane Pfannkuchen" is no diet conflict, a
// plain "Lemon curd" is.
var dishes = []compound{
	{[]string{"=fond", "-fond", "=stock", "=broth", "broth", "suppengruen"}, []string{"celery"}, diet.Unknown, nil},
	{[]string{"zaziki"}, []string{"dairy"}, diet.Vegetarian, []string{"joghurt"}},
	// Sweet nut spreads hold milk powder ("Haselnuss-Creme", "hazelnut cream").
	{
		[]string{
			"haselnusscreme", "haselnuss-creme", "haselnuss creme", "nussnougat", "nougatcreme", "nougat creme", "nougat-creme",
			"hazelnut cream", "hazelnut spread", "hazelnut chocolate", "chocolate spread", "schokocreme", "schoko-creme", "schokoaufstrich",
		},
		[]string{"nuts", "dairy"},
		diet.Vegetarian,
		[]string{"haselnuss", "nuss"},
	},
	{[]string{"pfannkuchen", "eierkuchen", "pancake", "crepe", "waffel", "waffle", "brioche", "quiche", "kuchen"}, []string{"egg", "dairy", "gluten"}, diet.Vegetarian, []string{"ei"}},
	{[]string{"croissant", "blaetterteig", "puff pastry", "muerbeteig", "shortcrust", "bechamel"}, []string{"dairy", "gluten"}, diet.Vegetarian, nil},
	{[]string{"hollandaise", "carbonara", "lemon curd", "zabaione"}, []string{"egg", "dairy"}, diet.Vegetarian, []string{"ei"}},
	{[]string{"biskuit", "sponge"}, []string{"egg", "gluten"}, diet.Vegetarian, []string{"ei"}},
	{[]string{"satay", "=sate"}, []string{"peanut"}, diet.Unknown, []string{"erdnuss"}},
	{[]string{"dukkah", "duqqa"}, []string{"nuts", "sesame"}, diet.Vegan, nil},
	{[]string{"maggi"}, []string{"gluten"}, diet.Unknown, nil},
	{[]string{"frikadelle", "bulette", "meatball", "hackbaellchen", "fleischpflanzerl", "fleischkuechle"}, []string{"egg", "gluten"}, diet.Unknown, []string{"ei"}},
	{[]string{"spritzgebaeck"}, []string{"egg", "dairy", "gluten"}, diet.Vegetarian, []string{"ei"}},
	{[]string{"moussaka"}, []string{"egg", "dairy", "gluten"}, diet.Unknown, []string{"ei"}},
	{[]string{"currypaste", "curry paste"}, []string{"shellfish"}, diet.Unknown, nil}, // Thai pastes hold shrimp paste
	{[]string{"quesadilla"}, []string{"dairy"}, diet.Vegetarian, nil},
	{[]string{"=schnitzel", "nugget", "panade", "paniert", "breaded", "krokette", "croquette", "pierogi", "pirogge", "piroggen"}, []string{"egg", "gluten"}, diet.Vegetarian, []string{"ei"}},
	{[]string{"cordon bleu"}, []string{"egg", "dairy", "gluten"}, diet.Vegetarian, []string{"ei", "kaese"}},
	{[]string{"=pizza", "=pizzas", "-pizza"}, []string{"dairy", "gluten"}, diet.Vegetarian, nil},
	{[]string{"lasagne", "lasagna"}, []string{"egg", "dairy", "gluten"}, diet.Vegetarian, []string{"ei"}},
	{
		[]string{"semmelknoedel", "serviettenknoedel", "brezenknoedel", "brownie", "muffin", "donut", "doughnut", "kaiserschmarrn", "dampfnudel", "germknoedel", "=scone", "=scones"},
		[]string{"egg", "dairy", "gluten"},
		diet.Vegetarian,
		[]string{"ei"},
	},
	{[]string{"risotto", "panna cotta", "kartoffelgratin", "rahmspinat"}, []string{"dairy"}, diet.Vegetarian, nil},
	{
		[]string{"ice cream", "speiseeis", "vanilleeis", "schokoeis", "schokoladeneis", "erdbeereis", "milcheis", "sahneeis", "softeis", "eiscreme", "gelato"},
		[]string{"egg", "dairy"},
		diet.Vegetarian,
		[]string{"ei"},
	},
	{[]string{"frische pasta", "fresh pasta", "pasta fresca", "frischei"}, []string{"egg"}, diet.Vegetarian, []string{"ei"}},
	{[]string{"=cake", "=cakes", "cheesecake", "cupcake"}, []string{"egg", "dairy", "gluten"}, diet.Vegetarian, []string{"ei"}},
	{[]string{"katsu", "tonkatsu"}, []string{"egg", "gluten"}, diet.Vegetarian, []string{"ei"}},
	{[]string{"tikka"}, []string{"dairy"}, diet.Vegetarian, nil},
	{[]string{"korma"}, []string{"nuts", "dairy"}, diet.Vegetarian, nil},
	{[]string{"shakshuka", "bauernfruehstueck", "fried rice", "gebratener reis", "bratreis"}, []string{"egg"}, diet.Vegetarian, []string{"ei"}},
	{[]string{"kartoffelsalat", "potato salad"}, []string{"egg", "mustard"}, diet.Vegetarian, []string{"ei"}},
	{[]string{"falafel", "japanese curry", "japanese vegetable curry", "curry roux"}, []string{"gluten"}, diet.Unknown, nil},
}

// compounds calls f with every row of hidden and dishes.
func compounds(f func(c compound, dish bool)) {
	for _, c := range hidden {
		f(c, false)
	}
	for _, c := range dishes {
		f(c, true)
	}
}
