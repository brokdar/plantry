// Package searxng searches photos through a SearXNG server, a self-hosted
// metasearch over Google, Bing, Brave and others.
package searxng

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/jaltszeimer/plantry/backend/internal/domain/photosearch"
)

// A search asks several engines; SearXNG gives each a few seconds.
const timeout = 15 * time.Second

const maxBody = 10 << 20

// Client implements photosearch.Source.
type Client struct {
	http *http.Client
	base string
}

// New creates a Client for the server at base ("http://searxng:8080"). Its
// settings must allow the json format.
func New(base string) *Client {
	return &Client{http: &http.Client{Timeout: timeout}, base: strings.TrimRight(base, "/")}
}

type response struct {
	Results []struct {
		URL        string `json:"url"`
		ImgSrc     string `json:"img_src"`
		Thumbnail  string `json:"thumbnail_src"`
		Resolution string `json:"resolution"` // "1500x1000", "2339 x 1693" or "1024×576"
		Engine     string `json:"engine"`
	} `json:"results"`
	Unresponsive [][]string `json:"unresponsive_engines"`
}

// Search returns the image results in the server's order. No result while an
// engine failed is an error: the food may well have photos.
func (c *Client) Search(ctx context.Context, query, lang string) ([]photosearch.Photo, error) {
	params := url.Values{"q": {query}, "categories": {"images"}, "format": {"json"}, "language": {lang}, "safesearch": {"1"}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+"/search?"+params.Encode(), nil)
	if err != nil {
		return nil, fmt.Errorf("searxng: %w", err)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("searxng: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("searxng: status %d", resp.StatusCode)
	}
	var body response
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxBody)).Decode(&body); err != nil {
		return nil, fmt.Errorf("searxng: decode: %w", err)
	}

	photos := make([]photosearch.Photo, 0, len(body.Results))
	for _, r := range body.Results {
		src := webURL(r.ImgSrc)
		if src == "" {
			continue
		}
		thumb := webURL(r.Thumbnail)
		if thumb == "" {
			thumb = src
		}
		w, h := dimensions(r.Resolution)
		photos = append(photos, photosearch.Photo{
			URL: src, ThumbURL: thumb, PageURL: r.URL, Width: w, Height: h,
			Archive: strings.HasPrefix(r.Engine, "wikicommons") || strings.Contains(src, "//upload.wikimedia.org/"),
		})
	}
	if len(photos) == 0 && len(body.Unresponsive) > 0 {
		return nil, fmt.Errorf("searxng: no results, engines failed: %v", body.Unresponsive)
	}
	return photos, nil
}

// webURL returns raw as an http(s) URL, or "". Some engines leave out the
// scheme.
func webURL(raw string) string {
	if strings.HasPrefix(raw, "//") {
		raw = "https:" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return ""
	}
	return raw
}

var resolution = regexp.MustCompile(`^\s*(\d{1,6})\s*[xX×]\s*(\d{1,6})`)

func dimensions(s string) (int, int) {
	m := resolution.FindStringSubmatch(s)
	if m == nil {
		return 0, 0
	}
	w, _ := strconv.Atoi(m[1])
	h, _ := strconv.Atoi(m[2])
	return w, h
}
