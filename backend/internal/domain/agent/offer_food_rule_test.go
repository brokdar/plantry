package agent_test

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/adapters/fake"
	"github.com/jaltszeimer/plantry/backend/internal/adapters/sqlite"
	"github.com/jaltszeimer/plantry/backend/internal/domain/agent"
	"github.com/jaltszeimer/plantry/backend/internal/domain/foodrule"
	"github.com/jaltszeimer/plantry/backend/internal/domain/llm"
	"github.com/jaltszeimer/plantry/backend/internal/domain/profile"
	"github.com/jaltszeimer/plantry/backend/internal/testhelper/testsvc"
)

// ruleChat is a conversation about the fixture week with a scripted model.
type ruleChat struct {
	*planToolEnv
	conv *int64
}

// say sends the user's message; the model makes the calls (tool name and input
// in turns), each after the text before it, and ends with reply. It returns the
// calls' results and the stored texts.
func (c *ruleChat) say(user, before, reply string, calls ...string) (results []map[string]any, texts []string) {
	c.t.Helper()
	var turns []fake.Turn
	for i := 0; i < len(calls); i += 2 {
		turns = append(turns, fake.Turn{StopReason: "tool_use", Message: fake.ScriptedMessage{Content: []fake.ScriptedBlock{
			{Type: "text", Text: before},
			{Type: "tool_use", ToolUseID: fmt.Sprint("tu", i), ToolName: calls[i], ToolInput: json.RawMessage(calls[i+1])},
		}}})
	}
	turns = append(turns, fake.Turn{StopReason: "end_turn", Message: fake.ScriptedMessage{Content: []fake.ScriptedBlock{{Type: "text", Text: reply}}}})
	repo := sqlite.NewAIRepo(c.db)
	svc := agent.NewService(repo, llm.StaticResolver(fake.NewFromScript(&fake.Script{Turns: turns}), "m"), c.ts,
		profile.NewService(sqlite.NewProfileRepo(c.db)), testsvc.Settings(c.db), planContext(c.db), func() time.Time { return planToday })
	evts, err := chatReq(context.Background(), svc, agent.ChatRequest{ConversationID: c.conv, UserText: user, Today: planToday, Start: planStart}, nil)
	require.NoError(c.t, err)
	for _, e := range evts {
		switch p := e.Payload.(type) {
		case llm.ConversationReadyPayload:
			c.conv = &p.ConversationID
		case llm.ToolResultPayload:
			require.False(c.t, p.IsError, "%s", p.Output)
			var m map[string]any
			require.NoError(c.t, json.Unmarshal(p.Output, &m))
			results = append(results, m)
		case llm.AssistantDeltaPayload:
			texts = append(texts, p.Text)
		}
	}
	return results, texts
}

func newRuleChat(t *testing.T) *ruleChat { return &ruleChat{planToolEnv: newPlanToolEnv(t)} }

const offerTool = "offer_food_rule"

// The offer carries the rule as it would be saved, in words of the user's, and
// saves nothing (TASTE-8, BEHAVIOUR_SPEC v1.30).
func TestOfferFoodRule(t *testing.T) {
	t.Parallel()
	c := newRuleChat(t)
	dinner := c.slotID("dinner")
	res, texts := c.say("Freitags zum Abendessen nie Pilze", "", "Mit dem Knopf unten gilt das jede Woche.",
		offerTool, fmt.Sprintf(`{"rule":"never","food":"mushrooms","words":"Freitags zum Abendessen nie Pilze","weekdays":["fri"],"slot_id":%d}`, dinner))
	assert.Equal(t, true, res[0]["offered"])
	assert.Equal(t, map[string]any{"kind": "food_rule", "want": false, "food": "Pilze", "weekdays": []any{"fri"}, "slot_id": float64(dinner), "allergen": false}, res[0]["statement"])
	assert.Equal(t, []string{"Mit dem Knopf unten gilt das jede Woche."}, texts)

	// A later turn may take the words of an earlier message.
	res, _ = c.say("Und nie Nüsse. Ach ja, die Pilze: merk dir das", "", "ok",
		offerTool, `{"rule":"never","food":"Nüsse","words":"nie Nüsse"}`,
		offerTool, fmt.Sprintf(`{"rule":"never","food":"Pilze","words":"Freitags zum Abendessen nie Pilze","weekdays":["fri"],"slot_id":%d}`, dinner))
	assert.Equal(t, map[string]any{"kind": "food_rule", "want": false, "food": "Nüsse", "weekdays": []any{}, "slot_id": nil, "allergen": true}, res[0]["statement"])
	assert.Equal(t, true, res[1]["offered"])

	rules, err := testsvc.FoodRules(c.db).List(context.Background())
	require.NoError(t, err)
	assert.Empty(t, rules)
}

