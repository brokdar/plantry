package planning

import (
	"cmp"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/jaltszeimer/plantry/backend/internal/domain/plate"
)

// The note a saved plan carries (E028) is the chooser's own words plus lines
// computed from the plan as it was saved, in kitchen words: dishes the code
// changed, sides it added (one line), days that are light or heavy by how
// much (only outside their range), cold plates, a dish that had to stay twice
// in a day. The balancing and guard log lines stay in the run log
// (FinishStep), where they are exact but read like a log.

// FinishStep is the run-log step of the lines the code wrote after the
// chooser: portion cap, guards, balancing, and the chooser's own appended notes.
const FinishStep = "plan.finish"

// noteWords are the words of the code-written note lines, per language (the
// pattern of texts and lightWords). English is the reference wording; the
// lines of the same kind in kcal.go, light.go and heuristic_floor.go read
// from it too.
type noteWords struct {
	lightDays, heavyDays, dayPart, cookCap string
	sidesAdded, sidesMore, dishesChanged   string
	instead, coldPlate                     string
	newDish, newDishNoRoom, sameDish       string
	emptyMeal                              string
	keptAllergen, keptNever, keptCookDay   string
	keptDiet, keptMeat, keptWeekCook       string
	keptFoodRule                           string
	keptNoBatch, keptNoMain, keptLate      string
	restBarred, restAllergen, restNever    string
	belowTarget, belowPart, floor, floorP  string
	protein, proteinP                      string
	notLight, notHearty, mealPart          string
	maxP, minP                             string
	stillOpen                              string
	notSaved, notSavedRule, dayRepeat      string // a run that saved nothing
	keptRepeat, keptRepeatPart, capped     string
	noMain, overCookDays, sideRole         string // what a model's plan left open
	modelPlan, modelBroke, modelEmpty      string
	why                                    map[string]string
	sameWhy                                [6]string
	slots                                  map[string]string
}

