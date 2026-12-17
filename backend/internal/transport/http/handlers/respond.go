package handlers

import (
	"encoding/json"
	"net/http"
	"regexp"
	"runtime"

	"github.com/jaltszeimer/plantry/backend/internal/domain/live"
)

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// writeErrorParams is writeError with interpolation params for the message
// ("Couldn't load {{host}}").
func writeErrorParams(w http.ResponseWriter, status int, messageKey string, params map[string]string) {
	noteKey(w, messageKey)
	writeJSON(w, status, map[string]any{
		"message_key": messageKey,
		"status":      status,
		"params":      params,
	})
}

func writeError(w http.ResponseWriter, status int, messageKey string) {
	noteKey(w, messageKey)
	writeJSON(w, status, map[string]any{
		"message_key": messageKey,
		"status":      status,
	})
}

// writeServerError answers 500 and notes err as the cause.
func writeServerError(w http.ResponseWriter, err error) {
	noteCause(w, err)
	writeError(w, http.StatusInternalServerError, "error.server")
}

// Outcome is what the request middleware learns from a handler about a
// failed request: the error, the handler function that gave up and the
// message key the user saw.
type Outcome struct {
	Cause      error
	Frame      string
	MessageKey string
	Panicked   bool
}

// outcomeHolder is the middleware's response writer.
type outcomeHolder interface{ Outcome() *Outcome }

// outcomeOf finds the middleware's outcome behind any wrappers; nil without
// the middleware (a handler test).
func outcomeOf(w http.ResponseWriter) *Outcome {
	for w != nil {
		if h, ok := w.(outcomeHolder); ok {
			return h.Outcome()
		}
		u, ok := w.(interface{ Unwrap() http.ResponseWriter })
		if !ok {
			return nil
		}
		w = u.Unwrap()
	}
	return nil
}

func noteKey(w http.ResponseWriter, key string) {
	if o := outcomeOf(w); o != nil {
		o.MessageKey = key
	}
}

// handlerMethod matches a handler's endpoint method, "handlers.(*FoodHandler).Get".
var handlerMethod = regexp.MustCompile(`^handlers\.\(\*\w+\)\.[A-Z]\w*$`)

// noteCause records err and the endpoint method that gave up on it, past the
// shared error writers.
func noteCause(w http.ResponseWriter, err error) {
	o := outcomeOf(w)
	if o == nil || err == nil {
		return
	}
	o.Cause, o.Frame = err, ""
	var pcs [16]uintptr
	frames := runtime.CallersFrames(pcs[:runtime.Callers(2, pcs[:])])
	for more := true; more; {
		var f runtime.Frame
		f, more = frames.Next()
		if name := live.FuncName(f.Function); handlerMethod.MatchString(name) {
			o.Frame = name
			return
		}
	}
}
