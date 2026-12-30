package planning

import (
	"regexp"
	"slices"
	"strings"

	"github.com/jaltszeimer/plantry/backend/internal/domain/diet"
	"github.com/jaltszeimer/plantry/backend/internal/domain/foodrule"
	"github.com/jaltszeimer/plantry/backend/internal/domain/slot"
)

// SaidRule is the rule a model read in what the user wrote in a chat (messages,
// the newest first), checked like one of the notes (ReadNotes): the words must be
// in one message, of several the newest counts. What the user said of an allergy
// counts from every message. It must also be the rule these words state, and one
// that holds for good (states).
func SaidRule(messages []string, r ReadRule, slotID int64, slots []slot.TimeSlot) (foodrule.Rule, error) {
	messages = slices.Clone(messages)
	for i, m := range messages {
		messages[i] = startsNow.ReplaceAllString(m, "$1")
	}
	r.Words = startsNow.ReplaceAllString(r.Words, "$1")
	oldestFirst := slices.Clone(messages)
	slices.Reverse(oldestFirst)
	text := noteText{text: strings.Join(oldestFirst, "\n")}
	var found []span
	end := len(text.text)
	for _, m := range messages {
		from := end - len(m)
		for _, at := range (noteText{text: m}).find(r.Words) {
			found = append(found, span{from + at.from, from + at.to})
		}
		if len(found) > 0 {
			break
		}
		end = from - 1
	}
	rule, err := text.rule(r, found)
	if err != nil {
		return rule, err
	}
	rule.SlotID = slotID
	return rule, text.states(found, rule, r.Food, slots)
}

// states checks a rule against the user's words, food being the model's word for
// its food. In doubt they do not state it: a rule not offered costs little, a
// wrong one plans against the household.
func (t noteText) states(found []span, r foodrule.Rule, food string, slots []slot.TimeSlot) error {
	at, own := found[0], t.sentencesOf(found)
	said := t.text[at.from:at.to]
	words, clause := diet.Fold(said), diet.Fold(t.clause(at, own[0]))
	sentence, asked := "", false
	for _, p := range own {
		s := t.text[p.from:p.to]
		sentence += diet.Fold(s) + "\n"
		asked = asked || strings.HasSuffix(strings.TrimSpace(s), "?")
	}
	if asked || !lastingWords.MatchString(clause) || passingWords.MatchString(sentence) {
		return ErrRulePassing
	}

	dietOnly := isWholeMeal(r.Food)
	if classWords["vegetarian"].MatchString(words) || classWords["vegan"].MatchString(words) {
		if !r.Want || !dietOnly || !classWords[r.Food].MatchString(words) {
			return ErrRuleDiet
		}
	}
	names := func(part string) bool {
		_, ok := (noteText{text: part}).food(food)
		return ok && (classWords[r.Food] == nil || classWords[r.Food].MatchString(part))
	}
	if !names(words) {
		return ErrRuleNotSaid
	}

	if r.Want && (negation.MatchString(clause) || refusedAfter.MatchString(diet.Fold(t.text[at.to:own[0].to]))) ||
		!r.Want && (!negation.MatchString(words) || slices.ContainsFunc(clauseEnd.Split(words, -1), func(c string) bool {
			return names(c) && lastingWords.MatchString(c) && !negation.MatchString(c)
		})) {
		return ErrRuleSense
	}

	days, ruled := daysNamed(words), r.Weekdays
	// beside is the rest of the sentences, up to a day that is not the rule's: a
	// meal there goes with that day ("..., and pizza every Saturday night").
	beside := ""
	for _, f := range found {
		own := t.sentencesOf([]span{f})[0]
		before, after := diet.Fold(t.text[own.from:f.from]), diet.Fold(t.text[f.to:own.to])
		if otherDay(before, days) < 0 {
			beside += before + "\n"
		}
		if i := otherDay(after, days); i >= 0 {
			after = after[:i]
		}
		beside += after + "\n"
	}
	if len(days) == 0 && len(daysNamed(sentence)) > 0 {
		return ErrRuleDays
	}
	if !r.Want || dietOnly { // for these all days and none are the same rule
		if len(ruled) == len(foodrule.Weekdays) {
			ruled = nil
		}
		if len(days) == len(foodrule.Weekdays) {
			days = nil
		}
	}
	switch {
	case len(days) == 0 && dietOnly && weekly.MatchString(clause):
		return ErrRuleUnsure // without a day it is every meal
	case len(days) == 0 && r.Want && !dietOnly && alwaysWords.MatchString(clause):
		days = foodrule.Weekdays // without a day a want is met once a week
	}
	if len(days) != len(ruled) || slices.ContainsFunc(days, func(d string) bool { return !slices.Contains(ruled, d) }) {
		return ErrRuleDays
	}

	_, named := mealsNamed(words+"\n"+beside, slots)
	if meals, _ := mealsNamed(words, slots); (named || r.SlotID != 0) && !slices.Contains(meals, r.SlotID) {
		return ErrRuleMeal
	}
	return nil
}