var noteTexts = map[string]noteWords{
	"en": {
		lightDays: "Light days (less food than planned for): %s.", heavyDays: "Heavy days (more food than planned for): %s.",
		dayPart: "%s about %s kcal", cookCap: " %s cooking days cannot carry more.",
		sidesAdded: "Sides added: %s%s.", sidesMore: "; and %d more meals", dishesChanged: "Dishes changed: %s.",
		instead: "instead of %s: %s (%s)", coldPlate: "%s is a cold plate, nothing to cook: %s (about %s kcal).",
		newDish: "The new dish %s did not fit this week: %s.", newDishNoRoom: "no meal this week had room for it",
		sameDish:     "%s: %s and %s are both %s. No other dish fits: %s.",
		emptyMeal:    "%s stays empty: no cooking time is left that day, and neither a cold plate nor a dish the plan already cooks fits.",
		keptAllergen: "%s: %s holds %s, which your allergies list (%s). The plan does not change a routine or kept meal, so the meal shows it: change it or keep it.",
		keptNever:    "%s: %s is or holds %s, which you never eat. The plan does not change a routine or kept meal, so the meal shows it: change it or keep it.",
		keptCookDay:  "%s: %s is cooked on a day you do not cook on. The plan does not change a routine or kept meal, so the meal shows it: change it or keep it.",
		keptDiet:     "%s: %s does not suit your diet. The plan does not change a routine or kept meal, so the meal shows it: change it or keep it.",
		keptFoodRule: "%s: %s goes against your food rule: %s. The plan does not change a routine or kept meal, so the meal shows it: change it or keep it.",
		keptWeekCook: "Cooking days this week: %d, the limit is %d. The plan does not change a routine or kept meal, so the latest ones show it (%s): change one or keep it.",
		keptMeat:     "Meat days this week: %d, your limit is %d (%s). The plan does not change a routine or kept meal, so the week shows it: change one or keep it.",
		keptNoBatch:  "%s has leftovers of %s, although \"Takes leftovers\" is off for this meal. The plan does not change a routine or kept meal, so the meal shows it: change it or keep it.",
		keptNoMain:   "%s holds %s, a lunch or dinner dish, although \"Takes leftovers\" is off for this meal. The plan does not change a routine or kept meal, so the meal shows it: change it or keep it.",
		keptLate:     "%s: %s no longer keeps by then. The plan does not change a routine or kept meal, so the meal shows it: change it or keep it.",
		restBarred:   "The rest of %s is not planned: %s.", restAllergen: "it holds %s, which your allergies list (%s)", restNever: "it is or holds %s, which you never eat",
		belowTarget: "Below target: ", belowPart: "%s −%s kcal",
		floor: "Below the daily minimum (the plan could not reach it, please add food to these days): ", floorP: "%s %s of %s kcal",
		protein: "Protein below target (no suitable food fit these days): ", proteinP: "%s %s of %s g",
		notLight: "Not light: ", notHearty: "Not hearty: ", mealPart: "%s %s %s kcal", maxP: "%s (max %s)", minP: "%s (min %s)",
		stillOpen: "Still open in this plan: %s.",
		notSaved:  "Nothing was saved: %s.", notSavedRule: "A hard rule is still open, so nothing was saved: %s.",
		dayRepeat:  "%s would be the main at both meals of the day and no other main or cold plate fits",
		keptRepeat: "Dish variety: no other dish fits, so these repeat a dish eaten or cooked shortly before (the plan had as many repeats before): %s.", keptRepeatPart: "%s on %s",
		capped: "%s: portions lowered from %s to %s (%s; at most %s portions of a dish per person).",
		noMain: "%s has no main dish, only %s.", overCookDays: "The plan cooks on %d days, your wish allows %d.", sideRole: "%s is another kind of side than %s.",
		modelPlan: "The model's plan %s; this is the heuristic plan instead.", modelBroke: "broke %s", modelEmpty: "left meals empty",
		why: map[string]string{
			excludeNever:    "it holds something you never eat",
			excludeAllergen: "it holds something you listed under allergies",
			excludeDiet:     "it does not suit your diet",
			excludeMeat:     "it holds meat, and you plan no meat days",
			excludeReplaced: "you asked for something else in its place",
			excludeSlotTime: "it takes longer than any meal this week has time for",
			excludeTrial:    "you already cook it on trial",
		},
		sameWhy: [6]string{"every batch of the week is full", "no main is a no-cook dish", "another dish would mean cooking more than %s a day", "there are no suitable no-cook foods for a cold plate", "once|%d times", "the week may not cook on another day"},
	},
	"de": {
		lightDays: "Leichte Tage (weniger Essen als geplant): %s.", heavyDays: "Tage mit mehr Essen als geplant: %s.",
		dayPart: "%s etwa %s kcal", cookCap: " Mehr geht mit den Kochtagen dieser Woche nicht.",
		sidesAdded: "Beilagen ergänzt: %s%s.", sidesMore: "; und %d weitere Mahlzeiten", dishesChanged: "Gerichte getauscht: %s.",
		instead: "statt %s: %s (%s)", coldPlate: "%s ist ein kalter Teller, nichts zu kochen: %s (etwa %s kcal).",
		newDish: "Das neue Gericht %s passte diese Woche nicht: %s.", newDishNoRoom: "keine Mahlzeit dieser Woche hatte Platz dafür",
		sameDish:     "%s: %s und %s sind beide %s. Kein anderes Gericht passt: %s.",
		emptyMeal:    "%s bleibt leer: An diesem Tag ist keine Kochzeit mehr frei, und weder ein kalter Teller noch ein Gericht, das der Plan schon kocht, passt.",
		keptAllergen: "%s: %s enthält %s, das bei deinen Allergien steht (%s). Der Plan ändert keine Routine- oder behaltene Mahlzeit, darum zeigt die Mahlzeit es an: ändere sie oder behalte sie.",
		keptNever:    "%s: %s ist oder enthält %s, das du nie isst. Der Plan ändert keine Routine- oder behaltene Mahlzeit, darum zeigt die Mahlzeit es an: ändere sie oder behalte sie.",
		keptCookDay:  "%s: %s wird an einem Tag gekocht, an dem du nicht kochst. Der Plan ändert keine Routine- oder behaltene Mahlzeit, darum zeigt die Mahlzeit es an: ändere sie oder behalte sie.",
		keptDiet:     "%s: %s passt nicht zu deiner Ernährung. Der Plan ändert keine Routine- oder behaltene Mahlzeit, darum zeigt die Mahlzeit es an: ändere sie oder behalte sie.",
		keptFoodRule: "%s: %s passt nicht zu deiner Essensregel: %s. Der Plan ändert keine Routine- oder behaltene Mahlzeit, darum zeigt die Mahlzeit es an: ändere sie oder behalte sie.",
		keptWeekCook: "Kochtage diese Woche: %d, vorgesehen sind höchstens %d. Der Plan ändert keine Routine- oder behaltene Mahlzeit, darum zeigen es die spätesten an (%s): ändere eine oder behalte es so.",
		keptMeat:     "Fleischtage diese Woche: %d, vorgesehen sind höchstens %d (%s). Der Plan ändert keine Routine- oder behaltene Mahlzeit, darum zeigt die Woche es an: ändere eine oder behalte es so.",
		keptNoBatch:  "%s: Hier stehen Reste von %s, obwohl „Reste erlaubt“ für diese Mahlzeit aus ist. Der Plan ändert keine Routine- oder behaltene Mahlzeit, darum zeigt die Mahlzeit es an: ändere sie oder behalte sie.",
		keptNoMain:   "%s: %s ist ein Mittag- oder Abendgericht, obwohl „Reste erlaubt“ für diese Mahlzeit aus ist. Der Plan ändert keine Routine- oder behaltene Mahlzeit, darum zeigt die Mahlzeit es an: ändere sie oder behalte sie.",
		keptLate:     "%s: %s ist bis dahin nicht mehr haltbar. Der Plan ändert keine Routine- oder behaltene Mahlzeit, darum zeigt die Mahlzeit es an: ändere sie oder behalte sie.",
		restBarred:   "Der Rest des Gerichts %s ist nicht eingeplant: %s.", restAllergen: "es enthält %s, das bei deinen Allergien steht (%s)", restNever: "es ist oder enthält %s, das du nie isst",
		belowTarget: "Unter dem Ziel: ", belowPart: "%s −%s kcal",
		floor: "Unter dem Tagesminimum (der Plan konnte es nicht erreichen, bitte ergänze Essen an diesen Tagen): ", floorP: "%s %s von %s kcal",
		protein: "Eiweiß unter dem Ziel (kein passendes Lebensmittel passte an diesen Tagen): ", proteinP: "%s %s von %s g",
		notLight: "Nicht leicht: ", notHearty: "Nicht deftig: ", mealPart: "%s %s %s kcal", maxP: "%s (höchstens %s)", minP: "%s (mindestens %s)",
		stillOpen: "In diesem Plan noch offen: %s.",
		notSaved:  "Es wurde nichts gespeichert: %s.", notSavedRule: "Eine feste Regel ist noch verletzt, darum wurde nichts gespeichert: %s.",
		dayRepeat:  "%s wäre bei beiden Mahlzeiten des Tages das Hauptgericht, und weder ein anderes Hauptgericht noch ein kalter Teller passt",
		keptRepeat: "Abwechslung der Gerichte: Kein anderes Gericht passt, darum gibt es diese kurz nach dem letzten Mal wieder (der Plan hatte vorher genauso viele Wiederholungen): %s.", keptRepeatPart: "%s am %s",
		capped: "%s: Portionen von %s auf %s gesenkt (%s; höchstens %s Portionen eines Gerichts pro Person).",
		noMain: "%s hat kein Hauptgericht, nur %s.", overCookDays: "Der Plan kocht an %d Tagen, dein Wunsch erlaubt %d.", sideRole: "%s ist eine andere Art Beilage als %s.",
		modelPlan: "Der Plan des Modells %s; das hier ist stattdessen der berechnete Plan.", modelBroke: "hielt nicht alles ein: %s", modelEmpty: "ließ Mahlzeiten leer",
		why: map[string]string{
			excludeNever:    "es enthält etwas, das du nie isst",
			excludeAllergen: "es enthält etwas, das du bei den Allergien angegeben hast",
			excludeDiet:     "es passt nicht zu deiner Ernährung",
			excludeMeat:     "es enthält Fleisch, und du planst keine Fleischtage",
			excludeReplaced: "du hast darum gebeten, es zu ersetzen",
			excludeSlotTime: "es dauert länger, als jede Mahlzeit dieser Woche Zeit hat",
			excludeTrial:    "du kochst es schon zur Probe",
		},
		sameWhy: [6]string{"jeder Vorrat der Woche ist voll", "jedes Hauptgericht muss gekocht werden", "ein anderes Gericht hieße mehr als %s am Tag zu kochen", "es gibt keine passenden Lebensmittel für einen kalten Teller", "einmal|%d-mal", "die Woche darf an keinem weiteren Tag kochen"},
		slots:   map[string]string{"breakfast": "Frühstück", "lunch": "Mittagessen", "dinner": "Abendessen", "snack": "Snack"},
	},
}

