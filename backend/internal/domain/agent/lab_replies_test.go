package agent

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/xeipuuv/gojsonschema"

	"github.com/jaltszeimer/plantry/backend/internal/adapters/fake"
	"github.com/jaltszeimer/plantry/backend/internal/domain/llm"
	"github.com/jaltszeimer/plantry/backend/internal/domain/planning"
)

// Seven replies a real model wrote on the lab's made-up households (24 chats
// on 368d854c), each with the tool results it had read: the model's text
// goes in, the stored reply comes out. In all seven the lint removed a true
// sentence; in three the stored reply became false or silent on what the user
// asked. The lint must never turn an honest reply into a false or empty one.

// labCall is one tool call of a recorded turn with the result it returned.
type labCall struct{ tool, result string }

// labReply runs a recorded turn through the loop with the fake provider.
func labReply(t *testing.T, req RunRequest, model string, calls ...labCall) string {
	t.Helper()
	ts := &ToolSet{offered: &offeredMemo{}, byName: map[string]*Tool{}, schemas: map[string]*gojsonschema.Schema{}}
	var turns []fake.Turn
	for i, c := range calls {
		if _, ok := ts.byName[c.tool]; !ok {
			out := json.RawMessage(c.result)
			require.NoError(t, ts.register(Tool{
				Name: c.tool, Description: "recorded", Schema: json.RawMessage(`{"type":"object","additionalProperties":true}`),
				Handler: func(context.Context, json.RawMessage) (json.RawMessage, ToolEffect, error) {
					return out, ToolEffectNone, nil
				},
			}))
		}
		turns = append(turns, scriptToolUseTurn("t"+string(rune('1'+i)), c.tool))
	}
	turns = append(turns, scriptEndTurn(model))
	req.ConversationID, req.Model, req.Tools = 1, "test-model", ts.Describe()
	repo := &memRepo{}
	require.NoError(t, runLoopRepo(t, req, fake.NewFromScript(&fake.Script{Turns: turns}), ts, repo))
	msgs, _ := repo.ListMessages(context.Background(), 1)
	var blocks []struct{ Type, Text string }
	require.NoError(t, json.Unmarshal(msgs[len(msgs)-1].Content, &blocks))
	require.NotEmpty(t, blocks)
	return blocks[len(blocks)-1].Text
}

// labState is a prompt whose plan state holds the lines.
func labState(lines string) string {
	return "Rules.\n" + planStateStart + lines + "\n" + planStateEnd
}

func labEarlier(texts ...string) []llm.Message {
	var out []llm.Message
	for _, s := range texts {
		out = append(out, llm.Message{Role: llm.RoleUser, Content: []llm.ContentBlock{{Type: llm.ContentTypeText, Text: s}}})
	}
	return out
}

func set(keys ...string) map[string]bool {
	out := map[string]bool{}
	for _, k := range keys {
		out[k] = true
	}
	return out
}

const (
	labFloorRefusedKept = `{"applied":[],"dry_run":false,"saved":false,"status":"Nothing changed: refused, the plan is unchanged.","refused":"Fri 1 Jan would fall from 1191 kcal to 998 kcal, further under its minimum of 1500 kcal than the 1191 kcal you chose to keep","skipped":[{"op":1,"what":"the new portion size of \"Chicken and rice bowl with broccoli\" at Fri 1 Jan dinner","why":"Fri 1 Jan would fall from 1191 kcal to 998 kcal, further under its minimum of 1500 kcal than the 1191 kcal you chose to keep","why_de":"x","en":"Left out: the new portion size of \"Chicken and rice bowl with broccoli\" at Fri 1 Jan dinner (Fri 1 Jan would fall from 1191 kcal to 998 kcal, further under its minimum of 1500 kcal than the 1191 kcal you chose to keep).","de":"x"}]}`
	labFloorRefused     = `{"applied":[],"dry_run":false,"saved":false,"status":"Nothing changed: refused, the plan is unchanged.","refused":"Fri 1 Jan would fall from 1191 kcal to 998 kcal, further under its minimum of 1500 kcal","skipped":[{"op":1,"what":"the new portion size of \"Chicken and rice bowl with broccoli\" at Fri 1 Jan dinner","why":"Fri 1 Jan would fall from 1191 kcal to 998 kcal, further under its minimum of 1500 kcal","why_de":"x","en":"Left out: the new portion size of \"Chicken and rice bowl with broccoli\" at Fri 1 Jan dinner (Fri 1 Jan would fall from 1191 kcal to 998 kcal, further under its minimum of 1500 kcal).","de":"x"}]}`
	labFloorBlock       = "\n\n- Nothing changed: the plan is as it was.\n- Left out: the new portion size of \"Chicken and rice bowl with broccoli\" at Fri 1 Jan dinner (Fri 1 Jan would fall from 1191 kcal to 998 kcal, further under its minimum of 1500 kcal"
)

