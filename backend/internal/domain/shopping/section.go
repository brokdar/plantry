package shopping

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/jaltszeimer/plantry/backend/internal/domain/food"
)

// Role sources of EffectiveRole.
const (
	RoleSourceUser    = "user"
	RoleSourceDerived = "derived"
)

// EffectiveRole is the role planning and the agent read for f and where it
// comes from. A composed food has its stored role (source user). A leaf has
// its stored role as an override (user), else one derived from its store
// section (SectionOf): produce is side_veg, bakery side_starch, meat and
// fish side_protein, anything else none (nil, empty source). It lives here,
// not in package food, because the section classifier does.
func EffectiveRole(f *food.Food) (*food.Role, string) {
	if f.Role != nil {
		return f.Role, RoleSourceUser
	}
	if f.Kind != food.KindLeaf {
		return nil, ""
	}
	var r food.Role
	switch SectionOf(f) {
	case food.SectionProduce:
		if seasoningProduce(f.Name) {
			return nil, ""
		}
		r = food.RoleSideVeg
	case food.SectionBakery:
		r = food.RoleSideStarch
	case food.SectionMeatFish:
		r = food.RoleSideProtein
	default:
		return nil, ""
	}
	return &r, RoleSourceDerived
}

// aromatics are produce used as seasoning: garlic, ginger and chili. They
// are produce for the store (Classify, which adds them to the produce
// keywords) but never a side.
var aromatics = []string{
	"knoblauch", "garlic", "ingwer", "ginger", "chili", "jalapeño", "jalapeno", "peperoni",
}

// seasoningProduce reports whether a produce leaf is a seasoning, not a
// vegetable: its head noun is an aromatic or a herb ("Knoblauchzehe", but not
// "Knoblauchkartoffeln"), or the pod or pepper of a chili ("Chilischote").
func seasoningProduce(name string) bool {
	words := nameWords(name)
	_, head := headNoun(words)
	// The tables mark exact words with "=", not always the same ones.
	bare := strings.TrimPrefix(head, "=")
	if slices.Contains(aromatics, head) || slices.Contains(herbs, bare) || slices.Contains(herbs, "="+bare) {
		return true
	}
	return slices.Contains([]string{"schote", "schoten", "=peppers"}, head) && anyWordMatches(words, []string{"chili"})
}

// RoleOf is EffectiveRole without the source, for plate.Deps.EffectiveRole.
func RoleOf(f *food.Food) *food.Role {
	r, _ := EffectiveRole(f)
	return r
}

// SectionOf returns a leaf's effective store section (D18): its override,
// or the section classified from its name.
func SectionOf(f *food.Food) food.ShopSection {
	if f.ShopSection != nil {
		return *f.ShopSection
	}
	return Classify(f.Name)
}

// rule lists one section's keywords. A keyword matches a word of the name
// when:
//
//   - "=word": the word is exactly it
//   - "stem-": the word starts or ends with it ("pute-" in "Putenbrust")
//   - otherwise: the word ends with it ("brot" in "Vollkornbrot"), or, for
//     keywords of five or more letters, contains it ("hähnchen" in
//     "Hähnchenbrust")
type rule struct {
	section  food.ShopSection
	keywords []string
}

// markers are packaging and state words. They decide the section wherever
// they stand: "Erbsen (TK)" is frozen, "Kidney beans (canned)" a can.
var markers = []rule{
	{food.SectionFrozen, []string{"tiefkühl", "tiefgekühlt", "gefroren", "=tk", "=frozen"}},
	{food.SectionCansJars, []string{"=dose", "dosen-", "konserve", "=glas", "=can", "=canned", "=tin", "=tinned", "=jar"}},
}

