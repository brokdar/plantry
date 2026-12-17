package handlers

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"

	"github.com/jaltszeimer/plantry/backend/internal/adapters/httpfetch"
	"github.com/jaltszeimer/plantry/backend/internal/adapters/imagestore"
	"github.com/jaltszeimer/plantry/backend/internal/domain/importer"
)

const proxyMaxBytes = 10 << 20 // 10 MB

// proxyAccept asks for the formats imagestore.Reencode decodes, so a host
// that negotiates on Accept does not send AVIF or SVG.
const proxyAccept = "image/webp,image/jpeg,image/png,image/gif;q=0.9"

// ImageProxyHandler fetches an image from a user-supplied URL on the server
// side (the browser cannot read image hosts across origins) and returns it
// decoded and re-encoded, so only pixels go back: never the upstream bytes or
// content type. The URL must resolve to public addresses only; the client
// re-checks every redirect hop and the dialled address.
type ImageProxyHandler struct {
	client  *http.Client
	resolve httpfetch.Resolver
}

// NewImageProxyHandler returns a handler that fetches through client, which
// must be an httpfetch.GuardedClient (it dials public addresses only and runs
// the URL check on every redirect). resolve is the first URL check's
// resolver; nil uses net.LookupIP. The client's Timeout is the time limit.
func NewImageProxyHandler(client *http.Client, resolve httpfetch.Resolver) *ImageProxyHandler {
	return &ImageProxyHandler{client: client, resolve: resolve}
}

// Fetch handles POST /api/image/fetch-url.
func (h *ImageProxyHandler) Fetch(w http.ResponseWriter, r *http.Request) {
	var body struct {
		URL string `json:"url"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "error.invalid_body")
		return
	}
	if body.URL == "" {
		writeError(w, http.StatusBadRequest, "error.image.url_invalid")
		return
	}

	if err := h.validateURL(body.URL); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	// The guard runs again on every redirect hop (httpfetch.checkRedirect).
	ctx := importer.WithURLGuard(r.Context(), h.validateURL)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, body.URL, nil)
	if err != nil {
		writeError(w, http.StatusBadRequest, "error.image.url_invalid")
		return
	}
	req.Header.Set("Accept", proxyAccept)
	req.Header.Set("User-Agent", "Plantry/1.0")

	resp, err := h.client.Do(req)
	if err != nil {
		if errors.Is(err, importer.ErrURLBlocked) || errors.Is(err, httpfetch.ErrBlockedURL) {
			slog.WarnContext(r.Context(), "image proxy blocked", "error", err)
			writeError(w, http.StatusBadRequest, string(errBlockedURL))
			return
		}
		noteCause(w, err)
		writeError(w, http.StatusBadGateway, "error.image.url_fetch_failed")
		return
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		noteCause(w, fmt.Errorf("image host answered status %d", resp.StatusCode))
		writeError(w, http.StatusBadGateway, "error.image.url_fetch_failed")
		return
	}

	// One byte past the cap tells an oversized body from one at the limit.
	data, err := io.ReadAll(io.LimitReader(resp.Body, proxyMaxBytes+1))
	if err != nil {
		noteCause(w, err)
		writeError(w, http.StatusBadGateway, "error.image.url_fetch_failed")
		return
	}
	if len(data) > proxyMaxBytes {
		writeError(w, http.StatusBadRequest, "error.image.too_large")
		return
	}

	img, contentType, err := imagestore.Reencode(data)
	switch {
	case errors.Is(err, imagestore.ErrImageTooLarge):
		writeError(w, http.StatusBadRequest, "error.image.too_large")
		return
	case err != nil:
		writeError(w, http.StatusBadRequest, "error.image.not_image")
		return
	}

	filename := "image.png"
	if contentType == "image/jpeg" {
		filename = "image.jpg"
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
	w.Header().Set("Content-Security-Policy", "sandbox")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(img)
}

func (h *ImageProxyHandler) validateURL(raw string) error {
	err := httpfetch.PublicURL(raw, h.resolve, false)
	switch {
	case err == nil:
		return nil
	case errors.Is(err, httpfetch.ErrInvalidURL):
		return errInvalidURL
	default:
		return errBlockedURL
	}
}

type proxyErr string

func (e proxyErr) Error() string { return string(e) }

var (
	errInvalidURL proxyErr = "error.image.url_invalid"
	errBlockedURL proxyErr = "error.image.url_blocked"
)
