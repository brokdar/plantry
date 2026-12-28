package handlers

import (
	"encoding/json"
	"net/http"

	"github.com/jaltszeimer/plantry/backend/internal/domain/kitchen"
	"github.com/jaltszeimer/plantry/backend/internal/domain/profile"
)

// KitchenHandler holds the HTTP handlers for the kitchen data (KIT).
type KitchenHandler struct {
	profile *profile.Service
	basics  *kitchen.Service
}

// NewKitchenHandler creates a KitchenHandler.
func NewKitchenHandler(p *profile.Service, b *kitchen.Service) *KitchenHandler {
	return &KitchenHandler{profile: p, basics: b}
}

type kitchenFood struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type kitchenRequest struct {
	MinutesWeekday int `json:"minutes_weekday"`
	MinutesWeekend int `json:"minutes_weekend"`
	// MinutesByDay are the minutes of each day, Monday first, in place of the
	// two above: seven or none ([]). An absent (or null) list keeps the stored
	// one, an empty one clears it.
	MinutesByDay []int `json:"minutes_by_day"`
	// MinutesCount is what the minutes count: "preparation" or "total"; an
	// absent one keeps the stored value.
	MinutesCount string `json:"minutes_count"`
	// CookDays are the days of the week the household cooks on, 0 = Monday
	// ... 6 = Sunday; an absent (or null) list keeps the stored days, an empty
	// one is refused (error.profile.no_cook_day).
	CookDays  []int    `json:"cook_days"`
	Skill     string   `json:"skill"`
	Equipment []string `json:"equipment"`
	Heat      string   `json:"heat"`
}

type kitchenResponse struct {
	kitchenRequest
	Basics []kitchenFood `json:"basics"`
}

func (h *KitchenHandler) respond(w http.ResponseWriter, r *http.Request, p *profile.Profile) {
	basics, err := h.basics.Basics(r.Context())
	if err != nil {
		writeServerError(w, err)
		return
	}
	k := p.Kitchen
	if k.MinutesByDay == nil {
		k.MinutesByDay = []int{}
	}
	resp := kitchenResponse{
		kitchenRequest: kitchenRequest{
			MinutesWeekday: k.MinutesWeekday, MinutesWeekend: k.MinutesWeekend, MinutesByDay: k.MinutesByDay, MinutesCount: string(k.MinutesCount),
			CookDays: k.CookDays, Skill: string(k.Skill), Equipment: k.Equipment, Heat: string(k.Heat),
		},
		Basics: make([]kitchenFood, len(basics)),
	}
	for i, b := range basics {
		resp.Basics[i] = kitchenFood{ID: b.ID, Name: b.Name}
	}
	writeJSON(w, http.StatusOK, resp)
}

// Get handles GET /api/kitchen.
func (h *KitchenHandler) Get(w http.ResponseWriter, r *http.Request) {
	p, err := h.profile.Get(r.Context())
	if err != nil {
		writeServerError(w, err)
		return
	}
	h.respond(w, r, p)
}

// Update handles PUT /api/kitchen: a full replace of the settings; the basics
// have their own routes.
func (h *KitchenHandler) Update(w http.ResponseWriter, r *http.Request) {
	var req kitchenRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "error.invalid_body")
		return
	}
	p, err := h.profile.UpdateKitchen(r.Context(), profile.Kitchen{
		MinutesWeekday: req.MinutesWeekday, MinutesWeekend: req.MinutesWeekend, MinutesByDay: req.MinutesByDay, MinutesCount: profile.MinutesCount(req.MinutesCount),
		CookDays: req.CookDays, Skill: profile.Skill(req.Skill), Equipment: req.Equipment, Heat: profile.Heat(req.Heat),
	})
	if err != nil {
		status, key := toHTTPFor(w, err, "kitchen")
		writeError(w, status, key)
		return
	}
	h.respond(w, r, p)
}

// AddBasic handles PUT /api/kitchen/basics/{id}: idempotent.
func (h *KitchenHandler) AddBasic(w http.ResponseWriter, r *http.Request) {
	id, ok := parseIDParam(w, r, "id")
	if !ok {
		return
	}
	if err := h.basics.AddBasic(r.Context(), id); err != nil {
		status, key := toHTTPFor(w, err, "food")
		writeError(w, status, key)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// RemoveBasic handles DELETE /api/kitchen/basics/{id}.
func (h *KitchenHandler) RemoveBasic(w http.ResponseWriter, r *http.Request) {
	id, ok := parseIDParam(w, r, "id")
	if !ok {
		return
	}
	if err := h.basics.RemoveBasic(r.Context(), id); err != nil {
		writeServerError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