// clause is the part of the sentence, between commas and the like, around at.
func (t noteText) clause(at, sentence span) string {
	from, to := sentence.from, sentence.to
	if before := clauseEnd.FindAllStringIndex(t.text[from:at.from], -1); len(before) > 0 {
		from += before[len(before)-1][1]
	}
	if after := clauseEnd.FindStringIndex(t.text[at.to:to]); after != nil {
		to = at.to + after[0]
	}
	return t.text[from:to]
}

var clauseEnd = regexp.MustCompile(`(?i)[,;:]|\b(und|and|aber|but|sondern)\b`)

func isWholeMeal(food string) bool { return food == "vegetarian" || food == "vegan" }

// daysNamed are the weekdays a folded text names, in their order.
func daysNamed(text string) (out []string) {
	for i, day := range foodrule.Weekdays {
		if dayWords[i].MatchString(text) || everyDay.MatchString(text) || i < 5 && workDays.MatchString(text) || i >= 5 && weekendDays.MatchString(text) {
			out = append(out, day)
		}
	}
	return out
}

// otherDay is where a folded text first names a day that is not one of days, or -1.
func otherDay(text string, days []string) int {
	for _, at := range anyDay.FindAllStringIndex(text, -1) {
		if slices.ContainsFunc(daysNamed(text[at[0]:at[1]]), func(d string) bool { return !slices.Contains(days, d) }) {
			return at[0]
		}
	}
	return -1
}

// mealsNamed are the meals a folded text names; named also when the household has
// no such meal.
func mealsNamed(text string, slots []slot.TimeSlot) (ids []int64, named bool) {
	for name, words := range mealWords {
		if !words.MatchString(text) {
			continue
		}
		named = true
		for _, s := range slots {
			if s.NameKey == "slot."+name {
				ids = append(ids, s.ID)
			}
		}
	}
	for _, s := range slots {
		name := diet.Fold(strings.TrimPrefix(s.NameKey, "slot."))
		if mealWords[name] == nil && regexp.MustCompile(`\b`+regexp.QuoteMeta(name)+`s?\b`).MatchString(text) {
			ids, named = append(ids, s.ID), true
		}
	}
	return ids, named
}

