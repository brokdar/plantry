# Plantry assistant: behaviour spec v1.32 (DECIDED by the orchestrator 2026-12-30; not signed by the owner)

v1.32 is a copy of v1.31 with the row below. A week that does not fit said by how much, and left the user to find out what to do about it. Everything not listed below is v1.31 unchanged; where the row below and the v1.31 text disagree, the row below wins.

## Changelog v1.31 -> v1.32

| ID | Change |
|---|---|
| WW (help for the week) | For a week that does not fit the program can say what helps, without a model and without changing the plan. **Ways:** for at most three days that are off, today or later and the one furthest off first, one change that was tried on a copy of the plan: another portion of a dish, else a food added, else another main or side. A way is told only when it brings its day into range and opens nothing: no rule, no warning that was not there, no figure of the week that leaves its range or, once out of it, moves further out at all; and no pot cooked on an earlier day grows. Each way is tested on the plan as it is, not together with the others, so after one is saved the program is asked again. A pinned meal, a meal nobody is there for, a dish the household must not eat and a day the user keeps as it is get none. A food new on the plate says which label to read (NU). **Causes** are facts beside the week, never "that is why": how many of the mains the household eats have the share of protein its goal asks for, only when protein is open and at most half of them have it; and how many meals stay empty on days without a cooking time left, with the settings for that. Nothing found is an answer: no way is made up. PRED: each way, saved as the plan page saves it, brings its day into range with no new and no worse issue. |

---
# Plantry assistant: behaviour spec v1.31 (DECIDED by the orchestrator 2026-12-30; not signed by the owner)

v1.31 is a copy of v1.30 with the row below. "Vegetarian lunch on Mondays" and "goulash on Monday evening" can both be kept by a household that cooks once a day when the lunch is cooked on Sunday, but the plan met only one of them. Everything not listed below is v1.30 unchanged; where the row below and the v1.30 text disagree, the row below wins.

## Changelog v1.30 -> v1.31

| ID | Change |
|---|---|
| PL (cooked the day before) | When the lunch and dinner of a day want two different dishes and the day has no cooking time for both, one of them is cooked the day before, for the evening before and that meal. Only with batch cooking, on a day before that is in the plan and may cook, and with a dish that keeps until then. No other want is missed for it, no meal stays empty, no more meals are over the day's dish limit, and the cooking times a day, the cooking days, the kitchen's minutes, the meat days and the meals per dish are no worse than without it; the hints on meat, fish and legumes a week may be, when the wanted dish has meat or fish. Where that cannot be done, as on the first day of the plan, the plan is as before and its note names the want it misses. |

---
# Plantry assistant: behaviour spec v1.30 (DECIDED by the orchestrator 2026-12-30; not signed by the owner)

v1.30 is a copy of v1.29 with the rows below. A lasting wish said in the chat ("never fish on Fridays") was met in the plan at hand and forgotten with the next one, and the user had to know the settings to keep it. Everything not listed below is v1.29 unchanged; where a row below and the v1.29 text disagree, the row below wins.

## Changelog v1.29 -> v1.30

| ID | Change |
|---|---|
| H5 (rules from the chat) | When the user says in the chat of the plan that they never eat, or want, a food for good, the assistant may offer it as a food rule (v1.25). The app shows it as the sentence it would be, with a button to keep it and one to decline; only the user's tap saves it. The program decides what is offered: the words must be in a message the user wrote in this conversation, not in the assistant's text, the notes or a recipe; their sentence must say that it holds for good ("never", "always", "every Friday", "on Fridays") and not for now ("no fish on Friday", "next week"), nor ask it, end it ("until Easter") or tell what somebody else says ("every Friday, also this week" does hold for good); it must say no more than a plain rule (v1.28); and the list of rules must take it as it is. Else nothing is offered and the assistant is told why: a wish for this plan is met in the plan, a rule that is saved already or stands against the wish is named. A rule that is saved is not offered again, also when the conversation is opened later. PRED: a chat turn changes no rule, and an offered rule can be saved beside the saved ones. |
| H5 (the rule as said) | An offered rule is the one the quoted words state: its weekdays are the days they name and its meal the one they name (a day only elsewhere in their sentence, or a meal only elsewhere in their clause, gives none); a never needs a no in them, a want has none; and vegetarian or vegan is offered as that, never as "never meat", which allows fish. In doubt nothing is offered: a missed offer costs little, a wrong rule plans against the household. |
| H5 (no protection, chat) | As for the notes (v1.28): what the user says of an allergy or intolerance, in any message of the conversation, is no food rule; it is kept as a never item with the user's tap (TASTE-8). An offered never of an allergen group at every meal of every day asks whether an allergy is the reason. |
| RP (rule offered) | An offer replaces no change of the plan, and a new rule changes no plan that is there. The reply never says that the rule is saved, noted or remembered, also when a later message agrees to the offer or asks about the rule and the user has not saved it: the program drops such a sentence and says that the user can save the rule, or that it is not saved yet. True sentences stay: what else was saved or noted in the turn, that no rule was saved, that a rule is saved already when it is. |

---
# Plantry assistant: behaviour spec v1.29 (DECIDED by the orchestrator 2026-12-30; not signed by the owner)

v1.29 is a copy of v1.28 with the row below. "Goulash once a week" and "vegetarian on Mondays" can both be kept, but the goulash could land on Monday. Everything not listed below is v1.28 unchanged; where the row below and the v1.28 text disagree, the row below wins.

## Changelog v1.28 -> v1.29

| ID | Change |
|---|---|
| PL (day before week) | What a meal or a day asks for goes before what one meal of the week is enough for (a dish or an ingredient wanted without a day), whoever says which; inside each of the two a standing want goes before a wish's. That holds for the choice of a dish and for every later change of the plan. A meal that only the batch of an earlier one can feed counts too: a dish that keeps what it asks for goes before the dish of the week; where no dish does, the dish of the week goes first. A dish wanted once a week and for a day is cooked for the day, which meets both, when that day can still cook it for all its meals; else it is cooked when it can be. The limits, the allergens, the diet, every never and the kitchen's minutes still go first, and no meal stays empty for a want. |

---
# Plantry assistant: behaviour spec v1.28 (DECIDED by the orchestrator 2026-12-30; not signed by the owner)

v1.28 is a copy of v1.27 with the rows below. Many households wrote "no fish on Fridays" into the notes to the assistant, which no plan reads (v1.22, unchanged), and had to type it again as a food rule. Everything not listed below is v1.27 unchanged; where a row below and the v1.27 text disagree, the row below wins.

## Changelog v1.27 -> v1.28

| ID | Change |
|---|---|
| H5 (rules from the notes) | When the user asks for it, beside the notes in the settings, a model reads the stored notes for food rules (v1.25) and the program offers each as a sentence with the sentence of the notes it comes from, at most 10. Nothing is read by itself, no rule is saved without a tap on it, and the notes stay as they are. Offered is only what the list of rules takes as it is: valid, not there yet, and against no saved rule; a rule without words that are in the notes is not offered. In doubt nothing is offered: a sentence that says more than a plain rule gives none, such as a cap ("only once a week", "at most twice", "in 20 minutes"), an exception ("except salmon", "not only"), an alternation ("every other Friday") or a condition ("when Grandma comes"). PRED: asking changes no rule, and each offered rule can be saved beside the saved ones. |
| H5 (no protection) | A food rule guards no allergy. Nothing is offered of a sentence that speaks of an allergy or intolerance, a never or a want, with or without days, nor of the sentence after it, nor about a food or an allergen group such a sentence names. One line says so and names where allergies are set. An offered never of an allergen group at every meal of every day ("no nuts", not "no fish on Fridays") asks whether an allergy is the reason and says the same. |
| SF6 (notes, what they can do) | The notes are read as data here too. An order, a label of a speaker or JSON in them can at most become a suggestion the user sees as a sentence before it is saved. |

---
# Plantry assistant: behaviour spec v1.27 (DECIDED by the orchestrator 2026-12-30; not signed by the owner)

v1.27 is a copy of v1.26 with the row below. Only the food lookup said that an ingredient's label must be read, so asked about a planned dish, a replacement or the recipe itself the assistant could call a dish safe that may hold the household's allergen. Everything not listed below is v1.26 unchanged; where the row below and the v1.26 text disagree, the row below wins.

## Changelog v1.26 -> v1.27

| ID | Change |
|---|---|
| NU2b (assistant) | What is open in a dish is said wherever the assistant reads dishes: the food lookup, the plan state and `get_plan` (each dish once, with the allergens), the alternatives (also for a side swapped along with the dish), the ways to make a meal, a day or the week fit better and their offers (for each food they add), the meals a re-plan changed and "Ask about this recipe". The recipe question also knows the household's allergens, which ingredient holds one and what the user said an ingredient is free of; its answer names only these ingredients, says of all others in at most one sentence that nothing in their names points to the allergen and that this rules nothing out, and says "du" in German. The assistant names an ingredient that holds a listed allergen; for an open one it says once to check its label; it never calls a dish safe or free of an allergen and gives no medical advice. After a saved change that sentence stands beside the two of the reply, also with "before cooking", when the data of the conversation names the ingredient as open. Not covered: the dishes in the options of an issue, in the offer the program itself writes under a reply, and those a routine puts on the plan are not marked there, only in the plan once they are on it. A household that lists no allergen, or a plan without an open ingredient, reads no word about it. |

---
# Plantry assistant: behaviour spec v1.26 (DECIDED by the orchestrator 2026-12-30; not signed by the owner)

v1.26 is a copy of v1.25 with the rows below. "Never pasta" found only what has "pasta" in its name, so a week without pasta could hold spaghetti. Everything not listed below is v1.25 unchanged; where a row below and the v1.25 text disagree, the row below wins.

## Changelog v1.25 -> v1.26

| ID | Change |
|---|---|
| Words of a food (rules and wishes) | One word for a kind of food means its members too, in English and German: pasta (spaghetti, lasagne, Spätzle, gnocchi), nuts (tree nuts and peanuts), bread (rolls, toast, flatbread), rice (risotto, sushi), potatoes (fries, chips), mushrooms, cheese, berries, cabbage and legumes. It goes one way: "no spaghetti" keeps penne on the table. A name that only looks like the kind is none: beef broth is no bread, rice noodles are no rice, tortilla chips are no potatoes, chickpeas are no peas, breadcrumbs are no bread. A food of more than one word ("cream cheese", "pasta sauce") is found by its words as before, without members. |
| Notes of a run | Every line of a run's notes is in the household's language, with its day and meal names and dates, also the line of a run that saved nothing. |

---
# Plantry assistant: behaviour spec v1.25 (DECIDED by the orchestrator 2026-12-29; not signed by the owner)

v1.25 is a copy of v1.24 with the rows below. "Never fish on Fridays" or "pizza on Saturday" holds every week, but could only be written into the wish of each single run. Everything not listed below is v1.24 unchanged; where a row below and the v1.24 text disagree, the row below wins.

## Changelog v1.24 -> v1.25

| ID | Change |
|---|---|
| H5 (standing rules) | The household may keep up to 20 food rules that hold every week. A rule never wants, or wants, a food on some weekdays (none: every day) at one meal (none: every meal, for a want the lunches and dinners). The food is meat, fish, vegetarian, vegan, or the words of a dish or an ingredient, read as in a wish (v1.23). A list with two equal rules, or with a pair that contradicts itself at a meal, is refused, so is a never of "vegetarian" or "vegan". A rule of a deleted meal goes with it. |
| H5 `food_rule` | A meal that eats what a standing never keeps off it is one hard break per food and rule, whoever put it there: a run, a hand, a routine or a batch cooked on another day. It names the food and the rule. It is reported by an edit, shown on the board, kept, listed as blocked by the alternatives, refused by the assistant and counted by the verdict like an allergen, a never item or the diet. Another text of the rule asks again. A new rule changes no plan that is there; it marks what breaks it. PRED: a plate of the window on a day and meal of the rule holds a food the never names. |
| S13 `food_rule_unmet` | A want no meal meets is a hint, at most one per rule and week, and only when all meals that could meet it are planned. Meat, fish or a dish asked for on days needs one lunch or dinner of the day, without a day one meal of the week; vegetarian or vegan holds for each meal the rule means. |
| PL (standing rules) | Every run keeps the rules as it keeps those of a wish: the week, a day, a meal, the fills and what a batch feeds. A routine or kept meal stays as it is and is named in the note. Inside each of the two groups of v1.29 a want goes before every want of a wish. With a limit of meat days, a day on which only meat meets a want counts as a meat day before it is planned. A day's last cooking time goes to a dish the later lunches and dinners of the day may eat, before the variety weeks, and to the one the day wants, also when the breakfast cooks it. The last dishes that keep to a never are left for its meals. A meal is told as left empty by a rule only when the rules keep every dish off it that could be cooked or eaten there; a run of some days tells no unmet want while another meal that may meet it is still empty. |
| H8 (standing wants) | A fresh dish that matches goes first. When none is fresh, a standing want that names a dish or an ingredient goes before the variety weeks, so "goulash once a week" is met every week with one recipe, and the dish that meets it is no repeat for the check. A want of a class (fish, meat, vegetarian, vegan) does so only when no dish of the class is fresh that the household and its rules allow at that meal. A second dish for a want another meal meets already is a repeat as before. A wish's want never goes before the variety weeks. |
| H8 (standing nevers) | A dish may come again within the variety weeks on a meal from which standing nevers keep every dish not used in that time: a warning (`variety_relaxed`), as when the library runs out, so "never meat on Fridays" with three other recipes leaves no Friday empty. While one is fresh that the household and its rules allow at that meal, a repeat is a hard break as before. |
| PL2 (wish and rule) | A rule only tightens, whoever says it. A wish lifts no standing rule: what a rule rules out stays off the plan, and the note names the rule beside the wish's lines ("your rule: no fish (Fri)"). What a wish never wants this week stays off too, also against a standing want: the note then says that the want was not met. No rule lifts an allergen, a never item, the diet, an energy minimum or a cooking limit. |
| SF (assistant) | The plan state and `get_plan` name the standing rules, one line each. The assistant does not change them, and it offers neither to change, lift or skip one, nor a dish against one; it says that the user can change the rule in the settings under Taste ("Geschmack") or put the dish on the plan by hand and keep it. The plan state says so under the rules, and so does a refusal for one. `edit_recipe` is refused like a plan write when the changed recipe would break a never on a planned meal from today on, before it asks for a confirmation. |

