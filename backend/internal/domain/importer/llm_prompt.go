package importer

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/jaltszeimer/plantry/backend/internal/domain"
	"github.com/jaltszeimer/plantry/backend/internal/domain/airun"
	"github.com/jaltszeimer/plantry/backend/internal/domain/llm"
)

// PromptVersion identifies the LLM extraction prompts. Bump it on every
// change to llmSystemPrompt, buildUserPrompt or the retry message.
const PromptVersion = "v1"

// htmlBodyLimit caps how many characters of stripped HTML we send to the LLM.
const htmlBodyLimit = 60000

// llmExtract runs the LLM fallback pipeline: strip HTML → send prompt → parse JSON.
// Returns a non-nil Recipe on success. Errors surface as domain.ErrAIProviderMissing
// (nil client), domain.ErrImportLLMFailed (invalid JSON after retry), or
// domain.ErrImportNoRecipe (LLM replied {"not_a_recipe": true}). Both attempts
// are recorded as steps of one import_fallback run.
func (s *Service) llmExtract(ctx context.Context, htmlBody string) (_ *RawRecipe, err error) {
	if s.llmResolver == nil {
		return nil, domain.ErrAIProviderMissing
	}
	client, model, err := s.llmResolver.Current(ctx)
	if err != nil {
		if errors.Is(err, llm.ErrProviderMissing) {
			return nil, domain.ErrAIProviderMissing
		}
		return nil, err
	}

	if s.recorder != nil {
		var run *airun.Run
		ctx, run = s.recorder.Start(ctx, airun.Start{Kind: airun.KindImportFallback, PromptVersion: PromptVersion})
		defer func() {
			status, errKey := importOutcome(ctx, err)
			run.Finish(ctx, status, errKey)
		}()
	}

	stripped := stripHTMLForLLM(htmlBody)
	strippedBytes := len(stripped)
	stripped = truncateMiddle(stripped, htmlBodyLimit)
	logStage(ctx, StageFallback, "step", "prepared", "model", model, "html_bytes", len(htmlBody),
		"stripped_bytes", strippedBytes, "sent_bytes", len(stripped), "truncated", len(stripped) < strippedBytes)

	userMsg := llm.Message{Role: llm.RoleUser, Content: []llm.ContentBlock{
		{Type: llm.ContentTypeText, Text: buildUserPrompt(stripped)},
	}}

	req := llm.Request{
		Model:       model,
		System:      llmSystemPrompt,
		Messages:    []llm.Message{userMsg},
		Temperature: 0,
		MaxTokens:   4096,
	}

	text, err := client.Complete(ctx, req)
	if err != nil {
		logStage(ctx, StageFallback, "attempt", 1, "outcome", "call_failed", "error", errText(err))
		return nil, callFailed(err)
	}

	rec, parseErr := parseLLMResponse(text)
	if parseErr == nil {
		logStage(ctx, StageFallback, "attempt", 1, "outcome", "ok", "reply_chars", len(text))
		return rec, nil
	}
	// Definitive "no recipe" responses should not trigger a retry.
	if errors.Is(parseErr, domain.ErrImportNoRecipe) {
		logStage(ctx, StageFallback, "attempt", 1, "outcome", "not_a_recipe", "reply_chars", len(text))
		return nil, domain.ErrImportNoRecipe
	}
	logStage(ctx, StageFallback, "attempt", 1, "outcome", "unreadable", "reply_chars", len(text),
		"parse_error", errText(parseErr), "retry_reason", "reply was not valid recipe JSON")

	// One retry with correction.
	req.Messages = append(req.Messages,
		llm.Message{Role: llm.RoleAssistant, Content: []llm.ContentBlock{{Type: llm.ContentTypeText, Text: text}}},
		llm.Message{Role: llm.RoleUser, Content: []llm.ContentBlock{{Type: llm.ContentTypeText, Text: "Your previous response was not valid JSON. Output only the JSON object, nothing else."}}},
	)
	text2, err := client.Complete(ctx, req)
	if err != nil {
		logStage(ctx, StageFallback, "attempt", 2, "outcome", "call_failed", "error", errText(err))
		return nil, callFailed(err)
	}
	firstErr := parseErr
	rec, parseErr = parseLLMResponse(text2)
	if parseErr != nil {
		if errors.Is(parseErr, domain.ErrImportNoRecipe) {
			logStage(ctx, StageFallback, "attempt", 2, "outcome", "not_a_recipe", "reply_chars", len(text2))
			return nil, domain.ErrImportNoRecipe
		}
		logStage(ctx, StageFallback, "attempt", 2, "outcome", "unreadable", "reply_chars", len(text2),
			"parse_error", errText(parseErr), "first_parse_error", errText(firstErr))
		return nil, fmt.Errorf("%w: %v (first attempt: %v)", domain.ErrImportLLMFailed, parseErr, firstErr)
	}
	logStage(ctx, StageFallback, "attempt", 2, "outcome", "ok", "reply_chars", len(text2))
	return rec, nil
}

