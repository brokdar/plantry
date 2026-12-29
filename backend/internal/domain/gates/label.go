package gates

import (
	"slices"
	"strings"
	"sync"

	"github.com/jaltszeimer/plantry/backend/internal/domain/diet"
)

// productKind is a kind of bought product whose recipe differs from maker to
// maker: some hold the groups of may, some do not, and the name does not say
// which. Keywords and not as in allergenGroup, matched against the name in
// words (normal), so a phrase is written with spaces. A group belongs in may
// when it is a common ingredient of the kind, not when it is only a trace or
// in a rare recipe: a row nobody would check on a label makes the household
// stop reading the list.
type productKind struct {
	keywords []string
	may      []string
	not      *strings.Replacer
}

// Words that say a product replaces meat or milk. "Vegan" clears egg, dairy
// and fish as always; what is used instead is the open question.
var (
	veganAdjectives      = []string{"vegan", "vegane", "veganer", "veganes", "plant based", "pflanzlich", "pflanzliche", "pflanzlicher", "pflanzliches"}
	vegetarianAdjectives = []string{"vegetarian", "vegetarische", "vegetarischer", "vegetarisches", "veggie", "meatless", "meat free", "fleischlose", "fleischloser", "fleischloses"}
)

// pairs are the phrases "adjective noun" and, with keywords, the words given.
func pairs(adjectives, nouns []string, keywords ...string) []string {
	for _, a := range adjectives {
		for _, n := range nouns {
			keywords = append(keywords, a+" "+n)
		}
	}
	return keywords
}