// NotSaved is what a run's note says stopped it from saving (noteWords.notSaved,
// notSavedRule) and the language of the note, "" when it says no such thing.
func NotSaved(notes string) (why, lang string) {
	for lang, w := range noteTexts {
		for _, text := range []string{w.notSavedRule, w.notSaved} {
			before, after, _ := strings.Cut(text, "%s")
			if _, rest, ok := strings.Cut(notes, before); ok {
				return strings.TrimSuffix(strings.TrimSpace(rest), after), lang
			}
		}
	}
	return "", ""
}

// KeptRepeat is a dish a saved replan still repeats too soon.
type KeptRepeat struct {
	Name string
	Date time.Time
}

// keptRepeatParts finds the dishes of a varietyKeptNote per language.
var keptRepeatParts = map[string]*regexp.Regexp{
	"en": regexp.MustCompile(`"([^"]+)" on (\d+ \w+ \d{4})`),
	"de": regexp.MustCompile(`„([^“]+)“ am (\d+\.\d+\.\d{4})`),
}

// KeptRepeats reads the dishes of a varietyKeptNote in a run's notes.
func KeptRepeats(notes string) (out []KeptRepeat) {
	for lang, w := range noteTexts {
		before, _, _ := strings.Cut(w.keptRepeat, "%s")
		_, rest, ok := strings.Cut(notes, before)
		if !ok {
			continue
		}
		rest, _, _ = strings.Cut(rest, "\n")
		for _, m := range keptRepeatParts[lang].FindAllStringSubmatch(rest, -1) {
			if d, err := time.Parse(wishRuleWords[lang].date, m[2]); err == nil {
				out = append(out, KeptRepeat{m[1], d})
			}
		}
	}
	return out
}

