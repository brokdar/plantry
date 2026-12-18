package planning

import "strings"

// Reason codes are the short "why this meal" lines the board shows (plan
// redesign D19); the client words them in its language.
const (
	ReasonNew           = "new"
	ReasonFavorite      = "favorite"
	ReasonLongest       = "longest"
	ReasonLeftovers     = "leftovers"
	ReasonDifferentSide = "different_side"
	ReasonColdFill      = "cold_fill"
	ReasonSameDish      = "same_dish"
)

// reasonCodes maps every reason text the heuristic and the day fill write,
// in every locale, to its code. Leftovers name their cook day, so they match
// by the text before it.
var reasonCodes, leftoverPrefixes = func() (map[string]string, []string) {
	codes := map[string]string{reasonColdFill: ReasonColdFill, reasonSameDishFill: ReasonSameDish}
	var prefixes []string
	for _, t := range texts {
		codes[t[textNew]] = ReasonNew
		codes[t[textFavorite]] = ReasonFavorite
		codes[t[textLongest]] = ReasonLongest
		codes[t[textDifferentSide]] = ReasonDifferentSide
		prefixes = append(prefixes, strings.TrimSuffix(t[textLeftovers], "%s"))
	}
	return codes, prefixes
}()

// ReasonCode returns the code of a stored plate or session reason, or "" for
// none and for any other text (the LLM chooser's prose is never shown).
func ReasonCode(reason *string) string {
	if reason == nil {
		return ""
	}
	r := strings.TrimSpace(*reason)
	if c, ok := reasonCodes[r]; ok {
		return c
	}
	for _, p := range leftoverPrefixes {
		if day, ok := strings.CutPrefix(r, p); ok && day != "" && !strings.ContainsAny(day, " :.") {
			return ReasonLeftovers
		}
	}
	return ""
}
