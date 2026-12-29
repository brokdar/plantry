package handlers

import (
	"context"
	"net/http"
	"strconv"

	"github.com/jaltszeimer/plantry/backend/internal/domain"
	"github.com/jaltszeimer/plantry/backend/internal/domain/food"
	"github.com/jaltszeimer/plantry/backend/internal/domain/gates"
	"github.com/jaltszeimer/plantry/backend/internal/domain/profile"
)

// LabelCheckHandler serves the ingredients for which only the label can tell
// whether they hold one of the household's allergens.
type LabelCheckHandler struct {
	foods   *food.Service
	profile *profile.Service
	tx      domain.Transactor
}

// NewLabelCheckHandler wires services into the handler; tx gives a list from
// one snapshot.
func NewLabelCheckHandler(foods *food.Service, profiles *profile.Service, tx domain.Transactor) *LabelCheckHandler {
	return &LabelCheckHandler{foods: foods, profile: profiles, tx: tx}
}

type labelCheckResponse struct {
	FoodID int64  `json:"food_id"`
	Name   string `json:"name"`
	// Allergens are the open groups: Plantry does not know them.
	Allergens []string         `json:"allergens"`
	Recipes   []labelRecipeDTO `json:"recipes"`
}

type labelRecipeDTO struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type labelChecksResponse struct {
	Items []labelCheckResponse `json:"items"`
}

// List handles GET /api/foods/label-checks[?recipe=id]: the ingredients of all
// recipes that are not archived, most used first, or those of one recipe
// (food.Service.LabelChecks).
func (h *LabelCheckHandler) List(w http.ResponseWriter, r *http.Request) {
	var recipe int64
	if v := r.URL.Query().Get("recipe"); v != "" {
		id, err := strconv.ParseInt(v, 10, 64)
		if err != nil || id <= 0 {
			writeError(w, http.StatusBadRequest, "error.invalid_id")
			return
		}
		recipe = id
	}
	var checks []food.LabelCheck
	err := h.tx.InTx(r.Context(), func(ctx context.Context) error {
		p, err := h.profile.Get(ctx)
		if err != nil {
			return err
		}
		checks, err = h.foods.LabelChecks(ctx, gates.HouseholdAllergens(p.DietaryRestrictions), recipe)
		return err
	})
	if err != nil {
		status, key := foodHTTPError(w, err)
		writeError(w, status, key)
		return
	}
	resp := labelChecksResponse{Items: make([]labelCheckResponse, len(checks))}
	for i, c := range checks {
		recipes := make([]labelRecipeDTO, len(c.Recipes))
		for j, rec := range c.Recipes {
			recipes[j] = labelRecipeDTO(rec)
		}
		resp.Items[i] = labelCheckResponse{FoodID: c.ID, Name: c.Name, Allergens: c.Open, Recipes: recipes}
	}
	writeJSON(w, http.StatusOK, resp)
}
