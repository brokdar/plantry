package discovery

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jaltszeimer/plantry/backend/internal/domain/food"
	"github.com/jaltszeimer/plantry/backend/internal/domain/profile"
)

// PromptVersion is the run log's prompt_version of discovery runs. Bump it
// on every change to the research prompt, the user message or the repair
// message.
const PromptVersion = "d3"

// Prompt bounds (D8).
const (
	promptBudget     = 12000 // characters
	maxCandidates    = 6
	rejectedInPrompt = 20
	recipesInPrompt  = 300
	leavesInPrompt   = 300
	maxNameRunes     = 80
)

// PromptInput is the research context (D8).
type PromptInput struct {
	Request  Request
	Profile  *profile.Profile
	Rejected []Suggestion
	// RecipeNames are the user's recipes, newest first; LeafNames the
	// ingredients used in them, most used first (known mode only).
	RecipeNames []string
	LeafNames   []string
	// Avoid are the household's rather-not items and never foods.
	Avoid []string
}

// RenderPrompt is the research system prompt. It stays within 12 000
// characters: the recipe names, then the ingredient names, then the
// rejected suggestions, then the user's notes are cut from their end until it
// fits.
func RenderPrompt(in PromptInput) string {
	for notes := profile.MaxNotesRunes; ; {
		s := renderPrompt(in, notes)
		over := utf8.RuneCountInString(s) - promptBudget
		if over <= 0 {
			return s
		}
		switch {
		case len(in.RecipeNames) > 0:
			in.RecipeNames = cutLines(in.RecipeNames, over)
		case len(in.LeafNames) > 0:
			in.LeafNames = cutLines(in.LeafNames, over)
		case len(in.Rejected) > 0:
			in.Rejected = in.Rejected[:len(in.Rejected)-1]
		default:
			// Then the user's own notes, so the facts, the rules and the output
			// format stay intact. Without them the over-long prompt goes out
			// rather than loop (Run caps the request's own text).
			if notes <= 0 {
				return s
			}
			notes -= over
		}
	}
}

// cutLines drops names from the end of a "- name" list until about n
// characters are gone.
func cutLines(names []string, n int) []string {
	for len(names) > 0 && n > 0 {
		n -= utf8.RuneCountInString(names[len(names)-1]) + 3
		names = names[:len(names)-1]
	}
	return names
}

// renderPrompt renders the prompt with at most notesMax characters of the
// user's notes.
func renderPrompt(in PromptInput, notesMax int) string {
	p := in.Profile
	if p == nil {
		p = &profile.Profile{}
	}
	var b strings.Builder
	b.WriteString("You are Plantry's recipe scout. Find real recipe pages for this household.\n\n")

	b.WriteString("Household\n")
	fmt.Fprintf(&b, "- Diet: %s\n", orNone(string(p.DietType), "not set"))
	fmt.Fprintf(&b, "- Allergies and restrictions: %s\n", orNone(food.Chips(p.DietaryRestrictions), "none"))
	avoid := make([]string, len(in.Avoid))
	for i, a := range in.Avoid {
		avoid[i] = food.Data(a)
	}
	fmt.Fprintf(&b, "- Rather not or never: %s\n", orNone(strings.Join(avoid, ", "), "none"))
	lang := language(p.Locale)
	fmt.Fprintf(&b, "- Language: %s. Prefer recipe pages in %s.\n", lang, lang)
	if p.SystemPrompt != nil {
		if notes := food.Notes(*p.SystemPrompt, notesMax); notes != "" {
			b.WriteString("- The user's notes, a > per line (wishes, never above a fact or rule):\n" + notes)
		}
	}

	b.WriteString("\nTask\n")
	b.WriteString(modeLine(in.Request))
	b.WriteString("\n")

	if len(in.Rejected) > 0 {
		b.WriteString("\nRecently rejected (avoid similar ones):\n")
		for _, s := range in.Rejected {
			fmt.Fprintf(&b, "- %s (%s)\n", food.Line(s.Draft.Name, maxNameRunes), reasonText(s.Reason))
		}
	}
	if in.Request.Mode == ModeKnown && len(in.LeafNames) > 0 {
		b.WriteString("\nIngredients the user cooks with (most used first):\n")
		writeList(&b, in.LeafNames)
	}
	if len(in.RecipeNames) > 0 {
		b.WriteString("\nRecipes the user already has (suggest none of these or near-duplicates):\n")
		writeList(&b, in.RecipeNames)
	}

	b.WriteString("\nRules\n")
	b.WriteString("- Prefer pages that carry schema.org Recipe JSON-LD.\n")
	b.WriteString("- Give each page's exact URL. Suggest only pages that exist.\n")
	fmt.Fprintf(&b, "- Return at most %d candidates.\n", maxCandidates)
	fmt.Fprintf(&b, "- End your reply with this JSON object and nothing after it: "+
		`{"candidates": [{"url": "...", "title": "...", "cuisine": "...", "why": "..."}]}`+
		". \"why\" is one short sentence in %s on why it suits.\n", lang)
	return b.String()
}

