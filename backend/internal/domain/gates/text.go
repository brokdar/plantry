package gates

import (
	"slices"
	"strings"
	"unicode"
)

// words splits a folded string into letter/digit words.
func words(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
}

// containsAny reports whether the folded text contains any keyword.
func containsAny(s string, kws []string) bool {
	for _, k := range kws {
		if strings.Contains(s, k) {
			return true
		}
	}
	return false
}

// multiWord returns the keywords that contain a space (they cannot match a
// single word).
func multiWord(kws []string) []string {
	var out []string
	for _, k := range kws {
		if strings.Contains(k, " ") {
			out = append(out, k)
		}
	}
	return out
}

// wordMatch reports whether a word matches a keyword: "=x" exactly, "-x" as a
// suffix, "^x" as a prefix, otherwise as a substring.
func wordMatch(w, kw string) bool {
	switch {
	case strings.HasPrefix(kw, "="):
		return w == kw[1:]
	case strings.HasPrefix(kw, "-"):
		return strings.HasSuffix(w, kw[1:])
	case strings.HasPrefix(kw, "^"):
		return strings.HasPrefix(w, kw[1:])
	}
	return strings.Contains(w, kw)
}

func anyWord(ws []string, kws []string) bool {
	for _, w := range ws {
		for _, k := range kws {
			if wordMatch(w, k) {
				return true
			}
		}
	}
	return false
}

func appendUnique(dst []string, add ...string) []string {
	for _, a := range add {
		if !slices.Contains(dst, a) {
			dst = append(dst, a)
		}
	}
	return dst
}

func containsStr(list []string, s string) bool { return slices.Contains(list, s) }

func parseNum(s string) float64 {
	var whole, frac, div float64 = 0, 0, 1
	after := false
	for _, r := range s {
		switch {
		case r == '.' || r == ',':
			after = true
		case after:
			frac = frac*10 + float64(r-'0')
			div *= 10
		default:
			whole = whole*10 + float64(r-'0')
		}
	}
	return whole + frac/div
}
