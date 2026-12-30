package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/jaltszeimer/plantry/backend/internal/domain/foodrule"
)

// FoodRuleHandler holds the HTTP handlers for the household's standing food
// rules.
type FoodRuleHandler struct {
	svc *foodrule.Service
	// dishes counts the library's dishes each rule means (planning.Builder.RuleDishes).
	dishes func(ctx context.Context, rules []foodrule.Rule, today time.Time) ([]int, error)
	now    func() time.Time
	// suggest reads the household's notes for rules (foodrule.Suggester).
	suggest func(ctx context.Context) (foodrule.Suggestions, error)
}

// NewFoodRuleHandler creates a FoodRuleHandler.
func NewFoodRuleHandler(svc *foodrule.Service, dishes func(context.Context, []foodrule.Rule, time.Time) ([]int, error), now func() time.Time) *FoodRuleHandler {
	return &FoodRuleHandler{svc: svc, dishes: dishes, now: now}
}

// WithSuggest sets what Suggest answers with.
func (h *FoodRuleHandler) WithSuggest(suggest func(context.Context) (foodrule.Suggestions, error)) *FoodRuleHandler {
	h.suggest = suggest
	return h
}

type foodRuleItem struct {
	// Weekdays are mon..sun, none for every day.
	Weekdays []string `json:"weekdays"`
	// SlotID is the meal; null for every meal (a want: every lunch and dinner).
	SlotID *int64 `json:"slot_id"`
	// Rule is "never" or "want".
	Rule string `json:"rule"`
	// Food is meat, fish, vegetarian, vegan, or the words of a dish or an ingredient.
	Food string `json:"food"`
}

type foodRuleResponse struct {
	foodRuleItem
	// Dishes is how many dishes of the library the rule means.
	Dishes int `json:"dishes"`
}

// List handles GET /api/food-rules.
func (h *FoodRuleHandler) List(w http.ResponseWriter, r *http.Request) {
	rules, err := h.svc.List(r.Context())
	if err != nil {
		writeServerError(w, err)
		return
	}
	out, err := h.responses(r.Context(), rules)
	if err != nil {
		writeServerError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": out})
}

func (h *FoodRuleHandler) responses(ctx context.Context, rules []foodrule.Rule) ([]foodRuleResponse, error) {
	dishes, err := h.dishes(ctx, rules, h.now())
	if err != nil {
		return nil, err
	}
	out := make([]foodRuleResponse, len(rules))
	for i, rule := range rules {
		out[i] = foodRuleResponse{foodRuleItem: foodRuleItem{Weekdays: rule.Weekdays, Rule: "never", Food: rule.Food}, Dishes: dishes[i]}
		if rule.Want {
			out[i].Rule = "want"
		}
		if rule.SlotID != 0 {
			out[i].SlotID = &rule.SlotID
		}
	}
	return out, nil
}

// suggestedRuleResponse is a rule read in the notes, with the words it comes from.
type suggestedRuleResponse struct {
	foodRuleResponse
	Quote string `json:"quote"`
	// Allergen is true for a never of an allergen group at every meal of every day.
	Allergen bool `json:"allergen"`
}

// Suggest handles POST /api/food-rules/suggest: the food rules the stored notes
// to the assistant state and the household does not have. It saves none. allergy
// says that one was left out because the notes speak of an allergy.
func (h *FoodRuleHandler) Suggest(w http.ResponseWriter, r *http.Request) {
	found, err := h.suggest(r.Context())
	if err != nil {
		status, key := toHTTPFor(w, err, "food_rule")
		writeError(w, status, key)
		return
	}
	rules := make([]foodrule.Rule, len(found.Items))
	for i, s := range found.Items {
		rules[i] = s.Rule
	}
	items, err := h.responses(r.Context(), rules)
	if err != nil {
		writeServerError(w, err)
		return
	}
	out := make([]suggestedRuleResponse, len(items))
	for i, it := range items {
		out[i] = suggestedRuleResponse{foodRuleResponse: it, Quote: found.Items[i].Quote, Allergen: found.Items[i].Allergen}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": out, "allergy": found.Allergy})
}

// Replace handles PUT /api/food-rules: the whole list in its order, saved
// together or refused with the number of the rule at fault (params.rule, and
// params.other for the one it clashes with).
func (h *FoodRuleHandler) Replace(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Items []foodRuleItem `json:"items"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Items == nil {
		writeError(w, http.StatusBadRequest, "error.invalid_body")
		return
	}
	rules := make([]foodrule.Rule, len(req.Items))
	for i, it := range req.Items {
		if it.Rule != "never" && it.Rule != "want" {
			writeError(w, http.StatusBadRequest, "error.invalid_body")
			return
		}
		rules[i] = foodrule.Rule{Weekdays: it.Weekdays, Want: it.Rule == "want", Food: it.Food}
		if it.SlotID != nil {
			rules[i].SlotID = *it.SlotID
			if *it.SlotID == 0 {
				rules[i].SlotID = -1 // no slot has it: 0 would mean every meal
			}
		}
	}
	if err := h.svc.Replace(r.Context(), rules); err != nil {
		status, key := toHTTPFor(w, err, "food_rule")
		var bad *foodrule.Error
		if !errors.As(err, &bad) {
			writeError(w, status, key)
			return
		}
		params := map[string]string{"rule": strconv.Itoa(bad.Index + 1)}
		if bad.Other >= 0 {
			params["other"] = strconv.Itoa(bad.Other + 1)
		}
		writeErrorParams(w, status, key, params)
		return
	}
	h.List(w, r)
}
