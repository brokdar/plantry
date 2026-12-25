package imagestore_test

import (
	"bytes"
	"context"
	"image"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/adapters/imagestore"
)

func storeWith(t *testing.T, id int64, width, height int) *imagestore.Store {
	t.Helper()
	store, err := imagestore.New(t.TempDir(), nil)
	require.NoError(t, err)
	save(t, store, id, width, height)
	return store
}

func save(t *testing.T, store *imagestore.Store, id int64, width, height int) {
	t.Helper()
	_, err := store.SaveUpload(context.Background(), bytes.NewReader(createTestImage(t, width, height)), "foods", id)
	require.NoError(t, err)
}

func get(store *imagestore.Store, path string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/images/"+path, nil)
	http.StripPrefix("/images/", store).ServeHTTP(rec, req)
	return rec
}

func size(t *testing.T, rec *httptest.ResponseRecorder) [2]int {
	t.Helper()
	require.Equal(t, http.StatusOK, rec.Code)
	cfg, format, err := image.DecodeConfig(rec.Body)
	require.NoError(t, err)
	require.Equal(t, "jpeg", format)
	return [2]int{cfg.Width, cfg.Height}
}

func TestServe_Sizes(t *testing.T) {
	store := storeWith(t, 7, 1200, 900)
	assert.Equal(t, [2]int{1200, 900}, size(t, get(store, "foods/7.jpg")))
	assert.Equal(t, [2]int{160, 120}, size(t, get(store, "foods/7.jpg?w=160")))
	assert.Equal(t, [2]int{480, 360}, size(t, get(store, "foods/7.jpg?w=480")))
	assert.Equal(t, [2]int{800, 600}, size(t, get(store, "foods/7.jpg?w=800")))
	// The second request is served from the saved copy.
	assert.Equal(t, [2]int{480, 360}, size(t, get(store, "foods/7.jpg?w=480")))
}

func TestServe_NeverEnlarges(t *testing.T) {
	store := storeWith(t, 7, 300, 200)
	assert.Equal(t, [2]int{300, 200}, size(t, get(store, "foods/7.jpg?w=480")))
	assert.Equal(t, [2]int{160, 107}, size(t, get(store, "foods/7.jpg?w=160")))
}

func TestServe_ReplacedImageGetsNewCopies(t *testing.T) {
	store := storeWith(t, 7, 1200, 900)
	assert.Equal(t, [2]int{480, 360}, size(t, get(store, "foods/7.jpg?w=480")))

	save(t, store, 7, 1000, 1000)
	// Older than the copy, as after an import: only "different" counts.
	old := time.Now().Add(-time.Hour)
	require.NoError(t, os.Chtimes(filepath.Join(store.BasePath(), "foods", "7.jpg"), old, old))
	assert.Equal(t, [2]int{480, 480}, size(t, get(store, "foods/7.jpg?w=480")))
}

func TestServe_CacheControl(t *testing.T) {
	store := storeWith(t, 7, 1200, 900)
	assert.Equal(t, "no-cache", get(store, "foods/7.jpg?w=160").Header().Get("Cache-Control"))
	assert.Contains(t, get(store, "foods/7.jpg?w=160&v=1").Header().Get("Cache-Control"), "immutable")
	missing := get(store, "foods/8.jpg?w=160&v=1")
	assert.Equal(t, http.StatusNotFound, missing.Code)
	assert.Empty(t, missing.Header().Get("Cache-Control"), "a missing image must not be remembered")
}

func TestServe_Refuses(t *testing.T) {
	store := storeWith(t, 7, 1200, 900)
	assert.Equal(t, http.StatusBadRequest, get(store, "foods/7.jpg?w=481").Code)
	assert.Equal(t, http.StatusBadRequest, get(store, "foods/7.jpg?w=x").Code)
	for _, p := range []string{"", "foods/", "foods/8.jpg", ".sizes/160/foods/7.jpg", "foods/../foods/7.jpg", "foods/7.png"} {
		assert.Equal(t, http.StatusNotFound, get(store, p).Code, p)
	}
}

func TestDelete_RemovesCopies(t *testing.T) {
	store := storeWith(t, 7, 1200, 900)
	get(store, "foods/7.jpg?w=160")
	get(store, "foods/7.jpg?w=800")
	require.NoError(t, store.Delete("foods", 7))
	require.NoError(t, filepath.WalkDir(store.BasePath(), func(p string, d fs.DirEntry, err error) error {
		require.NoError(t, err)
		assert.True(t, d.IsDir(), "left behind: %s", p)
		return nil
	}))
	assert.Equal(t, http.StatusNotFound, get(store, "foods/7.jpg?w=160").Code)
}

func TestReencode_CapsTheLongEdge(t *testing.T) {
	out, _, err := imagestore.Reencode(createTestImage(t, 4800, 1200))
	require.NoError(t, err)
	cfg, _, err := image.DecodeConfig(bytes.NewReader(out))
	require.NoError(t, err)
	assert.Equal(t, [2]int{2400, 600}, [2]int{cfg.Width, cfg.Height})
}