// phrases are names a word rule gets wrong, matched anywhere in the
// lowercased name (words joined by single spaces), in this order.
var phrases = []struct {
	phrase  string
	section food.ShopSection
}{
	// Dried pulses are dry goods however the head noun reads; precooked rice
	// comes in a pouch or jar, not in the dry-goods aisle.
	{"dried butter beans", food.SectionDryGoods},
	{"dried beans", food.SectionDryGoods},
	{"dried chickpeas", food.SectionDryGoods},
	{"getrocknete bohnen", food.SectionDryGoods},
	{"getrocknete kichererbsen", food.SectionDryGoods},
	{"cooked rice", food.SectionCansJars},
	{"gekochter reis", food.SectionCansJars},
	{"nussbutter", food.SectionDryGoods},
	{"studentenfutter", food.SectionDryGoods},
	{"kaffeebohnen", food.SectionDryGoods},
	{"cornflakes", food.SectionDryGoods},
	{"corn flakes", food.SectionDryGoods},
	{"granatapfel", food.SectionProduce},
	{"peanut butter", food.SectionDryGoods},
	{"almond butter", food.SectionDryGoods},
	{"kakao", food.SectionDryGoods},
	{"backpulver", food.SectionDryGoods},
	{"baking powder", food.SectionDryGoods},
	{"baking soda", food.SectionDryGoods},
	{"kokosmilch", food.SectionCansJars},
	{"coconut milk", food.SectionCansJars},
	{"gehackte tomaten", food.SectionCansJars},
	{"passierte tomaten", food.SectionCansJars},
	{"stückige tomaten", food.SectionCansJars},
	{"pizzatomaten", food.SectionCansJars},
	{"tomato paste", food.SectionCansJars},
	{"chopped tomatoes", food.SectionCansJars},
	{"diced tomatoes", food.SectionCansJars},
	{"crushed tomatoes", food.SectionCansJars},
	{"essiggurke", food.SectionCansJars},
	{"gewürzgurke", food.SectionCansJars},
	{"chiliflocken", food.SectionSpicesOils},
	{"chili flakes", food.SectionSpicesOils},
	{"pepper flakes", food.SectionSpicesOils},
	{"fischsauce", food.SectionSpicesOils},
	{"fish sauce", food.SectionSpicesOils},
	{"soy sauce", food.SectionSpicesOils},
	{"ice cream", food.SectionFrozen},
	{"speiseeis", food.SectionFrozen},
	{"grüne bohnen", food.SectionProduce},
	{"brechbohnen", food.SectionProduce},
	{"green beans", food.SectionProduce},
	{"peppercorn", food.SectionSpicesOils},
	{"bell pepper", food.SectionProduce},
	{"red pepper", food.SectionProduce},
	{"green pepper", food.SectionProduce},
	{"yellow pepper", food.SectionProduce},
	{"rote bete", food.SectionProduce},
	{"crème fraîche", food.SectionDairyEggs},
	{"creme fraiche", food.SectionDairyEggs},
	{"leberkäse", food.SectionMeatFish},
	{"fleischkäse", food.SectionMeatFish},
	{"tomatensauce", food.SectionCansJars},
	{"tomato sauce", food.SectionCansJars},
	{"coconut cream", food.SectionCansJars},
	{"kokoscreme", food.SectionCansJars},
	{"apfelmus", food.SectionCansJars},
	{"cocoa", food.SectionDryGoods},
	{"smoked paprika", food.SectionSpicesOils},
	{"paprika edelsüß", food.SectionSpicesOils},
	{"paprika rosenscharf", food.SectionSpicesOils},
	{"rosenpaprika", food.SectionSpicesOils},
	{"ground ginger", food.SectionSpicesOils},
	{"bay leaves", food.SectionSpicesOils},
	{"pumpkin seeds", food.SectionDryGoods},
	{"bay leaf", food.SectionSpicesOils},
	{"lime juice", food.SectionProduce},
	{"lemon juice", food.SectionProduce},
	{"zitronensaft", food.SectionProduce},
	{"limettensaft", food.SectionProduce},
}

// driedMarkers and herbs: a dried herb is a spice, not produce ("Basil
// (dried)"), while dried fruit stays what its head noun says.
var (
	driedMarkers = []string{"=dried", "getrocknet", "gerebelt"}
	herbs        = []string{
		"basilikum", "=basil", "thymian", "=thyme", "oregano", "rosmarin", "=rosemary",
		"petersilie", "=parsley", "=dill", "minze", "=mint", "salbei", "=sage",
		"koriander", "=coriander", "=cilantro", "schnittlauch", "=chives", "majoran", "=marjoram",
		"kräuter", "=herbs",
	}
)

// corianderSpiceMarkers turn coriander from fresh herb into spice.
var corianderSpiceMarkers = []string{"=ground", "=seeds", "=seed", "=powder", "gemahlen", "samen", "pulver"}

