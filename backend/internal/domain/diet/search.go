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
	members []string // belong to it and say so in no word of the kind; keywords as in match
	not     []string // hold its word, but are another food or only made with it
}

// foodKinds are the kinds with a member or a look-alike the words alone get
// wrong, folded, en and de. A member never stands for its kind.
var foodKinds = []foodKind{
	{
		words: []string{"noodle", "nudel", "pasta"},
		members: []string{
			"spaghetti", "penne", "tagliatelle", "lasagn", "macaroni", "makkaroni", "spaetzle", "gnocchi", "fusilli", "farfalle", "rigatoni", "linguin",
			"fettuccin", "pappardelle", "tortellini", "tortelloni", "ravioli", "cannelloni", "maultasche", "vermicelli", "=orzo", "=ramen", "=udon", "=soba",
		},
		not: []string{
			"courgette noodle", "zucchini noodle", "zucchininudel", "spaghetti squash", "spaghettikuerbis",
			"pasta sauce", "pastasauce", "nudelsauce", "spaghetti sauce", "spaghettisauce",
		},
	},
	{
		words:   []string{"nut", "nuss", "nuesse"},
		members: append([]string{"=nut", "=nuts", "nuss-", "nuesse", "peanut", "groundnut", "erdnuss"}, TreeNuts...),
		not:     []string{"kokosnuss", "kokosnuesse", "muskatnuss", "muskatnuesse", "nutmeg", "nutrition", "erdmandel", "nussschinken"},
	},
	{
		words: []string{"bread", "brot"},
		members: []string{
			"=flatbread", "=flatbreads", "=cornbread", "broetchen", "baguette", "ciabatta", "focaccia", "bagel", "=toast", "=toasts", "vollkorntoast",
			"sandwich", "=bun", "=buns", "=naan", "=pita", "=semmel", "=semmeln",
		},
		not: []string{" broth", "bread crumb", "brotkrume", "brotbroesel"},
	},
	{
		words:   []string{"rice", "reis"},
		members: []string{"risotto"},
		not:     []string{"rice noodle", "reisnudel", "rice vinegar", "reisessig", "rice wine", "reiswein"},
	},
	{
		words:   []string{"potato", "kartoffel", "erdapfel"},
		members: []string{"=pommes", "=fries", "roesti"},
		not:     []string{"potato starch", "potato flour", "kartoffelstaerke", "kartoffelmehl", "stir fries"},
	},
	{
		words:   []string{"mushroom", "pilz", "champignon"},
		members: []string{"shiitake", "pfifferling", "chanterelle", "porcini", "portobello", "seitling"},
	},
	{
		words: []string{"cheese", "kaese"},
		members: []string{
			"parmesan", "parmigian", "pecorino", "mozzarella", "burrata", "feta-", "gouda", "emmental", "edamer", "cheddar", "halloumi", "ricotta",
			"mascarpone", "gruyere", "camembert", "=brie", "gorgonzola", "roquefort", "manchego", "raclette", "paneer",
		},
		not: []string{"leberkaese", "fleischkaese"},
	},
	{
		words: []string{"berry", "berries", "beere"},
		members: []string{
			"=berry", "=berries", "beeren", "strawberr", "blueberr", "raspberr", "blackberr", "cranberr", "erdbeer", "himbeer", "heidelbeer", "blaubeer",
			"brombeer", "johannisbeer", "preiselbeer",
		},
		not: []string{" beer ", "lorbeer", "wacholderbeere", "juniper berr"},
	},
	{
		words:   []string{"cabbage", "kohl"},
		members: []string{"sauerkraut", "rotkraut", "blaukraut", "weisskraut", "krautsalat", "wirsing", "coleslaw"},
		not:     []string{"kohlrabi"},
	},
	{words: []string{"legume", "pulse", "huelsenfrucht", "huelsenfruechte"}, members: legumes, not: slices.Concat([]string{"linseed"}, greenBeans, notLegumes)},
	{words: []string{"bean", "bohne"}, not: append([]string{"vanilla bean"}, notLegumes...)},
	{words: []string{"pea", "erbse"}, not: append([]string{"kichererbse"}, notLegumes...)},
	{words: []string{"lentil", "linse"}, not: []string{"linseed"}},
	{words: []string{"beef", "rind"}, not: []string{"tamarind"}},
	{words: []string{"salmon", "lachs"}, not: []string{"seelachs"}},
}

// NamesFood reports whether the folded text names the food: for each of its
// words NamesWord, or for a kind of food a member of it ("pasta" finds
// "Spaghetti", "spaghetti" no penne).
func NamesFood(folded, food string) bool { return names(folded, food, true) }

// NamesWord reports whether the folded text has the words of the food: each as
// MatchesWord finds it, or a word that ends in it ("tomaten" finds
// "Kirschtomaten", "auberginen" "Aubergine").
func NamesWord(folded, food string) bool { return names(folded, food, false) }

func names(folded, food string, members bool) bool {
	food = spaced(Fold(food))
	ws := strings.Fields(food)
	return len(ws) > 0 && !slices.ContainsFunc(ws, func(w string) bool {
		i := slices.IndexFunc(foodKinds, func(k foodKind) bool {
			return slices.ContainsFunc(k.words, func(m string) bool { return namesMember(w, m) })
		})
		if i < 0 {
			return !namesWord(folded, w)
		}
		text := spaced(folded)
		for _, n := range foodKinds[i].not {
			if !strings.Contains(food, n) { // the user means "rice noodles" by that name
				text = strings.ReplaceAll(text, n, " ")
			}
		}
		return !namesWord(text, w) && (!members || !anyMatch(Words(text), foodKinds[i].members))
	})
}

// spaced are the words of a text with a space around each.
func spaced(s string) string { return " " + strings.Join(Words(s), " ") + " " }

func namesWord(folded, word string) bool {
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
	}
	return slices.ContainsFunc(Words(folded), func(w string) bool {
		return slices.ContainsFunc(ends, func(e string) bool {
			at := strings.LastIndex(w, e)
			return at >= 0 && namesMember(w[at:], e)
		})
	})
}
