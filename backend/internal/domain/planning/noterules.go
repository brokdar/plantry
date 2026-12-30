package planning

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/jaltszeimer/plantry/backend/internal/domain"
	"github.com/jaltszeimer/plantry/backend/internal/domain/diet"
	"github.com/jaltszeimer/plantry/backend/internal/domain/foodrule"
	"github.com/jaltszeimer/plantry/backend/internal/domain/gates"
	"github.com/jaltszeimer/plantry/backend/internal/domain/slot"
	"github.com/jaltszeimer/plantry/backend/internal/domain/window"
)

// Version implements foodrule.Reader.
func (e *LLMExtractor) Version() string { return WishVersion }

// ReadNotes implements foodrule.Reader with the reader of a run's wish: the
// notes stand where the wish does, and only its food rules are used, each with a
// meal that exists and with words that are in the notes. In doubt it leaves one
// out: the user can write a rule by hand, a wrong one plans against them.
func (e *LLMExtractor) ReadNotes(ctx context.Context, slots []slot.TimeSlot, today time.Time, notes string) ([]foodrule.Suggestion, error) {
	s := State{Window: window.Window{Start: today, End: today.AddDate(0, 0, window.Length-1)}, SlotNames: map[int64]string{}}
	for _, sl := range slots {
		s.SlotNames[sl.ID] = sl.NameKey
	}
	raw, err := e.read(ctx, s, notes)
	if err != nil {
		return nil, err
	}
	var in struct {
		FoodRules []struct {
			ReadRule
			Slot string `json:"slot"`
		} `json:"food_rules"`
	}
	if json.Unmarshal(raw, &in) != nil { // also no answer at all
		return nil, domain.ErrNotesUnread
	}
	text := noteText{text: notes}
	var out []foodrule.Suggestion
	for _, r := range in.FoodRules {
		found := text.find(r.Words)
		rule, err := text.rule(r.ReadRule, found)
		if errors.Is(err, ErrRuleIllness) {
			out = append(out, foodrule.Suggestion{Illness: true})
		}
		if err != nil {
			continue
		}
		if name := strings.ToLower(strings.TrimSpace(r.Slot)); name != "" {
			i := slices.IndexFunc(slots, func(sl slot.TimeSlot) bool { return s.slotIs(sl.ID, name) })
			if i < 0 {
				continue
			}
			rule.SlotID = slots[i].ID
		}
		out = append(out, foodrule.Suggestion{Rule: rule, Quote: text.quote(found[0], text.sentence(found[0]))})
	}
	return out, nil
}

// ReadRule is a food rule as a model reads it in the household's own text, with
// the words of the text it comes from.
type ReadRule struct {
	Rule     string   `json:"rule"` // never or want
	Food     string   `json:"food"`
	Weekdays []string `json:"weekdays"`
	Words    string   `json:"words"`
}

// Why the household's text gives no rule.
var (
	ErrRuleNotSaid = errors.New("no such words in the text")
	ErrRuleIllness = errors.New("may stand for an allergy or intolerance")
	ErrRuleUnsure  = errors.New("says more than a plain rule")
	ErrRulePassing = errors.New("does not say that it holds every week")
	ErrRuleSense   = errors.New("says never where the rule says want, or the other way")
	ErrRuleDiet    = errors.New("says vegetarian or vegan")
	ErrRuleDays    = errors.New("names other days")
	ErrRuleMeal    = errors.New("names another meal")
)