// noteLang is the language of the notes: German for the locale "de", else
// English (as planner.lang).
func noteLang(locale string) string {
	if locale == "de" {
		return "de"
	}
	return "en"
}

// kcalNum is a whole kcal or gram figure in the notes' number format
// (German groups thousands with a dot).
func kcalNum(v float64, lang string) string {
	n := fmt.Sprintf("%.0f", v)
	if lang != "de" {
		return n
	}
	neg := strings.HasPrefix(n, "-")
	n = strings.TrimPrefix(n, "-")
	for i := len(n) - 3; i > 0; i -= 3 {
		n = n[:i] + "." + n[i:]
	}
	if neg {
		n = "-" + n
	}
	return n
}

// numL is num in the notes' number format (a German decimal comma).
func numL(v float64, lang string) string {
	if lang == "de" {
		return strings.Replace(num(v), ".", ",", 1)
	}
	return num(v)
}

// noteDay is a short weekday name in the notes' language ("Mon", "Mo").
func noteDay(d time.Time, lang string) string { return lightWords[lang].weekdays[d.Weekday()] }

// slotWord is a slot's name in the notes' language; an unknown one stays as
// stored.
func slotWord(s State, id int64, lang string) string {
	n := slotName(s, id)
	if w, ok := noteTexts[lang].slots[n]; ok {
		return w
	}
	return n
}

// maxSideGroups bounds the plates the sides line names.
const maxSideGroups = 3

