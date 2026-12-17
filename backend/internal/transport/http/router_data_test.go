package http_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	nethttp "net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/domain/transfer"
	transport "github.com/jaltszeimer/plantry/backend/internal/transport/http"
	"github.com/jaltszeimer/plantry/backend/internal/transport/http/handlers"
)

// fakeTransfer reads the whole upload and answers err.
type fakeTransfer struct {
	read     atomic.Int64
	err      error
	export   string
	writeErr error
}

func (f *fakeTransfer) Export(context.Context) (handlers.DataExport, error) { return f, nil }
func (f *fakeTransfer) Close() error                                        { return nil }
func (f *fakeTransfer) Write(w io.Writer) error {
	if _, err := io.WriteString(w, f.export); err != nil {
		return err
	}
	return f.writeErr
}

func (f *fakeTransfer) Import(_ context.Context, body io.Reader) (string, error) {
	n, err := io.Copy(io.Discard, body)
	f.read.Store(n)
	if err != nil {
		return "", err
	}
	return "20261217-120000-0a0b0c0d", f.err
}

func (f *fakeTransfer) ImportStatus(id string) (transfer.Status, bool) {
	if id == "20261217-120000-0a0b0c0d" {
		return transfer.Status{ID: id, State: transfer.StateDone}, true
	}
	return transfer.Status{}, false
}

func dataServer(t *testing.T, f *fakeTransfer, restarts *atomic.Int32) *httptest.Server {
	t.Helper()
	h := transport.NewRouter(slog.New(slog.NewJSONHandler(io.Discard, nil)), nil, transport.Handlers{
		Data: handlers.NewDataHandler(f, func() { restarts.Add(1) }, func() time.Time {
			return time.Date(2026, 12, 17, 9, 30, 0, 0, time.UTC)
		}),
	})
	srv := httptest.NewUnstartedServer(h)
	srv.Config.ReadTimeout = 100 * time.Millisecond // the server's 30 s, scaled down
	srv.Start()
	t.Cleanup(srv.Close)
	return srv
}

func postZip(t *testing.T, url string, body io.Reader, contentType string) (int, string) {
	t.Helper()
	resp, err := nethttp.Post(url+"/api/data/import", contentType, body)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	b, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	return resp.StatusCode, string(b)
}

// An import is a zip body over 10 MB that may arrive slower than the
// server's read timeout; once staged it answers 202 and restarts once.
func TestDataImport_LargeSlowZipUpload(t *testing.T) {
	f := &fakeTransfer{}
	var restarts atomic.Int32
	srv := dataServer(t, f, &restarts)

	code, body := postZip(t, srv.URL, bytes.NewReader(make([]byte, 11<<20)), "application/zip")
	assert.Equal(t, nethttp.StatusAccepted, code)
	assert.JSONEq(t, `{"id":"20261217-120000-0a0b0c0d","state":"pending"}`, body)
	assert.Equal(t, int64(11<<20), f.read.Load())

	pr, pw := io.Pipe()
	go func() {
		for range 4 {
			_, _ = pw.Write(make([]byte, 1000))
			time.Sleep(60 * time.Millisecond) // past ReadTimeout in total
		}
		_ = pw.Close()
	}()
	code, _ = postZip(t, srv.URL, pr, "application/zip")
	assert.Equal(t, nethttp.StatusAccepted, code)
	assert.Equal(t, int64(4000), f.read.Load())
	assert.Equal(t, int32(2), restarts.Load())
}

// The import takes a zip only, and only the import takes a zip.
func TestDataImport_BodyType(t *testing.T) {
	var restarts atomic.Int32
	srv := dataServer(t, &fakeTransfer{}, &restarts)
	code, _ := postZip(t, srv.URL, strings.NewReader("{}"), "application/json")
	assert.Equal(t, nethttp.StatusUnsupportedMediaType, code)
	resp, err := nethttp.Post(srv.URL+"/api/settings/x", "application/zip", strings.NewReader("PK"))
	require.NoError(t, err)
	_ = resp.Body.Close()
	assert.Equal(t, nethttp.StatusUnsupportedMediaType, resp.StatusCode)
	assert.Zero(t, restarts.Load())
}

