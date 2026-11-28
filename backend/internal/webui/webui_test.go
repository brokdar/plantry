package webui

import (
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"
)

func TestHandler(t *testing.T) {
	h := newHandler(fstest.MapFS{
		"index.html":      {Data: []byte("<!doctype html>shell")},
		"favicon.svg":     {Data: []byte("<svg/>")},
		"assets/app-1.js": {Data: []byte("console.log(1)")},
	})

	tests := []struct {
		name      string
		path      string
		wantCode  int
		wantCache string
		wantBody  string
	}{
		{"index", "/", http.StatusOK, "no-cache", "shell"},
		{"client route falls back to the shell", "/recipes/3", http.StatusOK, "no-cache", "shell"},
		{"hashed asset is immutable", "/assets/app-1.js", http.StatusOK, "public, max-age=31536000, immutable", "console.log(1)"},
		{"unhashed file is revalidated", "/favicon.svg", http.StatusOK, "no-cache", "<svg/>"},
		{"missing asset is a 404", "/assets/gone-2.js", http.StatusNotFound, "", ""},
		{"missing file with an extension is a 404", "/missing.png", http.StatusNotFound, "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tt.path, nil))

			if rec.Code != tt.wantCode {
				t.Fatalf("status = %d, want %d", rec.Code, tt.wantCode)
			}
			if got := rec.Header().Get("Cache-Control"); got != tt.wantCache {
				t.Errorf("Cache-Control = %q, want %q", got, tt.wantCache)
			}
			if tt.wantBody != "" && !strings.Contains(rec.Body.String(), tt.wantBody) {
				t.Errorf("body = %q, want it to contain %q", rec.Body.String(), tt.wantBody)
			}
		})
	}
}

// The shell and the files it loads carry the Content-Security-Policy: only
// the app's own scripts run, nothing embeds or frames it, and no <base>
// can redirect its relative URLs.
func TestHandler_ContentSecurityPolicy(t *testing.T) {
	h := newHandler(fstest.MapFS{
		"index.html":      {Data: []byte("<!doctype html>shell")},
		"assets/app-1.js": {Data: []byte("console.log(1)")},
	})
	want := []string{
		"default-src 'self'",
		"script-src 'self' 'wasm-unsafe-eval'",
		"object-src 'none'",
		"base-uri 'none'",
		"frame-ancestors 'none'",
		"form-action 'self'",
	}
	for _, path := range []string{"/", "/plan", "/assets/app-1.js"} {
		t.Run(path, func(t *testing.T) {
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
			csp := rec.Header().Get("Content-Security-Policy")
			directives := map[string]bool{}
			for _, d := range strings.Split(csp, ";") {
				directives[strings.TrimSpace(d)] = true
			}
			for _, d := range want {
				if !directives[d] {
					t.Errorf("CSP %q lacks %q", csp, d)
				}
			}
			if strings.Contains(csp, "'unsafe-eval'") || strings.Contains(csp, "script-src 'self' 'unsafe-inline'") {
				t.Errorf("CSP %q allows script eval or inline script", csp)
			}
		})
	}
}

// connect-src names the exact zxing-wasm release the frontend resolves
// (frontend/bun.lock; package.json has none, barcode-detector pulls it in);
// bumping barcode-detector without the CSP would break the barcode scanner.
func TestZxingWasmVersionMatchesFrontend(t *testing.T) {
	raw, err := os.ReadFile("../../../frontend/bun.lock")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`"zxing-wasm": \["zxing-wasm@([^"]+)"`).FindSubmatch(raw)
	if m == nil {
		t.Fatal("zxing-wasm not found in frontend/bun.lock")
	}
	got := string(m[1])
	if got != zxingWasmVersion {
		t.Fatalf("frontend/bun.lock resolves zxing-wasm %q, webui.go zxingWasmVersion is %q: update both", got, zxingWasmVersion)
	}
	if !strings.Contains(contentSecurityPolicy, "connect-src 'self' https://fastly.jsdelivr.net/npm/zxing-wasm@"+got+"/dist/;") {
		t.Fatalf("CSP does not pin zxing-wasm@%s: %s", got, contentSecurityPolicy)
	}
}

// The production constructor (the real embedded FS, whatever the build put
// there) sets the policy on an SPA route, the root and a missing asset.
func TestHandler_EmbeddedFSCarriesCSP(t *testing.T) {
	h, err := Handler()
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/", "/plan/new", "/assets/missing-0000.js"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if got := rec.Header().Get("Content-Security-Policy"); got != contentSecurityPolicy {
			t.Errorf("%s: CSP = %q", path, got)
		}
	}
}