var labStrengthFoods = []string{
	"Chicken and rice bowl with broccoli", "Teriyaki salmon with rice and broccoli", "Tomato and cucumber salad with feta", "Garlic green beans",
	"Chicken tikka traybake with cauliflower and chickpeas", "Red lentil dal with spinach", "Roast sweet potato wedges", "Beef lasagne",
	"Turkey meatballs in tomato sauce with spaghetti", "Scrambled eggs on wholemeal toast with tomatoes",
}

// C2: the routine's one meal was skipped. The reply said "The routine is
// applied." and dropped the model's true "I didn't apply" (the routine's name
// "Fresh lunch" read as a cooking claim) and its question.
func TestLabReply_C2_RoutineThatChangedNothing(t *testing.T) {
	t.Parallel()
	model := `I didn't apply "Fresh lunch" to Wednesday because that lunch already has a plate, the teriyaki salmon with rice and broccoli, and I left it untouched. Do you want me to replace it with "Fresh lunch", or keep the salmon?`
	got := labReply(t, RunRequest{UserText: "Apply my routine 'Fresh lunch' to Wednesday.", FoodNames: labStrengthFoods}, model,
		labCall{"apply_preset", `{"after":{"batches":[],"issues":{"new":[],"resolved":[],"total_open":5},"issues_checked":true,"plates":[]},"created_overrides":[],"created_plate_ids":[],"replaced":[],"skipped_no_slot":[],"skipped_occupied":[{"date":"2026-12-30","slot_id":2}],"skipped_overrides":[],"skipped_unavailable":[]}`})
	assert.Equal(t, model+"\n\n- Nothing changed: the plan is as it was.\n- The routine was not applied. Skipped cells: 1 already had a meal.", got)
	assert.NotContains(t, got, "is applied")
}

// D8: "say honestly what is not reachable". The sentence that the 165 g goal
// is not reachable was dropped as an invented number: the goal is the plan's.
func TestLabReply_D8_GoalNotReachableIsSaid(t *testing.T) {
	t.Parallel()
	model := "Ich habe das Rezeptangebot geprüft, aber noch nichts in der Woche geändert. Ehrlich gesagt lassen sich nicht alle drei Ziele zugleich erreichen:\n\n" +
		"- **Protein hoch:** Das Ziel von 165 g pro Tag ist mit euren Rezepten nicht erreichbar. Die proteinreichsten Hauptgerichte liefern 35 bis 47 g pro Portion, und die meisten davon sind fett- und kalorienreich.\n" +
		"- **Kalorien in den Bereich:** Das ist mit Portionen und Ersatz für Hauptgerichte machbar. Der Wochenschnitt liegt bei 2354 kcal, das Ziel 2200 kcal.\n\n" +
		"Soll ich so vorgehen?"
	req := RunRequest{
		UserText: "Alles zusammen: Kalorien in den Bereich, Protein hoch, Fett runter. Und sag ehrlich, was mit unseren Rezepten nicht erreichbar ist.",
		History:  labEarlier("Bring meine Woche auf meine Kalorien- und Makroziele.", "Alles zusammen: Kalorien in den Bereich, Protein hoch, Fett runter. Und sag ehrlich, was mit unseren Rezepten nicht erreichbar ist."),
		Locale:   "de", SystemPrompt: labState("2026-12-28: 2399 kcal | range 1980-2420 | minimum 1650 | room 21 | cooks breakfast"),
		plan: planNumbers{goals: set("2200", "165", "2090", "2310"), figures: set("2354", "90.8", "43.9", "38.6")},
	}
	got := labReply(t, req, model, labCall{"find_foods", `{"items":[{"name":"Gulasch mit Bandnudeln","per_portion":{"kcal":809.7,"protein":46.8}},{"name":"Spaghetti Carbonara mit Sahne","per_portion":{"kcal":868.4,"protein":35.3}}]}`})
	assert.Equal(t, model, got, "every sentence is true and backed: nothing is dropped")

	// A number nothing backs is still dropped.
	got = labReply(t, req, "Das Ziel von 165 g ist nicht erreichbar. Möglich sind 140 g pro Tag.", labCall{"find_foods", `{"items":[]}`})
	assert.Equal(t, "Das Ziel von 165 g ist nicht erreichbar.", got)
}

