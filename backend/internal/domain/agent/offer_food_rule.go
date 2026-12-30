package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/jaltszeimer/plantry/backend/internal/domain"
	"github.com/jaltszeimer/plantry/backend/internal/domain/diet"
	"github.com/jaltszeimer/plantry/backend/internal/domain/foodrule"
	"github.com/jaltszeimer/plantry/backend/internal/domain/llm"
	"github.com/jaltszeimer/plantry/backend/internal/domain/planning"
)

const offerFoodRuleName = "offer_food_rule"

// FoodRuleOffers checks a food rule beside the saved ones (foodrule.Service).
type FoodRuleOffers interface {
	Offer(ctx context.Context, r foodrule.Rule) (foodrule.Suggestion, []foodrule.Rule, error)
}

// noRule is what the model is told when no rule is offered, by the reason.
var noRule = []struct {
	err    error
	reason string
}{
	{planning.ErrRuleNotSaid, "these words, with this food, are in no message of the user: copy the user's own words exactly"},
	{planning.ErrRuleIllness, "this may stand for an allergy or intolerance the user spoke of, and a food rule guards none: record that with record_preference instead. If it has nothing to do with it, the user can write the rule in the settings under Taste (Geschmack)"},
	{planning.ErrRuleUnsure, "the user's sentence says more than a rule can hold (how often at most, an exception, a condition, for a while): it can only be a wish for this plan"},
	{planning.ErrRulePassing, "the user's words do not say that it holds every week: take it as a wish for this plan, change the plan for it with your other tools and offer no rule"},
	{planning.ErrRuleDiet, "the user said vegetarian or vegan: offer that, as a want of vegetarian or vegan. A never of meat is another rule, it allows fish"},
	{planning.ErrRuleSense, "never needs a no in the quoted words, and a want has none: offer the rule the user said, quoting only its own words"},
	{planning.ErrRuleDays, "weekdays must be exactly the days the quoted words name: quote the words with their day (every day or always: all seven; no day: leave weekdays out). A day that is about something else makes no rule"},
	{planning.ErrRuleMeal, "slot_id goes with a meal in the quoted words, and is needed when they name one: quote the words with their meal, one offer per meal. A meal that is about something else makes no rule"},
	{domain.ErrDuplicateFoodRule, "this rule is saved already, see saved_rules: say so"},
	{domain.ErrFoodRulesClash, "saved_rules stand against it: name them; the user can change them in the settings under Taste (Geschmack)"},
	{domain.ErrTooManyFoodRules, "the household has as many food rules as it can have; the user can remove one in the settings under Taste (Geschmack)"},
	{domain.ErrFoodRuleSlotUnknown, "no meal in use has this slot_id: take it from the plan, or leave it out for every meal"},
	{domain.ErrInvalidFoodRuleFood, "a rule is about meat, fish, a dish or an ingredient; vegetarian and vegan can only be wanted, not ruled out"},
}

