package handlers_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/jaltszeimer/plantry/backend/internal/domain/photosearch"
	"github.com/jaltszeimer/plantry/backend/internal/transport/http/handlers"
)

type photoSource struct {
	err         error
	query, lang string
}

func (s *photoSource) Search(_ context.Context, query, lang string) ([]photosearch.Photo, error) {
	s.query, s.lang = query, lang
	return []photosearch.Photo{{
		URL: "https://cdn.test/a.jpg", ThumbURL: "https://t.test/a", PageURL: "https://www.food.test/page", Width: 1500, Height: 1000,
	}}, s.err
}

func searchPhotos(src photosearch.Source, target string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h := handlers.NewPhotoSearchHandler(photosearch.New(src))
	h.Search(rec, httptest.NewRequest(http.MethodGet, target, nil))
	return rec
}

func TestPhotoSearch(t *testing.T) {
	src := &photoSource{}
	rec := searchPhotos(src, "/api/photos/search?q=%20Kichererbsen%20&lang=de")
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.JSONEq(t, `{"configured":true,"photos":[{"url":"https://cdn.test/a.jpg","thumb_url":"https://t.test/a","site":"food.test","width":1500,"height":1000}]}`, rec.Body.String())
	assert.Equal(t, "Kichererbsen", src.query)
	assert.Equal(t, "de", src.lang)

	searchPhotos(src, "/api/photos/search?q=x&lang=fr")
	assert.Equal(t, "en", src.lang)
}

func TestPhotoSearch_NotConfigured(t *testing.T) {
	rec := searchPhotos(nil, "/api/photos/search?q=x")
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.JSONEq(t, `{"configured":false,"photos":[]}`, rec.Body.String())
}

func TestPhotoSearch_Errors(t *testing.T) {
	rec := searchPhotos(&photoSource{err: errors.New("down")}, "/api/photos/search?q=x")
	assert.Equal(t, http.StatusBadGateway, rec.Code)
	assert.Contains(t, rec.Body.String(), "error.photo.search_failed")

	for _, q := range []string{"", "%20", strings.Repeat("a", 201)} {
		rec := searchPhotos(&photoSource{}, "/api/photos/search?q="+q)
		assert.Equal(t, http.StatusBadRequest, rec.Code)
	}
}