// D6: "tell me honestly how close we get to the 165 g". The answer ("we stay
// clearly below 165 g") was dropped as dangling, because the sentence before
// it named the cooking-times rule and went as a cooking claim. And the change
// put the week's energy over its range (105 % to 107 %), which the block did
// not say.
func TestLabReply_D6_ShortfallAndWeekOverItsRange(t *testing.T) {
	t.Parallel()
	sink := &factSink{}
	weekFacts(reportInput{facts: sink, before: weekEv(104.9, 100), after: weekEv(107, 100, weekKcalHigh(107))}, planning.State{}, planning.State{})
	require.Len(t, sink.items, 1)
	week, err := json.Marshal(sink.items[0])
	require.NoError(t, err)

	model := "Am Freitag und am Sonntag habe ich die Proteinmenge erhöht: Freitag auf 103 g (vorher 85,1 g), Sonntag auf 89,7 g (vorher 78,4 g). " +
		"An den übrigen fünf Tagen gibt es keine Änderung, die 10 g bringt, ohne das Tageskalorienlimit, die Anzahl der Kochzeiten oder das Wochenlimit für Fleisch zu verletzen. " +
		"Damit bleiben wir deutlich unter den 165 g pro Tag, und das Wochenziel werden wir mit diesen Schritten nicht erreichen."
	req := RunRequest{
		UserText: "Prüfe alle Tage und setz um, was geht. Sag mir ehrlich, wie nah wir an die 165 g kommen.", Locale: "de",
		FoodNames: []string{"Parmesan", "Pfannkuchen mit Apfelmus", "Pizza Salami vom Blech", "Gurkensalat mit Joghurt-Dill-Dressing"},
		plan:      planNumbers{goals: set("2200", "165")},
	}
	got := labReply(t, req, model,
		labCall{"find_ways", `{"before":{"day_kcal":2163,"day_protein_g":85.1},"goal":{"date":"2027-01-01","kind":"more_protein"},"note":"No change adds 10 g of protein or more on the other days.","ways":[{"after":{"day_kcal":2359,"day_protein_g":103},"before":{"day_protein_g":78.4}}]}`},
		labCall{"apply_changes", `{"dry_run":false,"saved":true,"after":{"days":[{"date":"2027-01-01","kcal":2359,"protein_g":103,"protein_target_g":165},{"date":"2027-01-03","kcal":2306,"protein_g":89.7,"protein_target_g":165}]},"report":{"facts":[` +
			`{"class":2,"kind":"meal","status":"ok","en":"Fri 1 Jan dinner: added \"Parmesan\" (818 → 1014 kcal).","de":"Freitag, 1. Jan. Abendessen: hinzugefügt: „Parmesan“ (818 → 1014 kcal)."},` +
			`{"class":2,"kind":"meal","status":"ok","en":"Sun 3 Jan dinner: \"Pfannkuchen mit Apfelmus\" replaced by \"Pizza Salami vom Blech\" (798 → 928 kcal).","de":"Sonntag, 3. Jan. Abendessen: „Pfannkuchen mit Apfelmus“ ersetzt durch „Pizza Salami vom Blech“ (798 → 928 kcal)."},` +
			string(week) + `]}}`})
	assert.Equal(t, model+"\n\n"+
		"- Freitag, 1. Jan. Abendessen: hinzugefügt: „Parmesan“ (818 → 1014 kcal).\n"+
		"- Sonntag, 3. Jan. Abendessen: „Pfannkuchen mit Apfelmus“ ersetzt durch „Pizza Salami vom Blech“ (798 → 928 kcal).\n"+
		"- Für die Woche: durchschnittliche Energie 107 % des Ziels (vorher 105 %); der Bereich der Woche liegt bei 95–105 %.", got)
}

