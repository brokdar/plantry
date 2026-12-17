package middleware_test

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	chimw "github.com/go-chi/chi/v5/middleware"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/transport/http/middleware"
)

type reqSpec struct {
	method, path, body string
	headers            map[string]string
}

func run(t *testing.T, mw func(http.Handler) http.Handler, s reqSpec) (*httptest.ResponseRecorder, bool) {
	t.Helper()
	reached := false
	h := chimw.RequestID(mw(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		reached = true
		w.WriteHeader(http.StatusNoContent)
	})))
	var body *strings.Reader
	if s.body != "" {
		body = strings.NewReader(s.body)
	}
	var req *http.Request
	if body != nil {
		req = httptest.NewRequest(s.method, s.path, body)
	} else {
		req = httptest.NewRequest(s.method, s.path, nil)
	}
	req.Host = "plantry.lan:8080"
	for k, v := range s.headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec, reached
}

func logLines(t *testing.T, buf *bytes.Buffer) []map[string]any {
	t.Helper()
	var out []map[string]any
	for _, l := range strings.Split(strings.TrimSpace(buf.String()), "\n") {
		if l == "" {
			continue
		}
		var m map[string]any
		require.NoError(t, json.Unmarshal([]byte(l), &m))
		out = append(out, m)
	}
	return out
}

func TestCrossSite_Decisions(t *testing.T) {
	const jsonBody = `{"a":1}`
	ct := "application/json"
	cases := []struct {
		name  string
		spec  reqSpec
		allow bool
	}{
		{"same-origin fetch", reqSpec{"POST", "/api/x", jsonBody, map[string]string{"Sec-Fetch-Site": "same-origin", "Origin": "http://plantry.lan:8080", "Content-Type": ct}}, true},
		{"typed URL / bookmark", reqSpec{"POST", "/api/x", jsonBody, map[string]string{"Sec-Fetch-Site": "none", "Content-Type": ct}}, true},
		{"cross-site form", reqSpec{"POST", "/api/x", jsonBody, map[string]string{"Sec-Fetch-Site": "cross-site", "Origin": "https://evil.example", "Content-Type": ct}}, false},
		{"same-site other port", reqSpec{"POST", "/api/x", jsonBody, map[string]string{"Sec-Fetch-Site": "same-site", "Origin": "http://plantry.lan:3000", "Content-Type": ct}}, false},
		{"cross-site delete", reqSpec{"DELETE", "/api/x", "", map[string]string{"Sec-Fetch-Site": "cross-site"}}, false},
		{"cross-site put", reqSpec{"PUT", "/api/x", jsonBody, map[string]string{"Sec-Fetch-Site": "cross-site", "Content-Type": ct}}, false},
		{"cross-site patch", reqSpec{"PATCH", "/api/x", jsonBody, map[string]string{"Sec-Fetch-Site": "cross-site", "Content-Type": ct}}, false},
		{"cross-site GET is a read", reqSpec{"GET", "/api/x", "", map[string]string{"Sec-Fetch-Site": "cross-site"}}, true},
		{"old browser, matching Origin", reqSpec{"POST", "/api/x", jsonBody, map[string]string{"Origin": "http://plantry.lan:8080", "Content-Type": ct}}, true},
		{"old browser, foreign Origin", reqSpec{"POST", "/api/x", jsonBody, map[string]string{"Origin": "https://evil.example", "Content-Type": ct}}, false},
		{"old browser, null Origin", reqSpec{"POST", "/api/x", jsonBody, map[string]string{"Origin": "null", "Content-Type": ct}}, false},
		{"curl: no Origin, no Sec-Fetch-Site", reqSpec{"POST", "/api/x", jsonBody, map[string]string{"Content-Type": ct}}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var logs bytes.Buffer
			rec, reached := run(t, middleware.CrossSiteGuard(slog.New(slog.NewJSONHandler(&logs, nil)), nil), tc.spec)
			assert.Equal(t, tc.allow, reached)
			if tc.allow {
				assert.Equal(t, http.StatusNoContent, rec.Code)
				assert.Empty(t, logs.String())
				return
			}
			assert.Equal(t, http.StatusForbidden, rec.Code)
			assert.JSONEq(t, `{"message_key":"error.request.cross_site","status":403}`, rec.Body.String())
			lines := logLines(t, &logs)
			require.Len(t, lines, 1)
			assert.Equal(t, "WARN", lines[0]["level"])
			assert.Equal(t, "http.cross_site_rejected", lines[0]["msg"])
			assert.NotEmpty(t, lines[0]["request_id"])
			assert.Equal(t, tc.spec.method, lines[0]["method"])
		})
	}
}

func bodyType(r *http.Request) string {
	switch r.URL.Path {
	case "/api/upload":
		return "multipart/form-data"
	case "/api/zip":
		return "application/zip"
	}
	return "application/json"
}

