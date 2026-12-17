// Package importer turns a URL or HTML blob into a recipe Draft, ready for
// user review.
package importer

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/jaltszeimer/plantry/backend/internal/domain/units"
)

// unicodeFractions maps standalone Unicode vulgar fractions to their numeric value.
var unicodeFractions = map[rune]float64{
	'½': 0.5,
	'¼': 0.25,
	'¾': 0.75,
	'⅓': 1.0 / 3.0,
	'⅔': 2.0 / 3.0,
	'⅕': 0.2,
	'⅖': 0.4,
	'⅗': 0.6,
	'⅘': 0.8,
	'⅙': 1.0 / 6.0,
	'⅚': 5.0 / 6.0,
	'⅛': 0.125,
	'⅜': 0.375,
	'⅝': 0.625,
	'⅞': 0.875,
}

// leadingQualifiers are stripped from the start of a line without contributing to amount or note.
var leadingQualifiers = map[string]struct{}{
	"ca.":       {},
	"ca":        {},
	"etwa":      {},
	"ungefähr":  {},
	"ungefaehr": {},
	"circa":     {},
	"zirka":     {},
	"evtl.":     {},
	"evtl":      {},
	"eventuell": {},
}

// toTasteMarkers are multi-word qualifiers that set confidence=unparsed and
// land as Note. Keys match lowercased concatenated prefix.
var toTasteMarkers = []string{
	"nach geschmack",
	"nach belieben",
	"nach bedarf",
	"n. b.",
	"n.b.",
}

// singleTasteMarkers are single-token qualifiers with the same effect.
var singleTasteMarkers = map[string]string{
	"etwas":    "etwas",
	"wenig":    "wenig",
	"bisschen": "ein bisschen",
}

var whitespaceRE = regexp.MustCompile(`\s+`)

// pluralSuffixRE matches chefkoch-style plural markers glued to a word —
// "Zwiebel(n)", "Zehe/n", "Steak(s)", "Pilz(e)" — so they can be dropped
// before parentheticals are turned into notes.
var pluralSuffixRE = regexp.MustCompile(`(\p{L})(?:\([nse]\)|/[ns])(\s|,|$)`)

// heapedSpoonRE matches how full a spoon is, before or after the unit:
// "1 TL, gehäuft Paprikapulver", "3 EL, gestr. Mehl", "2 gestrichene EL Mehl".
var heapedSpoonRE = regexp.MustCompile(`(?i)^(\S+)\s+(?:(TL|EL|Teelöffel|Esslöffel),?\s+(?:gestr|geh(?:äuft|\.))\S*|(?:gestr|geh(?:äuft|\.))\S*\s+(TL|EL|Teelöffel|Esslöffel))\s+`)

// pairRE matches a count of pairs ("2 Paar Würstchen"): two pieces each.
var pairRE = regexp.MustCompile(`(?i)^(\d+)\s+paar\s+`)

// gluedAmountUnitRE splits a number glued to a unit token: "100g", "1,5kg".
var gluedAmountUnitRE = regexp.MustCompile(`^(\d+(?:[.,]\d+)?)(\p{L}+\.?)$`)

// multiplierRE matches "N x rest": "1 x 175ml glass white wine", "2 x 400g can tomatoes".
var multiplierRE = regexp.MustCompile(`^(\d+(?:[.,]\d+)?)\s*[x×]\s+(.+)$`)

// containerWords name the packaging that follows a measured amount ("250g
// pack chestnut mushrooms", "175ml glass white wine"). The amount is of the
// contents, so the word is not part of the ingredient's name.
var containerWords = map[string]struct{}{
	"glass": {}, "pack": {}, "packet": {}, "tin": {}, "tins": {}, "can": {}, "cans": {},
	"jar": {}, "bottle": {}, "carton": {}, "glas": {}, "packung": {}, "flasche": {},
}

// countWords are English words that count a food as a piece when no unit
// precedes them ("1 package tofu", "2 servings rice").
var countWords = setOf("package", "packages", "pkg", "serving", "servings", "box", "boxes", "batch", "batches")

