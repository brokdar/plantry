package importer

import "strings"

// WarningVariantsKeptFirst: the page lists several variants of one recipe
// (the ingredient list restarts the same set of ingredients); only the
// first variant is in the draft.
const WarningVariantsKeptFirst = "variants_kept_first"

// Thresholds of keepFirstVariant.
const (
	variantMinRun     = 4    // ingredients a run needs to count as a variant.
	variantMinOverlap = 0.75 // share of the larger run that two runs have in common.
)

// ingredientKey is a name folded so "Eier" and "Ei" (or "eggs" and "egg")
// compare equal.
func ingredientKey(name string) string {
	k := strings.ToLower(strings.TrimSpace(name))
	for _, suf := range []string{"er", "en", "n", "e", "s"} {
		if len([]rune(k))-len(suf) >= 2 && strings.HasSuffix(k, suf) {
			return strings.TrimSuffix(k, suf)
		}
	}
	return k
}

// keepFirstVariant cuts a list that restarts the same ingredients. The list
// is split into runs: a new run starts when an ingredient repeats one
// already in the current run. It is a multi-variant list only when there are
// at least two runs, every run has at least variantMinRun ingredients and
// every later run shares at least variantMinOverlap of its (or the first
// run's) ingredients with the first run. A recipe that names one to three
// ingredients again (flour and sugar in dough and streusel) has a short
// second run and is left alone. It returns the rows of the first run and
// whether it cut anything.
func keepFirstVariant(rows []DraftIngredient) ([]DraftIngredient, bool) {
	var runs [][]string
	var starts []int
	cur := map[string]struct{}{}
	for i, r := range rows {
		k := ingredientKey(r.Name)
		if k == "" || isHeading(r) {
			continue
		}
		if _, dup := cur[k]; dup || len(runs) == 0 {
			runs = append(runs, nil)
			starts = append(starts, i)
			cur = map[string]struct{}{}
		}
		cur[k] = struct{}{}
		runs[len(runs)-1] = append(runs[len(runs)-1], k)
	}
	if len(runs) < 2 || len(runs[0]) < variantMinRun {
		return rows, false
	}
	first := map[string]struct{}{}
	for _, k := range runs[0] {
		first[k] = struct{}{}
	}
	for _, run := range runs[1:] {
		if len(run) < variantMinRun {
			return rows, false
		}
		common := 0
		for _, k := range run {
			if _, ok := first[k]; ok {
				common++
			}
		}
		if float64(common) < variantMinOverlap*float64(max(len(run), len(runs[0]))) {
			return rows, false
		}
	}
	return rows[:starts[1]], true
}

// isHeading reports whether row is a heading line of the list ("Crêpes:"),
// not an ingredient: unparsed and ending in a colon.
func isHeading(row DraftIngredient) bool {
	return row.Confidence == ConfidenceUnparsed && strings.HasSuffix(strings.TrimSpace(row.RawText), ":")
}
