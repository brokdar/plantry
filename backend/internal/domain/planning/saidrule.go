package planning

import (
	"regexp"
	"slices"
	"strings"

	"github.com/jaltszeimer/plantry/backend/internal/domain/foodrule"
)

// SaidRule is the rule a model read in what the user wrote in a chat (messages,
// the newest first), checked like one of the notes (ReadNotes): the words must be
// in one message, of several the newest counts. What the user said of an allergy
// counts from every message. Nor is it a rule when its sentence does not say that
// it holds for good.
func SaidRule(messages []string, r ReadRule) (foodrule.Rule, error) {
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
	if own := text.sentencesOf(found); err == nil && (!text.says(own, lastingWords) || text.says(own, passingWords)) {
		err = ErrRulePassing
	}
	return rule, err
}

// lastingWords, in a sentence's folded text, say that a wish holds for good
// ("freitags nie Fisch"), not for the plan at hand ("kein Fisch am Freitag").
var lastingWords = regexp.MustCompile(`\b(` + strings.Join([]string{
	`nie|niemals|never|immer|always|stets|generell|generally|grundsaetzlich|prinzipiell|dauerhaft`,
	`(jede\w?|every|each) (tag|woche|wochenende|morgen|mittag|abend|mahlzeit|\w+tag|mittwoch|day|week|weekend|morning|evening|night|meal|breakfast|lunch|dinner|\w+day)`,
	`(mon|diens|donners|frei|sams|sonn)tags|mittwochs|sonnabends|wochentags|(mon|tues|wednes|thurs|fri|satur|sun|week)days|weekends`,
	`einmal (die|in der) woche|pro woche|once a week|per week|taeglich`,
	`ab (jetzt|sofort)|kuenftig|in zukunft|from now on|in (the )?future|merk\w* (dir|euch)|remember|als regel|as a rule`,
}, "|") + `)\b`)

// passingWords say that the sentence is about these days or what was, whatever
// else it says ("nächste Woche jeden Tag Suppe", "das hatten wir noch nie").
var passingWords = regexp.MustCompile(`\b(` + strings.Join([]string{
	`heute|today|tonight|tomorrow|diesmal|this time|vorerst|for now|dies\w* (\w+tag|mittwoch|wochenende)|this (\w+day|weekend)`,
	`(naechste\w?|kommende\w?|next|coming) (woche|wochenende|week|weekend|\w+tag|mittwoch|\w+day)`,
	`noch nie|noch immer|immer noch|never (had|tried)|nicht (immer|jede\w?)|not (always|every)|warum|wieso|weshalb|why`,
}, "|") + `)\b`)