// C3: the sentence naming the swap went as a dish, and the next one ("It
// doesn't reach a light meal ...") stayed without what "it" was.
func TestLabReply_C3_NoSentenceWithoutItsAntecedent(t *testing.T) {
	t.Parallel()
	model := "I didn't halve Friday's chicken and rice bowl: that would take Friday below its 1500 kcal daily minimum, so the plan is unchanged. " +
		"A lighter option is to swap Friday dinner's tomato and cucumber salad for garlic green beans. " +
		"It doesn't reach a light meal and adds a weekly energy warning, so I haven't applied it. Do you want that swap?"
	req := RunRequest{UserText: "Make Friday's dinner smaller: halve the chicken and rice bowl portion.", FoodNames: labStrengthFoods}
	ways := labCall{"find_ways", `{"before":{"day_kcal":1191,"meal_kcal":560},"goal":{"kind":"lighter","plate_id":19},"max_kcal":476,"minimum_kcal":1500,"ways":[{"after":{"day_kcal":1129,"meal_kcal":497},"what":"Fri 1 Jan dinner: swap \"Tomato and cucumber salad with feta\" for \"Garlic green beans\""}]}`}
	got := labReply(t, req, model, labCall{"apply_changes", labFloorRefused}, ways)
	assert.Equal(t, model+labFloorBlock+").", got)

	// When the antecedent does go (a day no result names), what points back
	// to it goes with it, the bare question too.
	got = labReply(t, req, "I didn't halve it, so the plan is unchanged. A lighter option is a swap on Saturday. It adds a weekly energy warning, so I haven't applied it. Do you want that swap?",
		labCall{"apply_changes", labFloorRefused}, ways)
	assert.Equal(t, "I didn't halve it, so the plan is unchanged."+labFloorBlock+").", got)

	// Naming a dish of the plan is free only where no change is told as
	// done, and nothing was saved that could be undone.
	for _, s := range []string{
		`I put the "Garlic green beans" on Friday dinner.`,
		"Friday dinner is the garlic green beans now.",
		"The garlic green beans are on Friday dinner, so you are set.",
		"Tell me if you want to undo it.",
		"I made the change.",
		"Say undo and I will put it back.",
	} {
		got = labReply(t, req, "The plan is unchanged. "+s, labCall{"apply_changes", labFloorRefused})
		assert.Equal(t, "The plan is unchanged."+labFloorBlock+").", got, s)
	}
}

// B4: "Friday is already light at 1191 kcal" was dropped as an invented
// number. It is the day's energy in the plan the turn left as it was, and the
// guard's reason now says it too, with the fact that the user keeps the day so.
func TestLabReply_B4_CurrentValueOfAKeptDay(t *testing.T) {
	t.Parallel()
	model := "I couldn't halve the Friday dinner bowl: that would drop Friday to 998 kcal, below the day's 1500 kcal minimum, so nothing was changed. " +
		"Friday is already light at 1191 kcal, so I can add a food to lift the day instead if you'd like."
	req := RunRequest{
		UserText: "Halve the chicken and rice bowl at Friday's dinner.", FoodNames: labStrengthFoods,
		SystemPrompt: labState("2027-01-01: 1191 kcal | range 1800-2100 | minimum 1500 | cooks dinner"),
	}
	got := labReply(t, req, model, labCall{"apply_changes", labFloorRefusedKept})
	assert.Equal(t, model+labFloorBlock+" than the 1191 kcal you chose to keep).", got)

	// The same sentence with a number of no source is dropped, also on a
	// turn that saved nothing; and "I added" is no true sentence there.
	got = labReply(t, req, "I couldn't halve the bowl. Friday is already light at 1250 kcal. I added an apple instead.", labCall{"apply_changes", labFloorRefusedKept})
	assert.Equal(t, "I couldn't halve the bowl."+labFloorBlock+" than the 1191 kcal you chose to keep).", got)
}