// rule is the rule in the household's words, found where the text has those of r.
// Words that are in it more than once stand for every sentence that has them.
func (t noteText) rule(r ReadRule, found []span) (foodrule.Rule, error) {
	if len(found) == 0 || (r.Rule != "never" && r.Rule != "want") {
		return foodrule.Rule{}, ErrRuleNotSaid
	}
	own := t.sentencesOf(found)
	name, ok := t.food(r.Food, found[0], own[0])
	switch {
	case slices.ContainsFunc(t.illness(), func(p span) bool {
		return slices.ContainsFunc(own, p.meets) || namesFood(t.text[p.from:p.to], name)
	}):
		return foodrule.Rule{}, ErrRuleIllness
	case !ok:
		return foodrule.Rule{}, ErrRuleNotSaid
	case t.says(own, unsureWords):
		return foodrule.Rule{}, ErrRuleUnsure
	}
	rule := foodrule.Rule{Weekdays: r.Weekdays, Want: r.Rule == "want", Food: name}
	if len(rule.Weekdays) == len(foodrule.Weekdays) && !rule.Want {
		rule.Weekdays = nil // the same rule
	}
	return rule, nil
}

// unsureWords, in a sentence's folded text, say that it is more than a plain
// rule: how often or how long at most, an exception, every other week, a
// condition, or for now only. Read as a rule it could plan against the household
// ("meat only once a week" as meat every week), so nothing of it is offered.
var unsureWords = regexp.MustCompile(`(?s)\b(` + strings.Join([]string{
	`at (most|least)|more than|more often|nicht mehr als|oefter|haeufiger|max ?(\d|einmal|zweimal|once|twice)|maximal|maximum|hoechstens|mindestens|twice`,
	`(two|three|four|five|zwei|drei|vier|fuenf) ?(x|mal|times)|[2-9] ?(x|mal|times)|min|minutes?|minuten?|monat\w*|months?`,
	`(nur|only|just|bloss)\b.*\b(einmal|once|1 ?(x|mal))|(einmal|once|1 ?(x|mal))\b.*\b(nur|only|bloss)|mehr nicht`,
	`selten\w*|wenig(er)?|kaum|rarely|seldom|less|fewer`,
	`ausser|bis auf|ausnahm\w*|except\w*|unless|but not|apart from|other than|nicht nur|not only`,
	`every (other|second|third|two|three|\d)|(other|second) (week|day)|jede\w? (zweite|dritte|\d)\w*|alle (zwei|drei|\d)|(zweite|two|zwei) (woche|weeks|wochen)|abwechselnd|alternat\w*`,
	`wenn|falls|if|when|until|solange|diese\w? (woche|monat)|this week`,
}, "|") + `)\b|\b(max|mind|min)\.`)

var (
	noteWord = regexp.MustCompile(`[\pL\p{Nd}]+`) // the words of diet.Words
	// sentenceEnd ends a sentence or line; the letters before the full stop tell
	// it from "z. B.". shortWord is no end, nor is one goesOn follows, in folded
	// text ("Never meat. Except on Sundays.").
	sentenceEnd = regexp.MustCompile(`[\pL\p{Nd}]{3}\.\s|[!?\n]`)
	shortWord   = regexp.MustCompile(`(?i)(\b(max|mind|bzw|evtl|inkl|ggf|incl)\.|,)\s*$`)
	goesOn      = regexp.MustCompile(`^[^\pL\p{Nd}]*(aber|but|nur|only|ausser|bis auf|except|unless|hoechstens|maximal|max|at most)\b`)
)

// span is a part of the notes, in bytes.
type span struct{ from, to int }

func (a span) meets(b span) bool { return a.from < b.to && b.from < a.to }

// noteText is the household's notes, cleaned as data (food.Notes), or what the
// user wrote in a chat (SaidRule).
type noteText struct{ text string }

// find is where the words are in the notes, each time.
func (t noteText) find(words string) (out []span) {
	q, at := diet.Words(diet.Fold(words)), noteWord.FindAllStringIndex(t.text, -1)
	for i := 0; len(q) > 0 && i+len(q) <= len(at); i++ {
		if slices.EqualFunc(at[i:i+len(q)], q, func(a []int, b string) bool { return diet.Fold(t.text[a[0]:a[1]]) == b }) {
			out = append(out, span{at[i][0], at[i+len(q)-1][1]})
		}
	}
	return out
}