func TestDataImport_Refusals(t *testing.T) {
	cases := []struct {
		err  error
		code int
		key  string
	}{
		{transfer.ErrInvalid, nethttp.StatusBadRequest, "error.data_import.invalid"},
		{transfer.ErrNewer, nethttp.StatusBadRequest, "error.data_import.newer"},
		{transfer.ErrTooLarge, nethttp.StatusRequestEntityTooLarge, "error.data_import.too_large"},
		{transfer.ErrBusy, nethttp.StatusConflict, "error.data_import.busy"},
		{&nethttp.MaxBytesError{Limit: 1}, nethttp.StatusRequestEntityTooLarge, "error.data_import.too_large"},
		{errors.New("disk full"), nethttp.StatusInternalServerError, "error.server"},
	}
	for _, tc := range cases {
		t.Run(tc.key, func(t *testing.T) {
			var restarts atomic.Int32
			srv := dataServer(t, &fakeTransfer{err: tc.err}, &restarts)
			code, body := postZip(t, srv.URL, strings.NewReader("PK"), "application/zip")
			assert.Equal(t, tc.code, code)
			assert.Contains(t, body, `"message_key":"`+tc.key+`"`)
			assert.Zero(t, restarts.Load())
		})
	}
}

func TestDataImport_Status(t *testing.T) {
	var restarts atomic.Int32
	srv := dataServer(t, &fakeTransfer{}, &restarts)
	for path, want := range map[string]int{
		"20261217-120000-0a0b0c0d": nethttp.StatusOK,
		"20261217-120000-ffffffff": nethttp.StatusNotFound,
		"..%2Fplantry":             nethttp.StatusNotFound,
	} {
		resp, err := nethttp.Get(srv.URL + "/api/data/import/" + path)
		require.NoError(t, err)
		b, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		assert.Equal(t, want, resp.StatusCode, path)
		if want == nethttp.StatusOK {
			assert.JSONEq(t, `{"id":"20261217-120000-0a0b0c0d","state":"done"}`, string(b))
		}
	}
}

// The export downloads as a dated zip; a failure mid-stream breaks the
// connection instead of ending a short file cleanly.
func TestDataExport(t *testing.T) {
	var restarts atomic.Int32
	srv := dataServer(t, &fakeTransfer{export: "PK-zip-bytes"}, &restarts)
	resp, err := nethttp.Get(srv.URL + "/api/data/export")
	require.NoError(t, err)
	b, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	_ = resp.Body.Close()
	assert.Equal(t, "PK-zip-bytes", string(b))
	assert.Equal(t, "application/zip", resp.Header.Get("Content-Type"))
	assert.Equal(t, `attachment; filename="plantry-2026-12-17-0930.zip"`, resp.Header.Get("Content-Disposition"))

	broken := dataServer(t, &fakeTransfer{export: strings.Repeat("x", 64<<10), writeErr: errors.New("disk")}, &restarts)
	resp, err = nethttp.Get(broken.URL + "/api/data/export")
	require.NoError(t, err)
	_, err = io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	assert.Error(t, err, "the client sees the download fail")

	// Another site may not start a copy; a direct visit and the app may.
	for site, want := range map[string]int{"cross-site": 403, "same-site": 403, "same-origin": 200, "none": 200} {
		req, err := nethttp.NewRequest(nethttp.MethodGet, srv.URL+"/api/data/export", nil)
		require.NoError(t, err)
		req.Header.Set("Sec-Fetch-Site", site)
		resp, err := nethttp.DefaultClient.Do(req)
		require.NoError(t, err)
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
		assert.Equal(t, want, resp.StatusCode, site)
	}
}
