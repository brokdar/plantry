package handlers

import (
	"bytes"
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jaltszeimer/plantry/backend/internal/adapters/httpfetch"
)

func testImagePNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 10, 10))
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// testResolve is the handler's URL check resolver: IP literals are
// themselves, internal.test is a private address, any other name is public.
func testResolve(host string) ([]net.IP, error) {
	if ip := net.ParseIP(host); ip != nil {
		return []net.IP{ip}, nil
	}
	if host == "internal.test" {
		return []net.IP{net.ParseIP("10.0.0.7")}, nil
	}
	return []net.IP{net.ParseIP("93.184.216.34")}, nil
}

// loopbackClient is the guarded client with every name dialled on 127.0.0.1,
// so a test server stands in for a public host. The dial guard still blocks
// private and link-local addresses; the handler's per-hop URL check (which
// uses testResolve, no loopback) blocks the redirects under test.
func loopbackClient() *http.Client {
	return httpfetch.GuardedClient(func(host string) ([]net.IP, error) {
		if ip := net.ParseIP(host); ip != nil {
			return []net.IP{ip}, nil
		}
		return []net.IP{net.ParseIP("127.0.0.1")}, nil
	}, true)
}

func newProxy() *ImageProxyHandler {
	return NewImageProxyHandler(loopbackClient(), testResolve)
}

// publicURL is srv's URL with its host replaced by a public-looking name.
func publicURL(t *testing.T, srv *httptest.Server, path string) string {
	t.Helper()
	u, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	return "http://public.test:" + u.Port() + path
}

func doFetch(t *testing.T, h *ImageProxyHandler, body string) *httptest.ResponseRecorder {
	t.Helper()
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/image/fetch-url", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	h.Fetch(rr, req)
	return rr
}

func fetchURL(u string) string {
	b, _ := json.Marshal(map[string]string{"url": u})
	return string(b)
}

func proxyKey(t *testing.T, rr *httptest.ResponseRecorder) string {
	t.Helper()
	var body map[string]any
	_ = json.NewDecoder(rr.Body).Decode(&body)
	k, _ := body["message_key"].(string)
	return k
}

func serveBody(t *testing.T, contentType string, body []byte) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", contentType)
		_, _ = w.Write(body)
	}))
	t.Cleanup(srv.Close)
	return srv
}

// A real image comes back re-encoded, typed from the new bytes, and boxed:
// a download in a sandbox that the browser never sniffs.
func TestImageProxy_Success(t *testing.T) {
	srv := serveBody(t, "application/octet-stream", testImagePNG(t))

	rr := doFetch(t, newProxy(), fetchURL(publicURL(t, srv, "/x.png")))
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d body = %s", rr.Code, rr.Body.String())
	}
	want := map[string]string{
		"Content-Type":            "image/png",
		"Content-Security-Policy": "sandbox",
		"X-Content-Type-Options":  "nosniff",
		"Content-Disposition":     `attachment; filename="image.png"`,
	}
	for k, v := range want {
		if got := rr.Header().Get(k); got != v {
			t.Errorf("%s = %q, want %q", k, got, v)
		}
	}
	if _, err := png.Decode(rr.Body); err != nil {
		t.Errorf("body is not a png: %v", err)
	}
}

// Whatever the upstream calls it, markup and SVG never go out.
func TestImageProxy_RefusesNonImages(t *testing.T) {
	cases := map[string]struct{ ct, body string }{
		"html":           {"text/html", `<html><script>alert(document.domain)</script></html>`},
		"html as png":    {"image/png", `<html><script>alert(document.domain)</script></html>`},
		"svg":            {"image/svg+xml", `<svg xmlns="http://www.w3.org/2000/svg" onload="alert(1)"/>`},
		"truncated jpeg": {"image/jpeg", "\xff\xd8\xff\xe0"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			srv := serveBody(t, tc.ct, []byte(tc.body))
			rr := doFetch(t, newProxy(), fetchURL(publicURL(t, srv, "/p")))
			if rr.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400", rr.Code)
			}
			if ct := rr.Header().Get("Content-Type"); ct != "application/json" {
				t.Errorf("content-type = %q", ct)
			}
			if k := proxyKey(t, rr); k != "error.image.not_image" {
				t.Errorf("message_key = %q", k)
			}
		})
	}
}

func TestImageProxy_RejectsPrivateIP(t *testing.T) {
	cases := []string{
		"127.0.0.1", "10.0.0.5", "192.168.1.1", "[::1]", "169.254.169.254", "[::ffff:127.0.0.1]",
	}
	for _, host := range cases {
		t.Run(host, func(t *testing.T) {
			rr := doFetch(t, newProxy(), fetchURL("http://"+host+"/x.png"))
			if rr.Code != http.StatusBadRequest {
				t.Fatalf("status = %d", rr.Code)
			}
			if k := proxyKey(t, rr); k != "error.image.url_blocked" {
				t.Errorf("message_key = %q", k)
			}
		})
	}
}

