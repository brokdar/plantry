package photosearch_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/domain/photosearch"
)

type source struct {
	photos []photosearch.Photo
	err    error
}

func (s source) Search(context.Context, string, string) ([]photosearch.Photo, error) {
	return s.photos, s.err
}

func photo(name string, w, h int) photosearch.Photo {
	return photosearch.Photo{URL: "https://" + name, ThumbURL: "https://t.test/" + name, PageURL: "https://" + name, Width: w, Height: h}
}

func urls(ps []photosearch.Photo) []string {
	out := []string{}
	for _, p := range ps {
		out = append(out, p.URL)
	}
	return out
}

func search(t *testing.T, in ...photosearch.Photo) []string {
	t.Helper()
	got, err := photosearch.New(source{photos: in}).Search(context.Background(), "Kichererbsen", "de")
	require.NoError(t, err)
	return urls(got)
}

func TestSearch_LandscapeFirstArchivesLast(t *testing.T) {
	archive := photo("wiki.test/harvest.jpg", 1600, 1200)
	archive.Archive = true
	got := search(t,
		archive,
		photo("shop.test/package.jpg", 1200, 1200),
		photo("a.test/bowl.jpg", 1500, 1000),
		photo("b.test/unknown.jpg", 0, 0),
		photo("c.test/pan.jpg", 1024, 768),
	)
	assert.Equal(t, []string{
		"https://a.test/bowl.jpg", "https://c.test/pan.jpg",
		"https://shop.test/package.jpg", "https://b.test/unknown.jpg",
		"https://wiki.test/harvest.jpg",
	}, got)
}

func TestSearch_DropsBadPhotos(t *testing.T) {
	stock := photo("cdn.test/x.jpg", 1500, 1000)
	stock.PageURL = "https://www.shutterstock.com/de/1"
	got := search(t,
		photo("a.test/small.jpg", 400, 300),
		photo("a.test/banner.jpg", 3000, 600),
		photo("a.test/recipe-pin.jpg", 1000, 2100),
		photo("i.pinimg.com/736x/1.jpg", 1500, 1000),
		stock,
		photo("salamy.test/good.jpg", 1500, 1000), // not alamy
	)
	assert.Equal(t, []string{"https://salamy.test/good.jpg"}, got)
}

func TestSearch_SamePhotoOnceInItsLargestSize(t *testing.T) {
	got := search(t,
		photo("a.test/kichererbsen-in-schale.jpg?w=900", 900, 600),
		photo("b.test/copy/Kichererbsen-in-Schale.jpg", 1500, 1000),
		photo("a.test/1.jpg", 1500, 1000),
		photo("b.test/1.jpg", 1500, 1000),
	)
	assert.Equal(t, []string{
		"https://b.test/copy/Kichererbsen-in-Schale.jpg", "https://a.test/1.jpg", "https://b.test/1.jpg",
	}, got)
}

func TestSearch_Limit(t *testing.T) {
	var in []photosearch.Photo
	for i := range 60 {
		in = append(in, photo(fmt.Sprintf("a.test/%d.jpg", i), 1500, 1000))
	}
	assert.Len(t, search(t, in...), 24)
}

func TestSearch_Errors(t *testing.T) {
	_, err := photosearch.New(nil).Search(context.Background(), "x", "de")
	require.ErrorIs(t, err, photosearch.ErrNotConfigured)

	down := errors.New("down")
	_, err = photosearch.New(source{err: down}).Search(context.Background(), "x", "de")
	require.ErrorIs(t, err, down)
}

func TestSearch_ProductCataloguesLast(t *testing.T) {
	got := search(t,
		photo("images.openfoodfacts.org/front.jpg", 1500, 1000),
		photo("cdn.knuspr.de/hummus.jpg", 1500, 1000),
		photo("a.test/plate.jpg", 900, 900),
		photo("b.test/bowl.jpg", 1500, 1000),
	)
	assert.Equal(t, []string{
		"https://b.test/bowl.jpg", "https://a.test/plate.jpg",
		"https://images.openfoodfacts.org/front.jpg", "https://cdn.knuspr.de/hummus.jpg",
	}, got)
}
