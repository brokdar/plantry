// Package photosearch finds photos of a food on the web, for the photo of an
// ingredient or a recipe.
package photosearch

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"path"
	"slices"
	"strings"
)

// ErrNotConfigured is returned while no search source is set up.
var ErrNotConfigured = errors.New("photo search: not configured")

const maxPhotos = 24

// Photo is one search result. The URLs are what the web says: fetch them only
// through a guarded client.
type Photo struct {
	URL      string
	ThumbURL string // a small preview of URL; never empty
	PageURL  string
	Width    int // 0 when unknown
	Height   int
	// Archive marks a general media archive: its matches are often about
	// something else that shares the word.
	Archive bool
}

// Source is a web image search.
type Source interface {
	Search(ctx context.Context, query, lang string) ([]Photo, error)
}

// Service searches photos and puts those that suit a food photo first.
type Service struct {
	source Source
}

// New creates a Service. A nil source leaves the search off.
func New(source Source) *Service { return &Service{source: source} }

// Search returns the best photos for the name of a food in lang ("de", "en").
func (s *Service) Search(ctx context.Context, name, lang string) ([]Photo, error) {
	if s.source == nil {
		return nil, ErrNotConfigured
	}
	found, err := s.source.Search(ctx, name, lang)
	if err != nil {
		return nil, fmt.Errorf("photo search: %w", err)
	}
	return pick(found), nil
}

// watermarked lists sites whose previews carry a watermark or a caption.
var watermarked = []string{
	"123rf.", "adobe.com", "alamy.", "depositphotos.", "dreamstime.", "freepik.", "gettyimages.",
	"istockphoto.", "magnific.", "pinimg.", "pinterest.", "shutterstock.", "vecteezy.",
}

// packages lists product catalogues: they show the package, not the food.
var packages = []string{
	"amazon.", "ebay.", "fddb.", "knuspr.", "openfoodfacts.", "supermarktcheck.", "wolt.",
}

// The smallest photo worth saving: a card shows it at 480 px on most screens.
const (
	minWidth  = 480
	minHeight = 360
)

// pick drops what would make a bad food photo and sorts the rest: landscape
// first (it fills a 4:3 card, and a package photo is square or upright), then
// other shapes, then media archives and product catalogues. Within a group the source's order stays.
func pick(found []Photo) []Photo {
	kept := make([]Photo, 0, len(found))
	at := map[string]int{} // photo → index in kept
	for _, p := range found {
		if !usable(p) {
			continue
		}
		key := fileName(p.URL)
		if i, dup := at[key]; dup {
			if p.Width > kept[i].Width {
				kept[i] = p
			}
			continue
		}
		at[key] = len(kept)
		kept = append(kept, p)
	}
	slices.SortStableFunc(kept, func(a, b Photo) int { return group(a) - group(b) })
	return kept[:min(len(kept), maxPhotos)]
}

func usable(p Photo) bool {
	if from(p, watermarked) {
		return false
	}
	if p.Width == 0 || p.Height == 0 {
		return true
	}
	ratio := float64(p.Width) / float64(p.Height)
	return p.Width >= minWidth && p.Height >= minHeight && ratio >= 0.6 && ratio <= 2.2
}

// from reports whether the photo or its page is on one of the sites.
func from(p Photo, sites []string) bool {
	return slices.ContainsFunc([]string{p.URL, p.PageURL}, func(u string) bool {
		host := "." + hostOf(u)
		return slices.ContainsFunc(sites, func(s string) bool { return strings.Contains(host, "."+s) })
	})
}

func group(p Photo) int {
	switch {
	case p.Archive || from(p, packages):
		return 2
	case p.Height > 0 && p.Width*10 >= p.Height*12 && p.Width*10 <= p.Height*18:
		return 0
	default:
		return 1
	}
}

// fileName identifies a photo that several sites or engines show: they keep
// its file name. A name too short to tell photos apart ("1.jpg") counts with
// its whole URL.
func fileName(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	if name := path.Base(u.Path); len(name) >= 16 {
		return strings.ToLower(name)
	}
	return raw
}

func hostOf(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return strings.ToLower(u.Hostname())
}