// productKinds is worked out from what such products commonly hold (the
// groups of EU 1169/2011 Annex II). A group the name shows already
// (allergenGroups, hidden, dishes) is not open and need not be left out here.
var productKinds = []productKind{
	// Meat products.
	{
		keywords: []string{
			"wurst", "wuerst", "sausage", "salami", "chorizo", "mortadella", "leberkaese", "fleischkaese", "frankfurter", "=wiener", "knacker", "kabanos",
			"cabanossi", "debreziner", "cervelat", "pepperoni", "merguez", "landjaeger", "nduja", "aufschnitt", "cold cuts", "lunch meat", "luncheon meat",
			"pastete", "=pate", "frikadelle", "bulette", "meatball", "hackbaellchen", "fleischpflanzerl", "cevapcici", "koettbullar", "gyros", "doener", "kebab",
		},
		may: []string{"dairy", "gluten", "soy", "celery", "mustard"},
		not: strings.NewReplacer("wurstkraut", " ", "gyrosgewuerz", " ", "doenergewuerz", " ", "sausage casing", " ", "wurstdarm", " "),
	},
	{keywords: pairs(vegetarianAdjectives, []string{"wurst", "wuerst", "sausage", "aufschnitt", "cold cuts"}, "veggiewurst"), may: []string{"egg"}},
	{
		keywords: pairs(slices.Concat(veganAdjectives, vegetarianAdjectives),
			[]string{"hack", "mince", "ground", "meat", "fleisch", "chicken", "haehnchen", "beef", "patt", "burger", "bratling", "schnitzel", "nugget", "steak", "filet", "bacon", "speck", "ball", "frikadelle"},
			"falafel", "bratling", "veggieburger", "gemueseburger", "gemuesefrikadelle", "fleischersatz", "fleischalternative", "meat substitute", "meat alternative",
			"meat analog", "pflanzenhack", "veggiehack", "quorn"),
		may: []string{"egg", "gluten", "soy", "celery", "mustard", "sesame"},
	},
	{keywords: []string{"seitan"}, may: []string{"soy"}},
	{keywords: []string{"nugget", "paniert", "breaded", "fischstaebchen", "fish finger", "fish stick", "cordon bleu"}, may: []string{"dairy", "soy", "celery", "mustard"}},
	{keywords: []string{"mariniert", "marinated", "marinade"}, may: []string{"gluten", "soy", "celery", "mustard"}},
	{keywords: []string{"surimi", "crab stick", "imitation crab"}, may: []string{"egg", "gluten", "shellfish", "soy"}},

	// Sauces, dressings and pastes.
	{
		keywords: []string{
			"ketchup", "catsup", "tomatensauce", "tomatensosse", "tomatensoss", "tomato sauce", "pasta sauce", "pastasauce", "pastasosse", "nudelsauce", "nudelsosse",
			"spaghettisauce", "spaghetti sauce", "pizzasauce", "pizzasosse", "pizza sauce", "marinara", "arrabbiata", "arrabiata", "=sugo", "baked beans",
			"gemuesesaft", "vegetable juice", "suppengemuese", "soup vegetable", "gemuesemischung", "mischgemuese", "mixed vegetable",
		},
		may: []string{"celery"},
	},
	{keywords: []string{"bolognese", "=ragu"}, may: []string{"dairy", "gluten", "celery"}},
	{
		keywords: []string{"dressing", "salatsauce", "salatsosse", "remoulade", "aioli", "cocktailsauce", "cocktailsosse", "cocktail sauce", "thousand island", "tartar sauce", "tartare sauce", "sauce tartare", "burgersauce", "burgersosse", "burger sauce", "=dip", "-dip"},
		may:      []string{"dairy", "egg", "gluten", "fish", "celery", "mustard"},
		not:      strings.NewReplacer("salad dressing mayonnaise", " "),
	},
	{keywords: []string{"mayonnaise", "=mayo"}, may: []string{"dairy", "soy"}},
	{keywords: []string{"vinaigrette"}, may: []string{"celery", "mustard"}},
	{
		keywords: []string{"barbecuesauce", "barbecuesosse", "barbecue sauce", "bbq", "grillsauce", "grillsosse", "steaksauce", "steaksosse", "steak sauce"},
		may:      []string{"gluten", "fish", "soy", "celery", "mustard"},
		not:      strings.NewReplacer("barbecue rub", " ", "bbq rub", " "),
	},
	{
		keywords: []string{
			"bratensauce", "bratensosse", "bratensaft", "=gravy", "sossenpulver", "saucenpulver", "currysauce", "currysosse", "curry sauce", "rahmsauce", "rahmsosse",
			"sahnesauce", "sahnesosse", "cream sauce", "kaesesauce", "kaesesosse", "cheese sauce", "pfeffersauce", "pfeffersosse", "peppercorn sauce", "jaegersauce",
			"jaegersosse", "knoblauchsauce", "knoblauchsosse", "garlic sauce",
		},
		may: []string{"dairy", "gluten", "soy", "celery", "mustard"},
	},
	{keywords: []string{"currypaste", "curry paste", "thai paste", "laksa", "tom yam", "tom yum"}, may: []string{"fish", "shellfish", "mustard"}},
	{keywords: []string{"sambal", "kimchi", "kimtschi", "kimchee"}, may: []string{"fish", "shellfish"}, not: strings.NewReplacer("sambal oelek", " ", "sambal olek", " ", "sambal ulek", " ")},
	{keywords: []string{"teriyaki", "hoisin", "ssamjang", "bulgogi", "stir fry sauce", "woksauce", "woksosse", "wok sauce"}, may: []string{"gluten", "soy", "sesame"}},
	{keywords: []string{"gochujang", "doubanjiang", "black bean sauce", "bohnenpaste", "ponzu", "oyster sauce", "austernsauce", "worcester"}, may: []string{"gluten", "soy"}},
	{keywords: []string{"=miso", "misopaste"}, may: []string{"gluten"}},
	{keywords: []string{"wasabi", "chutney", "masala paste", "tikka paste", "korma paste", "madras paste", "tandoori paste", "vindaloo paste"}, may: []string{"mustard"}},
	{keywords: []string{"tapenade"}, may: []string{"fish"}},
	{
		keywords: []string{
			"gewuerzgurke", "essiggurke", "cornichon", "gherkin", "=pickle", "=pickles", "mixed pickles", "pickled cucumber", "senfgurke", "relish", "piccalilli",
			"giardiniera", "rollmops", "bismarckhering",
		},
		may: []string{"celery", "mustard"},
	},
	{
		keywords: []string{"fleischsalat", "krautsalat", "coleslaw", "nudelsalat", "pasta salad", "macaroni salad", "kartoffelsalat", "potato salad", "eiersalat", "egg salad", "heringssalat", "waldorf"},
		may:      []string{"dairy", "egg", "celery", "mustard"},
	},

	// Seasoning, soups and ready meals.
	{keywords: []string{"currypulver", "curry pulver", "curry powder", "kraeutersalz", "herb salt", "herbed salt"}, may: []string{"celery", "mustard"}},
	{
		keywords: []string{
			"gewuerzmischung", "gewuerzsalz", "gewuerzzubereitung", "-gewuerz", "seasoning", "seasoned salt", "spice mix", "spice blend", "spice rub", "dry rub", "bbq rub", "barbecue rub",
			"=aromat", "=wuerze", "-wuerze", "wuerzmischung", "=fix",
		},
		may: []string{"dairy", "gluten", "soy", "celery", "mustard"},
		not: strings.NewReplacer("italienische gewuerz", " ", "lebkuchengewuerz", " ", "spekulatiusgewuerz", " ", "brotgewuerz", " ", "glueweingewuerz", " ", "italian seasoning", " ", "fuenf gewuerz", " ", "5 gewuerz", " "),
	},
	{
		keywords: []string{"brueh", "bouillon", "broth", "=stock", "=stocks", "=fond", "-fond", "suppenwuerfel", "demi glace", "demiglace"},
		may:      []string{"dairy", "gluten", "soy", "celery"},
		not:      strings.NewReplacer("dashi broth", " ", "dashi stock", " ", "dashibrueh", " ", "dashi brueh", " "),
	},
	{
		keywords: []string{
			"-suppe", "=suppen", "=soup", "=soups", "suppenpulver", "eintopf", "fertiggericht", "ready meal", "tv dinner", "pfannengemuese",
		},
		may: []string{"dairy", "gluten", "soy", "celery", "mustard"},
		not: strings.NewReplacer("soup bone", " ", "soup green", " ", "soup vegetable", " ", "soup meat", " ", "soup stock", " ", "soup beef broth", " ", "soup chicken broth", " ", "soup bouillon", " "),
	},

	// Bread, pasta and dough.
	{
		keywords: []string{
			"-brot", "-brote", "broetchen", "=semmel", "=semmeln", "=toast", "-toast", "-bread", "=breads", "bread roll", "dinner roll", "brezel", "breze", "pretzel", "knaecke",
			"zwieback", "cracker", "crouton", "breadcrumb", "bread crumb", "paniermehl", "semmelbroesel", "brotbroesel", "brotbackmischung", "bagel", "=pita", "pitta",
		},
		may: []string{"dairy", "soy", "sesame", "lupin"},
		not: strings.NewReplacer("johannisbrot", " ", "reiscracker", " ", "rice cracker", " ", "bread flour", " ", "sweetbread", " ", "gingerbread", " ", "shortbread", " ", "lebkuchen", " "),
	},
	{keywords: []string{"=bun", "=buns", "burgerbroetchen", "hamburgerbroetchen", "milchbroetchen", "=naan", "hefezopf", "challah", "hefeteig", "yeast dough"}, may: []string{"dairy", "egg", "soy", "sesame"}},
	{keywords: []string{"mehrkorn", "koernerbrot", "koernerbroetchen", "multigrain", "multi grain", "seeded bread"}, may: []string{"nuts"}},
	{keywords: []string{"maistortilla", "mais tortilla", "corn tortilla", "taco shell", "tacoschale", "tacos shells"}, may: []string{"gluten"}},
	{keywords: []string{"reiscracker", "rice cracker"}, may: []string{"gluten", "shellfish", "soy", "sesame"}},
	{keywords: []string{"kartoffelchips", "potato chip", "potato crisp", "=crisps", "tortilla chip", "tortillachip", "nacho"}, may: []string{"dairy", "gluten", "soy", "celery"}},
	{
		keywords: []string{"=nudel", "=nudeln", "suppennudel", "=noodle", "=noodles", "lasagneplatte", "lasagne sheet", "lasagna sheet", "lasagne noodle", "lasagna noodle", "teigwaren"},
		may:      []string{"egg"},
		not: strings.NewReplacer("rice noodle", " ", "glass noodle", " ", "cellophane noodle", " ", "soba noodle", " ", "udon noodle", " ", "konjac noodle", " ", "shirataki noodle", " ",
			"zucchini noodle", " ", "courgette noodle", " "),
	},
	{keywords: []string{"maultasche", "ravioli", "tortellini", "tortelloni"}, may: []string{"nuts", "dairy", "soy", "celery"}},
	{
		keywords: []string{"gyoza", "wonton", "wan tan", "fruehlingsrolle", "spring roll", "dim sum", "dumpling"}, may: []string{"egg", "shellfish", "soy", "celery", "sesame"},
		not: strings.NewReplacer("gyoza or wonton wrapper", " ", "gyoza wrapper", " ", "wonton wrapper", " ", "dumpling wrapper", " ", "spring roll wrapper", " ", "gyoza teigblaetter", " ",
			"wan tan blaetter", " ", "wan tan teig", " ", "teigblaetter fuer dumpling", " "),
	},
	{keywords: []string{"gyoza wrapper", "wonton wrapper", "dumpling wrapper", "gyoza teigblaetter", "wan tan blaetter", "wan tan teig", "teigblaetter fuer dumpling"}, may: []string{"egg"}},
	{keywords: []string{"knoedel", "kloesse", "=kloss", "kartoffelpuffer", "roesti", "hash brown", "kroketten", "croquette", "potato rosti"}, may: []string{"dairy", "egg", "gluten"}},
	{keywords: []string{"backpulver", "baking powder"}, may: []string{"gluten"}},

	// Sweets, cereals and spreads.
	{
		keywords: []string{"schokolade", "schoko", "chocolate", "kuvertuere", "couverture", "praline", "nutella", "nougat", "suessigkeit", "=candy", "candy bar"},
		may:      []string{"nuts", "peanut", "dairy", "gluten", "soy"},
	},
	{keywords: []string{"karamellsauce", "karamellsosse", "=karamell", "=karamellen", "caramel sauce", "=caramel", "=caramels", "=toffee", "=fudge"}, may: []string{"nuts", "dairy", "soy"}},
	{keywords: []string{"eiscreme", "speiseeis", "ice cream", "gelato", "vanilleeis"}, may: []string{"nuts", "soy"}},
	{
		keywords: []string{
			"muesli", "granola", "=riegel", "-riegel", "cereal bar", "protein bar", "energy bar", "energy ball", "breakfast cereal", "fruehstueckscerealien",
		},
		may: []string{"nuts", "peanut", "dairy", "gluten", "soy", "sesame"},
	},
	{keywords: []string{"cornflakes", "corn flakes"}, may: []string{"gluten"}},
	{keywords: []string{"nussmischung", "nussmix", "nusskernmischung", "mixed nuts", "nut mix"}, may: []string{"peanut"}},
	{keywords: []string{"koernermischung", "koernermix", "kernemischung", "kernemix", "kernmischung", "saatenmischung", "seed mix", "mixed seeds"}, may: []string{"nuts", "sesame"}},
	{
		keywords: []string{
			"keks", "cookie", "biscuit", "biskuit", "loeffelbiskuit", "ladyfinger", "gebaeck", "kuchen", "=cake", "=cakes", "cupcake", "muffin", "brownie", "waffel", "waffle", "lebkuchen",
			"gingerbread", "shortbread", "spekulatius", "stollen", "=torte", "-torte", "tortenboden", "pie crust", "backmischung", "baking mix", "cake mix",
		},
		may: []string{"nuts", "dairy", "egg", "soy", "lupin"},
		not: strings.NewReplacer("pfannkuchen", " ", "eierkuchen", " ", "reibekuchen", " ", "reiswaffel", " ", "maiswaffel", " ", "rice cake", " ", "corn cake", " ", "fish cake", " ", "crab cake", " ", "kuchengewuerz", " ", "brotbackmischung", " ", "tortenguss", " "),
	},
	{keywords: []string{"aufstrich", "=spread", "-spread"}, may: []string{"nuts", "dairy", "soy", "celery", "mustard", "sesame"}},
	{keywords: []string{"proteinpulver", "protein powder", "eiweisspulver"}, may: []string{"dairy", "egg", "soy"}},

	// What stands in for milk.
	{keywords: []string{"margarine"}, may: []string{"dairy", "soy"}},
	{
		keywords: pairs(append(veganAdjectives, "pflanzen"), []string{"kaese", "cheese", "feta", "mozzarella", "parmesan", "sahne", "cream", "creme", "joghurt", "yogurt", "yoghurt", "quark", "milch", "milk", "drink"},
			"pflanzenmilch", "pflanzendrink", "pflanzensahne", "plant milk"),
		may: []string{"nuts", "gluten", "soy"},
	},
}