// A public URL that redirects to an internal address is refused at the
// redirect, before anything is fetched from the internal host.
func TestImageProxy_BlocksRedirectToInternal(t *testing.T) {
	targets := map[string]string{
		"loopback":            "http://127.0.0.1:PORT/x.png",
		"rfc1918":             "http://192.168.1.10:PORT/x.png",
		"link-local metadata": "http://169.254.169.254/latest/meta-data/",
		"ipv6 loopback":       "http://[::1]:PORT/x.png",
		"ipv4-mapped ipv6":    "http://[::ffff:127.0.0.1]:PORT/x.png",
		"name to internal":    "http://internal.test:PORT/x.png",
	}
	img := testImagePNG(t)
	for name, target := range targets {
		t.Run(name, func(t *testing.T) {
			var internalHits atomic.Int32
			var srv *httptest.Server
			srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/start" {
					u, _ := url.Parse(srv.URL)
					http.Redirect(w, r, strings.Replace(target, "PORT", u.Port(), 1), http.StatusFound)
					return
				}
				internalHits.Add(1)
				w.Header().Set("Content-Type", "image/png")
				_, _ = w.Write(img)
			}))
			t.Cleanup(srv.Close)

			rr := doFetch(t, newProxy(), fetchURL(publicURL(t, srv, "/start")))
			if rr.Code != http.StatusBadRequest {
				t.Fatalf("status = %d body = %s", rr.Code, rr.Body.String())
			}
			if k := proxyKey(t, rr); k != "error.image.url_blocked" {
				t.Errorf("message_key = %q", k)
			}
			if n := internalHits.Load(); n != 0 {
				t.Errorf("internal target fetched %d times", n)
			}
		})
	}
}

// A name that passes the first check but resolves to an internal address
// when dialled (DNS rebinding) is refused by the dial guard.
func TestImageProxy_DialGuardBlocksRebinding(t *testing.T) {
	for _, ip := range []string{"10.0.0.7", "127.0.0.1", "169.254.169.254", "::1", "::ffff:127.0.0.1"} {
		t.Run(ip, func(t *testing.T) {
			client := httpfetch.GuardedClient(func(string) ([]net.IP, error) {
				return []net.IP{net.ParseIP(ip)}, nil
			}, false)
			h := NewImageProxyHandler(client, testResolve)
			rr := doFetch(t, h, fetchURL("http://rebind.test/x.png"))
			if rr.Code != http.StatusBadRequest {
				t.Fatalf("status = %d", rr.Code)
			}
			if k := proxyKey(t, rr); k != "error.image.url_blocked" {
				t.Errorf("message_key = %q", k)
			}
		})
	}
}

// The production client (no loopback) refuses to connect to a loopback
// server even when the first check was fooled.
func TestImageProxy_ProductionClientNeverDialsLoopback(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		hits.Add(1)
	}))
	t.Cleanup(srv.Close)

	public := func(string) ([]net.IP, error) { return []net.IP{net.ParseIP("93.184.216.34")}, nil }
	h := NewImageProxyHandler(httpfetch.GuardedClient(nil, false), public)
	rr := doFetch(t, h, fetchURL(srv.URL+"/x.png"))
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("status = %d", rr.Code)
	}
	if hits.Load() != 0 {
		t.Error("loopback server was contacted")
	}
}

func TestImageProxy_RejectsNonHTTPScheme(t *testing.T) {
	rr := doFetch(t, newProxy(), `{"url":"file:///etc/passwd"}`)
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("status = %d", rr.Code)
	}
}

func TestImageProxy_DNSFailureBlocks(t *testing.T) {
	h := NewImageProxyHandler(loopbackClient(), func(string) ([]net.IP, error) {
		return nil, errors.New("dns lookup failed")
	})
	rr := doFetch(t, h, `{"url":"http://nonexistent.example/x.png"}`)
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("status = %d", rr.Code)
	}
}

func TestImageProxy_EmptyURL(t *testing.T) {
	rr := doFetch(t, newProxy(), `{"url":""}`)
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("status = %d", rr.Code)
	}
}

func TestImageProxy_InvalidBody(t *testing.T) {
	rr := doFetch(t, newProxy(), `not-json`)
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("status = %d", rr.Code)
	}
}

func TestImageProxy_UpstreamError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "not found", http.StatusNotFound)
	}))
	t.Cleanup(srv.Close)

	rr := doFetch(t, newProxy(), fetchURL(publicURL(t, srv, "/missing")))
	if rr.Code != http.StatusBadGateway {
		t.Fatalf("status = %d", rr.Code)
	}
}

// An oversized body is refused, not truncated into a broken image.
func TestImageProxy_SizeCap(t *testing.T) {
	big := append(testImagePNG(t), bytes.Repeat([]byte{0x55}, proxyMaxBytes)...)
	srv := serveBody(t, "image/png", big)

	rr := doFetch(t, newProxy(), fetchURL(publicURL(t, srv, "/huge.png")))
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("status = %d", rr.Code)
	}
	if k := proxyKey(t, rr); k != "error.image.too_large" {
		t.Errorf("message_key = %q", k)
	}
}

// A host that never finishes is cut off by the client's time limit.
func TestImageProxy_TimeLimit(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	}))
	t.Cleanup(srv.Close)

	client := loopbackClient()
	client.Timeout = 50 * time.Millisecond
	h := NewImageProxyHandler(client, testResolve)
	rr := doFetch(t, h, fetchURL(publicURL(t, srv, "/slow.png")))
	if rr.Code != http.StatusBadGateway {
		t.Fatalf("status = %d", rr.Code)
	}
}