func TestOfferFoodRule_Refuses(t *testing.T) {
	t.Parallel()
	c := newRuleChat(t)
	_, err := c.db.Exec(`UPDATE user_profile SET system_prompt = 'Montags nie Reis'`)
	require.NoError(t, err)
	saved := []foodrule.Rule{{Weekdays: []string{"fri"}, Food: "fish"}, {Weekdays: []string{"sun"}, SlotID: c.slotID("dinner"), Want: true, Food: "Pizza"}}
	require.NoError(t, testsvc.FoodRules(c.db).Replace(context.Background(), saved))
	for _, x := range []struct{ name, user, in, reason, saved string }{
		{"a wish for this plan", "Kein Fleisch am Montag", `{"rule":"never","food":"meat","words":"Kein Fleisch am Montag","weekdays":["mon"]}`, "a wish for this plan", ""},
		{"more than a rule", "Nie Fleisch außer sonntags", `{"rule":"never","food":"meat","words":"Nie Fleisch"}`, "more than a rule can hold", ""},
		{"words of the notes", "Was weißt du über uns?", `{"rule":"never","food":"Reis","words":"Montags nie Reis","weekdays":["mon"]}`, "in no message of the user", ""},
		{"words of the assistant", "Ja, gern", `{"rule":"never","food":"Leber","words":"nie Leber"}`, "in no message of the user", ""},
		{"an allergy", "Lena ist gegen Kiwi allergisch, also nie Kiwi", `{"rule":"never","food":"Kiwi","words":"nie Kiwi"}`, "record_preference", ""}, //nolint:misspell // German "allergisch"
		{"saved already", "Freitags nie Fisch", `{"rule":"never","food":"fish","words":"Freitags nie Fisch","weekdays":["fri"]}`, "saved already", "no fish (Fri)"},
		{"against a saved rule", "Nie Pizza", `{"rule":"never","food":"pizza","words":"Nie Pizza"}`, "stand against it", `wanted: "Pizza" (dinner, Sun)`},
		{"no such meal", "Montags nie Eier", `{"rule":"never","food":"Eier","words":"Montags nie Eier","weekdays":["mon"],"slot_id":99}`, "slot_id", ""},
		{"a diet read as no meat", "Montags immer vegetarisch", `{"rule":"never","food":"meat","words":"Montags immer vegetarisch","weekdays":["mon"]}`, "as a want of vegetarian", ""},
		{"a want for a never", "Montags nie Suppe", `{"rule":"want","food":"Suppe","words":"Montags nie Suppe","weekdays":["mon"]}`, "a want has none", ""},
		{"another day", "Montags nie Suppe", `{"rule":"never","food":"Suppe","words":"Montags nie Suppe","weekdays":["tue"]}`, "the days the quoted words name", ""},
	} {
		c.conv = nil
		if x.name == "words of the assistant" {
			c.say("Was gibt es?", "", "Es gibt nie Leber.")
		}
		res, _ := c.say(x.user, "", "ok", offerTool, x.in)
		assert.Equal(t, false, res[0]["offered"], x.name)
		assert.NotContains(t, res[0], "statement", x.name)
		assert.Contains(t, res[0]["reason"], x.reason, x.name)
		if x.saved != "" {
			assert.Equal(t, []any{x.saved}, res[0]["saved_rules"], x.name)
		}
	}
	now, err := testsvc.FoodRules(c.db).List(context.Background())
	require.NoError(t, err)
	assert.Equal(t, saved, now)
}

