// Package transfer names what the data export and import tell their caller:
// why an upload was refused and how an import ended. The work itself is
// file-level (the database file and the image directory) and lives in
// cmd/plantry, beside the backup command.
package transfer

import "errors"

// An upload is refused with one of these; each has a message key in
// MessageKey.
var (
	ErrInvalid  = errors.New("not a Plantry export")
	ErrNewer    = errors.New("export comes from a newer Plantry")
	ErrTooLarge = errors.New("export too large")
	ErrBusy     = errors.New("an import is already running")
)

// MessageKey maps each sentinel to its i18n key.
var MessageKey = map[error]string{
	ErrInvalid:  "error.data_import.invalid",
	ErrNewer:    "error.data_import.newer",
	ErrTooLarge: "error.data_import.too_large",
	ErrBusy:     "error.data_import.busy",
}

// State is where an import stands.
type State string

const (
	// StatePending: checked and waiting for the restart that applies it.
	StatePending State = "pending"
	// StateDone: applied; the app runs on the imported data.
	StateDone State = "done"
	// StateFailed: not applied; the app runs on the data it had.
	StateFailed State = "failed"
)

// Status is how the import id ended, or that it is still pending.
type Status struct {
	ID    string `json:"id"`
	State State  `json:"state"`
}

// Size limits of an import: the uploaded zip and everything in it unpacked.
const (
	UploadMax   int64 = 2 << 30
	UnpackedMax int64 = 4 << 30
)