// dualUnitMetricFirstRE and dualUnitMetricSecondRE match a line that gives its
// amount in two systems ("300g/12oz flour", "12oz/300g flour"); the metric
// value is the one kept.
var (
	dualUnitMetricFirstRE  = regexp.MustCompile(`(?i)^(\d+(?:[.,]\d+)?\s*(?:kg|g|ml|l|cl|dl))\s*/\s*\d+(?:[.,]\d+)?\s*(?:fl\.?\s*oz|oz|lbs?|pints?|cups?|tbsp|tsp)\.?\s+`)
	dualUnitMetricSecondRE = regexp.MustCompile(`(?i)^\d+(?:[.,]\d+)?\s*(?:fl\.?\s*oz|oz|lbs?|pints?|cups?)\.?\s*/\s*(\d+(?:[.,]\d+)?\s*(?:kg|g|ml|l|cl|dl))\s+`)
)

// explicitWeightRE reads a weight a count line states in its parenthetical:
// "(ca. 200 g)", "(je 100 g)". "je"/"each" make it per piece.
var explicitWeightRE = regexp.MustCompile(`(?i)^(je|each|pro)?\s*(?:ca\.?|etwa|about|approx\.?|circa)?\s*(je|each|pro)?\s*(\d+(?:[.,]\d+)?)\s*(g|gramm|kg)$`)

