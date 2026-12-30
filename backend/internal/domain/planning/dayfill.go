package planning

import (
	"cmp"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/jaltszeimer/plantry/backend/internal/domain/availability"
	"github.com/jaltszeimer/plantry/backend/internal/domain/plate"
)

// A short run (a day replan) whose cooking cap left a meal empty fills it by
// KR7's fallbacks, in order (spec KR7, tune-v2c g2-replan-01: Sunday's lunch
// ate Saturday's batch, the replan avoided it and the one cooking of the day
// went to dinner, so lunch stayed empty and the day fell under its minimum):
//  1. a cold plate of the household's no-cook foods beside the one cooked meal;
//  2. an extra portion of a dish the plan already cooks: a stored batch cooked
//     on or before the meal grows by the meal's portions (storedMeal);
//  3. the same dish twice: the meal eats the day's cooked dish (cooked at the
//     earlier of the two meals), only where no hard rule breaks, so never
//     where dish variety (H8) triggers.
// Order (spec KR7: "With no spare portion and cook-once, in this order: cold
// plate > an extra portion of an earlier dish > the same dish twice"): the
// spare portion the spec's precondition names (supplyFor) and growing a batch
// the run already proposed (growable) are the chooser's own picks, made
// before a cell is left empty; this file runs only on a cell the chooser left
// empty. A day replan needs the second fallback: the cook it keeps on its day
// for later meals (keepCooks) uses the day's cooking time, so a meal before
// it can only eat what an earlier day cooked, and that batch shrank to its
// other meals when the day's plates went (D11): it has no spare portion and
// is no proposed batch, yet it fed the meal before the replan.
// A batch of an earlier day with a spare portion is the chooser's own first
// pick (supplyFor), so it is no fallback here. A fill must break no hard rule
// the plan does not already break and leave the day at or above its minimum
// after balancing; a meal no fallback fills stays empty and the saved note
// names it (emptyMealLines); a day newly under its minimum saves nothing
// (service: emptyDayMeals).

// The plate reasons of the cold plate and the same dish twice (stored with
// the plate, shown on the board); a stored batch's meal says "Leftovers from".
const (
	reasonColdFill     = "Cold plate, nothing to cook"
	reasonSameDishFill = "The day's dish again"
)

// fillEmptyMeals fills the short run's empty planned meals by KR7's fallbacks,
// and the meals of any run the food rules left without a dish.
// startOpen are the hard issues open before the run (SF1 (a)): only a day
// under its minimum that already was under it at the start may stay so.
func fillEmptyMeals(in ChooseInput, prop Proposal, startOpen []Issue) (Proposal, []string) {
	week := distinctDays(in.Target) >= minDGEDays
	skip := idSet(in.Exclude)
	var notes []string
	for _, c := range emptyMeals(Merge(in.State, in.Target, prop), in.Target) {
		// Of a week only the meals the food rules left without a dish.
		merged := Merge(in.State, in.Target, prop)
		x := newIndex(merged, in.Target)
		ruled := (in.noRepeat[idOf(c)] && x.timeLeft(c)) || len(x.emptiedBy(c)) > 0
		if week && !ruled {
			continue
		}
		why := "no dish fits this meal"
		capped := capUsed(merged, in.Target, c.Date)
		if capped {
			why = "no cooking time is left that day"
			switch {
			case !merged.Profile.CookDays.Cooks(c.Date.Weekday()):
				why = "no cooking on this day"
			case x.weekFull(c.Date):
				why = "the week's cooking days are used"
			}
		}
		// A breakfast or snack is filled only when the cooking cap emptied it
		// (one no recipe suits has the chooser's own note), and never by
		// moving the day's cook onto it.
		light := x.mealOf(c.SlotID) != mealFull
		if light && !capped && !ruled {
			continue
		}
		if next, ok := x.coldMeal(in, prop, merged, c, skip, startOpen); ok {
			prop = next
			notes = append(notes, fmt.Sprintf("Empty meal: %s %s is a cold plate, nothing to cook (%s).", c.Date.Weekday(), slotName(merged, c.SlotID), why))
			continue
		}
		if next, name, ok := x.storedMeal(in, prop, merged, c, skip, startOpen); ok {
			prop = next
			notes = append(notes, fmt.Sprintf("Empty meal: %s %s eats %s, a batch the plan already cooks, which grows (%s).", c.Date.Weekday(), slotName(merged, c.SlotID), name, why))
			continue
		}
		if light {
			continue
		}
		if next, ok := x.sameDishMeal(in, prop, c, startOpen); ok {
			prop = next
			notes = append(notes, fmt.Sprintf("Empty meal: %s %s eats the day's cooked dish again (%s).", c.Date.Weekday(), slotName(merged, c.SlotID), why))
		}
	}
	return prop, notes
}