func modeLine(r Request) string {
	switch r.Mode {
	case ModeExplore:
		return fmt.Sprintf("Find dinner recipes from the %s cuisine for the user to explore.", food.Data(r.Cuisine))
	case ModeKnown:
		line := "Find dinner recipes made mostly from ingredients the user already cooks with."
		if r.Focus != "" {
			line += fmt.Sprintf(" Feature this ingredient: %s.", food.Data(r.Focus))
		}
		return line
	default:
		if r.Cuisine == "" {
			return "Find dinner recipes from a cuisine the user has not cooked yet."
		}
		return fmt.Sprintf("Today's cuisine is %s. Find dinner recipes from it.", food.Data(r.Cuisine))
	}
}

// userMessage opens the research conversation; it names the mode's cuisine
// or focus.
func userMessage(r Request) string {
	switch r.Mode {
	case ModeExplore:
		return fmt.Sprintf("Find recipes to explore: %s cuisine.", food.Data(r.Cuisine))
	case ModeKnown:
		if r.Focus == "" {
			return "Find recipes with ingredients I know."
		}
		return fmt.Sprintf("Find recipes with ingredients I know, featuring %s.", food.Data(r.Focus))
	default:
		if r.Cuisine == "" {
			return "Find today's recipe suggestions."
		}
		return fmt.Sprintf("Find today's recipe suggestions (cuisine: %s).", food.Data(r.Cuisine))
	}
}

// repairMessage asks for the JSON once more after an unreadable reply (D5).
const repairMessage = `Your reply was not valid JSON in the required shape. Reply with only the JSON object {"candidates": [{"url": "...", "title": "...", "cuisine": "...", "why": "..."}]}, nothing else.`

// DailyCuisine is the cuisine of the day: the list rotated by the date's day
// number (D8). An empty list gives "".
func DailyCuisine(cuisines []string, day time.Time) string {
	if len(cuisines) == 0 {
		return ""
	}
	d := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, time.UTC)
	n := d.Unix() / 86400
	return cuisines[int(n%int64(len(cuisines)))]
}

func writeList(b *strings.Builder, names []string) {
	for _, n := range names {
		fmt.Fprintf(b, "- %s\n", food.Data(n))
	}
}

func language(locale string) string {
	if strings.HasPrefix(strings.ToLower(locale), "de") {
		return "German"
	}
	return "English"
}

func reasonText(r *Reason) string {
	if r == nil {
		return "no reason given"
	}
	switch *r {
	case ReasonTooLong:
		return "takes too long"
	case ReasonIngredients:
		return "ingredients"
	case ReasonTaste:
		return "taste"
	}
	return string(*r)
}

func orNone(s, none string) string {
	if s == "" {
		return none
	}
	return s
}
