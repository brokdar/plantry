package planning

import (
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/jaltszeimer/plantry/backend/internal/domain/diet"
	"github.com/jaltszeimer/plantry/backend/internal/domain/food"
	"github.com/jaltszeimer/plantry/backend/internal/domain/gates"
	"github.com/jaltszeimer/plantry/backend/internal/domain/plate"
)

// What a household must not eat, as the plan check reads it (H5
// CodeAllergen, CodeNeverFood): the never items and the allergen groups its
// restriction chips name (gates.RestrictionAllergens), looked for in a
// food's ingredients by name (gates.IngredientAllergens). Detection is by the
// ingredients' names only (every stored one); docs/dev/backend/planning.md lists what it misses.

// listedAllergens maps each allergen code the chips name to the first chip
// naming it; nil without one.
func listedAllergens(chips []string) map[string]string {
	var out map[string]string
	for _, c := range chips {
		for _, code := range gates.RestrictionAllergens(c) {
			if out == nil {
				out = map[string]string{}
			}
			if _, ok := out[code]; !ok {
				out[code] = c
			}
		}
	}
	return out
}

// nameAllergens memoises gates.IngredientAllergens by name: every plan read
// looks at the library's ingredients, and their names repeat.
var nameAllergens sync.Map

func allergensOfName(name string) []string {
	if v, ok := nameAllergens.Load(name); ok {
		return v.([]string)
	}
	a := gates.IngredientAllergens(name)
	nameAllergens.Store(name, a)
	return a
}

// ingredientsOf are the leaves the household's rules look at: every
// ingredient, else (a resolver that lists none) the weighed leaves.
func ingredientsOf(d food.Detailed) []food.LeafName {
	if len(d.Ingredients) > 0 {
		return d.Ingredients
	}
	out := make([]food.LeafName, len(d.Leaves))
	for i, l := range d.Leaves {
		out[i] = food.LeafName{ID: l.ID, Name: l.Name}
	}
	return out
}

// WithHousehold sets what of the household's exclusions the food holds:
// Allergens (every allergen any stored name of its ingredients holds, with
// the displayed name of the first ingredient holding it), NeverItem (the never item it is or holds) and
// Never, which keeps it out of every automatic choice: a never item, or an
// allergen the profile lists. never are the never items' food ids. The
// builder and the board read it alike, so the check sees the same.
func WithHousehold(ff FoodFacts, d food.Detailed, never map[int64]bool, p Profile) FoodFacts {
	ings := ingredientsOf(d)
	if len(ings) == 0 && !ff.Composed() {
		ings = []food.LeafName{{ID: ff.ID, Name: ff.Name}}
	}
	ff.Allergens = nil
	for _, in := range ings {
		for _, name := range append([]string{in.Name}, in.Other...) {
			for _, code := range allergensOfName(name) {
				if _, ok := ff.Allergens[code]; ok {
					continue
				}
				if ff.Allergens == nil {
					ff.Allergens = map[string]string{}
				}
				ff.Allergens[code] = in.Name
			}
		}
	}
	ff.NeverItem = ""
	if never[ff.ID] {
		ff.NeverItem = ff.Name
	} else {
		for _, in := range ings {
			if never[in.ID] {
				ff.NeverItem = in.Name
				break
			}
		}
	}
	ff.Never = ff.NeverItem != "" || len(p.heldAllergens(ff)) > 0
	return ff
}

// barred is why an existing batch of f may feed no new meal: a rule of the
// household as it is now (the batch may be older than the rule) that H5 would
// report on the meal. "" when it may; an unknown diet class that is not known
// to break the diet (BreaksDiet) is only a warning.
func (s State) barred(f FoodFacts) string {
	limit := s.Profile.MeatDaysPerWeekMax
	switch {
	case len(s.Profile.heldAllergens(f)) > 0:
		return excludeAllergen
	case f.Never:
		return excludeNever
	case f.BreaksDiet(s.Profile.DietType):
		return excludeDiet
	case limit != nil && *limit <= 0 && f.DietClass == diet.Omnivore:
		return excludeMeat
	}
	return ""
}