// capUsed reports whether the day's cooking times are all used
// (plan.max_cook_occasions_per_day, any value above 0), the household does not
// cook that day, or the week already cooks on as many days as it may.
func capUsed(s State, t Target, date time.Time) bool {
	x := newIndex(s, t)
	return s.cookFull(date, len(x.occasions[dayOf(date)])) || x.weekFull(date)
}

// emptyMeals are the target's planned cells (not routine, not away) that hold
// no plate, in cell order: a breakfast is a meal left empty too (H1).
func emptyMeals(s State, t Target) []plate.CellKey {
	x := newIndex(s, t)
	var out []plate.CellKey
	for _, c := range s.Cells {
		k := c.Key()
		if c.Mode != availability.ModePlan || !x.inTarget(k) || len(x.byCell[idOf(k)]) > 0 {
			continue
		}
		out = append(out, k)
	}
	slices.SortStableFunc(out, func(a, b plate.CellKey) int { return plate.Compare(a, b, s.SlotOrder) })
	return out
}

// fillHolds reports whether the plan with the fill breaks no hard rule the
// plan without it lacks, adds no cooking day, and keeps the day at or above its
// minimum once balanced; it returns the balanced plan. A warning never stops a
// fill: an empty meal is a hard rule broken, a warning is told. A day under its
// minimum fails the fill unless it was under it at the start of the run
// (startOpen), though the state with the empty meal already has it open.
func fillHolds(in ChooseInput, before State, next Proposal, startOpen []Issue) (Proposal, bool) {
	ev := evaluateLean(before, in.Target)
	hard := hardKeys(ev.Issues)
	started := hardKeys(startOpen)
	for _, k := range slices.Collect(maps.Keys(hard)) {
		if strings.Contains(k, "|"+CodeKcalBelowFloor+"|") && !started[k] {
			delete(hard, k)
		}
	}
	for k := range started {
		if strings.Contains(k, "|"+CodeKcalBelowFloor+"|") {
			hard[k] = true
		}
	}
	after := evaluateLean(Merge(in.State, in.Target, next), in.Target)
	for _, is := range after.Issues {
		// The day's energy is lifted by balancing: judged on the balanced plan below.
		if is.Severity == SeverityViolation && !hard[issueID(is)] && is.Code != CodeKcalBelowFloor {
			return next, false
		}
	}
	if cookDays(after) > cookDays(ev) {
		return next, false
	}
	bal, _ := balancePlan(in, next)
	if newHard(hard, evaluateLean(Merge(in.State, in.Target, bal), in.Target)) != "" {
		return next, false
	}
	return bal, true
}

// coldMeal puts a cold plate on the empty cell c (fallback 1).
func (x *index) coldMeal(in ChooseInput, prop Proposal, merged State, c plate.CellKey, skip map[int64]bool, startOpen []Issue) (Proposal, bool) {
	aim, dayTarget := 0.0, 0.0
	for _, dk := range x.dayAccounts([]time.Time{c.Date}) {
		if dk.Adjusted > 0 {
			aim, dayTarget = dk.mealShare(c.SlotID), dk.Adjusted
			if merged.lightMeal(c.Date, c.SlotID) {
				aim *= LightMealShare
			}
		}
	}
	comps, ok := merged.composeColdPlate(merged.barredFoods(skip, c), aim, dayTarget)
	if !ok {
		return prop, false
	}
	next := prop
	next.Plates = append(slices.Clone(prop.Plates), ProposedPlate{Date: c.Date, SlotID: c.SlotID, Components: comps, Reason: reasonColdFill})
	return fillHolds(in, merged, next, startOpen)
}