// ParseLineDE parses a German-language ingredient line into a DraftIngredient.
// The parser is best-effort: lines it cannot interpret still produce a
// DraftIngredient with Confidence=ConfidenceUnparsed that the UI can show for
// manual correction.
func ParseLineDE(raw string) DraftIngredient {
	out := DraftIngredient{RawText: raw, Confidence: ConfidenceUnparsed}

	s := strings.TrimSpace(raw)
	s = whitespaceRE.ReplaceAllString(s, " ")
	if s == "" {
		return out
	}

	if m := multiplierRE.FindStringSubmatch(s); m != nil {
		if n, err := strconv.ParseFloat(strings.ReplaceAll(m[1], ",", "."), 64); err == nil {
			if inner := ParseLineDE(m[2]); inner.Confidence != ConfidenceUnparsed && inner.Amount > 0 {
				inner.Amount *= n
				inner.RawText = raw
				return inner
			}
		}
	}

	s = dualUnitMetricFirstRE.ReplaceAllString(s, "$1 ")
	s = dualUnitMetricSecondRE.ReplaceAllString(s, "$1 ")

	// Drop plural markers so they never end up in the unit, name, or note.
	s = pluralSuffixRE.ReplaceAllString(s, "${1}${2}")
	s = heapedSpoonRE.ReplaceAllString(s, "$1 $2$3 ")
	s = pairRE.ReplaceAllStringFunc(s, func(m string) string {
		n, _ := strconv.Atoi(strings.Fields(m)[0])
		return strconv.Itoa(2*n) + " "
	})

	// Pull parenthetical content into a note candidate and strip it from the working string.
	s, parenNote := extractParenthetical(s)

	// Split on first comma (not inside parens, but parens already stripped).
	main, commaNote := splitMainAndNote(s)

	// Assemble note: parenthetical first, comma-note second, dedup whitespace.
	note := joinNote(parenNote, commaNote)

	// Check qualitative prefixes that preclude amount/unit parsing.
	if tasted, marker := matchToTasteMarker(main); tasted {
		nm := strings.TrimSpace(strings.TrimPrefix(lowerPrefix(main, marker), ""))
		// remove the marker from the head of `main`, preserving original case for name.
		rest := main[len(marker):]
		name := strings.TrimSpace(rest)
		if name == "" {
			name = strings.TrimSpace(nm)
		}
		out.Name = name
		out.Note = mergeNote(marker, note)
		out.Confidence = ConfidenceUnparsed
		return out
	}

	// Strip leading qualifiers like "ca.", "etwa".
	main = stripLeadingQualifiers(main)

	// Check single-token taste marker (e.g. "etwas Pfeffer").
	tokens := strings.Fields(main)
	if len(tokens) > 0 {
		if canonical, ok := singleTasteMarkers[strings.ToLower(tokens[0])]; ok {
			out.Name = strings.TrimSpace(strings.Join(tokens[1:], " "))
			out.Note = mergeNote(canonical, note)
			out.Confidence = ConfidenceUnparsed
			return out
		}
	}

	tokens = splitGluedUnit(tokens)

	amount, amountApprox, consumed, ok := parseAmount(tokens)
	if !ok {
		// No amount — whole remainder is the name; note is whatever we already collected.
		out.Name, out.Note = splitPrep(strings.TrimSpace(main), note)
		return out
	}

	tokens = tokens[consumed:]

	// "1 small bunch of coriander": a size word between amount and unit.
	if len(tokens) > 1 {
		if _, size := sizeWords[strings.ToLower(tokens[0])]; size {
			if _, _, isUnit := matchUnit(tokens[1:]); isUnit {
				tokens = tokens[1:]
			}
		}
	}

	// Peel the unit token, if any.
	unit, unitToken, hasUnit := matchUnit(tokens)
	if hasUnit {
		tokens = tokens[1:]
		// "1 piece of ginger", "2 Stiele von Thymian".
		if len(tokens) > 1 && (strings.EqualFold(tokens[0], "of") || strings.EqualFold(tokens[0], "von")) {
			tokens = tokens[1:]
		}
	}

	name := strings.TrimSpace(strings.Join(tokens, " "))

	// Compound-word suffix match: "Knoblauchzehe(n)" is really a Zehe count,
	// also behind a generic "Stk" ("2 Stk Knoblauchzehen"). A specific unit
	// the line states ("1 Bund Knoblauchzehen") is left alone.
	if !hasUnit || unit == "piece" {
		if u, disp, matched := matchCompoundUnit(name); matched {
			unit = u
			unitToken = disp
			hasUnit = true
		}
	}

	// English "3 garlic cloves finely chopped": the count word is the second token.
	if !hasUnit && len(tokens) >= 2 {
		if w := strings.ToLower(tokens[1]); w == "clove" || w == "cloves" {
			unit, unitToken, hasUnit = "clove", tokens[1], true
			name = strings.TrimSpace(tokens[0] + " " + strings.Join(tokens[2:], " "))
		}
	}

	// "1 package extra-firm tofu", "2 servings steamed rice": the package or
	// serving is the count, the rest the food.
	fromPackage := false
	if !hasUnit && len(tokens) > 1 {
		if _, ok := countWords[strings.ToLower(tokens[0])]; ok {
			fromPackage = strings.HasPrefix(strings.ToLower(tokens[0]), "p")
			unit, unitToken, hasUnit = "piece", tokens[0], true
			name = strings.TrimSpace(strings.Join(tokens[1:], " "))
		}
	}

	if !hasUnit {
		// Unit-less count ("1 Zwiebel") → piece.
		unit = "piece"
		unitToken = unitlessDisplay
	}
	out.OriginalUnit = unitToken
	out.Confidence = ConfidenceApproximate
	if units.IsCount(unit) {
		// Count units are kept (D19); grams come from the leaf's portion on
		// Finalize, estimated from units.CountGrams until then.
		out.Amount = amount
		out.Unit = unit
		if w, ok := explicitWeight(parenNote, amount); ok {
			out.PortionGrams = &w
		} else if fromPackage && strings.Contains(strings.ToLower(name), "tofu") {
			w := float64(units.PackageTofuGrams)
			out.PortionGrams = &w
		} else if estimate := units.EstimateCountGrams(unit, name); estimate > 0 {
			out.PortionGrams = &estimate
		} else {
			out.NeedsWeight = true
		}
	} else {
		name = stripContainerWord(name)
		def, _ := units.LookupDefault(unit)
		out.Amount = amount * def.Grams
		out.Unit = "g"
		if def.Kind == units.KindVolume {
			// Volume defaults assume water density, so grams equal ml.
			out.Unit = "ml"
		}
		if unit == "mg" && amount >= 100 {
			// Pages typo ml as mg ("300 mg Gemüsesuppe"): 0.3 g of broth.
			out.Warning = WarningSuspiciousUnit
		}
		if !amountApprox && (def.Kind == units.KindMass || metricVolume[unit]) {
			out.Confidence = ConfidenceParsed
		}
	}

	// "3 EL, gestr. Mehl" leaves name="" and note="gestr. Mehl" after the split.
	// When that happens, promote note to name — the real ingredient word sits
	// after the modifier in this chefkoch-style pattern.
	if name == "" && note != "" {
		name, note = note, ""
	}

	out.Name, out.Note = splitPrep(name, note)
	return out
}

