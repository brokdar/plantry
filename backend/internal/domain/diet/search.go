package diet

import (
	"slices"
	"strings"
	"unicode"
)

// Fold lowercases s and folds umlauts and accents the way the classifier does
// ("Hähnchen" and "haehnchen" are the same word).
func Fold(s string) string { return fold.Replace(strings.ToLower(s)) }

// synonyms are groups of equivalent food words (en/de, folded), a small
// data table like the classifier's: a search for any word of a group also
// finds the others ("potato" finds "Kartoffelgratin").
var synonyms = [][]string{
	{"potato", "kartoffel", "erdapfel"},
	{"onion", "zwiebel"},
	{"rice", "reis"},
	{"chicken", "haehnchen", "huehnchen", "huhn", "poulet"},
	{"turkey", "pute", "truthahn"},
	{"beef", "rind"},
	{"pork", "schwein"},
	{"fish", "fisch"},
	{"salmon", "lachs"},
	{"bean", "bohne"},
	{"lentil", "linse"},
	{"pea", "erbse"},
	{"tomato", "tomate"},
	{"carrot", "karotte", "moehre"},
	{"cabbage", "kohl"},
	{"mushroom", "pilz", "champignon"},
	{"pepper", "paprika"},
	{"spinach", "spinat"},
	{"garlic", "knoblauch"},
	{"cheese", "kaese"},
	{"cream", "sahne"},
	{"milk", "milch"},
	{"noodle", "nudel", "pasta"},
	{"bread", "brot"},
	{"egg", "eier"},
	{"soup", "suppe"},
	{"salad", "salat"},
}

// pluralSuffixes are the endings a search word may carry beyond a synonym
// member ("eggs", "bohnen", "nudeln"); anything longer is another word
// ("peanut" is not a pea).
var pluralSuffixes = []string{"s", "n", "e", "en", "er", "es"}

// Alt is one alternative of a search word. Exact alternatives (the English
// member of a group) match a whole word, optionally plural ("pea", "peas",
// not "peanut" or "peach"; "egg", not "eggplant"). The others match the start
// of a word, which covers German compounds ("reis" finds "Reispfanne", not
// "Preiselbeeren").
type Alt struct {
	Word  string
	Exact bool
}

// SearchAlternatives returns the alternatives for one search word: the word
// itself plus the members of every synonym group it names (a member, or a
// member with a plural ending), so "bohnen" and "bean" both find the beans
// group. The first member of a group is its English word.
func SearchAlternatives(word string) []Alt {
	w := Fold(word)
	out := []Alt{{Word: w}}
	for _, g := range synonyms {
		hit := -1
		for i, m := range g {
			if namesMember(w, m) {
				hit = i
				break
			}
		}
		if hit < 0 {
			continue
		}
		out[0].Exact = out[0].Exact || hit == 0
		for i, m := range g {
			if m != w {
				out = append(out, Alt{Word: m, Exact: i == 0})
			}
		}
	}
	return out
}

func namesMember(w, m string) bool {
	rest, ok := strings.CutPrefix(w, m)
	return ok && (rest == "" || slices.Contains(pluralSuffixes, rest))
}

// MatchesWord reports whether the folded text matches alts (the result of
// SearchAlternatives, the typed word first): some word of the text must
// match one of them. A typed word of five or more letters outside the
// synonym table may also end a German compound ("suppe" finds "Linsensuppe").
func MatchesWord(folded string, alts []Alt) bool {
	if len(alts) == 1 && len(alts[0].Word) >= 5 && strings.Contains(folded, alts[0].Word) {
		return true
	}
	for _, w := range Words(folded) {
		for _, a := range alts {
			if a.Exact {
				if namesMember(w, a.Word) {
					return true
				}
			} else if strings.HasPrefix(w, a.Word) {
				return true
			}
		}
	}
	return false
}

// Words are the words of a text: its runs of letters and digits.
func Words(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
}

// TreeNuts are the words of the tree nuts and of what is made of them, for the
// kind "nuts" and the allergen words (gates).
var TreeNuts = []string{
	"mandel", "almond", "walnuss", "walnut", "haselnuss", "hazelnut", "cashew", "pistazie", "pistachio", "pekan", "pecan", "paranuss",
	"macadamia", "pinienkern", "marzipan", "nougat",
}