// storedMeal lets the empty cell c eat a batch the plan already holds
// (fallback 2): a stored batch cooked on or before c that still keeps, the
// latest first, so the cook a day replan kept on its day comes before an
// earlier day's. Only a batch that exactly covers its meals: it cooks the
// meal's portions more when the plate is saved (D11), which is how the meal
// was fed before the replan. Never a batch cooked before today (a pot that
// stands cannot grow), one the meal would take past its recipe's reference
// portions (the stop of the heuristic's own cover), a pinned batch, an
// excluded dish or a routine's, and none that takes a dish past its weekly cap
// or the week past its meat or fish amount (keepsWeekLimits); fillHolds
// refuses the rest (keep days, meat days, variety). It returns the dish's name.
func (x *index) storedMeal(in ChooseInput, prop Proposal, merged State, c plate.CellKey, skip map[int64]bool, startOpen []Issue) (Proposal, string, bool) {
	need := ProposedPlate{Eaters: in.EatersByDate[c.Date.Format(time.DateOnly)]}.eaters(merged)
	var cands []Session
	for _, ss := range merged.Sessions {
		f, ok := merged.Foods[ss.FoodID]
		if !ok || ss.ID <= 0 || ss.Proposed() || ss.Confirmed || skip[ss.FoodID] || x.routine(ss.CookCell()) ||
			ss.CookDate.Before(merged.Today) || ss.Portions+need > f.ReferencePortions+epsilon ||
			!varietyRole(f.Role) || !isMain(f.Role, x.mealOf(c.SlotID)) || plate.Before(c, ss.CookCell(), merged.SlotOrder) ||
			plate.Classify(c, ss.CookSession, x.keepDays(ss.FoodID)) == plate.KindFrozen ||
			math.Abs(ss.Portions-x.usage(ss).Total) >= plate.PortionEpsilon {
			continue
		}
		cands = append(cands, ss)
	}
	slices.SortStableFunc(cands, func(a, b Session) int {
		return cmp.Or(plate.Compare(b.CookCell(), a.CookCell(), merged.SlotOrder), cmp.Compare(a.ID, b.ID))
	})
	lang := noteLang(in.Locale)
	before := evaluateLean(merged, in.Target)
	for _, ss := range cands {
		next := prop
		next.Plates = append(slices.Clone(prop.Plates), ProposedPlate{
			Date: c.Date, SlotID: c.SlotID, Eaters: in.EatersByDate[c.Date.Format(time.DateOnly)],
			Reason:     fmt.Sprintf(texts[lang][textLeftovers], weekdays[lang][ss.CookDate.Weekday()]),
			Components: []ProposedComponent{{FoodID: ss.FoodID, Portions: 1, SessionID: ss.ID, Grows: true}},
		})
		if !keepsWeekLimits(before, evaluateLean(Merge(in.State, in.Target, next), in.Target)) {
			continue
		}
		if out, held := fillHolds(in, merged, next, startOpen); held {
			return out, merged.Foods[ss.FoodID].Name, true
		}
	}
	return prop, "", false
}

// keepsWeekLimits reports whether after takes no dish past its weekly cap (S8)
// or further past it, and the week not past its meat or fish amount (S7),
// compared with before.
func keepsWeekLimits(before, after Evaluation) bool {
	was := softIssues(before.Issues)
	for _, is := range after.Issues {
		switch is.Code {
		case CodeDishRepeats, CodeWeekMeatAboveDGE, CodeWeekFishAboveDGE:
			old, had := was[softKey(is)]
			if !had || anyF(is.Params["meals"]) > anyF(old.Params["meals"]) || anyF(is.Params["meat_g"]) > anyF(old.Params["meat_g"])+epsilon ||
				anyF(is.Params["fish_meals"]) > anyF(old.Params["fish_meals"]) {
				return false
			}
		}
	}
	return true
}

// sameDishMeal lets the empty cell c eat the dish a proposed plate of the
// same day cooks (fallback 3): the batch grows by the meal's portions and
// cooks at the earlier of the two meals, so the day keeps one cooking time.
func (x *index) sameDishMeal(in ChooseInput, prop Proposal, c plate.CellKey, startOpen []Issue) (Proposal, bool) {
	merged := Merge(in.State, in.Target, prop)
	pp := ProposedPlate{Date: c.Date, SlotID: c.SlotID, Eaters: in.EatersByDate[c.Date.Format(time.DateOnly)], Reason: reasonSameDishFill}
	eaters := pp.eaters(merged)
	for _, p := range prop.Plates {
		if p.PlateID != 0 || dayOf(p.Date) != dayOf(c.Date) || len(p.Components) == 0 || p.Components[0].SessionKey == "" {
			continue
		}
		next := prop
		next.Sessions = slices.Clone(prop.Sessions)
		ok := true
		for _, pc := range p.Components {
			k := slices.IndexFunc(next.Sessions, func(ss ProposedSession) bool { return ss.Key == pc.SessionKey })
			switch {
			case pc.SessionKey == "" && pc.Grams > 0: // a no-cook leaf goes along as it is
				continue
			case k < 0:
				ok = false
			default:
				ss := &next.Sessions[k]
				ss.Portions += eaters * pc.Portions
				if plate.Before(c, plate.CellKey{Date: ss.CookDate, SlotID: ss.CookSlotID}, merged.SlotOrder) {
					ss.CookDate, ss.CookSlotID = c.Date, c.SlotID
				}
			}
		}
		if !ok {
			continue
		}
		pp.Components = slices.Clone(p.Components)
		next.Plates = append(slices.Clone(prop.Plates), pp)
		if out, held := fillHolds(in, merged, next, startOpen); held {
			return out, true
		}
	}
	return prop, false
}