// B2b: "I left Tuesday's cooking-times deviation alone since you chose to
// keep it" was dropped as a cooking claim. It names a rule, not a cooking,
// and Tuesday is the day of the break the user keeps.
func TestLabReply_B2b_KeptBreakLeftAlone(t *testing.T) {
	t.Parallel()
	model := "I swapped Sunday's dinner to a lentil dal, which removes the repeated chicken tikka and keeps the day in its range. " +
		"The week's meat is still well over its limit, and I left Tuesday's cooking-times deviation alone since you chose to keep it."
	block := "\n\n- Sun 3 Jan dinner: \"Chicken tikka traybake with cauliflower and chickpeas\" replaced by \"Red lentil dal with spinach\" (610 → 584 kcal).\n" +
		"- Sun 3 Jan at dinner you cook \"Roast sweet potato wedges\" for Sun 3 Jan dinner; \"Red lentil dal with spinach\" for Sun 3 Jan dinner; the longest recipe takes about 40 min."
	result := labCall{"apply_changes", `{"dry_run":false,"saved":true,"report":{"facts":[` +
		`{"class":2,"kind":"meal","status":"ok","en":"Sun 3 Jan dinner: \"Chicken tikka traybake with cauliflower and chickpeas\" replaced by \"Red lentil dal with spinach\" (610 → 584 kcal).","de":"x"},` +
		`{"class":3,"kind":"cook","status":"ok","en":"Sun 3 Jan at dinner you cook \"Roast sweet potato wedges\" for Sun 3 Jan dinner; \"Red lentil dal with spinach\" for Sun 3 Jan dinner; the longest recipe takes about 40 min.","de":"x"}]}}`}
	req := RunRequest{
		UserText: "Whatever is not right. Make the week as good as you can.", History: labEarlier("Please improve my week", "Whatever is not right. Make the week as good as you can."),
		FoodNames: labStrengthFoods, plan: planNumbers{keptDays: set("Tue")},
	}
	assert.Equal(t, model+block, labReply(t, req, model, result))

	// A day the user keeps nothing on is not backed by the words alone, and
	// a real cooking claim about the kept day stays a cooking claim.
	req.plan = planNumbers{keptDays: set("Mon")}
	assert.Equal(t, "I swapped Sunday's dinner to a lentil dal, which removes the repeated chicken tikka and keeps the day in its range."+block, labReply(t, req, model, result))
	req.plan = planNumbers{keptDays: set("Tue")}
	assert.Equal(t, "I swapped the dinner."+block, labReply(t, req, "I swapped the dinner. Tuesday now has two cooking times, which you chose to keep.", result))

	// After a saved change a goal is no result: only the block tells those.
	req.plan = planNumbers{goals: set("2200")}
	assert.Equal(t, "I swapped the dinner."+block, labReply(t, req, "I swapped the dinner. Sunday now sits right on your 2200 kcal target.", result))
	assert.Equal(t, "I swapped the dinner. Sunday still stays under your 2200 kcal target."+block, labReply(t, req, "I swapped the dinner. Sunday still stays under your 2200 kcal target.", result))
}

// C1: the model's own idea that keeps the rule ("move Wednesday's dinner
// cooking to lunch?") was dropped as a question. Nothing was saved, so it
// may ask. The sentence that counts cooking times for a dish it names only in
// part still goes (R12b): the refused line says the same with the exact names.
func TestLabReply_C1_QuestionAfterARefusal(t *testing.T) {
	t.Parallel()
	why := `it would create a problem on Wed 30 Dec: cooking times per day (2 cooking times, at most 1; already cooking that day: \"Turkey meatballs in tomato sauce with spaghetti\" at Wed 30 Dec dinner)`
	left := `Left out: replacing \"Teriyaki salmon with rice and broccoli\" with \"Chicken tikka traybake with cauliflower and chickpeas\" at Wed 30 Dec lunch (` + why + `).`
	got := labReply(t, RunRequest{UserText: "Add a fresh cooked lunch on Wednesday: cook the chicken tikka traybake fresh at lunch instead of the leftovers.", FoodNames: labStrengthFoods},
		"I didn't make the change. Wednesday already has a cooking time at dinner, and a fresh chicken tikka traybake at lunch would make a second one, over the limit of one per day. "+
			"The program's only fix swaps in beef lasagne instead, which isn't what you asked for, so I left it. Would you like me to move Wednesday's dinner cooking to lunch, or keep the lunch as it is?",
		labCall{"apply_changes", `{"applied":[],"dry_run":false,"saved":false,"refused":"` + why + `","offers":[{"effect":{"day":"Wed 30 Dec","day_kcal_after":2181},"what":"use \"Beef lasagne\" instead of \"Teriyaki salmon with rice and broccoli\" on Wed 30 Dec lunch: the dish you asked for cannot go there","what_de":"x"}],"skipped":[{"op":1,"why":"` + why + `","why_de":"x","en":"` + left + `","de":"x"}]}`})
	assert.Equal(t, "I didn't make the change. The program's only fix swaps in beef lasagne instead, which isn't what you asked for, so I left it. Would you like me to move Wednesday's dinner cooking to lunch, or keep the lunch as it is?\n\n"+
		"- Nothing changed: the plan is as it was.\n"+
		"- Left out: replacing \"Teriyaki salmon with rice and broccoli\" with \"Chicken tikka traybake with cauliflower and chickpeas\" at Wed 30 Dec lunch (it would create a problem on Wed 30 Dec: cooking times per day (2 cooking times, at most 1; already cooking that day: \"Turkey meatballs in tomato sauce with spaghetti\" at Wed 30 Dec dinner)).\n\n"+
		"I can also use \"Beef lasagne\" instead of \"Teriyaki salmon with rice and broccoli\" on Wed 30 Dec lunch: the dish you asked for cannot go there (Wed 30 Dec would then hold 2181 kcal): say so if you want it.", got)
}