// barredCells are the open meals that a batch would have fed which feeds none
// (State.barred).
func (h *planner) barredCells() []plate.CellKey {
	var out []plate.CellKey
	for _, c := range h.open {
		if slices.ContainsFunc(h.barred, func(sup *supply) bool { return h.feeds(sup, c, h.eaters(c.Date)) }) {
			out = append(out, c)
		}
	}
	return out
}

// barredBatchLines say of each batch whose rest would feed a meal of the run
// that it is not planned, and why (State.barred).
func barredBatchLines(in ChooseInput, lang string) []string {
	if !in.State.Settings.BatchCooking {
		return nil
	}
	h := newPlanner(in)
	w := noteTexts[lang]
	var out []string
	for _, sup := range h.barred {
		if !slices.ContainsFunc(h.open, func(c plate.CellKey) bool { return h.feeds(sup, c, h.eaters(c.Date)) }) {
			continue
		}
		f := h.s.Foods[sup.food]
		reason := h.s.barred(f)
		why := w.why[reason]
		switch reason {
		case excludeAllergen:
			code := h.s.Profile.heldAllergens(f)[0]
			why = fmt.Sprintf(w.restAllergen, f.Allergens[code], h.s.Profile.Allergens[code])
		case excludeNever:
			why = fmt.Sprintf(w.restNever, f.NeverItem)
		}
		if line := fmt.Sprintf(w.restBarred, f.Name, why); !slices.Contains(out, line) {
			out = append(out, line)
		}
	}
	return out
}

// meatOf reads the window's days with an omnivore dish as index.meatDays
// does: the meals with one the run did not propose, and the days that have
// one only from the run's proposal.
func meatOf(s State, lang string) (kept []string, runDays int) {
	plates := slices.Clone(s.Plates)
	slices.SortStableFunc(plates, func(a, b Plate) int { return plate.Compare(a.Cell(), b.Cell(), s.SlotOrder) })
	run, others := map[int]bool{}, map[int]bool{}
	for _, p := range plates {
		for _, c := range p.Components {
			switch f := s.Foods[c.FoodID]; {
			case f.DietClass != diet.Omnivore || !s.Window.Contains(p.Date):
			case c.Proposed:
				run[dayOf(p.Date)] = true
			default:
				others[dayOf(p.Date)] = true
				kept = append(kept, cellIn(s, p.Date, p.SlotID, lang)+": "+f.Name)
			}
		}
	}
	for d := range run {
		if !others[d] {
			runDays++
		}
	}
	return kept, runDays
}

// runCookDays counts the window's days that cook only because the run does:
// each of their cooking times is a cook the run proposed.
func runCookDays(s State) int {
	x := newIndex(s, Target{})
	n := 0
	for _, d := range x.cookDays() {
		run := map[cellID]bool{}
		for _, ev := range x.cooks {
			if c := idOf(ev.cell); c.day == dayOf(d) && !x.coldCook(ev) {
				if was, seen := run[c]; !seen || was {
					run[c] = ev.proposed
				}
			}
		}
		added := true
		for c := range x.occasions[dayOf(d)] {
			added = added && run[c]
		}
		if added {
			n++
		}
	}
	return n
}

