package imagestore

import (
	"errors"
	"fmt"
	"image"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"

	"github.com/disintegration/imaging"
)

// sizesDir holds the smaller copies, under the base path but outside the
// category directories: they are a cache, so an export leaves them out.
const sizesDir = ".sizes"

const sizeJPEGQuality = 82

// widths are the smaller copies a page may ask for (?w=): a list thumbnail, a
// card or plan tile, a large card. The stored image serves anything larger.
var widths = []int{160, 480, 800}

var storedPath = regexp.MustCompile(`^([a-z]+)/([0-9]+)\.jpg$`)

// ServeHTTP serves a stored image at "<category>/<id>.jpg", with ?w= one of
// the smaller copies. A URL with a version (?v=) never changes its content,
// so the browser keeps it; any other is checked again on each use.
func (s *Store) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	m := storedPath.FindStringSubmatch(r.URL.Path)
	if m == nil {
		http.NotFound(w, r)
		return
	}
	path := filepath.Join(s.basePath, m[1], m[2]+".jpg")
	if q := r.URL.Query().Get("w"); q != "" {
		width, err := strconv.Atoi(q)
		if err != nil || !knownWidth(width) {
			http.Error(w, "unknown image width", http.StatusBadRequest)
			return
		}
		path, err = s.sized(m[1], m[2]+".jpg", width)
		if errors.Is(err, fs.ErrNotExist) {
			http.NotFound(w, r)
			return
		}
		if err != nil {
			http.Error(w, "image unavailable", http.StatusInternalServerError)
			return
		}
	}
	if _, err := os.Stat(path); err != nil {
		http.NotFound(w, r)
		return
	}
	cache := "no-cache"
	if r.URL.Query().Get("v") != "" {
		cache = "private, max-age=31536000, immutable"
	}
	w.Header().Set("Cache-Control", cache)
	http.ServeFile(w, r, path)
}

func knownWidth(w int) bool {
	for _, k := range widths {
		if k == w {
			return true
		}
	}
	return false
}

// sized returns the path of the copy of category/name that is width wide,
// making it on first use. A copy carries the modification time of the image
// it was made from, so a replaced image gets new copies. An image that is not
// wider than width is its own copy.
func (s *Store) sized(category, name string, width int) (string, error) {
	src := filepath.Join(s.basePath, category, name)
	dst := filepath.Join(s.basePath, sizesDir, strconv.Itoa(width), category, name)

	// One resize at a time: a page of cards asks for many at once, and the
	// server may be a small ARM board.
	s.sizing.Lock()
	defer s.sizing.Unlock()

	srcInfo, err := os.Stat(src)
	if err != nil {
		return "", err
	}
	if dstInfo, err := os.Stat(dst); err == nil && dstInfo.ModTime().Equal(srcInfo.ModTime()) {
		return dst, nil
	}
	// The header is enough to see that a small image needs no copy.
	have, err := storedWidth(src)
	if err != nil {
		return "", err
	}
	if have <= width {
		return src, nil
	}
	img, err := imaging.Open(src)
	if err != nil {
		return "", fmt.Errorf("open image: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return "", fmt.Errorf("create sizes dir: %w", err)
	}
	tmp, err := os.CreateTemp(filepath.Dir(dst), "tmp-")
	if err != nil {
		return "", fmt.Errorf("save size: %w", err)
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	err = imaging.Encode(tmp, imaging.Resize(img, width, 0, imaging.Lanczos), imaging.JPEG, imaging.JPEGQuality(sizeJPEGQuality))
	if err := errors.Join(err, tmp.Close()); err != nil {
		return "", fmt.Errorf("save size: %w", err)
	}
	if err := os.Chtimes(tmp.Name(), srcInfo.ModTime(), srcInfo.ModTime()); err != nil {
		return "", fmt.Errorf("save size: %w", err)
	}
	if err := os.Rename(tmp.Name(), dst); err != nil {
		return "", fmt.Errorf("save size: %w", err)
	}
	return dst, nil
}

func storedWidth(path string) (int, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer func() { _ = f.Close() }()
	cfg, _, err := image.DecodeConfig(f)
	if err != nil {
		return 0, fmt.Errorf("read image size: %w", err)
	}
	return cfg.Width, nil
}

// deleteSizes removes the smaller copies of category/name.
func (s *Store) deleteSizes(category, name string) error {
	var errs []error
	for _, w := range widths {
		err := os.Remove(filepath.Join(s.basePath, sizesDir, strconv.Itoa(w), category, name))
		if !errors.Is(err, fs.ErrNotExist) {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}
