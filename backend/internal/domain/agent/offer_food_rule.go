package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/jaltszeimer/plantry/backend/internal/domain"
	"github.com/jaltszeimer/plantry/backend/internal/domain/foodrule"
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
		Description: "Offer to keep a lasting food wish of the user as a food rule for every week: what they never eat, or want, on some weekdays, at a meal or at all (\"never fish on Fridays\", \"pizza every Sunday\"). Only when the user's own words say that it holds for good (never, always, every, on Fridays). Not for a wish about this plan, nor for an allergy (record_preference). It saves nothing and changes no plan: the app shows the rule with a button under your reply, and only the user's tap saves it. Returns {offered, statement, next}, or {offered: false, reason}.",
		Schema: json.RawMessage(`{"type":"object","required":["rule","food","words"],"additionalProperties":false,"properties":{
  "rule":{"type":"string","enum":["never","want"]},
  "food":{"type":"string","minLength":1,"description":"meat, fish, vegetarian or vegan; else the dish or ingredient as the user wrote it, never translated"},
  "words":{"type":"string","minLength":1,"description":"the user's words it comes from, exactly as written"},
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
			rule, err := planning.SaidRule(turn.said, in.ReadRule)
			if err == nil {
				rule.SlotID = in.SlotID
				offer, atFault, err = svc.FoodRules.Offer(ctx, rule)
			}
			for _, no := range noRule {
				if errors.Is(err, no.err) {
					out := map[string]any{"offered": false, "reason": no.reason}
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
		Offered bool     `json:"offered"`
		Saved   []string `json:"saved_rules"`
	}
	if json.Unmarshal(output, &r) != nil {
		return
	}
	t.ruleOffered = t.ruleOffered || r.Offered
	t.ruleUnsaved = t.ruleUnsaved || len(r.Saved) == 0
}

// ruleOffer is the reply when nothing else is left of it but the chip.
func ruleOffer(lg lang) string {
	if lg == langDE {
		return "Du kannst das hier als Regel speichern."
	}
	return "You can save this as a rule here."
}

var (
	// ruleKept says that a wish is remembered from now on; ruleSaved that something
	// is saved, which after a plan change is the plan unless a rule is named.
	ruleKept  = regexp.MustCompile(`(?i)\b(?:remember(?:ed)?|noted|in mind|from now on|gemerkt|merke|vermerkt|notiert|im hinterkopf|ab (?:jetzt|sofort)|künftig)\b`)
	ruleSaved = regexp.MustCompile(`(?i)\b(?:saved|stored|recorded|added|set up|kept|gespeichert|eingetragen|hinterlegt|festgehalten|angelegt|aufgenommen|hinzugefügt|übernommen)\b`)
	ruleNamed = regexp.MustCompile(`(?i)\b(?:rules?|(?:essens)?regeln?|every week|jede woche)\b`)
	// ruleOpen takes such a word back ("not saved yet", "nichts ist gespeichert"), or
	// says what the user's tap does.
	ruleOpen = regexp.MustCompile(`(?i)(?:\bnot|n't|\bnothing|\bnicht|\bnichts)\s+(?:\w+\s+){0,3}?(?:remembered|noted|saved|stored|recorded|added|gemerkt|vermerkt|notiert|gespeichert|eingetragen|übernommen)\b|\b(?:tap|button|click|tipp\w*|knopf|klick\w*)\b`)
)

// claimsRule reports a sentence that says a rule is kept which only the user's tap
// saves.
func (t replyTurn) claimsRule(s string) bool {
	return t.ruleUnsaved && !ruleOpen.MatchString(s) && !strings.HasSuffix(s, "?") &&
		(ruleKept.MatchString(s) || ruleSaved.MatchString(s) && (!t.savedChange() || ruleNamed.MatchString(s)))
}