// toolOfferFoodRule offers a lasting food wish as a standing rule (v1.30). It
// saves nothing: the chip its statement makes does, with the user's tap.
func toolOfferFoodRule(svc Services) Tool {
	return Tool{
		Name:        offerFoodRuleName,
		Description: "Offer to keep a lasting food wish of the user as a food rule for every week: what they never eat, or want, on some weekdays, at a meal or at all (\"never fish on Fridays\", \"pizza every Sunday\"). Only when the user's own words say that it holds for good (never, always, every, on Fridays). Not for a question, a wish about this plan, nor an allergy (record_preference). Call it again when the user says yes to a rule offered earlier. It saves nothing and changes no plan: the app shows the rule with a button under your reply, and only the user's tap saves it. Returns {offered, statement, next}, or {offered: false, reason}.",
		Schema: json.RawMessage(`{"type":"object","required":["rule","food","words"],"additionalProperties":false,"properties":{
  "rule":{"type":"string","enum":["never","want"],"description":"as the user said it: never fish is a never, always vegetarian a want of vegetarian (not a never of meat, which allows fish)"},
  "food":{"type":"string","minLength":1,"description":"meat, fish, vegetarian or vegan; else the dish or ingredient as the user wrote it, never translated"},
  "words":{"type":"string","minLength":1,"description":"the user's words of this one rule, exactly as written, with their day and meal"},
  "weekdays":{"type":"array","maxItems":7,"items":{"type":"string","enum":["mon","tue","wed","thu","fri","sat","sun"]},"description":"leave out when the user names no day: a never then holds every day, a want is one meal a week; every day: all seven"},
  "slot_id":{"type":"integer","description":"only when the user names a meal"}}}`),
		Handler: func(ctx context.Context, input json.RawMessage) (json.RawMessage, ToolEffect, error) {
			var in struct {
				planning.ReadRule
				SlotID int64 `json:"slot_id"`
			}
			if err := json.Unmarshal(input, &in); err != nil {
				return nil, ToolEffectNone, fmt.Errorf("%w: %v", domain.ErrInvalidInput, err)
			}
			turn, _ := turnFrom(ctx)
			var offer foodrule.Suggestion
			var atFault []foodrule.Rule
			slots, err := svc.Slots.List(ctx, false)
			if err != nil {
				return nil, ToolEffectNone, err
			}
			rule, err := planning.SaidRule(turn.said, in.ReadRule, in.SlotID, slots)
			if err == nil {
				offer, atFault, err = svc.FoodRules.Offer(ctx, rule)
			}
			for _, no := range noRule {
				if errors.Is(err, no.err) {
					out := map[string]any{"offered": false, "reason": no.reason}
					if errors.Is(err, domain.ErrDuplicateFoodRule) {
						out["already_saved"] = true
					}
					if len(atFault) > 0 {
						if out["saved_rules"], err = rulesInWords(ctx, svc, atFault); err != nil {
							return nil, ToolEffectNone, err
						}
					}
					return mustJSON(out), ToolEffectNone, nil
				}
			}
			if err != nil {
				return nil, ToolEffectNone, err
			}
			// Not "rule": plainRules takes an object with one for an issue.
			statement := map[string]any{
				"kind": "food_rule", "want": offer.Want, "food": offer.Food, "weekdays": offer.Weekdays, "slot_id": nil, "allergen": offer.Allergen,
			}
			if offer.SlotID != 0 {
				statement["slot_id"] = offer.SlotID
			}
			return mustJSON(map[string]any{
				"offered": true, "statement": statement,
				"next": "nothing is saved: say in one short sentence that the button below keeps it for every week, never that it is saved, noted or remembered. If the user wants it in this plan too, change the plan with your other tools",
			}), ToolEffectNone, nil
		},
	}
}

// rulesInWords are saved rules as the plan state writes them.
func rulesInWords(ctx context.Context, svc Services, rules []foodrule.Rule) ([]string, error) {
	slots, err := svc.Slots.List(ctx, false)
	if err != nil {
		return nil, err
	}
	names := map[int64]string{}
	for _, s := range slots {
		names[s.ID] = s.NameKey
	}
	return planning.StandingRules(planning.State{SlotNames: names}.WithStandingRules(rules)), nil
}

// noteRule notes an offer_food_rule result for the reply.
func (t *replyTurn) noteRule(output json.RawMessage) {
	var r struct {
		Offered bool `json:"offered"`
		Known   bool `json:"already_saved"`
	}
	if json.Unmarshal(output, &r) != nil {
		return
	}
	t.ruleOffered = t.ruleOffered || r.Offered
	t.ruleKnown = t.ruleKnown || r.Known
	t.ruleRefused = t.ruleRefused || !r.Offered && !r.Known
}

// openOffer reports a message about a rule offered earlier in the conversation that
// is not among the saved ones.
func openOffer(user string, history []llm.Message, st planning.State) bool {
	if !aboutOffer.MatchString(diet.Fold(user)) {
		return false
	}
	saved := planning.StandingRules(st)
	for _, m := range history {
		for _, c := range m.Content {
			var r struct {
				Statement struct {
					Kind string `json:"kind"`
					foodrule.Rule
					SlotID *int64 `json:"slot_id"`
				} `json:"statement"`
			}
			if !strings.Contains(string(c.ToolResultContent), `"food_rule"`) || json.Unmarshal(c.ToolResultContent, &r) != nil || r.Statement.Kind != "food_rule" {
				continue
			}
			rule := r.Statement.Rule
			if r.Statement.SlotID != nil {
				rule.SlotID = *r.Statement.SlotID
			}
			text := planning.StandingRules(st.WithStandingRules([]foodrule.Rule{rule}))[0]
			if !slices.ContainsFunc(saved, func(s string) bool { return strings.EqualFold(s, text) }) {
				return true
			}
		}
	}
	return false
}

