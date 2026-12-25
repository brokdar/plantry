package handlers

import (
	"errors"
	"net/http"
	"net/url"
	"strings"
	"unicode/utf8"

	"github.com/jaltszeimer/plantry/backend/internal/domain/photosearch"
)

const maxPhotoQuery = 200

// PhotoSearchHandler searches the web for photos of a food.
type PhotoSearchHandler struct {
	svc *photosearch.Service
}

// NewPhotoSearchHandler creates a PhotoSearchHandler.
func NewPhotoSearchHandler(svc *photosearch.Service) *PhotoSearchHandler {
	return &PhotoSearchHandler{svc: svc}
}

type photoResponse struct {
	URL      string `json:"url"`
	ThumbURL string `json:"thumb_url"`
	Site     string `json:"site"`
	Width    int    `json:"width"` // 0 when unknown
	Height   int    `json:"height"`
}

type photoSearchResponse struct {
	// Configured is false while no search source is set up.
	Configured bool            `json:"configured"`
	Photos     []photoResponse `json:"photos"`
}

// Search handles GET /api/photos/search?q=&lang=.
func (h *PhotoSearchHandler) Search(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if q == "" || utf8.RuneCountInString(q) > maxPhotoQuery {
		writeError(w, http.StatusBadRequest, "error.photo.invalid_query")
		return
	}
	lang := "en"
	if r.URL.Query().Get("lang") == "de" {
		lang = "de"
	}
	photos, err := h.svc.Search(r.Context(), q, lang)
	if errors.Is(err, photosearch.ErrNotConfigured) {
		writeJSON(w, http.StatusOK, photoSearchResponse{Photos: []photoResponse{}})
		return
	}
	if err != nil {
		noteCause(w, err)
		writeError(w, http.StatusBadGateway, "error.photo.search_failed")
		return
	}
	out := photoSearchResponse{Configured: true, Photos: make([]photoResponse, len(photos))}
	for i, p := range photos {
		out.Photos[i] = photoResponse{URL: p.URL, ThumbURL: p.ThumbURL, Site: siteName(p.PageURL), Width: p.Width, Height: p.Height}
	}
	writeJSON(w, http.StatusOK, out)
}

// siteName is the host of a page as people read it ("chefkoch.de").
func siteName(page string) string {
	u, err := url.Parse(page)
	if err != nil {
		return ""
	}
	return strings.TrimPrefix(u.Hostname(), "www.")
}