// unplannedHouseholdBreaks splits from still, the hard issues a finished
// plan holds, the allergen, never-food, diet, no-cooking-day, no-batch and keep-days breaks on
// meals the chooser did not plan: a routine plate or a plate the run keeps (a
// plate the run adds to by plate_id is planned). A no_cooking_day is the
// user's only on a pinned batch or on such a kept plate the run left alone:
// one with no row id is a cooking the run proposed. Too many meat days are the
// user's when the run adds none (meatOf), and so are too many cooking days
// (runCookDays). The run cannot change the user's
// breaks, so they do not stop it; they stay open on the saved plan, which
// shows them with their reason and Keep, and note names each one.
func unplannedHouseholdBreaks(s State, prop Proposal, still []Issue, locale string) (rest []Issue, note string) {
	planned := map[string]bool{}
	for _, p := range prop.Plates {
		d, slot := p.Date, p.SlotID
		if i := slices.IndexFunc(s.Plates, func(h Plate) bool { return p.PlateID != 0 && h.ID == p.PlateID }); i >= 0 {
			d, slot = s.Plates[i].Date, s.Plates[i].SlotID
		}
		planned[fmt.Sprintf("%s|%d", d.Format(time.DateOnly), slot)] = true
	}
	lang := noteLang(locale)
	meat, runMeatDays := meatOf(s, lang)
	addedCookDays := -1
	users := func(is Issue) bool {
		unplanned := is.SlotID != nil && !planned[fmt.Sprintf("%s|%d", is.Date, *is.SlotID)]
		switch is.Code {
		case CodeAllergen, CodeNeverFood, CodeDietIncompatible, CodeNoBatchMeal, plate.WarnPastKeepDays:
			return unplanned
		case CodeMeatDaysExceeded:
			return runMeatDays == 0
		case CodeTooManyCookDays:
			if addedCookDays < 0 {
				addedCookDays = runCookDays(s)
			}
			return addedCookDays == 0
		case CodeNoCookingDay:
			return is.SessionID != nil || (is.PlateID != nil && unplanned)
		}
		return false
	}
	w := noteTexts[lang]
	var lines, beyond []string
	var over Issue // the last of too many cooking days: they share the figures
	for _, is := range still {
		if !users(is) {
			rest = append(rest, is)
			continue
		}
		if is.Code == CodeMeatDaysExceeded {
			lines = append(lines, fmt.Sprintf(w.keptMeat, is.Params["days"], is.Params["max"], strings.Join(meat, ", ")))
			continue
		}
		if is.Code == CodeTooManyCookDays {
			over = is
			beyond = append(beyond, cellIn(s, dateOf(is.Date), *is.SlotID, lang)+": "+plainName(s, paramID(is, "food_id")))
			continue
		}
		if is.SlotID == nil {
			continue // a pinned batch with no cell: its break stays open, unnamed
		}
		cell := cellIn(s, dateOf(is.Date), *is.SlotID, lang)
		switch is.Code {
		case CodeAllergen:
			lines = append(lines, fmt.Sprintf(w.keptAllergen, cell, is.Params["name"], is.Params["ingredient"], is.Params["restriction"]))
		case CodeNeverFood:
			lines = append(lines, fmt.Sprintf(w.keptNever, cell, is.Params["name"], is.Params["never"]))
		case CodeDietIncompatible:
			lines = append(lines, fmt.Sprintf(w.keptDiet, cell, plainName(s, paramID(is, "food_id"))))
		case CodeNoBatchMeal:
			text := w.keptNoBatch
			if is.Params["context"] == "light" {
				text = w.keptNoMain
			}
			lines = append(lines, fmt.Sprintf(text, cell, plainName(s, paramID(is, "food_id"))))
		case plate.WarnPastKeepDays:
			if i := slices.IndexFunc(s.Sessions, func(ss Session) bool { return is.SessionID != nil && ss.ID == *is.SessionID }); i >= 0 {
				lines = append(lines, fmt.Sprintf(w.keptLate, cell, plainName(s, s.Sessions[i].FoodID)))
			}
		default:
			lines = append(lines, fmt.Sprintf(w.keptCookDay, cell, plainName(s, paramID(is, "food_id"))))
		}
	}
	if len(beyond) > 0 {
		lines = append(lines, fmt.Sprintf(w.keptWeekCook, over.Params["days"], over.Params["limit"], strings.Join(slices.Compact(beyond), ", ")))
	}
	return rest, strings.Join(slices.Compact(lines), " ")
}

// heldAllergens lists the allergen codes the profile lists that f holds, in
// gates.AllergenCodes order.
func (p Profile) heldAllergens(f FoodFacts) []string {
	if len(p.Allergens) == 0 || len(f.Allergens) == 0 {
		return nil
	}
	var out []string
	for _, code := range gates.AllergenCodes {
		if _, listed := p.Allergens[code]; listed {
			if _, held := f.Allergens[code]; held {
				out = append(out, code)
			}
		}
	}
	return out
}