// foodKind is a kind of food a rule or a wish names with one word.
type foodKind struct {
	words   []string // name the kind; plural endings are found too
	members []string // belong to it and say so in no word of the kind (find)
	not     []string // hold its word, but are another food or only made with it (find)
}

// foodKinds are the kinds with a member or a look-alike the words alone get
// wrong, folded, en and de. A member never stands for its kind.
var foodKinds = []foodKind{
	{
		words: []string{"noodle", "nudel", "pasta", "teigware"},
		members: []string{
			"noodle", "nudel", "pasta", "spaghetti", "penne", "tagliatelle", "tagliolini", "lasagn", "macaroni", "makkaroni", "maccheroni", "=mac",
			"spaetzle", "gnocchi", "fusilli", "farfalle", "rigatoni", "linguin", "fettuccin", "fettucin", "pappardelle", "tortellini", "tortelloni", "tortiglioni",
			"ravioli", "cannelloni", "maultasche", "vermicelli", "capellini", "bucatini", "orecchiett", "conchigli", "spirelli", "rotini", "hoernli",
			"=ziti", "ditalini", "=orzo", "kritharaki", "=ramen", "=udon", "=soba",
		},
		not: []string{
			"courgette noodle", "zucchini noodle", "zucchini nudel", "courgette spaghetti", "zucchini spaghetti", "spaghetti squash", "spaghetti kuerbis",
			"pasta sauce", "nudel sauce", "nudel sosse", "spaghetti sauce", "pasta water", "nudel wasser", "dampfnudel",
		},
	},
	{
		words:   []string{"nut", "nuss", "nuesse"},
		members: append([]string{"nuss-", "nuesse", "peanut", "groundnut", "erdnuss", "=nutella", "studentenfutter", "krokant"}, TreeNuts...),
		not: []string{
			"coconut", "kokosnuss", "kokosnuesse", "muskatnuss", "muskatnuesse", "nutmeg", "nutrition", "butternut", "butternuss", "chestnut",
			"doughnut", "donut", "tiger nut", "erdmandel", "nussschinken", "=minute", "=minutes", "=minuten",
		},
	},
	{
		words: []string{"bread", "brot"},
		members: []string{
			"*brot", "=flatbread", "=flatbreads", "=cornbread", "crispbread", "sourdough", "broetchen", "semmel", "=schrippe", "=schrippen",
			"laugen-", "baguette", "ciabatta", "focaccia", "bagel", "brioche", "toast", "sandwich", "crouton", "zwieback", "pumpernickel",
			"brezel", "pretzel", "crumpet", "english muffin", "breadstick",
			"bruschetta", "crostini", "panini", "=bun", "=buns", "=naan", "=naans", "=pita", "=pitas", "=pitta", "=pittas", "=chapati", "=chapatis",
			"wholemeal roll", "wholegrain roll", "wheat roll", "rye roll", "spelt roll", "white roll", "crusty roll", "seeded roll", "burger roll",
			"hot dog roll", "dinner roll",
		},
		not: []string{
			"=broth", "=broths", "bread crumb", "brot krume", "brot kruemel", "brot broesel", "semmel broesel", "semmel mehl", "bread flour",
			"brot mehl", "brot aufstrich", "brot gewuerz", "toasted", "toasting", "getoastet",
		},
	},
	{
		words:   []string{"rice", "reis"},
		members: []string{"risotto", "=basmati", "arborio", "carnaroli", "=paella", "biryani", "sushi", "pilaf", "pilaw", "nasi goreng"},
		not: []string{
			"rice noodle", "reis nudel", "rice vermicelli", "rice vinegar", "reis essig", "rice wine", "reis wein", "cauliflower rice", "blumenkohl reis",
			"broccoli rice", "brokkoli reis", "cauliflower risotto", "blumenkohl risotto", "barley risotto", "gersten risotto", "graupen risotto",
			"spelt risotto", "dinkel risotto", "buckwheat risotto", "buchweizen risotto", "quinoa risotto", "lentil risotto", "linsen risotto", "orzo risotto",
			"sushi nori", "bulgur pilaf", "bulgur pilaw", "quinoa pilaf",
		},
	},
	{
		words: []string{"potato", "kartoffel", "erdapfel", "erdaepfel"},
		members: []string{
			"potato", "kartoffel", "erdapfel", "erdaepfel", "pommes", "=fries", "=frites", "chips", "roesti", "hash brown", "reibekuchen", "=kroketten",
			"schupfnudel", "tater tot", "=crisps", "=drillinge",
		},
		not: []string{
			"potato starch", "potato flour", "kartoffel staerke", "kartoffel mehl", "stir fries", "aux pomme", "halloumi fries", "halloumi pommes", "courgette fries",
			"zucchini fries", "zucchini pommes", "tortilla chips", "corn chips", "mais chips", "nacho chips", "pita chips", "banana chips", "bananen chips",
			"plantain chips", "apple chips", "apfel chips", "coconut chips", "kokos chips", "chocolate chips", "choc chips", "schoko chips",
			"schokoladen chips", "vegetable chips", "gemuese chips", "kale chips", "kale crisps", "veggie chips",
			"vegetable crisps", "parsnip chips", "carrot chips", "beetroot chips", "parsnip fries", "carrot fries", "polenta fries",
			"gruenkohl chips", "lentil chips", "linsen chips", "chickpea chips",
			"kichererbsen chips",
		},
	},
	{
		words: []string{"mushroom", "pilz", "champignon"},
		members: []string{
			"*pilz", "mushroom", "champignon", "shiitake", "shitake", "pfifferling", "chanterelle", "porcini", "portobello", "seitling", "king oyster", "egerling", "maitake", "enoki",
			"=trueffel",
			"morchel", "=morel", "=morels",
		},
	},
	{
		words: []string{"cheese", "kaese"},
		members: []string{
			"cheese", "kaese", "parmesan", "parmigian", "grana padano", "pecorino", "mozzarella", "burrata", "feta-", "gouda", "emmental", "edamer",
			"=edam", "appenzell", "tilsiter", "leerdammer", "gruyere", "greyerzer", "=comte", "cheddar", "stilton", "red leicester", "provolone",
			"scamorza", "taleggio", "fontina", "halloumi", "ricotta", "mascarpone", "camembert", "=brie", "gorgonzola", "roquefort", "manchego",
			"raclette", "limburger", "monterey jack", "havarti",
			"obatzda", "paneer",
		},
		not: []string{"leberkaese", "fleischkaese"},
	},
	{
		words: []string{"berry", "berries", "beere"},
		members: []string{
			"berry", "berries", "beere", "strawberr", "blueberr", "raspberr", "blackberr", "cranberr", "erdbeer", "himbeer", "heidelbeer", "blaubeer",
			"brombeer", "johannisbeer", "preiselbeer", "stachelbeer", "holunderbeer",
		},
		not: []string{
			"=beer", "=beers", "lorbeer", "wacholderbeer", "rosa beere", "juniper berry", "juniper berries", "wheat berry", "wheat berries",
			"spelt berries", "rye berries",
		},
	},
	{
		words: []string{"cabbage", "kohl"},
		members: []string{
			"*kohl", "cabbage", "sauerkraut", "rotkraut", "blaukraut", "weisskraut", "spitzkraut", "krautsalat", "krautwickel", "=kraut", "wirsing",
			"coleslaw", "kimchi",
		},
		not: []string{"kohlrabi", "kohlenhydrat", "kohlensaeure", "holzkohle", "=kohle"},
	},
	{
		words:   []string{"legume", "pulse", "huelsenfrucht", "huelsenfruechte"},
		members: append([]string{"=bean", "=pea", "=dal", "=dhal", "=daal"}, legumes...),
		not:     slices.Concat(notBeans, notPeas, notLentils, []string{"french bean"}, greenBeans, notLegumes),
	},
	{words: []string{"bean", "bohne"}, members: []string{"bohne"}, not: slices.Concat(notBeans, notLegumes)},
	{words: []string{"pea", "erbse"}, members: []string{"erbse"}, not: slices.Concat(notPeas, []string{"kichererbse", "chick pea", "black eyed pea"}, notLegumes)},
	{words: []string{"lentil", "linse"}, members: []string{"linse", "=dal", "=dhal", "=daal"}, not: notLentils},
	{words: []string{"beef", "rind"}, not: []string{"tamarind", "=rinde", "lemon rind", "lime rind", "orange rind", "cheese rind", "parmesan rind", "pork rind"}},
	{words: []string{"salmon", "lachs"}, members: []string{"gravlax"}, not: []string{"seelachs", "lachsschinken"}},
}