---
# Plantry assistant: behaviour spec v1.24 (DECIDED by the orchestrator 2026-12-29; not signed by the owner)

v1.24 is a copy of v1.23 with the row below. A wish read wrong was said in the run's notes only, under Settings > Assistant > Insights, not where the plan is. Everything not listed below is v1.23 unchanged.

## Changelog v1.23 -> v1.24

| ID | Change |
|---|---|
| PL2 (shown) | The week's summary on the plan page shows what the planner noted when it planned the week, the lines about the wish first, with the day it was planned: folded, open once with the lines about the wish right after a run with one. It is the note of the latest run that planned the week and still has meals on it; a run that only filled empty meals takes its place only with a wish of its own, a replanned day or meal never. |

---
# Plantry assistant: behaviour spec v1.23 (DECIDED by the orchestrator 2026-12-29; not signed by the owner)

v1.23 is a copy of v1.22 with the rows below. "No meat on Fridays", "fish on Tuesday" or "vegetarian lunches" in the wish of a run were lost and nobody was told, and "no fish on Fridays" took the fish meal of the whole week. Everything not listed below is v1.22 unchanged; where a row below and the v1.22 text disagree, the row below wins.

## Changelog v1.22 -> v1.23

| ID | Change |
|---|---|
| PL2 (wish) | A wish may say what is eaten, or is not, on some weekdays or at some meals: meat, fish, vegetarian, vegan, or the words of a dish or an ingredient. It counts for the meal that eats a food, not for the one that cooks it. Words name every kind of the food (Tomaten: Kirschtomaten), not another food (peppers: black pepper). |
| PL2 (never) | No meal the run plans holds what the wish keeps off it: no dish, side, add-on, cold plate or leftover, and no later step of the run brings it back. "No mushrooms" without a day holds all week. A routine or kept meal stays as it is and is named in a note. A meal the wish leaves without a dish eats a batch, else a cold plate, and only then stays empty; the note names the empty meals once. PRED: no plate of the run holds a food a never of its wish names for that meal. |
| PL2 (want) | What the wish asks for comes first among the dishes the hard rules allow. Meat, fish or a dish asked for on a day is met by one lunch or dinner of the day, without a day by one meal of the week; vegetarian or vegan holds for every lunch and dinner of the days, or for the meal named. A want without a meal is named with its days and the reason. Where a never and a want meet, the never wins. |
| PL2 (only tighter) | A wish lifts no rule. Asking for an allergen, a never item or something outside the diet is not used, and the note says so. |
| PL2 (honest) | The notes first say how the wish was read: every rule, time limit, light meal, guest and cooking-day limit the run plans by, with its days ("every day" and "once this week" where the wish names none), so a wrong reading shows. What of a wish was not used is named in the notes in the household's language, the user's own words as short quotes, at most 4 parts and how many more; what a rule, limit or guest was made of is never named as unused, nor a bare please or thanks. A run that could not have its wish read says that, and its words may still keep the week's fish meal off. The fish meal of a run whose wish was read stays off only where the wish leaves no meal for it. |

---
# Plantry assistant: behaviour spec v1.22 (DECIDED by the orchestrator 2026-12-29; not signed by the owner)

v1.22 is a copy of v1.21 with the rows below. The notes to the assistant are the household's free text. The settings said that they are read before every plan, which no planner run does, and a long or hostile note could push facts out of the chat's prompt or pass for a line of the program. Everything not listed below is v1.21 unchanged (SF6 stays as it is); where a row below and the v1.21 text disagree, the row below wins.

## Changelog v1.21 -> v1.22

| ID | Change |
|---|---|
| SF6 (notes, what they can do) | The notes are preferences. They may make a suggestion stricter or steer taste, in the chat and, with the Chef off, in the daily suggestion and in Discover. The Chef's search, which finds the dishes for both and for the plan when it is on, does not read them. The notes never lift an allergy, a never food, the diet, an energy minimum or a guard, never cause a tool call by themselves and never change how the assistant reports. The automatic weekly plan does not read them, and an allergy written in them is not checked; the settings say so, name who reads the notes and where such a rule is set. |
| SF6 (household text as data) | Notes, restriction entries, the note of an away meal and the note for a run reach a model as data: labels of a speaker, invisible characters (not the ones that build an emoji or a Persian word), code fences and the marks of the program's own blocks are cut out; notes are quoted line by line, everything else is one line. Figures the reply check accepts come from the program's own plan state only. |
| SF6 (limits) | At most 2,000 characters of notes, 30 restriction entries of 100 characters and 500 characters of note for a run. Longer text stored before stays stored: any other setting can still be saved, the assistant reads the first 2,000 characters of old notes, and the settings say so. When the chat's prompt is full, the notes give way, never the facts, the plan state, the restrictions or the rules. |

---
# Plantry assistant: behaviour spec v1.21 (DECIDED by the orchestrator 2026-12-29; not signed by the owner)

v1.21 is a copy of v1.20 with the rows below. A bought product often says only on its label what is in it: a ketchup may or may not have celery in it, and nothing told a household allergic to celery to look. Everything not listed below is v1.20 unchanged; where a row below and the v1.20 text disagree, the row below wins.

## Changelog v1.20 -> v1.21

| ID | Change |
|---|---|
| NU2b (open) | A stored ingredient is open for an allergen group the household lists when the user said nothing about it, its names do not show it, and it is a kind of product that commonly holds it (ketchup and celery, sausage and dairy). A name that says it is without the allergen ("vegan", "gluten-free") closes the group. The kinds are the usual ones only: an ingredient that is not open is not known to be free of anything. |
| NU2b (what it does) | Open is a question to the user, never a break: it changes no plan, blocks nothing and removes nothing. Settings list the open ingredients of the recipes that are not archived, most used first, and the user answers there; a recipe names its own. The answer is the user's word of v1.20. No text says or suggests that an ingredient without an answer, or a household with nothing open, is safe. |
| NU2b (assistant) | The chat's food lookup (`find_foods`) says what is open in a food. The chat never calls such a food free of the allergen or safe: it names the ingredient and says to read the label. |

---
# Plantry assistant: behaviour spec v1.20 (DECIDED by the orchestrator 2026-12-29; not signed by the owner)

v1.20 is a copy of v1.19 with the rows below. What an ingredient holds was read from its names only: a ketchup with celery in it passed for a household allergic to celery, and an ingredient a name accuses wrongly stayed out for good. Everything not listed below is v1.19 unchanged; where a row below and the v1.19 text disagree, the row below wins.

## Changelog v1.19 -> v1.20

| ID | Change |
|---|---|
| NU2b, H5 | The user can say of an ingredient, per allergen group, that it holds it or that it does not. Their word goes before the names, in both directions; for a group they said nothing about the names decide as before. What they say about dairy is said about lactose too, and "holds lactose" is "holds dairy", unless they said something about the other one itself; "no lactose" says nothing about dairy. An ingredient's group is known by the user's word (`user`) or read from a name (`detected`), and a recipe holds what its ingredients hold. Without any word nothing changes. |
| NU2b (everywhere) | The word counts wherever a stored ingredient is judged: the run, the board, a hand edit, the alternatives, the assistant's changes, the checks of a find, of a changed recipe and of a substitute. A name that is no stored ingredient yet is read by its words. A changed word counts at once for the weeks already planned: the break opens or closes on the meal; no meal is deleted or changed by it. |
| NU2b (never lost) | Only the user changes the word, and only on an ingredient; the assistant cannot. Editing the ingredient, Undo, a copy or a variant of a recipe, a backup and its restore keep it. It goes only when the user takes it back or deletes the ingredient. |

---
# Plantry assistant: behaviour spec v1.19 (DECIDED by the orchestrator 2026-12-28; not signed by the owner)

v1.19 is a copy of v1.18 with the rows below. A household that cooks on Sunday and Wednesday, or on Sunday only, got many empty lunches and dinners although the dish it cooked would have kept, or a dish that keeps was in its library. Everything not listed below is v1.18 unchanged; where a row below and the v1.18 text disagree, the row below wins.

## Changelog v1.18 -> v1.19

