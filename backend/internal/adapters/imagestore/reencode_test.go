package imagestore_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/gif"
	"image/jpeg"
	"testing"

	"github.com/disintegration/imaging"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/adapters/imagestore"
)

func TestReencode_KeepsImageFormats(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 4, 3))
	var jpg, gf bytes.Buffer
	require.NoError(t, jpeg.Encode(&jpg, img, nil))
	require.NoError(t, gif.Encode(&gf, img, nil))

	cases := []struct {
		name, wantType string
		in             []byte
	}{
		{"png", "image/png", createTestImage(t, 4, 3)},
		{"jpeg", "image/jpeg", jpg.Bytes()},
		{"gif becomes png", "image/png", gf.Bytes()},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out, ct, err := imagestore.Reencode(tc.in)
			require.NoError(t, err)
			assert.Equal(t, tc.wantType, ct)
			got, _, err := image.DecodeConfig(bytes.NewReader(out))
			require.NoError(t, err)
			assert.Equal(t, image.Config{Width: 4, Height: 3, ColorModel: got.ColorModel}, got)
		})
	}
}

// Only bytes the decoders understand go out: markup, SVG and polyglots
// with an image extension are refused.
func TestReencode_RefusesNonImages(t *testing.T) {
	cases := map[string]string{
		"html":  `<html><script>alert(1)</script></html>`,
		"svg":   `<svg xmlns="http://www.w3.org/2000/svg" onload="alert(1)"/>`,
		"empty": ``,
		"json":  `{"a":1}`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			_, _, err := imagestore.Reencode([]byte(body))
			require.ErrorIs(t, err, imagestore.ErrNotImage)
		})
	}
}

// The re-encoded bytes are fresh: anything appended after the image data
// (a script tail, a second file) does not survive.
func TestReencode_DropsTrailingBytes(t *testing.T) {
	in := append(createTestImage(t, 2, 2), []byte("<script>alert(1)</script>")...)
	out, _, err := imagestore.Reencode(in)
	require.NoError(t, err)
	assert.NotContains(t, string(out), "<script>")
}

// A small file that declares huge dimensions (a decompression bomb) is
// refused before its pixels are allocated.
func TestReencode_RefusesHugeDimensions(t *testing.T) {
	_, _, err := imagestore.Reencode(pngHeader(20000, 20000))
	require.ErrorIs(t, err, imagestore.ErrImageTooLarge)
}

// pngHeader is a PNG signature plus a valid IHDR chunk for w x h: enough for
// image.DecodeConfig, no pixel data.
func pngHeader(w, h uint32) []byte {
	var ihdr bytes.Buffer
	ihdr.WriteString("IHDR")
	_ = binary.Write(&ihdr, binary.BigEndian, w)
	_ = binary.Write(&ihdr, binary.BigEndian, h)
	ihdr.Write([]byte{8, 6, 0, 0, 0}) // 8-bit RGBA
	var out bytes.Buffer
	out.WriteString("\x89PNG\r\n\x1a\n")
	_ = binary.Write(&out, binary.BigEndian, uint32(13))
	out.Write(ihdr.Bytes())
	_ = binary.Write(&out, binary.BigEndian, crc32.ChecksumIEEE(ihdr.Bytes()))
	return out.Bytes()
}

func TestStore_RefusesTIFFAndBMP(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 4, 3))
	for name, f := range map[string]imaging.Format{"tiff": imaging.TIFF, "bmp": imaging.BMP} {
		var buf bytes.Buffer
		require.NoError(t, imaging.Encode(&buf, img, f))

		_, _, err := imagestore.Reencode(buf.Bytes())
		assert.ErrorIs(t, err, imagestore.ErrNotImage, "Reencode %s", name)

		store, err := imagestore.New(t.TempDir(), nil)
		require.NoError(t, err)
		_, err = store.SaveUpload(context.Background(), bytes.NewReader(buf.Bytes()), "foods", 1)
		assert.ErrorIs(t, err, imagestore.ErrNotImage, "SaveUpload %s", name)
	}
}

func TestSaveUpload_RefusesHugeDimensions(t *testing.T) {
	store, err := imagestore.New(t.TempDir(), nil)
	require.NoError(t, err)
	_, err = store.SaveUpload(context.Background(), bytes.NewReader(pngHeader(20000, 20000)), "foods", 1)
	require.ErrorIs(t, err, imagestore.ErrImageTooLarge)
}