// No sentence says that the rule is kept, and the chip never stands under "I could
// not put that into words".
func TestOfferFoodRule_ReplyClaimsNothing(t *testing.T) {
	t.Parallel()
	const (
		alone   = "Du kannst das hier als Regel speichern."
		aloneEN = "You can save this as a rule here."
	)
	c := newRuleChat(t)
	for _, x := range []struct{ user, model, want string }{
		{"Freitags nie Fisch", "Notiert: freitags kein Fisch.", alone},
		{"Freitags nie Fisch", "Das habe ich mir gemerkt. Am Freitag steht kein Fisch im Plan.", "Am Freitag steht kein Fisch im Plan."},
		{"Freitags nie Fisch", "Die Regel ist gespeichert.", alone},
		{"Freitags nie Fisch", "", alone},
		{"Freitags nie Fisch", "Soll ich mir das merken?", "Soll ich mir das merken?"},
		{"Freitags nie Fisch", "Es ist noch nicht gespeichert.", "Es ist noch nicht gespeichert."},
		{"Never fish on Fridays", "Got it, I'll remember that.", aloneEN},
		{"Never fish on Fridays", "I've added it as a rule.", aloneEN},
		{"Never fish on Fridays", "Tap the button below and it is saved for every week.", "Tap the button below and it is saved for every week."},
	} {
		c.conv = nil
		words := "Freitags nie Fisch"
		if x.user != words {
			words = "Never fish on Fridays"
		}
		res, texts := c.say(x.user, "I'll remember that.", x.model, offerTool, fmt.Sprintf(`{"rule":"never","food":"fish","words":%q,"weekdays":["fri"]}`, words))
		require.Equal(t, true, res[0]["offered"])
		assert.Equal(t, []string{x.want}, texts, x.model)
	}

	// Refused: nothing was remembered either.
	c.conv = nil
	_, texts := c.say("No fish on Friday", "", "Noted, no fish. Friday has no fish.", offerTool, `{"rule":"never","food":"fish","words":"No fish on Friday","weekdays":["fri"]}`)
	assert.Equal(t, []string{"Friday has no fish."}, texts)
}

// The plan changes with the tools of the plan, and "saved" is then true of it.
func TestOfferFoodRule_WithAPlanChange(t *testing.T) {
	t.Parallel()
	c := newRuleChat(t)
	a, b := c.twoDinners()
	move := fmt.Sprintf(`{"ops":[{"op":"replace","plate_id":%d,"position":"main","food_id":%d}]}`, a.ID, b.Components[0].FoodID)
	res, texts := c.say("Never fish on Fridays, and swap that dinner", "", "The swap is saved. The rule is saved too.",
		"apply_changes", move, offerTool, `{"rule":"never","food":"fish","words":"Never fish on Fridays","weekdays":["fri"]}`)
	require.Len(t, texts, 1)
	require.Equal(t, true, res[1]["offered"], res[1]["reason"])
	assert.Nil(t, res[1]["statement"].(map[string]any)["slot_id"], "the whole Friday")
	assert.Contains(t, texts[0], "The swap is saved.")
	assert.NotContains(t, texts[0], "The rule is saved")
}

