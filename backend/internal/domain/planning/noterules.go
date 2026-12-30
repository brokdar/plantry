package planning

import (
	"context"
	"encoding/json"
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
// meal that exists and with words that are in the notes.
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
			Rule     string   `json:"rule"`
			Food     string   `json:"food"`
			Slot     string   `json:"slot"`
			Weekdays []string `json:"weekdays"`
			Words    string   `json:"words"`
		} `json:"food_rules"`
	}
	if json.Unmarshal(raw, &in) != nil { // also no answer at all
		return nil, domain.ErrNotesUnread
	}
	text := noteText{notes, wishText{words: diet.Words(notes)}}
	ill := text.illness()
	var out []foodrule.Suggestion
	for _, r := range in.FoodRules {
		at, ok := text.find(r.Words)
		if !ok || (r.Rule != "never" && r.Rule != "want") || limitWords.MatchString(diet.Fold(text.around(at))) {
			continue
		}
		rule := foodrule.Rule{Weekdays: r.Weekdays, Want: r.Rule == "want", Food: text.food(r.Food)}
		if len(rule.Weekdays) == len(foodrule.Weekdays) && !rule.Want {
			rule.Weekdays = nil // the same rule
		}
		if name := strings.ToLower(strings.TrimSpace(r.Slot)); name != "" {
			i := slices.IndexFunc(slots, func(sl slot.TimeSlot) bool { return s.slotIs(sl.ID, name) })
			if i < 0 {
				continue
			}
			rule.SlotID = slots[i].ID
		}
		out = append(out, foodrule.Suggestion{Rule: rule, Quote: text.quote(at), Illness: !rule.Want && len(rule.Weekdays) == 0 &&
			slices.ContainsFunc(ill, func(p span) bool { return p.meets(at) || namesFood(notes[p.from:p.to], rule.Food) })})
	}
	return out, nil
}

// limitWords, in folded text, count or time something: "fish at most twice a
// week" is no rule about what is eaten.
var limitWords = regexp.MustCompile(`\b(at (most|least)|no more than|nicht mehr als|max ?\d|maximal|maximum|hoechstens|mindestens|twice|` +
	`(two|three|four|zwei|drei|vier) ?(x|mal|times)|[2-9] ?(x|mal|times)|min|minutes?|minuten?|monat\w*|months?|(other|zweite) (week|woche)|(two|zwei) (weeks|wochen))\b`)

var (
	noteWord = regexp.MustCompile(`[\pL\p{Nd}]+`) // the words of diet.Words
	// clauseEnd ends what one statement of the notes is about, sentenceEnd a
	// sentence or line; the letters before the full stop tell it from "z. B.".
	clauseEnd   = regexp.MustCompile(`(?i)[,.;:!?\n]|\b(?:and|but|und|aber|sondern)\b`)
	sentenceEnd = regexp.MustCompile(`[\pL\p{Nd}]{3}\.\s|[!?\n]`)
)

// span is a part of the notes, in bytes.
type span struct{ from, to int }

func (a span) meets(b span) bool { return a.from < b.to && b.from < a.to }

// noteText is the household's notes, cleaned as data (food.Notes).
type noteText struct {
	text string
	wishText
}

// find is where the words are in the notes.
func (t *noteText) find(words string) (span, bool) {
	from, to := t.at(words)
	if from < 0 {
		return span{}, false
	}
	at := noteWord.FindAllStringIndex(t.text, to)
	return span{at[from][0], at[to-1][1]}, true
}

// quote is a part of the notes on one line, cut short.
func (t *noteText) quote(at span) string {
	q := strings.ReplaceAll(t.text[at.from:at.to], "\n> ", " ")
	if r := []rune(q); len(r) > maxQuote {
		q = string(r[:maxQuote-1]) + "…"
	}
	return q
}

// parts are the notes cut after each end.
func (t *noteText) parts(end *regexp.Regexp) (out []span) {
	from := 0
	for _, m := range end.FindAllStringIndex(t.text, -1) {
		out = append(out, span{from, m[1]})
		from = m[1]
	}
	return append(out, span{from, len(t.text)})
}

// around are the clauses the part is in.
func (t *noteText) around(at span) string {
	var out strings.Builder
	for _, p := range t.parts(clauseEnd) {
		if p.meets(at) {
			out.WriteString(t.text[p.from:p.to])
		}
	}
	return out.String()
}

// illness are the sentences that speak of an allergy or intolerance, each with
// the next one when it does not say to what ("Lena has an allergy. No nuts.").
func (t *noteText) illness() (out []span) {
	sentences := t.parts(sentenceEnd)
	for i, p := range sentences {
		said := t.text[p.from:p.to]
		if !gates.NamesIllness(said) {
			continue
		}
		if i+1 < len(sentences) && len(gates.RestrictionAllergens(said)) == 0 {
			p.to = sentences[i+1].to
		}
		out = append(out, p)
	}
	return out
}

// namesFood reports whether the text names the food or an allergen group it
// names too ("nut allergy" and hazelnuts).
func namesFood(text, name string) bool {
	groups := gates.RestrictionAllergens(name)
	return (FoodRule{Food: name}).in(text) || slices.ContainsFunc(gates.RestrictionAllergens(text), func(g string) bool { return slices.Contains(groups, g) })
}
