package middleware

import (
	"bytes"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"strconv"

	chimw "github.com/go-chi/chi/v5/middleware"
)

// CrossSiteGuard rejects a state-changing request (POST, PUT, PATCH, DELETE)
// that a browser sent from another site, with 403 error.request.cross_site
// and one warn line. It is net/http's CrossOriginProtection: Sec-Fetch-Site
// same-origin or none passes, any other value fails; without that header
// the Origin must match Host; a request with neither (curl, CLI clients) is
// not from a browser and passes. A reverse proxy needs no setup when the
// browser sends Sec-Fetch-Site (it computes it against the address it shows);
// otherwise the proxy must preserve Host, or the origin must be listed in
// trusted (PLANTRY_TRUSTED_ORIGINS, validated by config.Load; an invalid
// entry panics here).
func CrossSiteGuard(logger *slog.Logger, trusted []string) func(http.Handler) http.Handler {
	cop := http.NewCrossOriginProtection()
	for _, o := range trusted {
		if err := cop.AddTrustedOrigin(o); err != nil {
			panic("middleware: invalid trusted origin " + o + ": " + err.Error())
		}
	}
	cop.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		logger.WarnContext(r.Context(), "http.cross_site_rejected",
			"method", r.Method,
			"path", r.URL.Path,
			"sec_fetch_site", r.Header.Get("Sec-Fetch-Site"),
			"origin", r.Header.Get("Origin"),
			"host", r.Host,
			"request_id", chimw.GetReqID(r.Context()),
		)
		writeKey(w, http.StatusForbidden, "error.request.cross_site")
	}))
	return cop.Handler
}

// RequireBodyType rejects a state-changing request whose body is not JSON,
// or not multipart/form-data where isUpload says the route takes an upload,
// with 415 error.request.content_type and one warn line. A request without a
// body and without a Content-Type passes. A browser sends text/plain,
// urlencoded and multipart bodies across sites without asking first; a JSON
// body needs a CORS preflight, which this server never grants.
func RequireBodyType(logger *slog.Logger, isUpload func(*http.Request) bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !unsafeMethod(r.Method) || bodyTypeOK(r, isUpload(r)) || (r.Header.Get("Content-Type") == "" && bodyless(r)) {
				next.ServeHTTP(w, r)
				return
			}
			logger.WarnContext(r.Context(), "http.content_type_rejected",
				"method", r.Method,
				"path", r.URL.Path,
				"content_type", r.Header.Get("Content-Type"),
				"request_id", chimw.GetReqID(r.Context()),
			)
			writeKey(w, http.StatusUnsupportedMediaType, "error.request.content_type")
		})
	}
}

func unsafeMethod(m string) bool {
	switch m {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return false
	}
	return true
}

// bodyless reports whether r carries no body at all, also with chunked
// encoding (ContentLength -1), where one byte is read and put back.
func bodyless(r *http.Request) bool {
	if r.Body == nil || r.Body == http.NoBody || r.ContentLength == 0 {
		return true
	}
	if r.ContentLength > 0 {
		return false
	}
	var b [1]byte
	n, err := io.ReadFull(r.Body, b[:])
	if n == 0 && err == io.EOF {
		return true
	}
	r.Body = struct {
		io.Reader
		io.Closer
	}{io.MultiReader(bytes.NewReader(b[:n]), r.Body), r.Body}
	return false
}

func bodyTypeOK(r *http.Request, upload bool) bool {
	ct := r.Header.Get("Content-Type")
	if ct == "" {
		return false
	}
	mt, _, err := mime.ParseMediaType(ct)
	if err != nil {
		return false
	}
	if upload {
		return mt == "multipart/form-data"
	}
	return mt == "application/json"
}

func writeKey(w http.ResponseWriter, status int, key string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write([]byte(`{"message_key":"` + key + `","status":` + strconv.Itoa(status) + `}`))
}