// savedPlanNotes are the code-written note lines of the plan final, which the
// chooser proposed as orig. Only lines that are true of final.
func savedPlanNotes(in ChooseInput, orig, final Proposal) []string {
	merged := Merge(in.State, in.Target, final)
	ev := Evaluate(merged, in.Target)
	x := newIndex(merged, in.Target)
	var out []string
	add := func(lines ...string) {
		for _, l := range lines {
			if l != "" {
				out = append(out, l)
			}
		}
	}
	lang := noteLang(in.Locale)
	add(lightNote(slices.DeleteFunc(slices.Clone(merged.Light), func(l LightIntent) bool { return slices.Contains(in.wishLight, l) }), in.Locale))
	add(dishChangeLines(merged, orig, final, lang)...)
	add(sidesLine(merged, orig, final, lang))
	add(dayGapLines(in, ev, final, lang)...)
	add(sameDishLines(x, merged, lang)...)
	h := newPlanner(in)
	own := noBatchEmpty(merged, in.Target)
	add(emptyMealLines(merged, in.Target, lang, own...)...)
	add(h.noBatchLines(merged, in.Target, own, lang)...)
	rest := Target{Cells: slices.DeleteFunc(slices.Clone(in.Target.Cells), func(c plate.CellKey) bool { return slices.ContainsFunc(own, c.Equal) })}
	add(cookDayLines(merged, rest, lang, h.barredCells()...)...)
	add(weekCookLine(merged, in.Target, lang, len(h.s.closed) > 0, slices.Concat(own, h.tooShort())...))
	add(barredBatchLines(in, lang)...)
	add(sameDishRunLines(merged, in.Target, lang)...)
	add(newDishLines(in, merged, lang)...)
	add(floorNote(merged, in.Target, in.Locale))
	if !in.wishRead { // else it is one of the lines about the wish
		add(mealNote(merged, in.Target, in.Locale))
	}
	add(proteinNote(merged, in.Target, in.Locale))
	return out
}

// newDishWhy says in kitchen words why a recipe the chooser never saw is out
// (excludedFood reasons).
// They live in noteTexts.why.

// newDishLines name the week's new dishes (untried explore recipes, placed
// ready finds among them) the plan merged leaves out while it holds fewer
// than New dishes (FIND-3), newest first, each with why it did not fit.
func newDishLines(in ChooseInput, merged State, lang string) []string {
	if in.ExploreQuota <= 0 {
		return nil
	}
	onPlan := map[int64]bool{}
	for _, p := range merged.Plates {
		if merged.Window.Contains(p.Date) {
			for _, c := range p.Components {
				onPlan[c.FoodID] = true
			}
		}
	}
	placed := 0
	var left []FoodFacts
	for _, f := range in.State.Foods {
		switch {
		case !f.Composed() || f.Archived || !f.Explore():
		case onPlan[f.ID]:
			placed++
		default:
			left = append(left, f)
		}
	}
	if placed >= in.ExploreQuota || len(left) == 0 {
		return nil
	}
	slices.SortFunc(left, func(a, b FoodFacts) int { return cmp.Compare(b.ID, a.ID) })
	_, excluded := candidateSplit(in)
	var out []string
	for _, f := range left[:min(len(left), in.ExploreQuota-placed)] {
		w := noteTexts[lang]
		why := w.newDishNoRoom
		if i := slices.IndexFunc(excluded, func(e excludedFood) bool { return e.ID == f.ID }); i >= 0 && w.why[excluded[i].Reason] != "" {
			why = w.why[excluded[i].Reason]
		}
		out = append(out, fmt.Sprintf(w.newDish, f.Name, why))
	}
	return out
}

// cellShort names a cell the way a cook says it ("Thu dinner").
func cellShort(s State, d time.Time, slot int64) string { return cellIn(s, d, slot, "en") }

// cellIn is cellShort in the notes' language ("Do Abendessen").
func cellIn(s State, d time.Time, slot int64, lang string) string {
	return noteDay(d, lang) + " " + slotWord(s, slot, lang)
}

// mainID is the id of the composed main a proposed plate holds (0: none).
func mainID(s State, p ProposedPlate) int64 {
	for _, c := range p.Components {
		if s.countsAsMain(c.FoodID) {
			return c.FoodID
		}
	}
	return 0
}

