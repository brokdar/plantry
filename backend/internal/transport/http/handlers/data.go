package handlers

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/jaltszeimer/plantry/backend/internal/domain/transfer"
)

// DataTransfer is the whole-data export and import (cmd/plantry).
type DataTransfer interface {
	// Export prepares a copy of the data to stream; Close removes it.
	Export(ctx context.Context) (DataExport, error)
	// Import checks an uploaded export and stages it for the next start;
	// it returns the import's id.
	Import(ctx context.Context, body io.Reader) (string, error)
	// ImportStatus says where the import id stands, false when unknown.
	ImportStatus(id string) (transfer.Status, bool)
}

// DataExport is one prepared export.
type DataExport interface {
	Write(w io.Writer) error
	Close() error
}

// transferTime bounds one upload or download, far past the server's
// ReadTimeout and WriteTimeout, which suit every other request.
const transferTime = 30 * time.Minute

var importID = regexp.MustCompile(`^[0-9]{8}-[0-9]{6}-[0-9a-f]{8}$`)

// DataHandler serves /api/data: export, import and the import's status.
type DataHandler struct {
	svc     DataTransfer
	restart func()
	now     func() time.Time
}

// NewDataHandler builds the handler; restart is called once an import is
// staged and its 202 written, and must make the server start again.
func NewDataHandler(svc DataTransfer, restart func(), now func() time.Time) *DataHandler {
	return &DataHandler{svc: svc, restart: restart, now: now}
}

// Export streams a zip of the database (without API keys) and the images.
func (h *DataHandler) Export(w http.ResponseWriter, r *http.Request) {
	// A GET passes the cross-site guard, and a copy holds the app's only
	// connection while it is made: another site may not start one.
	if s := r.Header.Get("Sec-Fetch-Site"); s == "cross-site" || s == "same-site" {
		writeError(w, http.StatusForbidden, "error.request.cross_site")
		return
	}
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(transferTime))
	e, err := h.svc.Export(r.Context())
	if err != nil {
		writeServerError(w, err)
		return
	}
	defer func() { _ = e.Close() }()
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="plantry-`+h.now().Format("2006-01-02-1504")+`.zip"`)
	w.Header().Set("Cache-Control", "no-store")
	if err := e.Write(w); err != nil {
		if r.Context().Err() == nil {
			slog.ErrorContext(r.Context(), "data.export failed", "error", err)
		}
		// The reply has started: break the connection so the browser shows
		// a failed download, not a short file.
		panic(http.ErrAbortHandler)
	}
}

// Import takes an export (application/zip body), checks and stages it,
// answers 202 {id, state: pending} and restarts the server to apply it.
func (h *DataHandler) Import(w http.ResponseWriter, r *http.Request) {
	rc := http.NewResponseController(w)
	_ = rc.SetReadDeadline(time.Now().Add(transferTime))
	_ = rc.SetWriteDeadline(time.Now().Add(transferTime + 5*time.Minute))
	id, err := h.svc.Import(r.Context(), r.Body)
	if tooBig := (*http.MaxBytesError)(nil); errors.As(err, &tooBig) {
		err = transfer.ErrTooLarge
	}
	switch {
	case err == nil:
	case errors.Is(err, transfer.ErrTooLarge):
		writeError(w, http.StatusRequestEntityTooLarge, transfer.MessageKey[transfer.ErrTooLarge])
		return
	case errors.Is(err, transfer.ErrBusy):
		writeError(w, http.StatusConflict, transfer.MessageKey[transfer.ErrBusy])
		return
	case errors.Is(err, transfer.ErrNewer):
		writeError(w, http.StatusBadRequest, transfer.MessageKey[transfer.ErrNewer])
		return
	case errors.Is(err, transfer.ErrInvalid):
		noteCause(w, err)
		writeError(w, http.StatusBadRequest, transfer.MessageKey[transfer.ErrInvalid])
		return
	case r.Context().Err() != nil:
		return // the client went away mid-upload
	default:
		writeServerError(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, transfer.Status{ID: id, State: transfer.StatePending})
	h.restart()
}

// ImportStatus answers {id, state} for an import id, 404 when unknown.
func (h *DataHandler) ImportStatus(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	s, ok := transfer.Status{}, false
	if importID.MatchString(id) {
		s, ok = h.svc.ImportStatus(id)
	}
	if !ok {
		writeError(w, http.StatusNotFound, "error.not_found")
		return
	}
	writeJSON(w, http.StatusOK, s)
}
