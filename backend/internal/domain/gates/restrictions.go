package gates

import (
	"slices"
	"strings"

	"github.com/jaltszeimer/plantry/backend/internal/domain/diet"
)

// restrictionWords are the folded words (en/de) a restriction chip names an
// allergen group with: the group's own names, its common members and the
// words people write for it ("Krustentiere", "Milcheiweiß", "Hafer").
// Keywords as in allergenGroup. A chip naming one food of a group ("Lachs")
// is no allergen: the never list holds single foods. A lactose chip is the
// milk sugar only (lactose-free milk is fine); a milk, dairy or casein chip
// is all dairy.
var restrictionWords = []struct {
	code     string
	keywords []string
}{
	{"nuts", append([]string{
		"=nut", "=nuts", "-nut", "-nuts", "tree nut", "nuss", "nuesse", "schalenfrucht", "schalenfruechte", "brazil nut", "pine nut",
	}, diet.TreeNuts...)},
	{"peanut", []string{"erdnuss", "erdnuesse", "peanut", "groundnut", "arachis"}},
	{"dairy", []string{"milch", "milk", "dairy", "casein", "kasein", "whey", "molke", "kaese", "cheese", "sahne", "cream", "butter", "joghurt", "yogurt", "yoghurt", "quark"}},
	{"lactose", []string{"lactose", "laktose", "lactos", "laktos", "milchzucker", "milk sugar"}},
	{"egg", []string{"=ei", "=eier", "^eier", "^eiprodukt", "^eiweiss", "^eigelb", "^eiklar", "^eidotter", "huehnerei", "^egg", "egg yolk", "egg white"}},
	{"gluten", []string{"gluten", "weizen", "wheat", "coeliac", "celiac", "zoeliakie", "dinkel", "^spelt", "roggen", "=rye", "gerste", "barley", "hafer", "^oat"}},
	{"fish", []string{"fisch", "fish"}},
	{"shellfish", []string{
		"shellfish", "crustacean", "krebstier", "krustentier", "schalentier", "mollus", "weichtier", "meeresfruecht", "seafood", "shrimp", "garnele",
		"prawn", "krabbe", "crab", "hummer", "lobster", "muschel", "mussel", "auster", "oyster", "scallop", "squid", "calamar", "octopus", "oktopus", "tintenfisch",
		"scampi", "langust", "krebs",
	}},
	{"soy", []string{"soja", "soy"}},
	{"celery", []string{"sellerie", "celery", "celeriac"}},
	{"mustard", []string{"senf", "mustard"}},
	{"sesame", []string{"sesam"}},
	{"lupin", []string{"lupin"}},
}

// notTheGroup are words that hold a group's name but are none of it,
// cut out before that group is matched: coconut, nutmeg and butternut are no
// tree nuts, a peanut is a legume, squid and shellfish are no fish (they are
// shellfish), a plant milk or peanut butter holds no milk, milk sugar is
// lactose, buckwheat holds no gluten, an eggplant no egg.
var notTheGroup = map[string]*strings.Replacer{
	"nuts": strings.NewReplacer("kokosnuss", " ", "kokosnuesse", " ", "muskatnuss", " ", "muskatnuesse", " ", "erdnuss", " ", "erdnuesse", " ", "coconut", " ",
		"nutmeg", " ", "butternut", " ", "peanut", " ", "groundnut", " ", "erdmandel", " ", "chestnut", " ", "doughnut", " ", "donut", " "),
	"fish":      strings.NewReplacer("shellfish", " ", "tintenfisch", " ", "crayfish", " ", "cuttlefish", " ", "jellyfish", " ", "starfish", " "),
	"dairy":     plantDairyCuts("milchzucker", "milk sugar"),
	"egg":       strings.NewReplacer("eggplant", " ", "eierschwammerl", " "),
	"gluten":    strings.NewReplacer("buchweizen", " ", "buckwheat", " "),
	"shellfish": strings.NewReplacer("crab apple", " ", "austernpilz", " "),
}

// chipSuffixes are endings a chip glues to a group's name ("Eiallergie",
// "glutenfrei", "Laktoseintoleranz"); a word is also matched without them.
var chipSuffixes = []string{
	"allergien", "allergie", "allergisch", "allergy", "allergic", "unvertraeglichkeit", "unvertraeglich", "intoleranz", "intolerance", //nolint:misspell // German "allergisch"
	"intolerant", "frei", "free",
}

// illnessStems, in folded text, speak of an allergy or intolerance in a sentence,
// or of what is only avoided for one (gluten, lactose).
var illnessStems = []string{"allerg", "intoleran", "vertraeg", "vertrag", "tolerate", "anaphyla", "gluten", "coeliac", "celiac", "zoeliakie", "lactose", "laktose"}

// NamesIllness reports whether a text speaks of an allergy or intolerance.
func NamesIllness(text string) bool {
	return containsAny(diet.Fold(text), illnessStems)
}

// RestrictionAllergens lists the allergen codes a restriction chip names, in
// AllergenCodes order: "peanuts" and "Erdnüsse" are peanut, "Milch" dairy,
// "lactose intolerance" lactose, "Zöliakie" gluten. A chip naming none
// ("no pork", "spicy") gives nil and stays free text for the assistant.
func RestrictionAllergens(chip string) []string {
	folded := diet.Fold(strings.TrimSpace(chip))
	if folded == "" {
		return nil
	}
	var out []string
	for _, r := range restrictionWords {
		s := normal(folded)
		if cut, ok := notTheGroup[r.code]; ok {
			s = cut.Replace(s)
		}
		var ws []string
		for _, w := range words(s) {
			ws = append(ws, w)
			for _, suf := range chipSuffixes {
				if stem := strings.TrimSuffix(w, suf); stem != w && stem != "" {
					ws = append(ws, stem)
				}
			}
		}
		if anyWord(ws, r.keywords) || containsAny(s, phrases(r.keywords)) {
			out = append(out, r.code)
		}
	}
	return out
}

// HouseholdAllergens lists the allergen codes the chips name together, in
// AllergenCodes order, each once; nil when none.
func HouseholdAllergens(chips []string) []string {
	var seen []string
	for _, c := range chips {
		seen = appendUnique(seen, RestrictionAllergens(c)...)
	}
	var out []string
	for _, code := range AllergenCodes {
		if slices.Contains(seen, code) {
			out = append(out, code)
		}
	}
	return out
}
