package searxng_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/adapters/searxng"
	"github.com/jaltszeimer/plantry/backend/internal/domain/photosearch"
)

func server(t *testing.T, status int, body string) (*searxng.Client, *http.Request) {
	t.Helper()
	var got http.Request
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = *r
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return searxng.New(srv.URL + "/"), &got
}

func TestSearch(t *testing.T) {
	c, got := server(t, http.StatusOK, `{"results":[
		{"url":"https://a.test/p","img_src":"https://a.test/1.jpg","thumbnail_src":"https://t.test/1","resolution":"1024×576","engine":"bing images"},
		{"url":"https://commons.test/p","img_src":"//commons.test/2.jpg","thumbnail_src":"","resolution":"2339 x 1693","engine":"wikicommons.images"},
		{"url":"https://w.test/p","img_src":"https://upload.wikimedia.org/w.jpg","engine":"bing images"},
		{"url":"https://b.test/p","img_src":"https://b.test/3.jpg","thumbnail_src":"data:image/png;base64,AA","resolution":null,"engine":"google cse images"},
		{"url":"https://c.test/p","img_src":"javascript:alert(1)","engine":"x"},
		{"url":"https://d.test/p","engine":"x"}
	],"unresponsive_engines":[["duckduckgo images","parsing error"]]}`)

	photos, err := c.Search(context.Background(), "Käse & Öl", "de")
	require.NoError(t, err)
	assert.Equal(t, []photosearch.Photo{
		{URL: "https://a.test/1.jpg", ThumbURL: "https://t.test/1", PageURL: "https://a.test/p", Width: 1024, Height: 576},
		{URL: "https://commons.test/2.jpg", ThumbURL: "https://commons.test/2.jpg", PageURL: "https://commons.test/p", Width: 2339, Height: 1693, Archive: true},
		{URL: "https://upload.wikimedia.org/w.jpg", ThumbURL: "https://upload.wikimedia.org/w.jpg", PageURL: "https://w.test/p", Archive: true},
		{URL: "https://b.test/3.jpg", ThumbURL: "https://b.test/3.jpg", PageURL: "https://b.test/p"},
	}, photos)

	q := got.URL.Query()
	assert.Equal(t, "/search", got.URL.Path)
	assert.Equal(t, "Käse & Öl", q.Get("q"))
	assert.Equal(t, "images", q.Get("categories"))
	assert.Equal(t, "de", q.Get("language"))
	assert.Equal(t, "json", q.Get("format"))
}

func TestSearch_Failures(t *testing.T) {
	cases := map[string]struct {
		status int
		body   string
	}{
		"json format off":    {http.StatusForbidden, ""},
		"not json":           {http.StatusOK, "<html>"},
		"every engine fails": {http.StatusOK, `{"results":[],"unresponsive_engines":[["bing images","timeout"]]}`},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			c, _ := server(t, tc.status, tc.body)
			_, err := c.Search(context.Background(), "x", "de")
			require.Error(t, err)
		})
	}
}

func TestSearch_NothingFound(t *testing.T) {
	c, _ := server(t, http.StatusOK, `{"results":[],"unresponsive_engines":[]}`)
	photos, err := c.Search(context.Background(), "x", "de")
	require.NoError(t, err)
	assert.Empty(t, photos)
}