// dishChangeLines say which dishes the code swapped in place of the chooser's
// ("Instead of Beef ragù: Egg fried rice (Sat dinner)") and which meals it
// made a cold plate.
func dishChangeLines(s State, orig, final Proposal, lang string) []string {
	w := noteTexts[lang]
	type change struct{ from, to int64 }
	cells := map[change][]string{}
	var order []change
	var cold []string
	coldLine := func(fp ProposedPlate) string {
		var parts []string
		kcal := 0.0
		for _, c := range fp.Components {
			f := s.Foods[c.FoodID]
			parts = append(parts, fmt.Sprintf("%s %s g", lowerName(f.Name, lang), numL(c.Grams, lang)))
			kcal += f.Macros.Kcal * c.Grams / 100
		}
		return fmt.Sprintf(w.coldPlate, cellIn(s, fp.Date, fp.SlotID, lang), strings.Join(parts, ", "), kcalNum(math.Round(kcal/10)*10, lang))
	}
	for i, fp := range final.Plates {
		if fp.PlateID != 0 {
			continue
		}
		if i >= len(orig.Plates) {
			// A meal the chooser left empty that a fallback filled with a cold plate (KR7).
			if fp.Reason == reasonColdFill {
				cold = append(cold, coldLine(fp))
			}
			continue
		}
		if !orig.Plates[i].Date.Equal(fp.Date) || orig.Plates[i].SlotID != fp.SlotID {
			continue
		}
		from, to := mainID(s, orig.Plates[i]), mainID(s, fp)
		if from == to || from == 0 {
			continue
		}
		if to == 0 {
			cold = append(cold, coldLine(fp))
			continue
		}
		k := change{from, to}
		if _, ok := cells[k]; !ok {
			order = append(order, k)
		}
		cells[k] = append(cells[k], cellIn(s, fp.Date, fp.SlotID, lang))
	}
	var out []string
	var parts []string
	for _, k := range order {
		parts = append(parts, fmt.Sprintf(w.instead, plainName(s, k.from), plainName(s, k.to), strings.Join(cells[k], ", ")))
	}
	if len(parts) > 0 {
		out = append(out, fmt.Sprintf(w.dishesChanged, strings.Join(parts, "; ")))
	}
	return append(out, cold...)
}

// sidesLine is one line of what was added to plates as sides, by plate.
func sidesLine(s State, orig, final Proposal, lang string) string {
	w := noteTexts[lang]
	var groups []string
	for i, fp := range final.Plates {
		if i >= len(orig.Plates) || fp.PlateID != 0 || !orig.Plates[i].Date.Equal(fp.Date) || orig.Plates[i].SlotID != fp.SlotID || mainID(s, fp) == 0 {
			continue
		}
		var names []string
		for _, c := range fp.Components {
			if c.FoodID == mainID(s, fp) || slices.ContainsFunc(orig.Plates[i].Components, func(o ProposedComponent) bool { return o.FoodID == c.FoodID }) {
				continue
			}
			names = append(names, lowerName(plainName(s, c.FoodID), lang))
		}
		if len(names) > 0 {
			groups = append(groups, cellIn(s, fp.Date, fp.SlotID, lang)+" "+strings.Join(names, ", "))
		}
	}
	if len(groups) == 0 {
		return ""
	}
	more := ""
	if len(groups) > maxSideGroups {
		more = fmt.Sprintf(w.sidesMore, len(groups)-maxSideGroups)
		groups = groups[:maxSideGroups]
	}
	return fmt.Sprintf(w.sidesAdded, strings.Join(groups, "; "), more)
}

// dayGapLines name the days of the run that are light or heavy, and by how
// much (about, to ten kcal), when they sit outside their range.
func dayGapLines(in ChooseInput, ev Evaluation, final Proposal, lang string) []string {
	w := noteTexts[lang]
	inTarget := map[string]bool{}
	for _, c := range in.Target.Cells {
		inTarget[c.Date.Format(time.DateOnly)] = true
	}
	var light, heavy []string
	for _, d := range ev.Days {
		if !inTarget[d.Date] || !d.Complete || d.TargetKcal == nil || *d.TargetKcal <= 0 {
			continue
		}
		part := func() string {
			return fmt.Sprintf(w.dayPart, weekdays[lang][dateOf(d.Date).Weekday()], kcalNum(math.Round(math.Abs(d.Kcal-*d.TargetKcal)/10)*10, lang))
		}
		switch {
		case d.Kcal < d.BandLow-0.5:
			light = append(light, part())
		case d.Kcal > d.BandHigh+0.5:
			heavy = append(heavy, part())
		}
	}
	var out []string
	if len(light) > 0 {
		line := fmt.Sprintf(w.lightDays, strings.Join(light, ", "))
		if limitBinds(ev, final) {
			n := cookDays(ev)
			word := fmt.Sprint(n)
			if n < len(countWords) {
				word = countWords[n]
			}
			if lang == "en" {
				line += fmt.Sprintf(w.cookCap, strings.ToUpper(word[:1])+word[1:])
			} else {
				line += w.cookCap
			}
		}
		out = append(out, line)
	}
	if len(heavy) > 0 {
		out = append(out, fmt.Sprintf(w.heavyDays, strings.Join(heavy, ", ")))
	}
	return out
}

