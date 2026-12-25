package imagestore

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"

	"github.com/disintegration/imaging"
)

// maxReencodePixels caps the decoded size (25 MP, about 100 MB of RGBA), so
// a small file that declares huge dimensions is refused before decoding.
const maxReencodePixels = 25_000_000

// Reencode output is a working copy that is cropped and stored afterwards:
// twice the stored size leaves room to zoom in, and the high quality keeps
// the second JPEG pass invisible.
const (
	reencodeDimension = 2 * maxDimension
	reencodeQuality   = 95
)

// Errors returned by Reencode.
var (
	ErrNotImage      = errors.New("imagestore: not a supported image")
	ErrImageTooLarge = errors.New("imagestore: image dimensions too large")
)

// Reencode decodes data as a JPEG, PNG, GIF or WebP image and encodes it
// afresh: a JPEG stays a JPEG, anything else becomes a PNG (keeping
// transparency), scaled down to reencodeDimension. It returns the new bytes and their content type. Anything
// else (SVG, HTML, a truncated file) is ErrNotImage, so only pixels from the
// original bytes survive.
func Reencode(data []byte) ([]byte, string, error) {
	if !supportedFormat(data) {
		return nil, "", fmt.Errorf("%w: unsupported format", ErrNotImage)
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, "", fmt.Errorf("%w: %w", ErrNotImage, err)
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width)*int64(cfg.Height) > maxReencodePixels {
		return nil, "", fmt.Errorf("%w: %dx%d", ErrImageTooLarge, cfg.Width, cfg.Height)
	}
	// The EXIF orientation is applied to the pixels: the new file has no EXIF.
	img, err := imaging.Decode(bytes.NewReader(data), imaging.AutoOrientation(true))
	if err != nil {
		return nil, "", fmt.Errorf("%w: %w", ErrNotImage, err)
	}
	img = fitWithin(img, reencodeDimension)

	var out bytes.Buffer
	if format == "jpeg" {
		if err := jpeg.Encode(&out, img, &jpeg.Options{Quality: reencodeQuality}); err != nil {
			return nil, "", fmt.Errorf("encode jpeg: %w", err)
		}
		return out.Bytes(), "image/jpeg", nil
	}
	if err := png.Encode(&out, img); err != nil {
		return nil, "", fmt.Errorf("encode png: %w", err)
	}
	return out.Bytes(), "image/png", nil
}

// supportedFormat sniffs the magic bytes: only JPEG, PNG, GIF and WebP pass.
// The imaging library also registers TIFF and BMP decoders, which have had
// crash and DoS bugs on crafted input, so those are refused before any decode.
func supportedFormat(data []byte) bool {
	switch {
	case bytes.HasPrefix(data, []byte{0xFF, 0xD8, 0xFF}): // JPEG
	case bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")):
	case bytes.HasPrefix(data, []byte("GIF87a")), bytes.HasPrefix(data, []byte("GIF89a")):
	case len(data) >= 12 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WEBP":
	default:
		return false
	}
	return true
}