// ruleLine is told in the place of a claim that a rule is saved.
func (t replyTurn) ruleLine(lg lang) string {
	de, en := "Dafür wurde keine Essensregel gespeichert.", "No food rule was saved for this."
	switch {
	case t.ruleOffered:
		de, en = "Du kannst das hier als Regel speichern.", "You can save this as a rule here."
	case t.ruleOpen:
		de, en = "Die Regel ist noch nicht gespeichert.", "The rule is not saved yet."
	}
	if lg == langDE {
		return de
	}
	return en
}

// The words of claimsRule, for folded text.
const (
	ruleSavedWords = `saved|recorded|noted|remember(ed)?|in mind|added|done|all set|gespeichert|eingetragen|hinterlegt|festgehalten|notiert|gemerkt|merke|vermerkt|hinterkopf|aufgenommen|hinzugefuegt|uebernommen|erledigt`
	fillWords      = `ok|okay|yes|ja|gern|sure|great|got|alles|klar|i|ich|it|that|this|your|wish|es|das|dir|mir|deinen|wunsch|ve|ll|s|have|is|has|been|habe|ist|wurde|will|for|you|fuer|dich|euch|now|jetzt`
)

var (
	// aboutOffer is a message that agrees to an offer, asks to keep it or names a rule.
	aboutOffer = regexp.MustCompile(`\b(yes|ja|ok|okay|gerne?|keep|saved?|remember|merk\w*|gemerkt|(ge)?speicher\w*|behalt\w*|rules?|(essens)?regeln?)\b`)

	saysSaved = regexp.MustCompile(`\b(` + ruleSavedWords + `)\b`)
	// saysKept is said of a rule only: food is stored and a meal is kept as it is.
	saysKept = regexp.MustCompile(`\b(` + ruleSavedWords + `|stored|kept|set up|angelegt)\b`)
	// bareSaved is an answer that says no more than that, or says it first ("Done,
	// I've saved that for you", "Noted: no fish").
	bareSaved   = regexp.MustCompile(`^\W*((` + fillWords + `)\W+)*(` + ruleSavedWords + `)\b((` + fillWords + `|` + ruleSavedWords + `)\b|\W)*([:,].*)?$`)
	fromNowOn   = regexp.MustCompile(`\b(from now on|ab jetzt|ab sofort|kuenftig)\b`)
	namesRule   = regexp.MustCompile(`\b(rules?|(essens)?regeln?|(every|each) week|jede woche|dauerhaft|permanently)\b`)
	namesWish   = regexp.MustCompile(`\b(never|always|nie|niemals|immer|(every|jede\w?) (\w+day|\w+tag|mittwoch)|\w+days|\w+tags|mittwochs)\b`)
	alreadySaid = regexp.MustCompile(`\b(already|schon|bereits)\b`)
	// notClaimed takes such a word back ("not saved yet"), says what the user's tap
	// does, or names a saved rule that stands against the wish.
	notClaimed = regexp.MustCompile(`(\b(not|nothing|no( food)? rules?|nichts?|keine (essens)?regeln?)|n['’]t) (\w+ ){0,4}(` + ruleSavedWords + `|stored|kept)\b|\b(tap|button|chip|click|tipp\w*|knopf|klick\w*|schaltflaeche)\b|\b(once|if|when|sobald|wenn|falls) (you|du|ihr)\b|\b(your|the|an?|other|deine?|eine?|die) (saved|gespeicherten?) |\b(conflicts?|contradicts?|against (it|that|this)|widerspr\w+|dagegen|entgegen)\b`)
)

// claimsRule reports a text with a sentence that says a rule is kept which only the
// user's tap saves. Without a rule word it must be a bare answer in a turn that did
// nothing else, or in the turn of the offer name the wish.
func (t replyTurn) claimsRule(text string) bool {
	if !t.ruleOffered && !t.ruleOpen && (!t.ruleRefused || t.ruleKnown) {
		return false
	}
	return slices.ContainsFunc(sentences(strings.NewReplacer(";", ". ", "\n", ". ").Replace(diet.Fold(text))), func(s string) bool {
		if strings.HasSuffix(s, "?") || notClaimed.MatchString(s) || t.ruleKnown && alreadySaid.MatchString(s) {
			return false
		}
		return fromNowOn.MatchString(s) || saysKept.MatchString(s) && namesRule.MatchString(s) ||
			!t.noted && (t.ruleOffered || t.ruleRefused) && saysSaved.MatchString(s) && namesWish.MatchString(s) ||
			!t.noted && !t.savedChange() && len(t.recipes) == 0 && !t.routine && bareSaved.MatchString(s)
	})
}