// Look-alikes of beans, peas and lentils beside notLegumes.
var (
	notBeans   = []string{"vanilla bean", "jelly bean", "bohnenkaffee", "sojabohnenoel"}
	notPeas    = []string{"pea shoot"}
	notLentils = []string{"linseed"}
)

// find is where the words hold the entry of a foodKind, from >= to when they do
// not. One word is a keyword as in match, or "*x" for x anywhere in a word. An
// entry of more words is these in a row, the last also in the plural, or all
// written as one: "reis nudel" is "Reis-Nudeln" and "Reisnudelsalat".
func find(words []string, entry string) (from, to int) {
	parts := strings.Fields(entry)
	joined, last := strings.Join(parts, ""), len(parts)-1
	for i, w := range words {
		if last == 0 {
			if part, ok := strings.CutPrefix(joined, "*"); (ok && strings.Contains(w, part)) || (!ok && match(w, joined)) {
				return i, i + 1
			}
			continue
		}
		if strings.Contains(w, joined) {
			return i, i + 1
		}
		if i+last < len(words) && namesMember(words[i+last], parts[last]) &&
			slices.EqualFunc(words[i:i+last], parts[:last], strings.HasSuffix) {
			return i, i + last + 1
		}
	}
	return 0, 0
}

// NamesFood reports whether the folded text names the food: NamesWord for each
// of its words. One word for a kind of food also means its members, and nothing
// that only looks like it: "pasta" finds "Spaghetti" and no "Pasta sauce",
// "spaghetti" no penne.
func NamesFood(folded, food string) bool {
	ws := Words(Fold(food))
	if len(ws) == 1 {
		i := slices.IndexFunc(foodKinds, func(k foodKind) bool {
			return slices.ContainsFunc(k.words, func(m string) bool { return namesMember(ws[0], m) })
		})
		if i >= 0 {
			text := Words(folded)
			for _, n := range foodKinds[i].not {
				for from, to := find(text, n); from < to; from, to = find(text, n) {
					text = slices.Delete(text, from, to)
				}
			}
			return NamesWord(strings.Join(text, " "), ws[0]) || slices.ContainsFunc(foodKinds[i].members, func(m string) bool {
				from, to := find(text, m)
				return from < to
			})
		}
	}
	return len(ws) > 0 && !slices.ContainsFunc(ws, func(w string) bool { return !NamesWord(folded, w) })
}