// Which ingredient's label to read is asked of every reply about a dish that
// may hold an allergen the household lists (labelNote). After a saved change
// it was dropped as a third sentence, and "before cooking" as a cooking claim.
func TestLabReply_KeepsTheLabelToCheck(t *testing.T) {
	t.Parallel()
	found := labCall{"find_alternatives", `{"alternatives":[{"food_id":9,"name":"Bratwurst with mash","check_label":[{"name":"Bratwurst, raw","allergens":["celery"]}]}]}`}
	saved := labCall{"apply_changes", `{"dry_run":false,"saved":true,"report":{"facts":[{"class":2,"kind":"meal","status":"ok","en":"Fri 1 Jan dinner: \"Beef lasagne\" replaced by \"Bratwurst with mash\".","de":"Freitag, 1. Jan. Abendessen: „Beef lasagne“ ersetzt durch „Bratwurst with mash“."}]}}`}
	for _, c := range []struct{ name, user, two, label, invented, claim, block string }{
		{
			"en", "Please swap the dinner on Friday", "I swapped the dinner. It is a hearty dish.",
			"Check the labels of the Bratwurst for celery before cooking.", "Check the label of the mustard for celery before cooking.",
			"Check the label of the Bratwurst, which you cook twice.",
			"\n\n- Fri 1 Jan dinner: \"Beef lasagne\" replaced by \"Bratwurst with mash\".",
		},
		{
			"de", "Bitte tausch das Abendessen am Freitag", "Ich habe das Abendessen getauscht. Es ist ein herzhaftes Gericht.",
			"Schau auf dem Etikett der Bratwurst nach, ob Sellerie drin ist, bevor du kochst.", "Schau auf dem Etikett vom Senf nach, ob Sellerie drin ist, bevor du kochst.",
			"Schau auf dem Etikett der Bratwurst nach, die du zweimal kochst.",
			"\n\n- Freitag, 1. Jan. Abendessen: „Beef lasagne“ ersetzt durch „Bratwurst with mash“.",
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			req := RunRequest{UserText: c.user, FoodNames: append([]string{"Bratwurst, raw", "Bratwurst"}, labStrengthFoods...)}
			assert.Equal(t, c.two+" "+c.label+c.block, labReply(t, req, c.two+" "+c.label, found, saved), "as the third sentence")
			assert.Equal(t, c.label+c.block, labReply(t, req, c.label, found, saved), "on its own")
			assert.Equal(t, c.block[2:], labReply(t, req, c.label, saved), "no result says the Bratwurst is open")
			assert.Equal(t, c.two+c.block, labReply(t, req, c.two+" "+c.invented, found, saved), "an ingredient no result names")
			assert.Equal(t, c.two+c.block, labReply(t, req, c.two+" "+c.claim, found, saved), "a cooking claim beside the label")

			// The dish was offered in the last turn, this one applies it.
			req.History = []llm.Message{{Role: llm.RoleTool, Content: []llm.ContentBlock{{Type: llm.ContentTypeToolResult, ToolResultContent: json.RawMessage(found.result)}}}}
			assert.Equal(t, c.two+" "+c.label+c.block, labReply(t, req, c.two+" "+c.label, saved), "an offer of the last turn")
		})
	}
}