// The words of days, meals, food classes, yes and no, for folded text.
var (
	dayWords = func() (out []*regexp.Regexp) {
		for _, d := range []string{"montag|monday", "dienstag|tuesday", "mittwoch|wednesday", "donnerstag|thursday", "freitag|friday", "samstag|sonnabend|saturday", "sonntag|sunday"} {
			out = append(out, regexp.MustCompile(`\b(`+d+`)(s|en|e)?(morgen|vormittag|mittag|nachmittag|abend|nacht|fruehstueck)?(s|essen)?\b`))
		}
		return out
	}()
	anyDay      = regexp.MustCompile(`\b(mon|diens|donners|frei|sams|sonn)tag|\b(mittwoch|sonnabend|wochenende|weekend)|\b(mon|tues|wednes|thurs|fri|satur|sun)day`)
	workDays    = regexp.MustCompile(`\b((wochen|werk)tag(s|e|en)?|weekdays?|unter der woche|during the week)\b`)
	weekendDays = regexp.MustCompile(`\b(wochenenden?|weekends?)\b`)
	everyDay    = regexp.MustCompile(`\b(jede[nrsm]? (tag|morgen|mittag|abend)|(every|each) ?(day|morning|evening|night)|taeglich|daily)\b`)

	mealWords = map[string]*regexp.Regexp{
		"breakfast": regexp.MustCompile(`\b(breakfasts?|(\w+tags?|mittwochs?)?fruehstuecks?)\b`),
		"lunch":     regexp.MustCompile(`\b(lunch(es)?|(\w+tags?|mittwochs?)?mittag(s|essen)?)\b`),
		"dinner":    regexp.MustCompile(`\b(dinners?|suppers?|evenings?|nights?|(\w+tags?|mittwochs?)?abend(s|essen|brot)?)\b`),
	}

	// classWords name a class itself, not a food of it: tuna is one fish.
	classWords = map[string]*regexp.Regexp{
		foodrule.Meat: regexp.MustCompile(`\b(fleisch(los\w*|frei\w*|gericht\w*)?|meat(less)?)\b`),
		foodrule.Fish: regexp.MustCompile(`\b(fisch(e|gericht\w*)?|fish(es)?)\b`),
		"vegetarian":  regexp.MustCompile(`\bvegetari\w*`),
		"vegan":       regexp.MustCompile(`\bvegan\w*`),
	}

	negation     = regexp.MustCompile(`\b(nie|niemals|kein\w*|nicht|nichts|ohne|never|no|not|none|without|fleisch(los|frei)\w*|meatless|meat.free)\b|n['’]t\b`)
	refusedAfter = regexp.MustCompile(`^\W*((bitte|aber|lieber|please|but|rather) )*(nicht|nein|not|no)( danke| thanks)?\W*$`)
	weekly       = regexp.MustCompile(`\b(einmal|once|(jede|pro|die|der|every|each|per|a) (woche|week))\b`)
	alwaysWords  = regexp.MustCompile(`\b(immer|always|stets)\b`)
)

// startsNow says at the end of a wish that it holds from this week on.
var startsNow = regexp.MustCompile(`(?i)(?:,| und| and)\s*(?:bitte |und |and |please )?(?:auch (?:(?:schon|gleich) )?(?:ab )?dieser? woche|also this week|starting this week)\s*([.,;!?)\n]|$)`)

// lastingWords, in a clause's folded text, say that a wish holds for good
// ("freitags nie Fisch"), not for the plan at hand ("kein Fisch am Freitag").
var lastingWords = regexp.MustCompile(`\b(` + strings.Join([]string{
	`nie|niemals|never|immer|always|stets|generell|generally|grundsaetzlich|prinzipiell|dauerhaft`,
	`(jede\w?|every|each) (tag|woche|wochenende|morgen|mittag|abend|mahlzeit|\w+tag|mittwoch|day|week|weekend|morning|evening|night|meal|breakfast|lunch|dinner|\w+day)`,
	`(mon|diens|donners|frei|sams|sonn)tags|mittwochs|sonnabends|wochentags|werktags|(mon|tues|wednes|thurs|fri|satur|sun|week)days|weekends`,
	`einmal (die|in der) woche|pro woche|once a week|per week|taeglich`,
	`ab (jetzt|sofort)|kuenftig|in zukunft|from now on|in (the )?future|als regel|as a rule`,
}, "|") + `)\b|\b(do|does)(n['’]t| not) ever\b`)

// passingWords say that the sentence is about these days, what was, how often, a
// rule that ends or what somebody else says ("nächste Woche jeden Tag Suppe").
var passingWords = regexp.MustCompile(`\b(` + strings.Join([]string{
	`heute|today|tonight|tomorrow|diesmal|this time|vorerst|for now|dies\w* (\w+tag|mittwoch|wochenende)|this (\w+day|weekend)`,
	`(naechste\w?|kommende\w?|next|coming) (woche|wochenende|week|weekend|\w+tag|mittwoch|\w+day|(\w+ )?(wochen|tagen?|weeks|days))`,
	`(fuer|for) (\w+ )?(wochen|tage|weeks|days)|bis|till?|until`,
	`noch nie|noch immer|immer noch|never (had|tried)|nicht (immer|jede\w?)|not (always|every)|warum|wieso|weshalb|why`,
	`mehr als|more than|gilt (\w+ )?nicht|nicht mehr|no longer`,
	`sagt\w?|meint\w?|says?|said|told|tells?|laut|according to`,
}, "|") + `)\b`)