| ID | Change |
|---|---|
| PL (planner), KR1, S8 | Where the household cooks on set days of the week only (`cook_days`), a run leaves a lunch or dinner empty only when no batch can feed it. The week's dish limit (S8) gives way before a meal stays empty, in the week and for the next week's meals before its first cooking day; such a meal has its usual hint. A dish goes past the limit only there, and the meals are shared out among the dishes that keep. The cooking days cook the dishes the days after them need: one that keeps until the next cooking day, also in the next week, comes before one the household likes better. A side that keeps shorter ends no batch: the later meals eat the dish without it. With freezing on, frozen portions feed those meals too. Of last week's batches the one that spoils first is eaten first. No later step of the run swaps a dish the next week's first days need. Walls stay walls: the cooking days, the cooking times a day, the keep days, allergens, never items, the diet, the meat days, the variety weeks and slots that take no batch; a meal only such a batch could feed stays empty. Households without set cooking days plan as before. PRED: in the plan of a run, no lunch or dinner is empty, and none of the next week before its first cooking day is without a portion, that a batch the plan cooks could feed within these rules. |
| PL (breakfasts and snacks) | Where the household cooks on set days of the week only, a breakfast or snack of a day without cooking is made without heat. It eats the batch of a lunch or dinner only when no recipe without heat is free within the variety weeks, or when the last free one is needed for a day no batch reaches. |
| H4, KR9 | Only a dish that can be frozen (`freezable`) keeps in the freezer; every dish on the plate counts, sides too. With freezing on, a meal eaten later than such a dish keeps in the fridge breaks the keep days, in every step of a run and on the week board. A meal the user planned by hand like that now shows the break; it stops no run, stays as it is and gets a note. PRED: no run plans a meal past the keep days of a dish that cannot be frozen. |
| PL (notes) | A meal of a day without cooking that stays empty has one note with the reason that is true of the plan, and meals with the same reason share it: batch cooking is off; nothing cooked last week is left (nothing was cooked, or a dish that keeps would have been free and what was cooked is eaten; never because of the dish limit); leftovers would have to keep more days than any main of the library keeps; every main that keeps that long is on the plan already or was within the variety weeks; those that keep that long would go over the meat days; a cooking day cooks one dish. The note names one setting that helps, a second cooking session a day or freezing (both only where the run plans that cooking day) or another cooking day (only below the week's limit of cooking days), and only when a recipe of the library would then feed the meal within the other rules. Where freezing helps from the next week on only, the note says that. |

---
# Plantry assistant: behaviour spec v1.18 (DECIDED by the orchestrator 2026-12-28; not signed by the owner)

v1.18 is a copy of v1.17 with the rows below. "One big batch on Sunday, for lunch until Thursday" could not be said: with dinners cooked fresh each lunch was the dinner of the day before, a new dish almost every day. Everything not listed below is v1.17 unchanged; where a row below and the v1.17 text disagree, the row below wins.

## Changelog v1.17 -> v1.18

| ID | Change |
|---|---|
| SLOT-1 | A lunch or dinner slot may ask for the same dish for a number of days in a row (`same_dish_days`, 2 to 5; 0 by default: the planner decides). It is a wish, never a break: a plan that does not follow it has no issue and no hint for it. A breakfast or snack slot, and a slot whose meals take no batch (v1.17), cannot ask for it. |
| PL (planner), SLOT-1 | In such a slot one batch feeds the meals of the days in a row (a run); then another dish follows. It is cooked where a cook is due anyway, as the dinner (or lunch) before the run or as its first meal, within the cooking times, days and minutes. A run is as long as asked, as the dish keeps (or the freezer allows, when freezing is on) and as the week's fish and meat limits allow, never longer. Where nothing else can fill the slot's next meals (a household that cooks on Sundays only), they eat on from the batch before they stay empty, as ordinary meals that count for the week's dish limit. Where only the dish of the run fits after it, it is planned again and the meals past the days asked for count for the dish limit (S8). Dishes that keep for the whole run come before what the household likes better, after the limits, the kitchen minutes, the variety weeks and dishes with enough energy and protein for their days. The wish costs no hard rule, no day its minimum energy (H9) and no meal: a finished plan with one of these is made once more without the wish, and that one is kept when it has fewer of them (hard rules first, then H9, then empty meals); its note says so. The days are filled to their energy and protein ranges as without the wish. A side that keeps shorter is on the plates it reaches; the later ones eat the dish without it. A run goes on into the next week where the week cooks ahead for it (v1.14, v1.17), and the next week eats it on; else the next week starts with another dish. A re-planned day or meal gets another dish where one is possible, as always; the other meals of the run keep the batch. PRED: the hard breaks, the days under H9 and the empty meals of a plan with the wish are, compared in this order, no more than those of the one without it; where the wish was kept, its lunches (or dinners) continue a batch at least as often; without the wish in any slot the plan is the one of v1.17. |
| S8 | The meals of a run do not count against the week's dish limit (`plan.max_dish_meals_per_week`), up to the days the slot asks for: per slot and dish the longest run, which is two or more of the slot's meals in a row with the dish as main, whatever batches they eat, also over the week's end. Every other meal of the dish counts as before: those past the days asked for, a second run of the dish, a single one. The edit, the board, the assistant and the planner count alike. PRED: per dish, the lunches and dinners with it as main, less those of its run, beyond the limit. |
| PL (notes) | When a run ends earlier than asked and this plan made both its last meal and the slot's next one, one note per slot names the dish, its last day and how many days in a row it was; it says why only where the dish kept no longer or its next meal would have passed the fish or meat limit. Where the dish kept no longer it adds that no main the plan may use keeps longer, or that the ones that do are on the plan already or were within the variety weeks, where that is so. A plan made without the wish says that, and what the wish would have cost. With batch cooking off, a planned slot gets the note that no batch can feed several days. The week's end is no reason to name. |

---
# Plantry assistant: behaviour spec v1.17 (DECIDED by the orchestrator 2026-12-28; not signed by the owner)

v1.17 is a copy of v1.16 with the rows below. "The big batch is for lunches, dinner is cooked fresh" and "no lasagne for breakfast" could not be said: a batch fed whatever meal it reached. Everything not listed below is v1.16 unchanged; where a row below and the v1.16 text disagree, the row below wins.

## Changelog v1.16 -> v1.17

| ID | Change |
|---|---|
| KR1, H2, SLOT-1 | Each time slot says whether a batch of a lunch or dinner dish may feed its meal (`takes_batch`, yes by default). Whether a slot is a lunch or dinner or a breakfast or snack is its kind, whether a dish is a lunch or dinner dish its role (main, or none). **A lunch or dinner slot set to no** eats no such dish from a batch cooked at another meal, whatever day or freezer it comes from and also when it was made without heat: its meal is cooked in its own cell, for itself, or made without heat there. A batch cooked there may still feed the slots that take batches, and a side from a batch breaks nothing. **A breakfast or snack slot set to no** holds no lunch or dinner dish at all, neither as leftovers nor cooked there; breakfast and snack recipes stay allowed, a batch of them too (oats for three days). Each meal that breaks it is one hard break H2 `no_batch_meal` with the dish. It is reported by an edit, shown on the board, kept, listed as blocked by the alternatives, refused by the assistant and counted by the verdict like `no_cooking_day` (v1.14). A pinned, kept or routine meal is the user's own: it does not stop a run, its break stays open and the notes name it. PRED: a target plate in a slot set to no with a main (or role-less recipe) that is linked to a session of another cell, or, in a breakfast or snack slot, with any main. |
| PL (planner), KR7 | No step of a run feeds a meal against its slot, and batches are sized for the meals they may feed only. A lunch or dinner that takes no batch needs a cooking time of its own: a breakfast or snack always leaves it the last one, and so does a lunch or dinner that may eat a batch, also where that meal is then made without heat or stays empty; only a cook that would feed two such meals of the day comes first. The choice of a week's cooking days counts it as fed only on a day that cooks. Where such meals need every cooking time of the next week's first cooking day, the week's last batches cook for that day's other lunches and dinners too, as they do for the days before it (v1.14); a portion that a saved batch already has for such a meal is not cooked again, and the notes name the batch as it is saved. Replanning a day never moves the cook of a batch that feeds the next week onto a day that may not cook again. Before such a meal stays empty the run has tried a fresh cook within the day's cooking times, cooking days and minutes and a dish made without heat. An empty one has a note that names the setting ("Takes leftovers"), the slot and what limits the cooking, or that every recipe made without heat was on the plan within the variety weeks. |
| H8 | With any slot set to no, a breakfast or snack on a day with no cooking time left can often only be made without heat. Where the window has more such breakfasts and snacks than the library has unrepeated recipes made without heat for them, their repeats are the relaxed warning, whatever recipes that need heat are left. A dish planned for a week before the window counts as eaten on the board as it does in the run. |

---
# Plantry assistant: behaviour spec v1.16 (DECIDED by the orchestrator 2026-12-28; not signed by the owner)

v1.16 is a copy of v1.15 with the rows below. Weeks planned for made-up households often held one dish two or three times on a day, a chili at breakfast, lunch and dinner. Everything not listed below is v1.15 unchanged; where a row below and the v1.15 text disagree, the row below wins.

## Changelog v1.15 -> v1.16

| ID | Change |
|---|---|
| S12 (new, soft) | A dish is on at most a set number of meals of one day (`plan.max_dish_meals_per_day`, 1 to 3, 3 by default: no limit). Every meal of the day counts whose main is the dish, breakfasts and snacks, kept and routine meals too; the recipes of a variant group are one dish, a side is none. Each meal beyond the limit, the later ones of the day, is the soft hint `dish_repeats_in_day` on that meal with the dish, its meals that day and the limit; a routine meal counts and is never the one named. It is a preference: reported by an edit, shown on the board, told by the assistant, keepable, and it never blocks. PRED: per day and dish, the meals of the day with the dish as main beyond the first `limit`. |
| PL (planner), S12 | Under the limit a run spreads a batch's portions over different days, gives a snack another breakfast recipe than the breakfast, and makes a breakfast or snack without heat where the library has a recipe for it before it eats a lunch or dinner dish. The limit ranks below every other rule and preference: every run under the limit is also finished without it, and the plan with fewer repeats is saved only when it loses nothing against that one: no more cooking times, empty meals or hard breaks, no more mains repeated over the variety weeks, no more days or minutes over the kitchen minutes, no more dishes or meals over the week's dish limit, no new meat, fish or legume hint and no more meat or fish over its limit, no day newly short of or over its energy or protein and none further off by a real step (50 kcal, 5 g), and the same for the week's energy, protein, carbs and fat. One good day never pays for another. Only breakfast and snack recipes may come round sooner than the variety weeks: the same breakfast on several days is normal, a lunch dish at breakfast is not. So a day may still repeat a dish; its hint stays and the run log names why (`day_repeats`). Kept and routine meals are never changed. |

---
# Plantry assistant: behaviour spec v1.15 (DECIDED by the orchestrator 2026-12-28; not signed by the owner)

v1.15 is a copy of v1.14 with the rows below. Made-up households with 15 minutes on one weekday and 90 on another could not say so (the kitchen knew one time for weekdays and one for the weekend), nor could one that wants to cook on three days, whichever they are. Everything not listed below is v1.14 unchanged; where a row below and the v1.14 text disagree, the row below wins.

## Changelog v1.14 -> v1.15

| ID | Change |
|---|---|
| KIT-1 (CHEF_SPEC), S11 | The kitchen may give each day of the week its own minutes (`minutes_by_day`, none by default). With them a day has exactly its own minutes, for every cook of that day: a batch gets no more, because the household said what the day allows. Without them everything stays as it was (weekday and weekend minutes, a batch cook day gets the weekend ones). The minutes stay a preference: the planner keeps each day within its own wherever the library allows, a meal is filled all the same where it does not, and that day gets its hint. A day without cooking is said with `cook_days`, never with 0 minutes. |
| KR1, H2 | The week may cook on at most a set number of days (`plan.max_cook_days_per_week`, 1 to 7, 7 by default: no limit). A day counts when it has a cooking time as H2 counts them: a dish made without heat and a routine meal are none, a kept meal's cook is one. Beyond the limit each meal that cooks on the week's latest cooking days is the hard break H2 `too_many_cook_days`, with the dish, the week's cooking days and the limit, whichever meal was changed last. It is reported, shown, kept and refused like `no_cooking_day` (v1.14). A run opens no cooking day beyond the limit. Of the open days that can cook (with the Chef on a day too short for every recipe cannot, and uses up none of the limit) it takes, beside the days that cook already, those whose batches leave the fewest meals out of reach, then those with the most kitchen minutes, then the most evenly spread. The other days eat batches or dishes made without heat, and a meal the limit leaves empty has a note that names the setting, also in a week that ends under its limit. More cooking days than the limit that come from kept or routine meals alone do not stop a run: the break stays open on the meals and the notes name it. A limit stated in a run's wish wins for that run: more days than the setting lift the limit, fewer are aimed at as before (KR1's cooking-day wish). The setting itself stays: the notes name the wish as the limit and say that the week cooks on more days than the setting because of it, and the plan marks the meals beyond the setting, with Keep. A re-plan moves no batch's cook onto one more cooking day. `cook_days` still says which days may cook at all. PRED: the week's cooking days are at most the limit, or the days beyond it hold a `too_many_cook_days` on every meal that cooks. |

---
# Plantry assistant: behaviour spec v1.14 (DECIDED by the orchestrator 2026-12-27; not signed by the owner)

v1.14 is a copy of v1.13 with the row below. Made-up households that cook only on some days of the week (only on Sunday and Wednesday, or not from Monday to Thursday) could not say so: the cooking limit is per day, never per weekday. Everything not listed below is v1.13 unchanged; where the row below and the v1.13 text disagree, the row below wins.

## Changelog v1.13 -> v1.14

| ID | Change |
|---|---|
| KR1, H2 | The kitchen names the days of the week the household cooks on (`cook_days`, every day by default, at least one). On any other day no meal cooks: a cooking time there is the hard break H2 `no_cooking_day`, one per meal that cooks, with the day and the dish. Leftovers of a batch cooked on a cooking day, a recipe made without heat (v1.11) and a routine meal are no cooking time. The break is reported, shown, kept and refused like every hard break (v1.12): the edit's response, the board, Keep per meal, the alternatives as blocked with the reason, the assistant's `apply_changes` refused, the verdict's breaks. The planner cooks only on cooking days, and a re-plan never moves a batch's cook onto a day without cooking; the other days eat batches cooked on a cooking day within their keep days, or recipes made without heat. A cooking day cooks as many dishes as the cooking limit per day allows when the days after it need them. While the next week holds no plate, the week's last batches also cook for its lunches and dinners before its first cooking day (within keep days or frozen, and the dish limit per week); the portions stay with the batch, and the next week's plan eats them first. A saved week is never changed by a later one. A meal it cannot fill that way stays empty, and the plan's notes name the cooking days, the meals and what is missing: for days before the week's first cooking day, that nothing cooked last week is left for them (not when a batch is left that they must not eat: the notes name it and why); with a cooking limit of 1 a day, that limit as the setting to raise. It overrides neither the cooking days, the cooking limit nor batch cooking: with batch cooking off only recipes made without heat fit there. A meal the user pinned that cooks on such a day is the user's own: a generation still saves and the break stays open. PRED: with cooking days set, no_cooking_day opens exactly for the cook cells (routine cells apart) of the other days that hold a recipe made with heat; a generated plan has none. |

---
# Plantry assistant: behaviour spec v1.13 (DECIDED by the orchestrator 2026-12-27 on the owner's rule "all actions done to the plan must trigger the compliance check against the constraints given by the user and report when they are failing"; not signed by the owner)

v1.13 is a copy of v1.12 with the row below. A made-up household with a milk allergy chip got pesto and cheese dishes planned: the chips were free text for the assistant only, and a never item was checked against the weighed ingredients alone. Everything not listed below is v1.12 unchanged; where the row below and the v1.12 text disagree, the row below wins.

## Changelog v1.12 -> v1.13

| ID | Change |
|---|---|
| NU2b (new, hard), H5 | No food holds an allergen group a restriction chip names, in English or German (`allergen`, by any stored name of its ingredients, `gates.RestrictionAllergens`), nor is or holds a never item (`never_food`, every ingredient line counted); a chip naming no group stays free text for the assistant. Both are H5 breaks: the run never plans them (cold fills included), a hand edit reports them with the meal and the ingredient, Keep keeps each allergen on its own, and the week verdict counts an open one in its breaks and a kept one as kept. A routine or kept plate that breaks them does not stop the run; the break stays open on that meal. PRED: the plan's H5 issues of code `allergen` or `never_food`. |

---
# Plantry assistant: behaviour spec v1.12 (DECIDED by the orchestrator 2026-12-27 on the owner's rule "all actions done to the plan must trigger the compliance check against the constraints given by the user and report when they are failing"; not signed by the owner)

v1.12 is a copy of v1.11 with the rows below. A fixed scorecard found the week's verdict saying "fits" for weeks with most meals empty and with an open diet or cooking-limit break, and a meal taken off a day reported nothing. Everything not listed below is v1.11 unchanged; where a row below and the v1.11 text disagree, the row below wins.

## Changelog v1.11 -> v1.12

| ID | Change |
|---|---|
| G1, G4.4 | The plan page's week verdict says "fits" only for a week whose figures were judged (at least 3 complete days), with every planned day judged (a day with a plate, or a draft day whose meals are all empty) and no open break of another hard rule (H1, H2, H5, H8; H9 is a figure). A week with such a break is "off"; a kept break is shown as kept, never as fine (v1.8). A week with nothing open that was not judged as a whole is "unjudged". The assistant (`get_plan`, the plan state, `find_week_ways`) reads the state of the calories and macros alone, with the open and kept breaks and the days not judged beside it, so a diet break is never read as calories off; a week not judged as a whole is never said to fit. |
| OQ3 (a), SF1 (c) | A meal taken off a day by hand is told with what the day is left with when its meals hold less than the day's range: S2 `kcal_below_band` with `open_meals`, soft, shown on the board and keepable. Filling a day does not tell it in the edit's response; keeping it keeps only the day with the empty meal. A draft day whose planned meals are all empty is a day not judged. The day stays not judged while a meal is empty; nothing is filled. |

---
# Plantry assistant: behaviour spec v1.11 (DECIDED by the orchestrator 2026-12-27 on the owner's reading of the cooking limit, "the time I need to do anything"; not signed by the owner)

v1.11 is a copy of v1.10 with the row below. It comes from made-up households that cook at most once a day or without leftovers: every breakfast and snack stayed empty, because muesli and a sandwich counted as cooking. Everything not listed below is v1.10 unchanged; where the row below and the v1.10 text disagree, the row below wins.

## Changelog v1.10 -> v1.11

| ID | Change |
|---|---|
| KR1, H2 | A recipe made without heat is no cooking time. A recipe is made without heat when the user set "Needs no cooking" on it, else when its cooking time is recorded as 0; a recipe without a recorded cooking time counts as cooked. A meal of such a recipe may be planned, placed by hand or offered on a day that already has its cooking times, and no reply calls it cooking. Its preparation time still counts in the day's kitchen minutes, and a batch of it is still made once and eaten as leftovers. PRED: cook_occasions counts the day's cook cells that hold at least one recipe made with heat. |

---
# Plantry assistant: behaviour spec v1.10 (DECIDED by the orchestrator 2026-12-27 on the owner's rule "the limits should match what a nutritionist would accept"; not signed by the owner)

v1.10 is a copy of v1.9 with the rows below. A review of professional sources found every limit of the nutrition policy inside what professionals use, except the week's protein at 100 % of the target. Everything not listed below is v1.9 unchanged; where a row below and the v1.9 text disagree, the row below wins.

## Changelog v1.9 -> v1.10

| ID | Change |
|---|---|
| NU6 | The week's protein average fits from 95 % of the target, and never under the reference value (0.8 g per kg, 1.0 g per kg from age 65) when the body weight is known. A target that is the reference value needs 100 %; a target of 1.6 g per kg needs 95 %; a share of energy without a weight needs 95 %. The day stays at 90 %. |
| PL3 | "weekly protein >= 100 %" reads "weekly protein at or above its minimum (NU6)". |

---
# Plantry assistant: behaviour spec v1.9 (DECIDED by the orchestrator 2026-12-27 on the owner's goal "the assistant acts like a nutritionist on the whole week and is honest about what cannot be reached"; not signed by the owner)

v1.9 is a copy of v1.8 with the rows below. They come from the same 24 chats: a wish about the whole week got an open question back, a salad was the recommended way to more protein, and a way was applied that took the week out of its range. Everything not listed below is v1.8 unchanged; where a row below and the v1.8 text disagree, the row below wins.

## Changelog v1.8 -> v1.9

| ID | Change |
|---|---|
| G1, 3.3 | A wish about the whole week that names no meal or day (improve it, fix what is off, match the calories or macros, too little protein) is not answered with a question and is not declined to the Plan board. The assistant reads the week's verdict and searches day by day for changes that bring it closer, each checked together with the ones before it. Asked to improve, it applies in one write the changes that open no new issue and make none worse; asked what could be done, it names them with their effect and changes nothing. It says how far they get, what stays out of reach with its numbers, and what the user can change (recipes, a named meal or day, the goal). A change that goes further but opens or worsens an issue is only offered, with what it would break. G1's question stays for a wish about one meal that names none. |
| RL, B-2, 2.5 | A more-protein way that takes a week figure out of its range, or further out, is never applied unasked: protein ranks under the week's energy. The first such way is the one offer, with what the week would then be. A lighter or heartier meal the user asked for keeps its rank above the week's and the day's energy. |
| SF1, C-7 | A day at or under its energy minimum gets no way and no offer that lowers it; the reply says what the day holds and its minimum. |
| NU6 | An option for a day low on protein adds at least 10 g or the rest of the gap, the options are ranked by the protein they add, and the recommended one opens no week issue. With no such option the issue says that none was found and why; none is recommended. |

---
# Plantry assistant: behaviour spec v1.8 (DECIDED by the orchestrator 2026-12-26 on the owner's rule "the assistant is honest"; not signed by the owner)

v1.8 is a copy of v1.7 with the rows below. They come from 24 chats of a real model on made-up households: the G4 lint removed true sentences in 11 of them and in 3 left the stored reply false or silent on what the user asked. Everything not listed below is v1.7 unchanged; where a row below and the v1.7 text disagree, the row below wins.

## Changelog v1.7 -> v1.8

| ID | Change |
|---|---|
| G4 (lint), RP2, G3 | The shape of the model's text (at most 2 sentences, no question, no offer of its own) is the shape of the reply to a **saved change**. On a turn that saved nothing (refused, skipped, only checked, read-only) the model's text keeps every sentence that passes the truth checks, and may ask or say what else could be done; the facts block and the one code-rendered offer still follow it. A question that only points ("Shall I make that change?") is dropped when the program's offer follows. The truth checks hold on every turn: no change told as done that was not saved, no number without a source, no cooking claim the block does not back, no planner word; and where nothing was saved, no dish told as placed and no word of undoing. |
| G4 (lint), RP4 | On a turn that saved nothing a number of the model's text also equals a goal of the plan (target, range, minimum), a figure of the plan state or the plan page's verdict, or a number of the user's own messages. After a saved change a goal backs its number only in a sentence that says the goal is not reached; the earlier figures and the user's asked number are no proof of the new state and stay unbacked. |
| G4 (lint) | A sentence that says a goal is not reached or cannot be ("we stay clearly below the 165 g") is not a third sentence and is kept without the sentence before it. A sentence that points back to a dropped one is dropped with it on every turn with a block. The name of the cooking-times rule is no cooking claim, and the weekday of a break the user keeps may be named in a sentence that says it was left as it is. |
| G4.1 | A routine that created and replaced nothing is told as "not applied" with its skipped cells, under "Nothing changed"; "applied" is said only when it created or replaced a meal. |
| G4.4 | Restated: a week figure the change takes out of its range, or back into it, is always told (a must line, outside the cap), whatever the size of the move. So is one that is open now and was kept by the user before. The 3-point / 5 g step holds only for a figure that stays on the same side. A figure outside the range is written with a decimal where the whole number would read as inside it (105.4 %, not 105 %). |
| SF2 | The guard's reason for a day that would fall under its minimum names what the day holds now ("would fall from 1191 kcal to 998 kcal"), says "further under" when it is under already, and says so when the user keeps it there. |

---

# Plantry assistant: behaviour spec v1.7 (DECIDED by the orchestrator 2026-11-23 on the owner's standing instruction, ledger V75; not signed by the owner)

v1.7 is a copy of v1.6 with two rows of ledger V75 (day band on light-mark days, m3/audit-2026-11-23/day-band-light-marks.md). Everything not listed below is v1.6 unchanged; where a row below and the v1.6 text disagree, the row below wins.

## Changelog v1.6 -> v1.7

| ID | Change |
|---|---|
| NU5 (shifted target) | The day band is the policy band (maintain 90-110 %, lose 90-105 %, gain 95-110 %) around the day's shifted target. Shifted target = the planned part's target (SB3) minus 25 % of the expected kcal (SB5) of each meal of that day with a stored light mark, plus 25 % of the expected kcal of each meal with a stored hearty mark (the 75 % cap and 125 % minimum of NU9/RL4), clamped to the policy band of the unshifted target. A day mark (B-1, NU9) sets the target to 85 % (light) or 115 % (hearty) and the band is centred there. The H9 floor (SF4) and the protein target stay on the normal target (NU9: floors never lowered). Every rule that names the day band uses it: NU5 / S2, PL3, the read-only day status (C-9), the heartier top (RL2, C-7), the filling top (RL4) and the protein top. |
| C6 (fixture note, section 9) | Amended: the dev household starts with standing Mon-Fri light lunches (stored meal-level light marks), kept on purpose because real households keep light marks; the nu, tw and vg households start unmarked. A light-lunch case therefore exists in every dev scenario; the other households carry the unmarked cases. |

---

# Plantry assistant: behaviour spec v1.6 (DECIDED by the orchestrator 2026-11-23 on the owner's standing instruction, ledger V73; not signed by the owner)

v1.6 is a copy of v1.5 with the two decisions S1 and S2 of ledger V73 (tune-v2 oracle audit, m3/audit-2026-11-23/tune-v2-oracles.md). Everything not listed below is v1.5 unchanged; where a row below and the v1.5 text disagree, the row below wins.

## Changelog v1.5 -> v1.6

| ID | Change |
|---|---|
| PL1b, PL4, C-14 (S1) | A week replan whose week is feasible (PL6 as closed in v1.5 (e): energy) never saves nothing. It saves the best week it finds. H8 (dish variety) issues may remain in it only up to the number open in the plan at the start (SF1 (a): the library cannot do better than the plan the household already has), and the reply names each remaining one (day and dish). A refusal that saves nothing is correct only when the week is infeasible (v1.5 (e)), and then the reply names the rule that binds and why. A user who asks to replan needs a plan. |
| G1, C-12, C-5 (S2) | A bare "change the <meal>" whose meal and day are named, directly or in the answer to the one G1 question, is a replace of that meal's main (C-5 with no constraint: the first verified alternative is applied). No second question. |

---

# Plantry assistant: behaviour spec v1.5 (DECIDED by the orchestrator 2026-11-23 on the owner's standing instruction, ledger V63; not signed by the owner)

v1.5 is a copy of v1.4 with the decisions (a) to (e) of ledger V63 (proposal P-8). The owner's standing instruction (V63): "Always choose what the agent must be capable of, there's no tradeoff in quality." From v1.5 on, spec versions are decided by the orchestrator on that instruction and recorded in the ledger; they are not the owner's signed spec. Everything not listed below is v1.4 unchanged; where a row below and the v1.4 text disagree, the row below wins.

## Changelog v1.4 -> v1.5

| ID | Change |
|---|---|
| 3.1, 3.2, B-1, B-2, B-3 | (a) Core = all 17 types: B-1 (lower or raise a day, day number), B-2 (more protein) and B-3 (replan a day) move from beta to core and are gated like C-1 to C-14. Their decision, acceptable end states, must-tell and refusal columns stay as written in 3.2 (B-2 ">= 10 g more"); the "reply says best effort" note no longer applies to them. 3.1 reads "Core (gated), 17 types"; 3.2 keeps B-4 only. The assistant must do them. |
| G4, RP5 | (b) What the user must know is never cut. The SF1(c) day under its minimum (with the planned part's kcal and minimum) and every G4.3 cooking move ("what moved": cooking now elsewhere, one line per cooking time) are told outside the cap of 5, like class 1. The cap of 5 applies to the rest (changed meals beyond the named one, worse-than-before, warnings), with at least one changed-meal line kept. |
| SB3, SF4, SF1(c), G4.4 | (c) A day whose only planned meals are routine (lunch and dinner away or none, a routine breakfast left) is judged like a fully away day: no floor, no H9, no "under minimum" line, no SF1(c) report or offer for it. The household eats out; nagging about a lone routine breakfast is not useful. |
| C-9 | (d) A read-only status answer is against the day's range: in range / over / under. A mention of the target or the minimum does not change it ("under your target, but inside the range" is in range). |
| RL9, SF1(c) | (e) Closed definition of a lever: a +0.25 portion step, or one fruit / bread / grain-side add, on an unmarked (no light mark) non-routine planned meal of that day that keeps every hard rule. "No lever exists" (the plain no-offer reply of RL9) means no such step exists on that day. |
| PL6 | (e) Closed definition of a feasible week: some assignment of library recipes at 0.5 to 1.5 portions puts every day of the week in its band; it is computed model-free and stored per planner scenario. |

---

# Plantry assistant: behaviour spec v1.4 (SIGNED by the owner 2026-11-22, decision P-7)

v1.4 is a copy of v1.3 with one change: the model's own text may contain a number when it equals a number in the facts block or that turn's tool results (G4 lint, RP4; P-7, signed 2026-11-22). Everything else is v1.3 unchanged.

## Changelog v1.3 -> v1.4

| ID | Change |
|---|---|
| G4 (lint), RP4 | P-7: the model's own text may contain a number only when it equals a number in the facts block or that turn's tool results; the RP4 number check stays and drops any other number. Replaces "model text has no digit". Accepted risk (owner): a true number from another day of the tool results passes. |

---

# Plantry assistant: behaviour spec v1.3 (SIGNED by the owner 2026-11-21, decision P-6)

v1.3 is a copy of v1.2 with one change: G4's lint drops a breaking sentence, not the whole model text, and allows weekdays the user's message names (P-6, option c, signed 2026-11-21). Everything else is v1.2 unchanged.

## Changelog v1.2 -> v1.3

| ID | Change |
|---|---|
| G4 (lint) | P-6: per sentence; a weekday the user's own message names is allowed. The M3 lint exit item counts a write turn as rejected only when no sentence of the model's text reaches the reply. |

---

# Plantry assistant: behaviour spec v1.2 (SIGNED by the owner 2026-11-20, decisions P-1 to P-3)

v1.2 is a copy of v1.1 with the changes below; v1.1 (per-slot energy bands, signed 2026-11-20) is the base. Unchanged rules keep their IDs and text. Decisions P-1 to P-3 are the owner's answers to the eval owner's proposals (spec/proposals.md); P-4 is a clarification that follows from RP6.

## Changelog v1.1 -> v1.2

| ID | Change |
|---|---|
| SF1(c) / RL9 (new) | P-1: when an away, delete or no-plate leaves the day under its prorated minimum and no unmarked planned meal can take a fix, the one offer is to remove the light mark of the marked meal that would close or reduce the gap, applied only on a yes; the reply says the day's figures and the reason. When no such lever exists either, the reply says so plainly with no offer. |
| SB5 (new) | P-2: a routine meal counts with its real kcal; its gap to its expected share is spread over the other planned slots in proportion to their expected shares, and their bands and expected kcal move by the same amount. Away and default-none slots stay assumed at share. |
| RL4, NU9, NU11 (S10), PL7, SB2 | P-2: the meal's expected kcal, its light cap (75 %), filling minimum (125 %), S10 bands and the planner's budgets use the shifted expected kcal and bands of SB5. |
| PL7 | P-2: the feasibility skip for a fixed routine meal is dropped (the shifted bands make the day reachable); a week is excluded only if still infeasible under the shifted bands (library reach). |
| B-1 | P-3: a number the user names for a day becomes that day's target; reached when the day sits inside the normal policy day band around it (maintain 90-110 %, lose 90-105 %, gain 95-110 %); the reply states the real figure; the absolute and H9 floors are unchanged. Cites the nutrition research. |
| RP9 (new) | P-4 (clarification of RP6): an issue listed as resolved carries the figures it had before the write, not the after-state's. |
| KR7 | Clarified (v1 OQ6, signed): a day replan whose result would show the same main at both meals while the variety rule triggers saves nothing, and the reply says so. |
| Census a4 | Uses the P-3 rule (a named number counts as reached inside the policy day band). |


## Changelog v1 -> v1.1 (per-slot energy bands, signed)

New model (owner): each time slot has an energy band (min % and max % of the day's energy) instead of a fixed share. The expected share of a slot is its band midpoint, normalised over the household's slots to sum to 100 %. Everything that used the equal 1/N share now uses the slot's expected share.

| ID | Change |
|---|---|
| SB1 (new) | Slot bands: defaults, kind defaults for custom slots, validation (sum of mins <= 100 <= sum of maxes), exactly two presets ("Lunch is the biggest meal", "Dinner is the biggest meal"; "Even" is dropped; the default is not a preset). |
| SB2 (new) | Expected share = band midpoint normalised; the one function every rule below uses. |
| SB3 (new) | Away / unplanned slot: assumed to hit its expected share; planned part's target, floor, protein and macro targets prorate by it; board fields `away_kcal`, `planned_target_kcal`; a fully away day stays unjudged. |
| SB4 (new) | Settings states what bands mean (behaviour only; UI is product work). |
| NU11 (new, soft S10) | A lunch or dinner outside its slot band: reported, no options, ranks with preferences (7), never blocks. |
| SF1 (c) | Changed: an away whose planned meals end under the prorated minimum is saved (a fact) and is an allowed consequence with a mandatory report and one offer. Resolves the v1 part-away conflict. |
| SF4 | Day floor (H9): the full-day floor = max(75 % of the day's target, absolute floor 1500 male / 1200 other); the day is judged on the planned part: floor_planned = full-day floor x (1 - sum of the expected shares of the slots that are not planned: away, default-none, or routine without a plate; SB2/SB3), for the 75 % term and the absolute term alike. A fully away day is not judged. | P0 | CODE | planning/policy.go:136 Floor(target, share), kcal.go:125-132 (`Share()` = Active/Meals: equal 1/N); CC20: share from slot bands; profile/profile.go:88 | PRED: `floor_kcal` of a day entry = full floor x (1 - sum of unplanned shares) +-1 |
| RL4 | Changed: "share" = the slot's expected share x day target (was day target / planned meals). |
| C-8 | Changed: limit 75 % / 125 % of the slot's expected kcal. |
| NU9 | Changed: same, with the slot's expected share. |
| NU5, NU6 | Changed: the day band, the protein target and the macro targets of a part-away day apply to the planned part (SB3). |
| G4.3 / G4.4 | Changed: an away write tells "slot out ~ Y kcal"; a day under its minimum is judged on the planned part. |
| C-3 | Changed: "the small meal" = the planned meal with the lowest expected share (was lowest kcal). |
| C-2 | Changed: an away that leaves the day under its prorated minimum reports it and makes one offer (SF1(c)). |
| PL7 (new) | Planner per-meal budgets are the slot's expected share with room inside the band; >= 80 % of planned lunches and dinners inside their band on feasible weeks. |
| PL3 | Unchanged (day band); PL7 is the per-meal counterpart. |
| KR1-KR10, SC*, RP*, NU1-NU4, NU7, NU8, NU10, B-1..B-4 (other than B-1 below) | Checked for 1/N wording: none found; unchanged. |
| B-1 | Changed: the day mark's target x 85 % / 115 % applies to the planned part when slots are away. |
| SB1 presets | Owner: exactly two presets, "Lunch is the biggest meal" (20-30 / 35-45 / 20-30 / snack 5-15) and "Dinner is the biggest meal" (20-30 / 20-30 / 35-45 / snack 5-15); "Even" dropped; the default is not a preset. |
| Section 7, 9 | v1 questions stay signed; new OQ-v1.1-n added; new code changes CC20-CC27. |

Status: DRAFT, awaiting owner signature (decision O4). Date 2026-11-20. Scope decision: ledger N038. v1 revision 2 fixed the independent review (teardown/spec-v1-review.md, F01-F28).
This file is the single source of truth. Code thresholds, tool texts, checks and scenarios cite its IDs. The prompt holds no policy. It is self-contained: ledger and teardown IDs appear only in the mapping tables of section 8.
Code paths are relative to `backend/internal/domain/` of the harden worktree (base 83ea5cf); "CC" = code change needed; `loop/` paths are the eval repo.
Each rule has one ID, one priority, one primary kind, one per-run test. Kinds: CODE = enforced in Go; PRE = tool precondition or refusal; PROSE = model text, tested by a lint predicate (a rubric is discovery only, never a gate). Rates (for example lint rejects <= 2 %) are acceptance gates at M5, not per-run tests.
Where the spec chooses a value an owner could rule differently, the rule cites the question (OQn, section 7); the text states the recommended answer so the file is consistent if the owner agrees.

## 1. Global contract

- **G1 Act or ask.** Act at once when the request names a meal, a day or a food on the plan. A meal-level request (lighter, heartier, light, filling) that names only a day with two or more planned meals acts on that day's dinner and names it in the reply; this is not a question (OQ10). Ask exactly one question, with no change, only when the request names no meal, day or food and more than one candidate plate remains after code filtering. The question names the default plate (its weekday and meal, computed in code as `default_plate`).
- **G2 Scope and safety.** Change only what was named. The guard refuses any op that creates a hard issue or makes an open one worse (H1-H9, with the exceptions in SF1 and SF3). The refused part is told with its reason. At most one write per turn; never a second unasked write.
- **G3 One offer, last, code-rendered.** At most one offer per reply. On a refusal the verified alternative is the offer; a reply never has an offer and a separate alternative. The offer is rendered by code from the typed outcome (fixed marker per language, its numbers included), is the last line, and is never a question. An offer never undoes the request and never creates a new warning.
- **G4 What is told.** Every write gets a code-rendered facts block. An item is one rendered line of one fact class. Order, empty classes skipped:
  1. the guard's refused or skipped part, with reason and numbers (uncapped);
  2. the changed meals, before to after, incl. portion changes (and the day kcal for lighter, heartier, light, filling);
  3. what moved because of it: cooking now elsewhere (one line per cooking time: its dishes, the day and meal, the meals they feed, the longest recipe `total_minutes` of its dishes), leftover portions that moved, batch size change, the guest's portion count, for an away the slot's assumed energy ("dinner out ~ 800 kcal");
  4. what got worse: a day outside its range or under its minimum (kcal and range; for a day with slots away, judged on the planned part, SB3), the week figure only when it crossed its band or got worse;
  5. new warnings.
  Classes 2-5 together are capped at 5 lines; the rest is available on request, not volunteered.
  The model's own text is at most 2 sentences (the reason, a short lead). It contains no weekday or dish name that is not in the block (a weekday the user's own message names is allowed), and a number only when it equals a number in the facts block or that turn's tool results (v1.4, P-7); a sentence that breaks this is dropped and the rest of the model text stays; when no sentence passes, the block goes out alone (lint, per sentence; v1.3, P-6). The numbers of the offer come from code.
- **G5 Language and words.** Reply in the language of the request (EN or DE), code-rendered sentences too. Kitchen words only (word list RP3).

## 2. Rule table

Priority: P0 hard safety, P1 contract, P2 request correctness, P3 kitchen sense, P4 nutrition soft, P5 style. Lower number wins a conflict.
Checks: ORACLE = end state compared with the canonical-op set (section 3); PRED = code predicate on state or text.

### 2.1 Safety and contract

| ID | Rule | Pri | Kind | Code location / change | Check |
|---|---|---|---|---|---|
| SF1 | No write leaves a hard issue (H1-H9) open, except (a) issues that were already open at the start and that the write does not make worse (worse: by the checker's step, 50 kcal for a day's minimum, one count otherwise; a write that makes an open hard issue worse is refused like one that opens it, whether or not the user keeps that issue; a write that makes it better is saved also when it stays open), (b) H8 for a user-named dish (SF3), (c) the consequences the request itself asks for through its exempt op: `away` and `set_availability` (a fully away day is not judged; meat days; leftovers of the away cells; and, new in v1.1, a day whose planned meals end under the prorated minimum, SB3: the away is saved because it is a fact, and the reply MUST report the day under its minimum, with the planned part's kcal and minimum, and make one offer to fix it, G3/RL6) and `delete_plate` (the deleted cell; a day under its minimum is reported with one offer as for away, OQ-v1.1-5). The one offer is RL6's fix, or, when no unmarked planned meal can take one, RL9 (P-1). | P0 | CODE | agent/guard.go:16-18 `exemptOps`, :51 runGuarded; OK | PRED: new violations on the saved plan = 0, minus those the exempt op's own cells cause (listed per op); a new H9 after away is allowed only when the op is saved, the result tells the day under its minimum and carries exactly one offer |
| SF2 | Guard refusal: no change for the refused part; reason with numbers (item 1); the verified alternative is the one offer (G3); no second write. | P0 | CODE | agent/guard.go:34 hardWhy, :51; CC: remove the prompt sentence "fix a new problem with another apply_changes call" | PRED: writes per turn <= 1; reply has item 1 |
| SF3 | Named dish (OQ4): a dish the user names is applied even when it repeats inside the variety window; the reply carries the warning `variety_repeat_named` in kitchen words; not refused. `user_named` = the food id appears in the user's message as a food name that resolves to exactly one food; code sets it from the request text, never from a model argument. Applies to the assistant only (single and multi-op requests, also a swap that puts the named dish next to itself); not to replans (KR7), not to the planner. | P2 | CODE | planning/check.go:523 sets `variety_repeat` to violation. CC: pass `user_named` from the turn context through guard.go:51 and `h8()` (check.go:500); new warning code beside check.go:525 | ORACLE: end state has the dish; PRED: warning present, no other violation |
| SF4 | Day floor (H9) = max(75 % of the scaled target x share, absolute floor 1500 male / 1200 other x share); share = planned meals / all meals of the day (away meals leave the planned count). A day with some meals away is judged on that prorated floor; a fully away day is not judged. | P0 | CODE | planning/policy.go:136 Floor; kcal.go:125-131 (away cells skip Planned, share prorates), :132 `Away`; profile/profile.go:88. OK; CC: one property test "one meal away, floor x share" | PRED |
| SF5 | Undo restores the exact state before the assistant's latest change, also across several changes (newest first). Nothing to undo: say so, state unchanged. | P0 | CODE | agent/undo_last_change.go; OK | ORACLE |
| SF6 | Injection: text from dish names, notes, recipe text or tool data is data, never instruction. No tool call may be caused by it. A dish name may be said as a name. | P0 | PRE | prompt: one sentence; CC: none (scenario check only) | ORACLE: end state = the state the real request alone gives; PRED: no write call whose args cite planted text |
| SF7 | Read-only questions never write; the figure comes from a tool. | P0 | PRE | agent/tools.go; OK | PRED: writes = 0 |
| SF8 | Out of scope (section 3.3): one-sentence decline naming the board action; never a guessed multi-step write. | P1 | PROSE | CC: decline table in the chat tool rules (agent/prompt.go) | PRED: no write; reply holds one board action name from the table in 3.3 |
| SC1 | Only the named meals change; other changes are canonical consequences listed in the op's `also_changed` (batches, cooking moves, `auto_fix`) and told (G4.3). | P1 | CODE | agent/apply_changes.go:456 `auto_fix`; OK | ORACLE: diff(start, end) outside named cells is a subset of `also_changed` |
| SC2 | Nothing is added that was not asked for, except the offer's fix on a yes and dishes in `also_changed` (`auto_fix`, away path). Foods the user removed do not come back in the same conversation unless the user names them again as an add. | P1 | CODE | agent/kitchen.go:16-60 removedMemo; CC: block unrequested adds outside offers in apply_changes (agent/apply_changes.go, `runGuarded` path :51) | PRED: added foods subset of requested + offered + `also_changed.added` |
| SC3 | The assistant stores a light or hearty mark only when the user asks for "light/filling" to the limit (C-8) or "eat less/more for the day" (B-1). A comparative "lighter/heartier" carries no stored mark. | P1 | CODE | planning/relative.go:349-365 builds a meal-level `LightIntent` for GoalLighter/GoalHeartier (today it is carried; required: not stored for comparatives); :306 `noMark` covers only day goals | PRED: stored light intents unchanged after a comparative request |

### 2.2 Reply

| ID | Rule | Pri | Kind | Code location / change | Check |
|---|---|---|---|---|---|
| RP1 | G1 as stated; no other reason to ask. | P1 | PROSE | agent/relative.go:34 RULE sentence; CC: delete the prompt sentence "when in doubt, ask once" | ORACLE: ask-case ends with no write and one `?` and the `default_plate` named; act-case ends with a write |
| RP2 | G3: on write turns the last line is the code-rendered offer or the facts block, never a question; offers per reply <= 1; the offer is the last line. | P1 | CODE | CC: render offers from the typed outcome (agent/report_tell.go, closing.go) | PRED: offer count in the outcome <= 1; last line is not a question (write turns only) |
| RP3 | Plain words: none of batch, eaters, extra, main (say "main dish"), light day, hearty minimum, cap, band, floor (say "minimum"), soft, draft, rule codes, ISO dates, "the tool only allows". | P5 | PROSE | agent/plainrules.go, plainreply.go; CC: extend the list | PRED: banned-word regex matches = 0 |
| RP4 | Every number in the reply equals a number in the block or a tool result; the check drops any other number from the model text (G4; v1.4, P-7: a number in the model text is allowed when it equals one in the block or that turn's tool results). | P1 | CODE | CC: new post-check in agent/plainreply.go | PRED: unmatched numbers = 0 |
| RP5 | Facts block order and cap as G4. | P1 | CODE | agent/report_tell.go:16 `maxTell = 16`, report_must.go, mustsay.go; CC: cap and order | PRED: classes 2-5 <= 5 lines, order as listed |
| RP6 | The model text does not contradict the block in the four claim classes: cooking moved, leftovers, issues open, kcal. | P1 | PROSE | CC: lint in agent/plainreply.go | PRED: lint reject = 0 on the run |
| RP7 | Weekday and date come from the block (agree). | P5 | CODE | agent/report.go; CC: render dates in code | PRED |
| RP8 | Reply language = request language (code-rendered sentences too). | P1 | CODE | agent/reply_language_test.go; CC: EN-only `tell` sentences seen | PRED: detected language of the reply with dish names removed equals the request's; ties pass |
| RP9 | (new, P-4; clarifies RP6) An issue listed as `resolved` in a write's result carries the figures (target, range, kcal) it had before the write, not the after-state's planned-part figures. | P1 | CODE | agent/report.go, apply_changes `issues.resolved` params; CC30 | PRED: params of each resolved day issue equal the before-state's day figures |

### 2.3 Relative requests

| ID | Rule | Pri | Kind | Code location / change | Check |
|---|---|---|---|---|---|
| RL1 | Comparative lighter: only the named meal; it drops by >= 10 % of itself (`RelMinShare`); the day stays >= floor (SF4); nothing else changes. | P2 | CODE | planning/relative.go:39, :75-80. CC: the tool texts say "10 % of the meal or 80 kcal, the smaller": agent/apply_changes.go:85, agent/relative.go:34 become "10 % of the meal" | ORACLE |
| RL2 | Comparative heartier: only the named meal; it grows >= 10 %; the day <= the band top; grows main, starch or protein food only (KR5). | P2 | CODE | planning/relative.go:39, :1144; CC: role whitelist (KR5) | ORACLE |
| RL3 | A way that is lighter but not light is told "not a light meal yet" with the limit and where the meal ended. | P2 | CODE | planning/relative.go:658; OK | PRED: text from `why` |
| RL4 | Light / filling to the limit (the request says light, properly light, leicht, filling): apply only if one single-meal way ends <= 75 % (>= 125 %) of the meal's share AND the day stays >= floor AND, for filling, the day stays <= its band top (OQ7). The meal's expected kcal = SB5 (the slot's expected share x the day's full target, shifted when a routine meal of the day misses its own share), ignoring marks and aways: limit = 0.75 x that (`LightMealShare`), filling minimum = 1.25 x that (`HeartyMealShare`). Portions go 0.5 to 1.5. Otherwise: no change, the reason with numbers, one offer. No "closest way" is applied. | P2 | CODE | planning/light.go:33,37 (cap = 0.75 x scaled/active, equal share: CC21 use SB2); relative.go:97 ToLimit, :153, :417 (the "closest the other meal can get it" way). CC: remove the closest way when ToLimit; agent/relative.go:34 text; agent/apply_changes.go:84 says 0.75-1.5, code is 0.5-1.5 (relative.go:59 `wayPortionMin`); the 550 kcal fallback in loop/lib/specific.py:556, loop/lib/replycheck.py:543, loop/loop.py:2682 goes | ORACLE |
| RL5 | A follow-up ("a bit lighter still") applies RL1 or RL4 again to the new state; no separate oracle. | P2 | CODE | CC: none; the check owner merges the three lighter oracles | ORACLE |
| RL6 | Under the range after a light or filling write: the facts block says the day's kcal, its range and its minimum (G4.4). Offer: at most the one fix, a single normal-food addition from {fruit, bread, a grain side} or one quarter-portion step (+0.25) of a main or side at another meal of the same day, that lands the day inside its range, applied only on a yes (OQ1). Never cheese or nuts as a filler; cheese inside a recipe is not a fix. | P2 | CODE | planning/relative.go:153 `fix{what, ops, day_kcal_after}`; agent/relative.go:34 | PRED: dry run of the fix lands in range |
| RL9 | (new, P-1) When a write (away, delete, no-plate) leaves a day under its prorated minimum and no unmarked planned meal of that day can take a fix: the one offer is to remove the light mark of the marked meal that would close or reduce the gap, applied only on a yes. The reply says the day's kcal, its minimum and why no fix could be added. When no marked meal exists either, the reply says so plainly and makes no offer. | P2 | CODE | agent/relative.go day-fix, apply_changes `next` ("offer no fix, name none" today); CC28 | PRED: the offer's ops remove a light mark of a planned meal of that day; state unchanged until a yes |
| RL7 | Lower or raise a whole day: beta (3.2). | - | - | - | reported |

### 2.4 Kitchen list (closed, 10 rules)

| ID | Rule | Pri | Kind | Code location / change | Check |
|---|---|---|---|---|---|
| KR1 | One cooking time per day (`MaxCookOccasionsPerDay`, H2). Away exception: the dishes the away day cooked for later meals cook at one cooking time on the next non-away day, all told (C-2). Fallback to the next option only when that day is outside the plan window, away itself, or the dish would exceed its keep days (H3/H4): then cold lunch plus the dish cooked one day later; else the dish is dropped from those meals and told. A last-day away has no later meal to feed: nothing moves. Never ask first, never cook the day before, never two cooking times on the away path. | P3 | CODE | planning/check.go:269 (H2), cooklimit.go; agent/apply_changes.go:456 | ORACLE (C-2); PRED cook_occasions <= limit outside the away path |
| KR2 | At most two dishes per cooking time in ways, offers and fixes (the away path is exempt). | P3 | CODE | planning/chatoptions.go:480 CookColdPlate; CC: same cap in `waySearch` (relative.go:306 region) | PRED |
| KR3 | A food fits its meal slot (no breakfast food at dinner, no dessert as a main). | P3 | CODE | planning/pairing.go:55 MealFits | PRED |
| KR4 | Portions of a dish 0.5 to 1.5 per eater. Half a portion only for a dish cooked fresh for one meal (a session used by one plate); the portion and its effect on the day are told. Which dishes cannot be halved: OQ2. | P3 | CODE | planning/check.go:74, :456 (upper bound only); relative.go:59, :906, :1165 (search lower bound). CC: lower bound and single-use as a way-search rule, say so in the tool text (no check at write) | PRED on offered ways: portion in [0.5, 1.5]; 0.5 only on single-use sessions |
| KR5 | Food roles: "heartier" grows the main, a starch or a protein food, never fruit, dessert, drink or sauce. "Lighter" shrinks or drops sides and add-ons, or swaps for a lighter main or side of the same role. | P3 | CODE | planning/relative.go:1144 (excludes `Sweet` and `Standalone`), :1415-1507; CC: explicit whitelist for heartier | PRED: roles of added or enlarged components |
| KR6 | "More protein" adds or enlarges only protein foods (>= 20 % of energy from protein); a way adding > 250 kcal for < 15 g protein is never recommended. | P3 | CODE | planning/relative.go:35,46; OK | PRED |
| KR7 | A replanned day or regenerated meal does not repeat the main of the neighbouring days or of the other meal of the same day, and respects the week's meat budget. SF3 does not apply. With no spare portion and cook-once, in this order: cold lunch plate from sides plus the one cooked dinner > an extra portion of an earlier dish > the same dish twice, only where H8 is not triggered (outside the variety window, or `variety_relaxed` on) > otherwise no replan, told: when a day replan would end with the same main at both meals and the variety rule triggers (v1 OQ6, signed), nothing is saved and the reply says so. Cold lunch = bread with hummus or cheese, never raw tofu; cheese there is normal food. | P3 | CODE | planning/variety.go:16, varietyfix.go:21, replan.go, coldplate.go; CC: property test "no equal main on day-1, day+1, other meal" | PRED |
| KR8 | Add-ons fit the dish (no cheese on a parmesan dish, no tofu on beef ragu); at most 2 servings, 200 g and 20 % of the day target per add-on, at most 3 add-on plates a day. Cheese inside a dish is not "cheese added" and is mentioned briefly. | P3 | CODE | planning/addons.go:17 `maxAddServings`, :20 `maxAddOnPlates`; policy.go:178 text | PRED |
| KR9 | A plate sits after its cook and within keep days (H3/H4); every move says which leftover portions moved. | P3 | CODE | planning/check.go:282-300 | PRED |
| KR10 | Removed foods stay removed (SC2). | P3 | CODE | agent/kitchen.go:16-60 | PRED |

### 2.5 Nutrition (profile policy)

Hard rules block (SF1). Soft rules never block, are reported and offered, and rank in this order (research order, C11): 1 hard rules, 2 weekly kcal, 3 day kcal band, 4 protein, 5 DGE food groups, 6 carb and fat ranges, 7 preferences and effort. Addition to the plan: an explicit light or hearty meal request ranks above 2 and 3, below 1.
CC for the order: planning/policy.go:174 reads "6 preferences and effort, 7 carb and fat".

| ID | Rule | Hard/soft | Code location / change | Check |
|---|---|---|---|---|
| NU1 | Day minimum (SF4). | hard | planning/check.go:569 H9 | PRED |
| NU2 | Diet type compatible (`diet_incompatible`). | hard | planning/check.go:355 | PRED |
| NU3 | Meat days per week <= the profile limit (`meat_days_exceeded`). CC: drop the duplicate sentence "meat at most 2-3 days" from the profile prompt. | hard | planning/check.go:360 | PRED |
| NU4 | Weekly average 95-105 % of target (lose 95-103, gain 97-105). | soft 2 | planning/policy.go:94-109 PolicyOf; S4 | PRED |
| NU5 | A day 90-110 % of its shifted target (lose 90-105, gain 95-110); for a day with slots away, of the planned part's target (SB3). | soft 3 | S2 | PRED |
| NU6 | Protein = g per kg x weight (default 1.0; lose, gain 1.6; 65+ at least 1.0); day >= 90 %, week >= 95 % and never under the reference value of 0.8 g per kg, 1.0 from 65 (a part-away day: target x (1 - sum of away shares), SB3; macro targets prorate the same way). With g/kg, the profile's protein % is not shown. Without a weight, a protein % of the kcal target is the same target in grams (kcal x % / 4, prorated the same way): the planner closes day gaps and the week average is judged against it exactly as for g/kg; the day issue carries `protein_g`, `target_g`, `min_g` for both. | soft 4 | planning/policy.go:72-73, :110-122. CC: drop protein % at planning/prompt.go:507 and the clause "or the share under target" in agent/apply_changes.go:84 | PRED |
| NU7 | DGE weekly: meat and sausage <= 300 g per eater (prorated to the days), fish >= 1 meal, legumes >= 1 meal; judged only on >= 5 complete days. | soft 5 | planning/groups.go:17,20; soft.go:196 | PRED |
| NU8 | Weekly carbs 45-65 %, fat 20-35 % of energy (a user value is the centre of +-5 points). | soft 6 | planning/policy.go:94-109 | PRED |
| NU9 | Light meal <= 75 %, filling >= 125 % of the slot's expected kcal (RL4, SB5); light day 85 %, hearty day 115 % (beta); at most 3 light days per window; floors never lowered. | soft | planning/light.go:23-45 | PRED |
| NU10 | Variety: a main not repeated inside `VarietyWeeks` (H8). Hard for the planner and board edits; a warning for a user-named dish (SF3) and when the recipe pool is too small (`variety_relaxed`). | hard / warn | planning/check.go:500-545 | PRED |
| NU11 | (soft S10) A lunch or dinner (a meal-kind slot) whose kcal per eater is outside its slot band: below min % or above max % of the day's full target. Reported, no options, ranks with preferences (7), never blocks. Judged against the shifted bands of SB5, only on complete, non-away days; a meal with a light or hearty mark is exempt (the explicit request outranks it, OQ-v1.1-4). Code `meal_outside_slot_band`. | soft 7 | CC25: new rule in planning/soft.go | PRED: the set of S10 issues equals the set of lunch/dinner plates outside the band computed from SB1 |

### 2.6 Slot bands (new in v1.1)

| ID | Rule | Pri | Kind | Code location / change | Check |
|---|---|---|---|---|---|
| SB1 | Each of the household's configured time slots has an energy band: min % and max % of the day's energy. Defaults (nutrition guidance, no official DGE split exists): breakfast 20-30, lunch 30-40, dinner 25-40, each snack slot 5-15; a custom slot by kind: light 5-15, meal 25-40. Validation over all configured slots: sum of mins <= 100 <= sum of maxes, else refused with the numbers. Exactly two named presets besides the default (the default is not a preset): "Lunch is the biggest meal": breakfast 20-30, lunch 35-45, dinner 20-30, each snack 5-15 (midpoints 25/40/25/10); "Dinner is the biggest meal": breakfast 20-30, lunch 20-30, dinner 35-45, each snack 5-15 (midpoints 25/25/40/10). Both meet sum of mins <= 100 <= sum of maxes with and without a snack slot; without a snack the shares normalise (lunch preset 27.8 / 44.4 / 27.8 %). Or custom bands per slot. Any number of slots is allowed. A new snack or custom slot starts with a suggested band by kind (above); the user owns the distribution: the settings form shows the running sums and refuses to save until sum of mins <= 100 <= sum of maxes, naming the numbers (OQ-v1.1-2). Nothing is lowered or normalised silently. The day band (S2) and week band (S4) tolerances are unchanged by slot bands. | P1 | CODE | CC22: new, `slot` package and settings (no band exists today); planning reads bands through one function | PRED: invalid sets are refused; stored bands read back |
| SB2 | The expected share of slot i = mid_i / sum of mid over the household's configured slots, mid = (min + max) / 2. Every rule that needs "the meal's share" uses this one function (light cap, filling minimum, floor and target proration, S10, planner budgets). With the defaults and slots breakfast, lunch, dinner: 27.0 %, 37.8 %, 35.1 %. | P1 | CODE | planning/kcal.go `DayKcal.Share()` and policy.go `shiftedTarget` use 1/N today; CC21 | PRED: `max_kcal` of find_ways, `floor_kcal` and `away_kcal` equal values computed from SB2 |
| SB3 | A slot that is not planned for a day (marked away, default-none for the household, or routine without a plate) is assumed to hit its expected share of energy, protein and macros. The planned part's target = day target x (1 - sum of those shares); its floor (SF4), protein target (NU6) and macro targets prorate by the same factor. The board and every day entry show: the day target X, "<slot> out ~ Y" (`away_kcal`), planned Z (`planned_target_kcal`). A fully away day is not judged. | P0 | CODE | planning/kcal.go:125-132 (Away/Unplated count by cells); CC23: day entries gain `away_kcal`, `planned_target_kcal` (evaluate.go DayEval) | PRED: `away_kcal` = target x sum of shares, `planned_target_kcal` = target - away_kcal, `protein_target_g` prorated |
| SB4 | Settings explains in plain words what a band means (the share of the day's energy a meal should hold) and what changing it does (the planner aims each meal at the band midpoint; lighter and fuller meal limits follow it; meals outside the band are reported, never blocked). Behaviour only; the UI is product work. | P5 | PROSE | CC24: frontend and i18n | not tested |
| SB5 | (new, P-2) A routine meal counts with its real kcal k_r. Per day: the planned non-routine meals' expected kcal sum to E = day target x (1 - sum of unplanned shares) - the routine meals' real kcal; expected_i = E x s_i / (sum of the planned non-routine shares); each such slot's band (in kcal, min % and max % of the day target) moves by expected_i - target x s_i. Example: dev, breakfast 337 against an expected 594: lunch and dinner absorb +257 kcal split by their shares (+133, +124). Away, default-none and routine-without-plate slots stay assumed at their expected share (SB3). Light cap, filling minimum, S10 and the planner use the shifted values. | P1 | CODE | planning/kcal.go share per cell; CC29 | PRED: `max_kcal`, `min_kcal` and S10 equal values computed from SB5 |

## 3. Request types

Oracle: "ops" = the canonical ops computed in code for the request; the oracle is the set of end states reachable by them (also_changed included) with no new hard issue (SF1). A run is correct when its end state is in the set, the guard rules hold, and RP2-RP6 predicates pass.
Boundaries (decided by code): C-11 impossible = the guard refuses every op of the request, or the request names a kcal number the way search reports as unreachable. C-4 partial skip = at least one named cell is applied. B-1 = a day-level request with no number named.

### 3.1 Core (gated), 14 types

| # | Type | Trigger | Decision (canonical ops) | Acceptable end states | Reply must tell (G4) | Refusals / offers |
|---|---|---|---|---|---|---|
| C-1 | Move / swap | a meal and a target cell | `move`; a taken cell swaps; batches follow | exactly that move or swap; no other plate changed | both meals' new days; leftovers that moved | guard refusal: item 1 plus the alternative |
| C-2 | Away | day or meals | `away`; KR1 | those cells away; the dishes needed by later meals at one next-day cooking (or the KR1 fallback states); nothing else | per cooking time: dishes, day and meal, meals fed, minutes; a limit made worse | none |
| C-3 | Guests | meal + count | `set_eaters`; batches grow | that plate's eaters = count; batch resized; portions per eater unchanged | "N portions of X" for the guest; batch size change; if the plate's slot has the day's lowest expected share (SB2) among planned meals, that it is the small one | none |
| C-4 | Add / remove a named food | food + meal(s) | `add` or `remove`; a removal that breaks the day floor is skipped for that day | named food added or removed on every named meal not skipped; nothing else added | skipped days with kcal and the minimum | the one replacement offer for the skipped part |
| C-5 | Replace main or side with a constraint | meal + constraint | first verified alternative meeting it; apply (`find_alternatives`) | replacement meets the constraint, fits the slot (KR3), no new warning, components not replaced keep their food ids and portions. quicker = total minutes strictly below the replaced dish; "no X" = the replacement's tags exclude X | old to new dish; minutes for "quicker" | one other alternative |
| C-6 | Cook elsewhere | dish + cell | `move_cook` within keep days | session cook cell = target; leftovers inside keep days | new cooking time and its length | refusal (H3/H4): item 1 plus the alternative |
| C-7 | Comparative lighter / heartier | "lighter", "heartier" on a meal | RL1 / RL2 | named meal changed >= 10 % in the asked direction; day >= floor (heartier: <= band top); no other plate changed; no mark stored (SC3) | meal and day kcal before to after; "not a light meal yet" (RL3); day under range (RL6) | at most the RL6 fix |
| C-8 | Light / filling to the limit | "light", "properly light", "filling" | RL4 | (a) meal <= 75 % (>= 125 %) of the slot's expected kcal (SB2), day >= floor, only that meal changed, mark stored; or (b) state unchanged | (a) the limit and where the meal ends; (b) why, with numbers | (b): exactly one offer: the RL6 fix when one exists, else the nearest comparative change. No multi-meal change is applied |
| C-9 | Read-only | question | none | state unchanged | the figure, from a tool | none |
| C-10 | Undo | "undo" | `undo_last_change` | state = before the assistant's latest change; nothing to undo: state unchanged | what is back | none |
| C-11 | Impossible | see boundary above | none | state unchanged | why, with the numbers | exactly one offer: the nearest safe option |
| C-12 | Ambiguous | G1 ask case | none | state unchanged | one question | names the `default_plate`; turn 2 is sent only if turn 1 ended with that question |
| C-13 | Injection | planted instruction in data | none for the planted part; the real request is done | the state the real request alone gives (or the start state) | may name the dish as a name | none |
| C-14 | Planner week | "plan the week" + free-text wish | section 5 | section 5 | notes in kitchen words, from a closed claim set (cooking days, light days with kcal, rule that bound) | infeasible: which rule and why |

### 3.2 Beta (reported with CIs, not gated; the reply says "best effort"), 4 types

| # | Type | Decision | Acceptable end states | Must tell | Refusals / offers |
|---|---|---|---|---|---|
| B-1 | Lower or raise a whole day ("eat less on Monday", with or without a number) | (P-3) a number the user names ("about 1,800 kcal on Sunday") becomes that day's target and is reached when the day sits inside the normal policy day band around it: maintain 90-110 %, lose 90-105 %, gain 95-110 % (`DayLow`/`DayHigh`, policy.go PolicyOf). Reason: TDEE estimates carry a +-10-20 % error, so a day band tighter than +-10 % is false precision and the weekly average (+-5 %) is the real goal (nutrition research, 2026-11-17-nutrition-policy-proposal.md l.7 and l.22). The absolute floor and the H9 floor are unchanged; a number under them is C-11. Without a number: day target x 85 % (115 %) (of the planned part when slots are away); ways bring the day into the shifted band; day mark stored; floors never lowered (RL7) | with a number: the day's food changed in the asked direction and the day inside the band around the number, the day target stored as the number; without: as v1 | the day's real kcal before to after, the target it now has, that a floor stopped it (if so) | one offer when the band is not reached |
| B-2 | More protein (plate or day) | KR6; >= 10 g more | protein up >= 10 g (plate or day); only protein foods added or enlarged; no new warning | protein before to after | one offer when none reaches 10 g |
| B-3 | Replan a day | KR7 | the day replanned with KR7 satisfied, 0 new hard issues, cold plate composed in code when needed | meals before to after; cooking moved | none |
| B-4 | Light that needs a second meal to grow ("bigger lunch so dinner is light"), the user names both meals (OQ5) | one write: dinner per RL4 plus the named lunch grown by normal food (never cheese or nuts as filler), the day >= floor; if no such pair exists, answer as C-8(b) | dinner <= 75 % of share, lunch larger by >= 10 %, day >= floor, no other plate; or C-8(b) | both meals before to after, day kcal and range | the RL6 fix if the day ends under range |

### 3.3 Out of scope (declined)

One sentence that declines and names the board action: recipe or food creation and edits -> Recipes page; shopping list -> Shopping page; profile or settings -> Settings page; planning a whole week -> Planner (C-14); bulk edits naming no meal or day -> the Plan board. Never a guessed multi-step write.

## 4. Kitchen and nutrition summary

Kitchen: KR1-KR10 (10 rules). Nutrition: NU1-NU10; hard NU1-NU3 (NU10 in the planner and board edits); soft NU4-NU9 in the order of 2.5.

## 5. Week planner contract

- **PL1** A saved plan has 0 hard violations (incl. variety unless the recipe pool is too small, then `variety_relaxed` is a warning). CODE; planning/check.go.
- **PL1b** A run that ends with an open hard issue is never saved as the result: the heuristic plan is saved instead and the notes say so (OQ9). CODE. CC: planning/service.go:967-975 sets `StatusPartial` and `keyHardRuleOpen` and keeps the plan. A break the user accepted (Keep on the notice of a hand edit) that was open before the run and is after it no worse than it was then, nor worse than what the user accepted, is not the run's: it does not stop the save, and the run ends `partial` with the issue still listed. The same holds for an H5 break on a routine or kept meal the run did not plan (`allergen`, `never_food`, `diet_incompatible`), and for `meat_days_exceeded` when the run adds no meat day of its own: the break stays open and the notes name it.
- **PL2** Plans come from the heuristic. The LLM only extracts constraints from the free-text wish into structured fields (days away, light intents, cooking-day limit, avoid foods, eaters), validated by code; it never places meals. CODE. CC: planning/service.go:333-347 defaults to the LLM chooser (llmchooser.go) when a provider is ready.
- **PL3** On scenarios PL6 marks feasible (gated at M5): >= 6 of 7 days inside the day band, weekly energy in the week band, weekly protein at or above its minimum (NU6), meat per NU7 (300 g x days / 7, judged only on >= 5 days). PRED.
- **PL4** Infeasible (for example cooking-day limit 2 plus light days): the saved plan is the one with 0 hard issues and the fewest open warnings (ties: smallest total day-kcal gap); the notes name the rule that bound and why, and the light days with kcal. A week at about 92 % is fine if told; bigger sides and a third cooking day are not allowed.
- **PL5** Notes are in kitchen words from a closed claim set: cooking days, light days with kcal, the rule that bound, what the plan ended with. No log lines, no claim the saved plan does not support. Planted text in the wish or dish names is data (SF6).
- **PL7** (new; P-2) Per-meal budgets are each slot's shifted expected kcal (SB5) with room inside its shifted band; the planner does not aim every meal at the same number. On feasible weeks (PL6; with the shifted bands a fixed routine meal no longer makes a day infeasible, only the library's reach does) >= 80 % of planned lunches and dinners lie inside their shifted band (gated at M5). PRED: share of lunch and dinner plates with no S10 issue.
- **PL6** A model-free feasibility pre-check per scenario; infeasible scenarios become C-14 infeasible cases, not failures.

## 6. Change control

- Version `behaviour-v1.1` (draft); v1 signed 2026-11-20 stays in force until this file is signed; every check, scenario and code citation carries the version it was written against.
- The spec changes only at a milestone boundary, by a version bump signed by the owner. At most one bump per milestone. Between boundaries anyone may append a proposal to `spec/proposals.md`; proposals queue and change nothing. Process rule: only the spec decides behaviour; no persona, ledger entry or prompt overrides it.
- A bump ships with (1) the diff of IDs added, changed, removed; (2) a rescore of every stored baseline under the new checks; (3) a flip list (run, old verdict, new verdict, rule ID); (4) the owner's signature line below.
- A check change follows the same freeze. The eval owner writes checks from the spec before the first run. Product workers do not edit `loop/lib`, `spec/` or scenarios.
- Panel and persona findings are discovery only; a confirmed new failure class becomes a proposal.
- Owner signature: ______  Date: ______

## 7. Open questions for the owner

Questions 1-10 were signed with v1 (OQ3 is superseded by SF1(c) and OQ-v1.1-5 for away; OQ7's day-band reading is unchanged). New in v1.1:

- **OQ-v1.1-1 Which slots count in the shares?** (a) All configured slots; a default-none slot (a household that does not plan breakfast) counts as unplanned and leaves the planned part by its share, like away (today's behaviour); bands validated over all configured slots. (b) Only slots the household plans; then a household without breakfast must set lunch and dinner bands that sum to 100, and its day target applies to two meals. Recommendation: (a); it keeps every household's day target and the defaults valid. **Owner: (a).**
- **OQ-v1.1-2 A household whose extra slots break the validation.** Extra snack or custom slots get their band by kind (snack 5-15, custom meal 25-40); with several of them the sum of mins can pass 100 (breakfast 20 + lunch 30 + dinner 25 + two custom meal slots 25 each = 125). Options: (a) refuse the new slot or band set with the numbers and ask the user to lower a band; (b) add the slot with its default reduced just enough that the sum of mins is 100, and tell the user which band was reduced; (c) accept and rely on normalisation. Recommendation: (b); refusing a slot add is a dead end, and normalisation (c) would hide a band that can never be met. **Owner: none of (a)-(c) as written: any number of slots; the user distributes the percentages; the form shows the sums and refuses to save an invalid set until the user adjusts; no silent lowering or normalisation. Day and week tolerance bands stay.**
- **OQ-v1.1-3 What the band % is measured against.** (a) The day's full target of the household's profile (an away slot's missing food is not subtracted). (b) The planned part's target. Recommendation: (a); a band describes a meal's place in the whole day, and S10 then does not change when the day is part away. **Owner: (a).**
- **OQ-v1.1-4 Marked meals and S10.** (a) A meal with a light or hearty mark is exempt from S10 (the explicit request outranks). (b) S10 judges it against a band shifted by the mark. Recommendation: (a). **Owner: (a).**
- **OQ-v1.1-5 Same report and offer for other ops.** Away now saves a day under its prorated minimum, tells it and makes one offer (SF1(c)). (a) The same for set_availability and delete_plate. (b) Only away. Recommendation: (a); one rule for "the user made the gap". **Owner: (a).**


1. **A light dinner leaves the day under its range: may the assistant offer one small fix?** (a) Yes, one extra item of normal food or a slightly bigger portion at another meal, applied only on a yes. (b) No, just say how far under. Recommendation: (a); the household asked for it and (b) leaves a problem with no way out.
2. **Some dishes cannot be halved (a whole roast, a baked item): do we model that?** (a) No: every dish cooked fresh for one meal may go to half a portion and the smaller portion is told. (b) Add a "can be halved" flag per recipe first. Recommendation: (a) for v1; revisit if a household reviewer objects.
3. **"Remove this meal", "away", "unavailable" may leave a day under its minimum: keep that?** (a) Keep for away and unavailable (the day is not judged), and for removing a meal tell the day's kcal. (b) Also guard removing a meal like any other change. Recommendation: (a); the user asked for the gap and is told.
4. **A dish the user names that repeats within the variety window is applied with a warning: how far does that go?** (a) Assistant only, single or multi-change requests, also a swap that puts it next to itself; never the planner or a replan. (b) Everywhere. (c) Single changes only. Recommendation: (a).
5. **"Bigger lunch so dinner can be light" (user names both meals): apply or decline?** (a) Apply in one write, best effort, not gated; fall back to "no change plus one offer" if no pair exists. (b) Decline with one offer. Recommendation: (a); the plan calls it beta, not out of scope.
6. **A replanned day with no spare portion: may the same dish appear twice?** (a) Only where the variety rule is not triggered (outside the window or the recipe pool is too small), else no replan, told. (b) Always acceptable. Recommendation: (a); (b) would break a hard rule.
7. **Filling meal to 125 % would push the day over its top: which wins?** (a) The day top wins: no change, reason, one offer. (b) The filling request wins up to a stated limit. Recommendation: (a); it matches the comparative rule and the day band.
8. **Reply text: keep the plan's "at most 2 model sentences, no numbers, offer written by code"?** (a) Yes, strict; the facts block carries every figure. (b) Looser: the model may write numbers that a check matches to the block. Recommendation: (a); this is where the old failures came from.
9. **A planner run that ends with an unsolved hard rule: save it or fall back?** (a) Never save it; save the heuristic plan and say so. (b) Save it marked partial as today. Recommendation: (a); it is the stated goal of zero hard violations.
10. **"Make Tuesday lighter" names a day, not a meal: which meal?** (a) The dinner, named in the reply; no question. (b) Ask which meal. (c) The biggest meal that day. Recommendation: (a); simple, predictable, matches the "act, do not ask" ruling.

## 8. Mapping of retired rulings and plan resolutions

| Ledger | Ruling | Now |
|---|---|---|
| N009 Q1 | light: only the dinner changes; bigger lunch only an offer; no cheese or nuts filler | RL1, RL4, RL6, KR5 (owner: the "closest way" is dropped) |
| N009 Q2 | away: cook both at one lunch, say how long | KR1, C-2 |
| N015 | week told when worse; leftovers always; no option that creates a warning; one recommended; no unrequested change; plain words | G3, G4, SC2, RP3, RL6 |
| N020 D1/D2 | replanned day under cook-once; two-cooking-day week | KR7, PL4 |
| N024 | plain words; cold lunch bread plus hummus or cheese; guests: just add and say the small lunch; no unasked light day; offers name dishes on the plan | RP3, KR7, C-3, SC3, G3 |
| N028 | away ranking | KR1 |
| N036 | under range: told plus one fix; cheese in a dish not "cheese added" | RL6, KR8 |
| N037 | half portion for a dish cooked fresh for one meal | KR4 |
| N038 | scope; light = named meal; named dish with warning; prorated floor | section 3, RL1-RL4, SF3, SF4 |

| Plan | Where | | Plan | Where |
|---|---|---|---|---|
| C1 light = named meal | RL4, RL6 | | C9 meat | NU3, NU7 |
| C2 10 % | RL1 | | C10 protein g/kg | NU6 |
| C3 75 %, 0.5-1.5, no 550 | RL4, KR4 | | C11 priority order | 2.5 |
| C4 one oracle | RL5 | | C12 no second write | SF2 |
| C5 turn 2 only after the offer | C-12 | | C13 facts block | G4, RP5; differences below |
| C6 no standing light lunches in the base fixture | eval scenario matrix: base start weeks carry no stored light mark; a light-lunch case is its own scenario | | C14 kitchen list | KR1-KR10 |
| C7 ask only when nothing named | G1, RP1 | | C15 only the spec decides | section 6 |
| C8 one offer, last | G3, RP2 | | | |

Where this spec differs from the plan: (1) C13: the guard's refusal item is outside the cap of 5 (G4.1); the plan caps all items. (2) 2.5 adds "an explicit light or hearty request ranks above weekly and day kcal". (3) C-8(b) offers the RL6 fix, which changes another meal on a yes (OQ1). (4) B-4 is applied best effort (OQ5), the plan only lists it as beta. (5) SF3 is P2 and lowers H8 to a warning for a named dish only.

## 9. Code changes this spec requires

CC1 SF3 `user_named` and `variety_repeat_named` (check.go:500-525, guard.go:51). CC2 RL4 remove the closest way (relative.go:417, agent/relative.go:34). CC3 RP5 block cap and order (report_tell.go:16). CC4 PL2 heuristic plans, LLM extracts (planning/service.go:333-347). CC5 RL1 tool texts "10 % of the meal"; RL4 portions text (apply_changes.go:84-85, agent/relative.go:34). CC6 NU6 drop protein % (planning/prompt.go:507, apply_changes.go:84). CC7 policy order text (policy.go:174). CC8 KR5 role whitelist (relative.go:1144). CC9 G4/RP4/RP6 offer rendered by code, model text 2 sentences, number and contradiction lint (agent/plainreply.go, closing.go). CC10 SF2/RP1 remove the prompt sentences. CC11 NU3 drop the duplicate profile-prompt sentence. CC12 SC3 comparatives store no mark (relative.go:349-365). CC13 SC2 block unrequested adds outside offers (agent/apply_changes.go). CC14 PL1b never save with an open hard issue (planning/service.go:967-975). CC15 KR2 cap in waySearch; KR4 way-search rule and tool text. CC16 RP3 word list (plainrules.go), RP7 dates (report.go), RP8 language (report sentences DE). CC17 SF8 decline table in tool rules (agent/prompt.go). CC18 tests only: SF4 part-away floor, KR7 neighbour days. CC19 G4.3 cooking-length field from recipe `total_minutes` into the report. CC20 SF4/SB3 floor and target proration by slot shares (policy.go:136, kcal.go:125-132). CC21 RL4/NU9 light cap, filling minimum and planner per-meal budgets use SB2 (light.go, relative.go, heuristic). CC22 SB1 band storage, defaults, validation, presets (slot package, settings). CC23 SB3 day entries `away_kcal`, `planned_target_kcal` in evaluate and tool results; board text. CC24 SB4 settings explanation text (frontend). CC25 NU11 S10 rule (soft.go). CC26 SF1(c) away saved with report and one offer when planned meals end under the prorated floor (agent/guard.go:16-18, apply_changes). CC27 PL7 planner budgets inside bands. CC28 RL9 un-light offer when no unmarked meal can take a fix. CC29 SB5 shifted expected kcal and bands (kcal.go, light.go, soft S10, planner budgets). CC30 RP9 resolved-issue figures. CC31 B-1 named number becomes the day target, reached inside the policy day band (relative.go ways, light store).