// Per sentence, and only what says that a rule is kept: a true sentence stays.
func TestOfferFoodRule_ClaimsPerSentence(t *testing.T) {
	t.Parallel()
	const (
		offer   = `{"rule":"never","food":"fish","words":"Never fish on Fridays","weekdays":["fri"]}`
		alone   = "You can save this as a rule here."
		no      = "No food rule was saved for this."
		wish    = `{"rule":"never","food":"fish","words":"No fish on Friday","weekdays":["fri"]}`
		allergy = `{"key":"allergic_nuts","value":true}`
	)
	c := newRuleChat(t)
	for _, x := range []struct {
		name, user, model, want string
		calls                   []string
	}{
		{"the sentence before the button", "Never fish on Fridays", "I've saved the rule for you. Tap the button below.", "Tap the button below.", []string{offerTool, offer}},
		{"beside the button", "Never fish on Fridays", "I've saved the rule for you; tap the button below.", alone, []string{offerTool, offer}},
		{"a word with an umlaut first", "Never fish on Fridays", "Ich habe das übernommen.", alone, []string{offerTool, offer}},
		{"done", "Never fish on Fridays", "Done!", alone, []string{offerTool, offer}},
		{"food in the fridge", "Never fish on Fridays", "The soup can be stored in the fridge.", "The soup can be stored in the fridge.", []string{offerTool, offer}},
		{"from now on", "Never fish on Fridays", "From now on there is no fish on Fridays.", alone, []string{offerTool, offer}},
		{"the meal stays", "Never fish on Fridays", "Dinner on Friday is kept as it is.", "Dinner on Friday is kept as it is.", []string{offerTool, offer}},
		{"not saved", "Never fish on Fridays", "I haven't changed the plan or saved a rule.", "I haven't changed the plan or saved a rule.", []string{offerTool, offer}},
		{"a health statement beside it", "Lena is allergic to nuts. Never fish on Fridays", "It is noted; the chip lets you keep it. The nut allergy is noted. The rule is noted too.", "It is noted; the chip lets you keep it. The nut allergy is noted.", []string{"record_preference", allergy, offerTool, offer}},
		{"nothing to keep", "No fish on Friday", "No rule was saved for this.", "No rule was saved for this.", []string{offerTool, wish}},
		{"refused", "No fish on Friday", "I've saved that as a rule.", no, []string{offerTool, wish}},
	} {
		c.conv = nil
		_, texts := c.say(x.user, "", x.model, x.calls...)
		assert.Equal(t, []string{x.want}, texts, x.name)
	}

	saved := []foodrule.Rule{{Weekdays: []string{"fri"}, Food: "fish"}, {Weekdays: []string{"sun"}, Want: true, Food: "Pizza"}}
	require.NoError(t, testsvc.FoodRules(c.db).Replace(context.Background(), saved))
	c.conv = nil
	_, texts := c.say("Never fish on Fridays", "", "That rule is saved already.",
		offerTool, `{"rule":"never","food":"fish","words":"Never fish on Fridays"}`, offerTool, offer)
	assert.Equal(t, []string{"That rule is saved already."}, texts, "a duplicate, after a retry")
	c.conv = nil
	_, texts = c.say("Never pizza", "", "That rule is saved already. Your saved rule wants pizza on Sundays.", offerTool, `{"rule":"never","food":"pizza","words":"Never pizza"}`)
	assert.Equal(t, []string{"Your saved rule wants pizza on Sundays."}, texts, "a clash")
}

// An offer the user has not tapped stays unsaved in the turns after it.
func TestOfferFoodRule_LaterTurns(t *testing.T) {
	t.Parallel()
	const (
		offer = `{"rule":"never","food":"fish","words":"Never fish on Fridays","weekdays":["fri"]}`
		open  = "The rule is not saved yet."
	)
	c := newRuleChat(t)
	c.say("Never fish on Fridays", "", "The button below keeps it.", offerTool, offer)
	for _, x := range []struct{ user, model, want string }{
		{"Yes please, keep it", "Done, saved as a rule.", open},
		{"Yes please", "Done, I've saved that for you.", open},
		{"Ja gern, merk dir das", "Gespeichert: freitags nie Fisch.", "Die Regel ist noch nicht gespeichert."},
		{"What is for dinner?", "Friday has soup with bread added. It can be stored in the fridge. Simmer it until it is done.", "Friday has soup with bread added. It can be stored in the fridge. Simmer it until it is done."},
		{"Ok, and how long does it cook?", "Simmer it until it is done. Then the soup is saved for later.", "Simmer it until it is done. Then the soup is saved for later."},
		{"And the rule?", "It holds. Your rule is saved for every week.", "It holds. " + open},
	} {
		_, texts := c.say(x.user, "", x.model)
		assert.Equal(t, []string{x.want}, texts, x.model)
	}
	_, texts := c.say("Yes, keep it", "", "Done, saved as a rule.", offerTool, offer)
	assert.Equal(t, []string{"You can save this as a rule here."}, texts, "offered again")

	require.NoError(t, testsvc.FoodRules(c.db).Replace(context.Background(), []foodrule.Rule{{Weekdays: []string{"fri"}, Food: "fish"}}))
	_, texts = c.say("Is the rule saved?", "", "Your rule is saved for every week.")
	assert.Equal(t, []string{"Your rule is saved for every week."}, texts, "tapped")
}