// splitPrep moves the preparation text of a name ("onion roughly chopped")
// into the note.
func splitPrep(name, note string) (string, string) {
	clean, prep := CleanName(name)
	if clean == "" {
		return name, note
	}
	return clean, joinNote(note, prep)
}

// explicitWeight is the grams per count unit a line's parenthetical states.
func explicitWeight(paren string, amount float64) (float64, bool) {
	m := explicitWeightRE.FindStringSubmatch(strings.TrimSpace(paren))
	if m == nil || amount <= 0 {
		return 0, false
	}
	v, err := strconv.ParseFloat(strings.ReplaceAll(m[3], ",", "."), 64)
	if err != nil || v <= 0 {
		return 0, false
	}
	if strings.EqualFold(m[4], "kg") {
		v *= 1000
	}
	if m[1] == "" && m[2] == "" {
		v /= amount
	}
	return v, true
}

// stripContainerWord drops a leading packaging word ("glass white wine" →
// "white wine") when the name has more words after it.
func stripContainerWord(name string) string {
	first, rest, ok := strings.Cut(name, " ")
	if !ok {
		return name
	}
	if _, isContainer := containerWords[strings.ToLower(first)]; isContainer {
		return strings.TrimSpace(rest)
	}
	return name
}

// ParseLineEN is a thin English fallback. v1 does not ship a full English
// parser; it recognizes a minimal set of units so the draft still renders.
func ParseLineEN(raw string) DraftIngredient {
	// For v1 we reuse the German pipeline: the token structure is similar
	// (amount unit name) and the alias table covers g/ml already. Callers
	// pass the original language through DetectLanguage, so non-matching
	// English units fall through to unparsed — which is what we want.
	return ParseLineDE(raw)
}

// DetectLanguage classifies a set of ingredient lines as German, English, or unknown
// using a small German stopword heuristic.
func DetectLanguage(lines []string) string {
	if len(lines) == 0 {
		return "unknown"
	}
	deMarkers := []string{
		"teelöffel", "esslöffel", "nach", "zehen", "prise", "stück", "bund",
		" tl ", " el ", "knoblauch", "mehl", "salz", "pfeffer",
	}
	enMarkers := []string{
		"tablespoon", "teaspoon", "cup", "cups", "clove", "cloves", "ounce",
		"pinch", "pound",
	}

	joined := " " + strings.ToLower(strings.Join(lines, " ")) + " "
	de, en := 0, 0
	for _, m := range deMarkers {
		if strings.Contains(joined, m) {
			de++
		}
	}
	for _, m := range enMarkers {
		if strings.Contains(joined, m) {
			en++
		}
	}
	switch {
	case de == 0 && en == 0:
		return "unknown"
	case de >= en:
		return "de"
	default:
		return "en"
	}
}

// -- helpers --

// extractParenthetical removes every parenthetical substring from s and returns
// the rest plus the joined note content. Chefkoch ingredient lines routinely
// carry both a plural marker "(n)" AND a prose comment "(etwa gleich viel ...)".
func extractParenthetical(s string) (rest, note string) {
	var notes []string
	for {
		open := strings.Index(s, "(")
		if open < 0 {
			break
		}
		close := strings.Index(s[open:], ")")
		if close < 0 {
			break
		}
		close += open
		inner := strings.TrimSpace(s[open+1 : close])
		if inner != "" {
			notes = append(notes, inner)
		}
		s = strings.TrimSpace(s[:open] + " " + s[close+1:])
	}
	return whitespaceRE.ReplaceAllString(s, " "), strings.Join(notes, "; ")
}