// dayOpenWords are the words of emptyDayMeals.
type dayOpenWords struct {
	empty, floor, meal, noDish, noTime string
	noCooking, noCookingBatch          string
	setting, wish                      string
	weekFull, weekFullBatch            string
	takesNone, tried                   string
}

var dayOpenTexts = map[string]dayOpenWords{
	"en": {
		empty: "%s %s would stay empty (%s)", floor: "%s would stay under its minimum (%s of %s kcal)", meal: "a meal",
		noDish: "no dish fits that meal (diet or library)", noTime: "no cooking time is left that day",
		noCooking: "you do not cook on this day", noCookingBatch: " and no batch of a cooking day keeps until then",
		setting: `"Cooking days per week"`, wish: "your wish",
		weekFull:      "%s allows %d and the week already cooks on that many days",
		weekFullBatch: "%s allows %d, the week already cooks on that many days, and no batch feeds this one",
		takesNone:     `"Takes leftovers" is off for it and `, tried: ", and neither a cold plate nor a second serving of the day's dish fits",
	},
	"de": {
		empty: "%s %s bliebe leer (%s)", floor: "%s bliebe unter dem Tagesminimum (%s von %s kcal)", meal: "eine Mahlzeit",
		noDish: "kein Gericht passt zu dieser Mahlzeit (Ernährung oder Rezepte)", noTime: "an diesem Tag ist keine Kochzeit mehr frei",
		noCooking: "an diesem Tag kochst du nicht", noCookingBatch: " und kein Vorrat eines Kochtags hält bis dahin",
		setting: "„Kochtage pro Woche“", wish: "dein Wunsch",
		weekFull:      "%s erlaubt %d, und an so vielen Tagen wird diese Woche schon gekocht",
		weekFullBatch: "%s erlaubt %d, an so vielen Tagen wird diese Woche schon gekocht, und kein Vorrat reicht für diese Mahlzeit",
		takesNone:     "„Reste erlaubt“ ist dafür aus, und ", tried: ", und weder ein kalter Teller noch eine zweite Portion vom Gericht des Tages passt",
	},
}

// emptyDayMeals says what a day replan would leave open on its day: a planned
// meal without a plate, or the day under its minimum, other than the hard
// issues open before the run (start, SF1 (a): the run may leave those as they
// were); "" when nothing. tried says the KR7 fallbacks ran on this plan. It is
// in the household's language.
func emptyDayMeals(s State, t Target, date time.Time, start []Issue, tried bool) string {
	day, lang := date.Format(time.DateOnly), noteLang(s.Profile.Locale)
	w, started := dayOpenTexts[lang], hardKeys(start)
	for _, is := range openHard(s, t) {
		if is.Date != day || started[issueID(is)] {
			continue
		}
		switch is.Code {
		case CodeMissingPlate:
			meal := w.meal
			if is.SlotID != nil {
				meal = slotWord(s, *is.SlotID, lang)
			}
			why := w.noDish
			if capUsed(s, t, date) {
				why = w.noTime
				noBatch := is.SlotID != nil && s.emptyForNoBatch(*is.SlotID)
				switch {
				case !s.Profile.CookDays.Cooks(date.Weekday()):
					why = w.noCooking
					if !noBatch {
						why += w.noCookingBatch
					}
				case newIndex(s, t).weekFull(date):
					limit, _ := s.weekCookLimit()
					from := w.setting
					if s.wishLifts() {
						from = w.wish
					}
					why = fmt.Sprintf(w.weekFullBatch, from, limit)
					if noBatch {
						why = fmt.Sprintf(w.weekFull, from, limit)
					}
				}
				if noBatch {
					why = w.takesNone + why
				}
				if tried {
					why += w.tried
				}
			}
			return fmt.Sprintf(w.empty, weekdays[lang][date.Weekday()], meal, why)
		case CodeKcalBelowFloor:
			return fmt.Sprintf(w.floor, weekdays[lang][date.Weekday()], kcalNum(anyF(is.Params["kcal"]), lang), kcalNum(anyF(is.Params["floor_kcal"]), lang))
		}
	}
	return ""
}