// sections is the head-noun table. Names are decided by their head noun,
// which comes last in German compounds and English phrases: the match in
// the last matching word that ends rightmost wins ("Fleischtomaten" is a
// tomato), and on a tie the earlier section in this table wins
// ("Muskatnuss" is a spice).
var sections = []rule{
	{food.SectionFrozen, []string{
		"=eis", "fischstäbchen", "pommes",
	}},
	{food.SectionCansJars, []string{
		"bohnen", "beans", "kichererbsen", "chickpeas", "passata", "tomatenmark",
		"mais", "=corn", "sweetcorn", "oliven", "olives", "=olive", "kapern", "capers",
		"sauerkraut", "pickles", "thunfisch", "=tuna", "pesto", "tahini",
		"marmelade", "konfitüre", "=jam", "salsa", //nolint:misspell // German "Marmelade"
	}},
	{food.SectionSpicesOils, []string{
		"öl", "essig", "balsamico", "salz", "pfeffer", "pulver", "gewürz", "zimt", "zimtstange",
		"kümmel", "kurkuma", "lorbeer", "nelken", "kardamom", "anis", "curry",
		"oregano", "muskat", "muskatnuss", "vanille", "vanilleschote", "senf",
		"brühe", "brühwürfel", "fond", "sojasauce", "worcester", "ketchup",
		"majoran", "=marjoram", "mayonnaise", "=mayo", "sauce", "soße", "sambal", "sriracha", "tabasco", "masala", "ghee",
		"=oil", "vinegar", "=salt", "=pepper", "peppercorn", "cayenne", "powder",
		"spice", "cinnamon", "cumin", "turmeric", "nutmeg", "vanilla", "mustard",
		"broth", "=stock", "bouillon", "paprika edelsüß", "safran", "safranfäden", "saffron",
	}},
	{food.SectionDairyEggs, []string{
		"milch", "käse", "joghurt", "jogurt", "quark", "sahne", "rahm", "butter",
		"=ei", "eier", "hühnerei", "eigelb", "eiweiß", "schmand", "mozzarella",
		"parmesan", "feta", "ricotta", "mascarpone", "skyr", "halloumi", "gouda",
		"emmentaler", "cheddar", "margarine", "kefir", "tofu",
		"milk", "cheese", "yogurt", "yoghurt", "cream", "=egg", "=eggs", "yolk",
	}},
	{food.SectionMeatFish, []string{
		"fleisch", "hähnchen", "hühnchen", "huhn", "hühner-", "pute-", "rind-",
		"schwein", "kalb-", "lamm-", "=ente", "enten-", "hack", "speck", "schinken", "wurst",
		"würstchen", "salami", "chorizo", "prosciutto", "schnitzel", "steak", "filet",
		"lachs", "fisch", "garnele", "forelle", "muscheln", "kabeljau", "sardellen",
		"krabben", "calamari", "anchovies", "squid", "=crab",
		"meat", "chicken", "turkey", "beef", "pork", "mince", "bacon", "=ham",
		"sausage", "pepperoni", "salmon", "fish", "shrimp", "prawn", "lamb", "=cod",
		"fillet", "duck", "thighs",
	}},
	{food.SectionBakery, []string{
		"brot", "brötchen", "semmel", "toast", "baguette", "ciabatta", "croissant",
		"tortilla", "brezel", "=naan", "bread", "sourdough", "=bun", "=buns",
		"=pita", "=wrap", "=wraps", "bagel",
	}},
	{food.SectionDryGoods, []string{
		"reis", "basmati", "nudel", "pasta", "spaghetti", "penne", "lasagne", "mehl",
		"zucker", "linsen", "hafer", "haferflocken", "quinoa", "couscous", "bulgur",
		"polenta", "grieß", "nuss", "nüsse", "mandel", "kerne", "sesam", "cashew",
		"honig", "sirup", "hefe", "müsli", "rosinen", "datteln", "schokolade",
		"stärke", "semmelbrösel", "kokosraspeln", "leinsamen",
		"=rice", "noodle", "noodles", "flour", "sugar", "lentil", "lentils", "=oats",
		"almond", "almonds", "peanut", "peanuts", "=nuts", "walnuts", "pecans",
		"cornstarch", "breadcrumbs", "honey", "syrup", "yeast", "granola",
		"raisins", "chocolate", "=chia", "sunflower", "flaxseed",
	}},
	{food.SectionProduce, append([]string{
		"zwiebel", "schalotte", "tomate", "tomaten", "kartoffel",
		"karotte", "möhre", "möhren", "paprika", "salat", "rucola", "gurke",
		"zucchini", "aubergine", "apfel", "äpfel", "banane", "zitrone", "limette",
		"orange", "beere", "beeren", "kirsche", "kirschen", "kirsch-", "trauben",
		"birne", "pfirsich", "pflaume", "mango", "ananas", "melone", "=kiwi",
		"spinat", "brokkoli", "kohl", "kohlrabi", "lauch", "sellerie", "fenchel",
		"spargel", "radieschen", "rettich", "pastinake", "mangold", "pilz", "pilze",
		"champignon", "seitling", "avocado", "petersilienwurzel", "petersilie", "basilikum", "koriander",
		"schnittlauch", "kräuter", "salbei", "thymian", "rosmarin", "minze", "=dill",
		"obst", "gemüse", "kürbis", "erbsen", "schote", "schoten",
		"onion", "onions", "shallot", "shallots", "scallion", "scallions",
		"tomato", "tomatoes", "potato", "potatoes", "carrot", "carrots", "lettuce",
		"arugula", "cucumber", "zucchini", "eggplant", "apple", "apples", "banana",
		"bananas", "lemon", "lemons", "=lime", "=limes", "berry", "berries",
		"spinach", "broccoli", "cabbage", "=kale", "cauliflower", "=leek", "=leeks",
		"celery", "fennel", "asparagus", "radish", "mushroom", "mushrooms",
		"parsley", "=basil", "cilantro", "=coriander", "chives", "herbs", "=sage", "thyme",
		"rosemary", "=mint", "fruit", "vegetable", "vegetables", "=pear", "=pears",
		"pumpkin", "=peas", "=peppers", "avocados", "grapes",
		"peaches", "melon", "courgette", "courgettes", "sprouts", "squash", "butternut",
		"feige", "feigen", "figs",
	}, aromatics...)},
	// Head nouns with no section of their own: "Zitronensaft" is a juice,
	// not a lemon.
	{food.SectionOther, []string{"saft", "juice", "wasser", "water", "wein", "wine"}},
}