// splitMainAndNote splits on the first ", " (comma + space) into the working
// "main" string and a trailing note. Bare commas inside numbers like "0,5" are
// not split.
func splitMainAndNote(s string) (main, note string) {
	i := strings.Index(s, ", ")
	if i < 0 {
		return s, ""
	}
	return strings.TrimSpace(s[:i]), strings.TrimSpace(s[i+2:])
}

func joinNote(parts ...string) string {
	var clean []string
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			clean = append(clean, p)
		}
	}
	return strings.Join(clean, "; ")
}

func mergeNote(lead, existing string) string {
	if existing == "" {
		return lead
	}
	return lead + "; " + existing
}

func stripLeadingQualifiers(s string) string {
	// Repeatedly peel a single leading qualifier token if present.
	for {
		tokens := strings.Fields(s)
		if len(tokens) == 0 {
			return s
		}
		low := strings.ToLower(tokens[0])
		if _, ok := leadingQualifiers[low]; !ok {
			return s
		}
		s = strings.TrimSpace(strings.Join(tokens[1:], " "))
	}
}

// matchToTasteMarker returns (true, marker) when s starts with a multi-word
// to-taste phrase (matching the original casing of s up to marker length).
func matchToTasteMarker(s string) (bool, string) {
	low := strings.ToLower(s)
	for _, m := range toTasteMarkers {
		if strings.HasPrefix(low, m) {
			// Return the matched prefix from the original string to preserve case.
			return true, s[:len(m)]
		}
	}
	return false, ""
}

func lowerPrefix(s, prefix string) string {
	return strings.ToLower(s[:len(prefix)])
}

// parseAmount consumes one or two leading tokens and returns (amount, approximate, consumedTokens, ok).
// Recognized forms:
//   - unicode fraction standalone: "½"
//   - mixed unicode glued:          "1½"
//   - ascii fraction:               "1/2"
//   - mixed ascii (two tokens):     "1 1/2"
//   - decimal comma/dot:            "0,5" / "0.5"
//   - integer:                      "200"
//   - range:                        "1-2" / "1–2" (midpoint, approximate)
func parseAmount(tokens []string) (amount float64, approximate bool, consumed int, ok bool) {
	if len(tokens) == 0 {
		return 0, false, 0, false
	}
	first := tokens[0]

	// Range: contains "-" or "–" between two numeric halves.
	for _, sep := range []string{"-", "–"} {
		if strings.Contains(first, sep) {
			parts := strings.SplitN(first, sep, 2)
			if len(parts) == 2 {
				a, okA := parseSingleNumber(parts[0])
				b, okB := parseSingleNumber(parts[1])
				if okA && okB {
					return (a + b) / 2, true, 1, true
				}
			}
		}
	}

	// Mixed unicode glued, e.g. "1½".
	if v, rest, ok := splitLeadingDigitsAndFraction(first); ok && rest != "" {
		if frac, fok := parseSingleNumber(rest); fok {
			return v + frac, false, 1, true
		}
	}

	// Single-token number (integer, decimal, fraction, unicode fraction).
	if v, ok := parseSingleNumber(first); ok {
		// Check for mixed-ascii: "1" followed by "N/D".
		if len(tokens) >= 2 && isFractionLiteral(tokens[1]) {
			if frac, fok := parseSingleNumber(tokens[1]); fok {
				return v + frac, false, 2, true
			}
		}
		return v, false, 1, true
	}

	return 0, false, 0, false
}