// sameDishLines name the days of a short run whose lunch and dinner still hold
// the same dish, with the reason in kitchen words.
func sameDishLines(x *index, merged State, lang string) []string {
	if distinctDays(x.t) >= minDGEDays {
		return nil
	}
	var out []string
	for _, d := range x.days {
		var cells []Plate
		for _, p := range merged.Plates {
			if dayOf(p.Date) == dayOf(d) && x.mealOf(p.SlotID) == mealFull && !x.routine(p.Cell()) && x.mainIndex(p) >= 0 {
				cells = append(cells, p)
			}
		}
		slices.SortStableFunc(cells, func(a, b Plate) int { return cmp.Compare(merged.SlotOrder[a.SlotID], merged.SlotOrder[b.SlotID]) })
		for i, a := range cells {
			for _, b := range cells[i+1:] {
				ma, mb := a.Components[x.mainIndex(a)].FoodID, b.Components[x.mainIndex(b)].FoodID
				if ma == mb {
					out = append(out, fmt.Sprintf(noteTexts[lang].sameDish, weekdays[lang][d.Weekday()], slotWord(merged, a.SlotID, lang), slotWord(merged, b.SlotID, lang), plainName(merged, ma), x.kitchenSameDishReason(d, lang)))
				}
			}
		}
	}
	return out
}

// emptyMealLines name the meals a short run leaves empty because their day's
// cooking times are used and no fallback fits (fillEmptyMeals): the cell is
// never left without a word. A meal no recipe suits has the chooser's own line,
// and a meal of other its own reason.
func emptyMealLines(merged State, t Target, lang string, other ...plate.CellKey) []string {
	if distinctDays(t) >= minDGEDays {
		return nil
	}
	var out []string
	for _, c := range emptyMeals(merged, t) {
		// A day that may not cook has its own line (cookDayLines, weekCookLine).
		if capUsed(merged, t, c.Date) && merged.Profile.CookDays.Cooks(c.Date.Weekday()) && !newIndex(merged, t).weekFull(c.Date) && !slices.ContainsFunc(other, c.Equal) {
			out = append(out, fmt.Sprintf(noteTexts[lang].emptyMeal, cellIn(merged, c.Date, c.SlotID, lang)))
		}
	}
	return out
}

// kitchenSameDishReason says in kitchen words why a day keeps one dish twice.
func (x *index) kitchenSameDishReason(d time.Time, lang string) string {
	r := noteTexts[lang].sameWhy
	why := []string{r[0], r[1]}
	if x.weekFull(d) {
		why = append(why, r[5])
	} else if n := x.s.Settings.MaxCookOccasionsPerDay; n > 0 {
		once, times, _ := strings.Cut(r[4], "|")
		why = append(why, fmt.Sprintf(r[2], map[bool]string{true: once, false: fmt.Sprintf(times, n)}[n == 1]))
	}
	if _, ok := x.s.composeColdPlate(nil, 1, 0); !ok {
		why = append(why, r[3])
	}
	return strings.Join(why, ", ")
}

// lowerName lowercases a food name inside a sentence in English; German
// nouns keep their capital.
func lowerName(name, lang string) string {
	if lang == "de" {
		return name
	}
	return strings.ToLower(name)
}

// plainName is a food's name for the user: as stored, not marked as data.
func plainName(s State, id int64) string {
	if f, ok := s.Foods[id]; ok {
		return f.Name
	}
	return fmt.Sprintf("food %d", id)
}