// nuts are the endings that make a word a nut ("walnuts", "Haselnüsse").
var nuts = []string{"nut", "nuss", "nuesse"}

// notKinds are the words that end like a food they are no kind of.
var notKinds = []string{"coconut", "kokosnuss", "kokosnuesse", "muskatnuss", "butternut", "doughnut", "tamarind", "leberkaese", "fleischkaese"}

// NamesWord reports whether the folded text has the typed word or a word that
// ends in it: MatchesWord, or "tomaten" finds "Kirschtomaten", "auberginen"
// "Aubergine".
func NamesWord(folded, word string) bool {
	alts := SearchAlternatives(word)
	if MatchesWord(folded, alts) {
		return true
	}
	ends := []string{}
	for _, a := range alts {
		if !a.Exact && len(a.Word) >= 4 {
			ends = append(ends, a.Word)
		}
	}
	if len(alts) == 1 { // no word of the table: its singular too
		for _, p := range pluralSuffixes {
			if one, ok := strings.CutSuffix(alts[0].Word, p); ok && len(one) >= 4 {
				ends = append(ends, one)
			}
		}
		if slices.ContainsFunc(nuts, func(n string) bool { return namesMember(alts[0].Word, n) }) {
			ends = nuts
		}
	}
	return slices.ContainsFunc(Words(folded), func(w string) bool {
		return slices.ContainsFunc(ends, func(e string) bool {
			at := strings.LastIndex(w, e)
			return at >= 0 && namesMember(w[at:], e)
		}) && !slices.ContainsFunc(notKinds, func(n string) bool { return namesMember(w, n) })
	})
}