// callFailed is the error of a failed provider call: the key's own error when
// the provider rejected the key, else the general extraction failure.
func callFailed(err error) error {
	if llm.FailureOf(err) == llm.FailureKeyRejected {
		return fmt.Errorf("%w: %v", domain.ErrImportAIKeyRejected, err)
	}
	return fmt.Errorf("%w: %v", domain.ErrImportLLMFailed, err)
}

// importOutcome maps the result of llmExtract to the run status and the i18n
// key the import handler shows for it.
func importOutcome(ctx context.Context, err error) (airun.Status, string) {
	switch {
	case err == nil:
		return airun.StatusOK, ""
	case errors.Is(err, context.Canceled) || ctx.Err() != nil:
		return airun.StatusCancelled, ""
	case errors.Is(err, domain.ErrImportNoRecipe):
		return airun.StatusError, "error.import.no_recipe"
	case errors.Is(err, domain.ErrImportLLMFailed):
		return airun.StatusError, "error.import.llm_failed"
	case errors.Is(err, domain.ErrImportAIKeyRejected):
		return airun.StatusError, "error.import.ai_key_rejected"
	default:
		return airun.StatusError, "error.server"
	}
}

// parseLLMResponse converts the strict-JSON assistant output into a RawRecipe.
// A "{not_a_recipe: true}" payload is treated as ErrImportNoRecipe.
func parseLLMResponse(text string) (*RawRecipe, error) {
	trimmed := stripCodeFences(strings.TrimSpace(text))
	var payload struct {
		NotARecipe      bool     `json:"not_a_recipe"`
		Name            string   `json:"name"`
		Description     string   `json:"description"`
		ImageURL        string   `json:"image_url"`
		PrepMinutes     *int     `json:"prep_minutes"`
		CookMinutes     *int     `json:"cook_minutes"`
		Servings        int      `json:"servings"`
		Instructions    []string `json:"instructions"`
		IngredientLines []string `json:"ingredient_lines"`
		Tags            []string `json:"tags"`
		Language        string   `json:"language"`
	}
	if err := json.Unmarshal([]byte(trimmed), &payload); err != nil {
		return nil, fmt.Errorf("llm: invalid json: %w", err)
	}
	if payload.NotARecipe {
		return nil, domain.ErrImportNoRecipe
	}
	rec := &RawRecipe{
		Name:               payload.Name,
		Description:        payload.Description,
		RecipeIngredient:   payload.IngredientLines,
		RecipeInstructions: payload.Instructions,
		Keywords:           payload.Tags,
		RecipeYieldNumber:  payload.Servings,
	}
	if payload.ImageURL != "" {
		rec.Image = []string{payload.ImageURL}
	}
	if payload.PrepMinutes != nil {
		rec.PrepMinutes = *payload.PrepMinutes
	}
	if payload.CookMinutes != nil {
		rec.CookMinutes = *payload.CookMinutes
	}
	if rec.PrepMinutes > 0 && rec.CookMinutes > 0 {
		rec.TotalMinutes = rec.PrepMinutes + rec.CookMinutes
	}
	return rec, nil
}

const llmSystemPrompt = `You extract a structured recipe from messy HTML. You MUST output only a single JSON object matching the schema, no prose, no markdown, no backticks. If the HTML does not contain a recipe, output {"not_a_recipe": true}.`

func buildUserPrompt(htmlBody string) string {
	return `Extract the recipe from this HTML. Output language: German if the page is German, else English.

Schema:
{
  "name": string,
  "description": string,
  "image_url": string,
  "prep_minutes": number|null,
  "cook_minutes": number|null,
  "servings": number,
  "instructions": string[],
  "ingredient_lines": string[],
  "tags": string[],
  "language": "de"|"en"
}

HTML:
` + htmlBody
}

// scriptStyleRE removes <script>, <style>, and <svg> blocks from HTML.
var scriptStyleRE = regexp.MustCompile(`(?is)<(script|style|svg|noscript)[^>]*>.*?</(?:script|style|svg|noscript)>`)

// tagRE strips any remaining HTML tags.
var tagRE = regexp.MustCompile(`<[^>]+>`)

// whitespaceBlobRE collapses runs of whitespace to a single space.
var whitespaceBlobRE = regexp.MustCompile(`\s+`)

// stripHTMLForLLM returns the visible text of htmlBody with scripts/styles removed.
func stripHTMLForLLM(htmlBody string) string {
	body := scriptStyleRE.ReplaceAllString(htmlBody, " ")
	body = tagRE.ReplaceAllString(body, " ")
	body = whitespaceBlobRE.ReplaceAllString(body, " ")
	return strings.TrimSpace(body)
}

// truncateMiddle keeps the head and tail halves of s when it exceeds limit,
// preserving the ends of the page where recipe content usually sits.
func truncateMiddle(s string, limit int) string {
	if len(s) <= limit {
		return s
	}
	half := limit / 2
	return s[:half] + "\n…[truncated]…\n" + s[len(s)-half:]
}

func stripCodeFences(s string) string {
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, "```") {
		return s
	}
	// Drop the opening fence line.
	if idx := strings.Index(s, "\n"); idx >= 0 {
		s = s[idx+1:]
	}
	// Drop trailing fence.
	if idx := strings.LastIndex(s, "```"); idx >= 0 {
		s = s[:idx]
	}
	return strings.TrimSpace(s)
}