// parseSingleNumber parses integers, decimals (comma or dot), ASCII fractions
// "N/D", and single Unicode fractions.
func parseSingleNumber(tok string) (float64, bool) {
	tok = strings.TrimSpace(tok)
	if tok == "" {
		return 0, false
	}

	// Single unicode fraction character.
	runes := []rune(tok)
	if len(runes) == 1 {
		if v, ok := unicodeFractions[runes[0]]; ok {
			return v, true
		}
	}

	// ASCII fraction "N/D".
	if strings.Contains(tok, "/") && !strings.Contains(tok, " ") {
		parts := strings.SplitN(tok, "/", 2)
		if len(parts) == 2 {
			num, errN := strconv.ParseFloat(parts[0], 64)
			den, errD := strconv.ParseFloat(parts[1], 64)
			if errN == nil && errD == nil && den != 0 {
				return num / den, true
			}
		}
	}

	// Decimal with comma.
	if strings.Contains(tok, ",") {
		if v, err := strconv.ParseFloat(strings.ReplaceAll(tok, ",", "."), 64); err == nil {
			return v, true
		}
	}

	if v, err := strconv.ParseFloat(tok, 64); err == nil {
		return v, true
	}

	return 0, false
}

func isFractionLiteral(tok string) bool {
	if strings.Contains(tok, "/") {
		parts := strings.SplitN(tok, "/", 2)
		if len(parts) != 2 {
			return false
		}
		if _, errN := strconv.ParseFloat(parts[0], 64); errN != nil {
			return false
		}
		if _, errD := strconv.ParseFloat(parts[1], 64); errD != nil {
			return false
		}
		return true
	}
	if r := []rune(tok); len(r) == 1 {
		_, ok := unicodeFractions[r[0]]
		return ok
	}
	return false
}

// splitLeadingDigitsAndFraction splits a token like "1½" into integer "1" and rest "½".
// Returns v, rest, ok. If the token is not a digit-prefixed run, ok=false.
func splitLeadingDigitsAndFraction(tok string) (float64, string, bool) {
	var digits []rune
	rest := tok
	for i, r := range tok {
		if r < '0' || r > '9' {
			rest = tok[i:]
			break
		}
		digits = append(digits, r)
		rest = tok[i+len(string(r)):]
	}
	if len(digits) == 0 {
		return 0, tok, false
	}
	if rest == tok {
		// Whole token was digits.
		return 0, "", false
	}
	v, err := strconv.ParseFloat(string(digits), 64)
	if err != nil {
		return 0, tok, false
	}
	return v, rest, true
}

// metricVolume lists the volume units that convert to ml exactly; spoons and
// cups stay approximate.
var metricVolume = map[string]bool{"ml": true, "l": true, "cl": true, "dl": true}

// lookupUnit maps a unit token to its canonical key when it is a mass,
// volume or count unit. Lookup is case-insensitive and ignores a single
// trailing period ("Stk." → piece).
func lookupUnit(token string) (string, bool) {
	u := units.Normalize(token)
	if _, ok := units.LookupDefault(u); ok {
		return u, true
	}
	return u, units.IsCount(u)
}

// matchCompoundUnit checks whether the (lowercased) first whitespace-delimited
// word of name ends with one of the compound suffixes. Returns the canonical
// unit + display form when found.
func matchCompoundUnit(name string) (string, string, bool) {
	first := strings.ToLower(strings.SplitN(name, " ", 2)[0])
	for _, c := range compoundUnitSuffixes {
		if len(first) > len(c.suffix) && strings.HasSuffix(first, c.suffix) {
			if u, ok := lookupUnit(c.display); ok {
				return u, c.display, true
			}
		}
	}
	return "", "", false
}

// splitGluedUnit turns a leading "100g" token into "100", "g" when the glued
// suffix is a known unit; anything else is returned unchanged.
func splitGluedUnit(tokens []string) []string {
	if len(tokens) == 0 {
		return tokens
	}
	m := gluedAmountUnitRE.FindStringSubmatch(tokens[0])
	if m == nil {
		return tokens
	}
	if _, ok := lookupUnit(m[2]); !ok {
		return tokens
	}
	return append([]string{m[1], m[2]}, tokens[1:]...)
}

// matchUnit looks up the first token as a unit and returns its canonical key
// plus the token as the user wrote it.
func matchUnit(tokens []string) (string, string, bool) {
	if len(tokens) == 0 {
		return "", "", false
	}
	if u, ok := lookupUnit(tokens[0]); ok {
		return u, tokens[0], true
	}
	return "", "", false
}
