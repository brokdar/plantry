package planning

import "fmt"

// IssueKey identifies an issue across two evaluations of one plan: the same
// key before and after a change is the same issue, a key only after it is a
// new one.
//
// A warning is the same warning wherever its plate went: an extra is
// identified by its food and reason, a repeated dish by its food (one repeated on a
// day by its meal and food), a light or filling meal by its cell. Plate and batch ids are not part of those, so a
// move or an undo (new ids) does not make an old warning new.
func IssueKey(is Issue) string {
	switch is.Rule {
	case "S9":
		return fmt.Sprintf("S9|%s|%v|%v", is.Code, is.Params["food_id"], is.Params["reason"])
	case "S8":
		return fmt.Sprintf("S8|%s|%v", is.Code, is.Params["food_id"])
	case "S6", "S6b":
		var slot int64
		if is.SlotID != nil {
			slot = *is.SlotID
		}
		return fmt.Sprintf("%s|%s|%s|%d", is.Rule, is.Code, is.Date, slot)
	case "S12":
		return AcceptKey(is) // the meal and its dish
	}
	if is.Code == CodeAllergen || is.Code == CodeNeverFood {
		// One plate may hold several such foods and allergens.
		return fmt.Sprintf("%s|%v|%v", issueID(is), paramID(is, "food_id"), is.Params["allergen"])
	}
	if is.Code == CodeFoodRule || is.Code == CodeFoodRuleUnmet {
		return fmt.Sprintf("%s|%v|%v", issueID(is), paramID(is, "food_id"), is.Params["food_rule"]) // one meal may break several rules
	}
	return issueID(is)
}

// IssueChange is an issue open before and after a change.
type IssueChange struct {
	Before, After Issue
}

// IssueDiff is what a change did to the open issues, hard and soft alike.
type IssueDiff struct {
	// New are the issues after the change that were not open before.
	New []Issue
	// Worsened were open before and got worse by a real step (Worsened).
	Worsened []IssueChange
}

// DiffIssues compares the issues of one plan before and after a change, by
// IssueKey. Both lists keep the order of after.
func DiffIssues(before, after []Issue) IssueDiff {
	was := make(map[string]Issue, len(before))
	for _, is := range before {
		was[IssueKey(is)] = is
	}
	var d IssueDiff
	for _, is := range after {
		b, old := was[IssueKey(is)]
		switch {
		case !old:
			d.New = append(d.New, is)
		case Worsened(b, is):
			d.Worsened = append(d.Worsened, IssueChange{Before: b, After: is})
		}
	}
	return d
}

// WeekBreaks are the issues behind the week's verdict (its average energy,
// protein, carbs and fat) that a change opens or makes worse by a real step:
// what a suggestion must not do to a week unasked.
func WeekBreaks(d IssueDiff) []Issue {
	week := func(is Issue) bool {
		switch is.Code {
		case CodeWeekKcalBelowBand, CodeWeekKcalAboveBand, CodeWeekProteinLow, CodeWeekCarbsRange, CodeWeekFatRange:
			return true
		}
		return false
	}
	var out []Issue
	for _, is := range d.New {
		if week(is) {
			out = append(out, is)
		}
	}
	for _, c := range d.Worsened {
		if week(c.After) {
			out = append(out, c.After)
		}
	}
	return out
}

// Badness is how bad an open issue is, larger is worse, from the numbers in
// its params; false for an issue without a measure (a rule that is either
// broken or not).
func Badness(is Issue) (float64, bool) {
	p := func(k string) float64 {
		switch v := is.Params[k].(type) {
		case float64:
			return v
		case int:
			return float64(v)
		}
		return 0
	}
	switch is.Code {
	case CodeKcalBelowBand:
		return p("band_low_kcal") - p("kcal"), true
	case CodeKcalAboveBand:
		return p("kcal") - p("band_high_kcal"), true
	case CodeKcalBelowFloor:
		return p("floor_kcal") - p("kcal"), true
	case CodeProteinLow:
		return p("min_g") - p("protein_g"), true
	case CodeMealNotLight:
		return p("kcal") - p("max_kcal"), true
	case CodeMealNotHearty:
		return p("min_kcal") - p("kcal"), true
	case CodeWeekMeatAboveDGE:
		return p("meat_g") - p("max_g"), true
	case CodeMeatDaysExceeded:
		return p("days") - p("max"), true
	case CodeWeekKcalBelowBand:
		return p("band_low_pct") - p("pct"), true
	case CodeWeekKcalAboveBand:
		return p("pct") - p("band_high_pct"), true
	case CodeWeekProteinLow:
		return p("target_protein_g") - p("avg_protein_g"), true
	case CodeWeekCarbsRange, CodeWeekFatRange:
		return max(p("range_low_pct")-p("pct"), p("pct")-p("range_high_pct")), true
	case CodeTooManyCookOccasions:
		return p("count") - p("max"), true
	case CodeDishRepeats:
		return p("meals") - p("max"), true
	case CodeKitchenMinutes:
		return p("minutes") - p("max"), true
	}
	return 0, false
}

// WorseStep is the smallest step in Badness's unit that counts as "got
// worse" for an issue that was already open: a share moving 0.2 points or the
// week's meat 4 g further out is the same warning, not a new one. Day and meal
// kcal: 50 kcal; protein grams: 5 g; week meat: 25 g; shares (weekly energy,
// carbs, fat): 1 percentage point; kitchen minutes: 10; counts (meat days,
// cooking times, dish repeats): 1.
func WorseStep(code string) float64 {
	switch code {
	case CodeKcalBelowBand, CodeKcalAboveBand, CodeKcalBelowFloor, CodeMealNotLight, CodeMealNotHearty:
		return 50
	case CodeProteinLow, CodeWeekProteinLow:
		return 5
	case CodeWeekMeatAboveDGE:
		return 25
	case CodeKitchenMinutes:
		return 10
	}
	return 1
}

// Worsened reports whether an issue open before and after got worse by at
// least its WorseStep.
func Worsened(before, after Issue) bool {
	b, ok := Badness(before)
	if !ok {
		return false
	}
	a, ok := Badness(after)
	return ok && a >= b+WorseStep(after.Code)-1e-9
}