func TestContentType_Decisions(t *testing.T) {
	const body = `{"url":"x","a":"="}`
	cases := []struct {
		name  string
		spec  reqSpec
		allow bool
	}{
		{"json", reqSpec{"POST", "/api/x", body, map[string]string{"Content-Type": "application/json"}}, true},
		{"json with charset", reqSpec{"PUT", "/api/x", body, map[string]string{"Content-Type": "application/json; charset=utf-8"}}, true},
		{"no body, no type", reqSpec{"POST", "/api/x/confirm", "", nil}, true},
		{"delete, no body", reqSpec{"DELETE", "/api/x", "", nil}, true},
		{"GET with any type", reqSpec{"GET", "/api/x", "", map[string]string{"Content-Type": "text/plain"}}, true},
		{"text/plain form body", reqSpec{"POST", "/api/x", body, map[string]string{"Content-Type": "text/plain"}}, false},
		{"urlencoded form", reqSpec{"POST", "/api/x", "a=b", map[string]string{"Content-Type": "application/x-www-form-urlencoded"}}, false},
		{"multipart on a JSON route", reqSpec{"POST", "/api/x", "--b--", map[string]string{"Content-Type": "multipart/form-data; boundary=b"}}, false},
		{"body without a type", reqSpec{"POST", "/api/x", body, nil}, false},
		{"empty body typed text/plain", reqSpec{"POST", "/api/x", "", map[string]string{"Content-Type": "text/plain"}}, false},
		{"malformed type", reqSpec{"POST", "/api/x", body, map[string]string{"Content-Type": "application/json; ="}}, false},
		{"upload multipart", reqSpec{"POST", "/api/upload", "--b--", map[string]string{"Content-Type": "multipart/form-data; boundary=b"}}, true},
		{"upload as text/plain", reqSpec{"POST", "/api/upload", "x", map[string]string{"Content-Type": "text/plain"}}, false},
		{"upload as json", reqSpec{"POST", "/api/upload", body, map[string]string{"Content-Type": "application/json"}}, false},
		{"upload delete, no body", reqSpec{"DELETE", "/api/upload", "", nil}, true},
		{"zip on a zip route", reqSpec{"POST", "/api/zip", "PK", map[string]string{"Content-Type": "application/zip"}}, true},
		{"json on a zip route", reqSpec{"POST", "/api/zip", body, map[string]string{"Content-Type": "application/json"}}, false},
		{"zip on a JSON route", reqSpec{"POST", "/api/x", "PK", map[string]string{"Content-Type": "application/zip"}}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var logs bytes.Buffer
			mw := middleware.RequireBodyType(slog.New(slog.NewJSONHandler(&logs, nil)), bodyType)
			rec, reached := run(t, mw, tc.spec)
			assert.Equal(t, tc.allow, reached)
			if tc.allow {
				assert.Empty(t, logs.String())
				return
			}
			assert.Equal(t, http.StatusUnsupportedMediaType, rec.Code)
			assert.JSONEq(t, `{"message_key":"error.request.content_type","status":415}`, rec.Body.String())
			lines := logLines(t, &logs)
			require.Len(t, lines, 1)
			assert.Equal(t, "WARN", lines[0]["level"])
			assert.Equal(t, "http.content_type_rejected", lines[0]["msg"])
			assert.NotEmpty(t, lines[0]["request_id"])
		})
	}
}

func TestCrossSite_TrustedOrigins(t *testing.T) {
	// Behind a proxy that does not keep Host and a browser that sends no Sec-Fetch-Site.
	proxied := func(origin string) reqSpec {
		return reqSpec{"POST", "/api/x", `{"a":1}`, map[string]string{"Origin": origin, "Content-Type": "application/json"}}
	}
	cases := []struct {
		name    string
		trusted []string
		spec    reqSpec
		allow   bool
	}{
		{"mismatch, not listed", nil, proxied("https://plantry.example.com"), false},
		{"mismatch, listed", []string{"https://plantry.example.com"}, proxied("https://plantry.example.com"), true},
		{"listed, other origin still refused", []string{"https://plantry.example.com"}, proxied("https://evil.example"), false},
		{
			"listed, cross-site Sec-Fetch-Site still refused",
			[]string{"https://plantry.example.com"},
			reqSpec{"POST", "/api/x", `{"a":1}`, map[string]string{"Sec-Fetch-Site": "cross-site", "Origin": "https://evil.example", "Content-Type": "application/json"}},
			false,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var logs bytes.Buffer
			_, reached := run(t, middleware.CrossSiteGuard(slog.New(slog.NewJSONHandler(&logs, nil)), tc.trusted), tc.spec)
			assert.Equal(t, tc.allow, reached)
			if !tc.allow {
				lines := logLines(t, &logs)
				require.Len(t, lines, 1)
				assert.Equal(t, tc.spec.headers["Origin"], lines[0]["origin"])
				assert.Equal(t, "plantry.lan:8080", lines[0]["host"])
				assert.NotContains(t, lines[0], "content_type")
			}
		})
	}
}

func TestContentType_ChunkedBodyless(t *testing.T) {
	var logs bytes.Buffer
	mw := middleware.RequireBodyType(slog.New(slog.NewJSONHandler(&logs, nil)), bodyType)
	serve := func(body string, ct string) (int, string) {
		var got string
		h := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			b, _ := io.ReadAll(r.Body)
			got = string(b)
			w.WriteHeader(http.StatusNoContent)
		}))
		req := httptest.NewRequest("POST", "/api/x", io.NopCloser(strings.NewReader(body)))
		req.ContentLength = -1 // chunked
		if ct != "" {
			req.Header.Set("Content-Type", ct)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code, got
	}
	code, _ := serve("", "")
	assert.Equal(t, http.StatusNoContent, code, "empty chunked body, no type")
	code, _ = serve("", "text/plain")
	assert.Equal(t, http.StatusUnsupportedMediaType, code, "a wrong declared type is rejected even when empty")
	code, _ = serve("a=b", "")
	assert.Equal(t, http.StatusUnsupportedMediaType, code, "real chunked body without a type")
	code, _ = serve("a=b", "text/plain")
	assert.Equal(t, http.StatusUnsupportedMediaType, code)
	code, got := serve(`{"a":1}`, "application/json")
	assert.Equal(t, http.StatusNoContent, code)
	assert.Equal(t, `{"a":1}`, got)
}