// sentences are the sentences and lines of the notes, each with a word.
func (t noteText) sentences() (out []span) {
	from := 0
	for _, m := range sentenceEnd.FindAllStringIndex(t.text, -1) {
		if said := t.text[from:m[1]]; noteWord.MatchString(said) && !shortWord.MatchString(said) && !goesOn.MatchString(diet.Fold(t.text[m[1]:])) {
			out = append(out, span{from, m[1]})
			from = m[1]
		}
	}
	return append(out, span{from, len(t.text)})
}

// sentence is the sentence the part is in, or all it is in.
func (t noteText) sentence(at span) span {
	out := at
	for _, p := range t.sentences() {
		if p.meets(at) {
			out = span{min(out.from, p.from), max(out.to, p.to)}
		}
	}
	return out
}

// sentencesOf is the sentence of each part.
func (t noteText) sentencesOf(parts []span) []span {
	out := make([]span, len(parts))
	for i, at := range parts {
		out[i] = t.sentence(at)
	}
	return out
}

// says reports whether one of the parts has the words, in folded text.
func (t noteText) says(parts []span, words *regexp.Regexp) bool {
	return slices.ContainsFunc(parts, func(p span) bool { return words.MatchString(diet.Fold(t.text[p.from:p.to])) })
}

// illness are the sentences that speak of an allergy or intolerance, each with
// the next one: it may be what follows from it ("Grandpa has celiac disease. No
// bread."). A heading covers the rest of the notes ("Allergies:").
func (t noteText) illness() (out []span) {
	sentences := t.sentences()
	for i, p := range sentences {
		said := t.text[p.from:p.to]
		if !gates.NamesIllness(said) {
			continue
		}
		p.to = sentences[min(i+1, len(sentences)-1)].to
		if strings.HasSuffix(strings.TrimSpace(said), ":") {
			p.to = len(t.text)
		}
		out = append(out, p)
	}
	return out
}

// food is a rule's food in the household's own words: a class, else as the
// quoted part names it, then the sentence, then the notes. Not ok: none does.
func (t noteText) food(raw string, scopes ...span) (string, bool) {
	name := ""
	for _, p := range append(scopes, span{0, len(t.text)}) {
		words := diet.Words(t.text[p.from:p.to])
		// "tomatoes" is Tomaten before it is Tomatensuppe.
		slices.SortStableFunc(words, func(a, b string) int { return len(a) - len(b) })
		w := wishText{words: words}
		if name = w.food(raw); foodrule.ClassOf(name) != "" || !slices.ContainsFunc(diet.Words(name), func(n string) bool {
			return !slices.ContainsFunc(words, func(u string) bool { return diet.Fold(u) == diet.Fold(n) || (FoodRule{Food: n}).in(u) })
		}) {
			return name, true
		}
	}
	return name, false
}

// maxSentence is how much of a sentence a quote shows.
const maxSentence = 160

// quote is the sentence the part is in, on one line; of a long one what is
// around the part.
func (t noteText) quote(at, sentence span) string {
	line := func(from, to int) []rune { return []rune(strings.ReplaceAll(t.text[from:to], "\n> ", " ")) }
	start := sentence.from + noteWord.FindStringIndex(t.text[sentence.from:])[0]
	before, said, after := line(start, at.from), line(at.from, at.to), line(at.to, sentence.to)
	if len(before)+len(said)+len(after) > maxSentence {
		if len(said) > maxSentence {
			said, after = said[:maxSentence], []rune{' '}
		}
		room := (maxSentence - len(said)) / 2
		if n := len(before) - room; n > 0 {
			before = append([]rune{'…'}, before[n:]...)
		}
		if len(after) > room {
			after = append(after[:room:room], '…')
		}
	}
	return strings.TrimSpace(string(slices.Concat(before, said, after)))
}

// namesFood reports whether the text names the food or an allergen group it
// names too ("nut allergy" and hazelnuts).
func namesFood(text, name string) bool {
	groups := gates.RestrictionAllergens(name)
	return (FoodRule{Food: name}).in(text) || slices.ContainsFunc(gates.RestrictionAllergens(text), func(g string) bool { return slices.Contains(groups, g) })
}