// Classify derives a store section from a food name with a deterministic
// en/de keyword table, falling back to other: packaging markers first, then
// the phrase table, then the head noun.
func Classify(name string) food.ShopSection {
	words := nameWords(name)
	for _, m := range markers {
		for _, w := range words {
			for _, kw := range m.keywords {
				if matchEnd(w, kw) >= 0 {
					return m.section
				}
			}
		}
	}
	// Ground coriander and coriander seeds are spices, like a dried herb.
	if anyWordMatches(words, corianderSpiceMarkers) && anyWordMatches(words, []string{"koriander", "=coriander"}) {
		return food.SectionSpicesOils
	}
	if anyWordMatches(words, driedMarkers) && anyWordMatches(words, herbs) {
		return food.SectionSpicesOils
	}
	joined := strings.Join(words, " ")
	for _, p := range phrases {
		if strings.Contains(joined, p.phrase) {
			return p.section
		}
	}
	section, _ := headNoun(words)
	return section
}

func nameWords(name string) []string {
	return strings.FieldsFunc(strings.ToLower(name), func(r rune) bool { return !unicode.IsLetter(r) })
}

// headNoun returns the section and the keyword of the name's head noun:
// other and "" when the table knows none.
func headNoun(words []string) (food.ShopSection, string) {
	best, keyword, bestScore := food.SectionOther, "", -1
	for i, w := range words {
		for _, r := range sections {
			for _, kw := range r.keywords {
				if end := matchEnd(w, kw); end >= 0 {
					score := i<<16 + end
					// "Knoblauch" also ends in "lauch": the longer keyword names it.
					if score > bestScore || (score == bestScore && r.section == best && len(kw) > len(keyword)) {
						best, keyword, bestScore = r.section, kw, score
					}
				}
			}
		}
	}
	return best, keyword
}

func anyWordMatches(words, keywords []string) bool {
	for _, w := range words {
		for _, kw := range keywords {
			if matchEnd(w, kw) >= 0 {
				return true
			}
		}
	}
	return false
}

// matchEnd returns where keyword kw ends in word (a byte offset), or -1
// when it does not match.
func matchEnd(word, kw string) int {
	if exact, ok := strings.CutPrefix(kw, "="); ok {
		if word == exact {
			return len(word)
		}
		return -1
	}
	stem, prefix := strings.CutSuffix(kw, "-")
	switch {
	case strings.HasSuffix(word, stem):
		return len(word)
	case prefix && strings.HasPrefix(word, stem):
		return len(stem)
	case !prefix && utf8.RuneCountInString(stem) >= 5:
		if i := strings.LastIndex(word, stem); i >= 0 {
			return i + len(stem)
		}
	}
	return -1
}