// kindsIn is what a product of the folded name's kinds may hold.
func kindsIn(folded string) []string {
	var may []string
	n := normal(folded)
	for _, k := range productKinds {
		s := n
		if k.not != nil {
			s = k.not.Replace(s)
		}
		if matches(s, k.keywords) {
			may = appendUnique(may, k.may...)
		}
	}
	return may
}

// labelRead is what a name leaves to the label: the groups its kinds of
// product may hold, and those of them the name says it is free of.
type labelRead struct{ may, free []string }

// labelReadByName memoises labelOf by name, as detectedByName.
var labelReadByName sync.Map

func labelOf(name string) labelRead {
	if v, ok := labelReadByName.Load(name); ok {
		return v.(labelRead)
	}
	folded := diet.Fold(name)
	r := labelRead{may: heldIn(folded, kindsIn)}
	for _, code := range append(kindsIn(folded), "lactose") {
		if !slices.Contains(r.may, code) {
			r.free = append(r.free, code)
		}
	}
	labelReadByName.Store(name, r)
	return r
}

// OpenAllergens lists the allergen groups of listed (the household's) for
// which only the label can tell whether the ingredient holds them, in
// AllergenCodes order: the user said nothing about the group, no name shows it
// (Allergens), and the ingredient is a kind of product that commonly holds it
// (productKinds) without a name saying it is free of it. Where dairy is open,
// lactose is not listed beside it: the answer about dairy is one about both.
//
// Open says only that Plantry does not know. An ingredient without an open
// group is not one without allergens.
func OpenAllergens(names []string, said map[string]bool, listed []string) []string {
	if len(listed) == 0 {
		return nil
	}
	var may, closed []string
	for _, n := range names {
		r := labelOf(n)
		may, closed = appendUnique(may, r.may...), appendUnique(closed, r.free...)
	}
	if len(may) == 0 {
		return nil
	}
	for _, a := range Allergens(names, said) {
		closed = append(closed, a.Code)
	}
	var out []string
	for _, code := range AllergenCodes {
		if slices.Contains(listed, code) && slices.Contains(may, code) && !slices.Contains(closed, code) &&
			(code != "lactose" || !slices.Contains(out, "dairy")) {
			out = append(out, code)
		}
	}
	return out
}
