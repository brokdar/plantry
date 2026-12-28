package handlers

import (
	"encoding/json"
	"net/http"
	"unicode/utf8"

	"github.com/jaltszeimer/plantry/backend/internal/domain/gates"
	"github.com/jaltszeimer/plantry/backend/internal/domain/profile"
)

// ProfileHandler holds the HTTP handlers for the user profile.
type ProfileHandler struct {
	svc *profile.Service
}

// NewProfileHandler creates a ProfileHandler.
func NewProfileHandler(svc *profile.Service) *ProfileHandler {
	return &ProfileHandler{svc: svc}
}

type profileRequest struct {
	KcalTarget          *float64 `json:"kcal_target"`
	ProteinPct          *float64 `json:"protein_pct"`
	FatPct              *float64 `json:"fat_pct"`
	CarbsPct            *float64 `json:"carbs_pct"`
	DietaryRestrictions []string `json:"dietary_restrictions"`
	SystemPrompt        *string  `json:"system_prompt"`
	Locale              string   `json:"locale"`
	// DietType and HouseholdPortions keep the stored value when absent.
	DietType           *profile.DietType `json:"diet_type"`
	MeatDaysPerWeekMax *int              `json:"meat_days_per_week_max"`
	HouseholdPortions  *float64          `json:"household_portions"`
	// Goal keeps the stored value when absent; the body fields are a full replace.
	Goal          *profile.Goal `json:"goal"`
	WeightKg      *float64      `json:"weight_kg"`
	ProteinGPerKg *float64      `json:"protein_g_per_kg"`
	HeightCm      *float64      `json:"height_cm"`
	BirthYear     *int          `json:"birth_year"`
	Sex           *profile.Sex  `json:"sex"`
	ActivityLevel *float64      `json:"activity_level"`
}

type profileResponse struct {
	KcalTarget          *float64 `json:"kcal_target"`
	ProteinPct          *float64 `json:"protein_pct"`
	FatPct              *float64 `json:"fat_pct"`
	CarbsPct            *float64 `json:"carbs_pct"`
	DietaryRestrictions []string `json:"dietary_restrictions"`
	// RestrictionAllergens maps each chip to the allergen codes the plan check
	// reads it as (gates.RestrictionAllergens); an empty list: free text only.
	RestrictionAllergens map[string][]string `json:"restriction_allergens"`
	SystemPrompt         *string             `json:"system_prompt"`
	Locale               string              `json:"locale"`
	DietType             string              `json:"diet_type"`
	MeatDaysPerWeekMax   *int                `json:"meat_days_per_week_max"`
	HouseholdPortions    float64             `json:"household_portions"`
	Goal                 string              `json:"goal"`
	WeightKg             *float64            `json:"weight_kg"`
	ProteinGPerKg        *float64            `json:"protein_g_per_kg"`
	HeightCm             *float64            `json:"height_cm"`
	BirthYear            *int                `json:"birth_year"`
	Sex                  *profile.Sex        `json:"sex"`
	ActivityLevel        *float64            `json:"activity_level"`
	UpdatedAt            string              `json:"updated_at"`
}

func toProfileResponse(p *profile.Profile) profileResponse {
	restrictions := p.DietaryRestrictions
	if restrictions == nil {
		restrictions = []string{}
	}
	var updatedAt string
	if !p.UpdatedAt.IsZero() {
		updatedAt = p.UpdatedAt.UTC().Format("2006-01-02T15:04:05Z")
	}
	return profileResponse{
		KcalTarget:           p.KcalTarget,
		ProteinPct:           p.ProteinPct,
		FatPct:               p.FatPct,
		CarbsPct:             p.CarbsPct,
		DietaryRestrictions:  restrictions,
		RestrictionAllergens: restrictionAllergens(restrictions),
		SystemPrompt:         p.SystemPrompt,
		Locale:               p.Locale,
		DietType:             string(p.DietType),
		MeatDaysPerWeekMax:   p.MeatDaysPerWeekMax,
		HouseholdPortions:    p.HouseholdPortions,
		Goal:                 string(p.Goal),
		WeightKg:             p.WeightKg,
		ProteinGPerKg:        p.ProteinGPerKg,
		HeightCm:             p.HeightCm,
		BirthYear:            p.BirthYear,
		Sex:                  p.Sex,
		ActivityLevel:        p.ActivityLevel,
		UpdatedAt:            updatedAt,
	}
}

// Get handles GET /api/profile.
func (h *ProfileHandler) Get(w http.ResponseWriter, r *http.Request) {
	p, err := h.svc.Get(r.Context())
	if err != nil {
		writeServerError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toProfileResponse(p))
}

// Update handles PUT /api/profile.
func (h *ProfileHandler) Update(w http.ResponseWriter, r *http.Request) {
	var req profileRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "error.invalid_body")
		return
	}

	restrictions := req.DietaryRestrictions
	if restrictions == nil {
		restrictions = []string{}
	}

	in := profile.ReplaceInput{
		Profile: profile.Profile{
			KcalTarget:          req.KcalTarget,
			ProteinPct:          req.ProteinPct,
			FatPct:              req.FatPct,
			CarbsPct:            req.CarbsPct,
			DietaryRestrictions: restrictions,
			SystemPrompt:        req.SystemPrompt,
			Locale:              req.Locale,
			MeatDaysPerWeekMax:  req.MeatDaysPerWeekMax,
			WeightKg:            req.WeightKg,
			ProteinGPerKg:       req.ProteinGPerKg,
			HeightCm:            req.HeightCm,
			BirthYear:           req.BirthYear,
			Sex:                 req.Sex,
			ActivityLevel:       req.ActivityLevel,
		},
		DietType:          req.DietType,
		HouseholdPortions: req.HouseholdPortions,
		Goal:              req.Goal,
	}

	updated, err := h.svc.Replace(r.Context(), in)
	if err != nil {
		status, key := toHTTPFor(w, err, "profile")
		writeError(w, status, key)
		return
	}
	writeJSON(w, http.StatusOK, toProfileResponse(updated))
}

// Bounds of one restriction-allergens request, well above a real household's
// chips.
const (
	maxRestrictionChips     = 50
	maxRestrictionChipRunes = 200
)

// RestrictionAllergens handles GET /api/profile/restriction-allergens?chip=a&chip=b:
// restriction_allergens for chips that are not saved yet (the setup wizard's
// draft).
func (h *ProfileHandler) RestrictionAllergens(w http.ResponseWriter, r *http.Request) {
	chips := r.URL.Query()["chip"]
	if len(chips) > maxRestrictionChips {
		writeError(w, http.StatusBadRequest, "error.invalid_query")
		return
	}
	for _, c := range chips {
		if utf8.RuneCountInString(c) > maxRestrictionChipRunes {
			writeError(w, http.StatusBadRequest, "error.invalid_query")
			return
		}
	}
	writeJSON(w, http.StatusOK, restrictionAllergens(chips))
}

// restrictionAllergens maps each chip to the allergen codes it names, never
// nil.
func restrictionAllergens(chips []string) map[string][]string {
	out := make(map[string][]string, len(chips))
	for _, c := range chips {
		codes := gates.RestrictionAllergens(c)
		if codes == nil {
			codes = []string{}
		}
		out[c] = codes
	}
	return out
}
