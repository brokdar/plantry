package live

import (
	"context"
	"log/slog"
	"maps"
	"runtime"
	"sync/atomic"
)

// requestLines are logged by the HTTP middleware, which records the request
// itself.
var requestLines = map[string]bool{"http.request": true, "http.panic": true}

// logAttrs are the log attributes an event keeps. All are ids, codes or
// names the code or the provider chose; text a user typed has other keys.
var logAttrs = map[string]bool{
	"kind": true, "stage": true, "host": true, "site": true, "status": true, "outcome": true,
	"message_key": true, "error_key": true, "run_id": true, "conversation_id": true, "food_id": true,
	"find_id": true, "find": true, "job": true, "tool": true, "field": true, "lang": true, "key": true,
	"provider": true, "provider_status": true, "model": true, "provider_error_type": true, "provider_request_id": true,
	"attempt": true, "requests": true, "duration_ms": true, "reason": true, "results": true,
}

// LogHandler passes every record on and records warnings and errors as
// events, so each slog line in the code is part of the live signal.
type LogHandler struct {
	next  slog.Handler
	rec   *atomic.Pointer[Recorder]
	reqID func(context.Context) string
	attrs map[string]any
}

// NewLogHandler wraps next. It records nothing until Attach; reqID reads
// the request id from a context.
func NewLogHandler(next slog.Handler, reqID func(context.Context) string) *LogHandler {
	return &LogHandler{next: next, rec: &atomic.Pointer[Recorder]{}, reqID: reqID}
}

// Attach starts recording (the recorder needs the migrated database, the
// log is needed before).
func (h *LogHandler) Attach(r *Recorder) { h.rec.Store(r) }

// Enabled implements slog.Handler: warnings count even when the log level
// hides them.
func (h *LogHandler) Enabled(ctx context.Context, l slog.Level) bool {
	return h.next.Enabled(ctx, l) || (l >= slog.LevelWarn && h.rec.Load() != nil)
}

// Handle implements slog.Handler.
func (h *LogHandler) Handle(ctx context.Context, rec slog.Record) error {
	if r := h.rec.Load(); r != nil && rec.Level >= slog.LevelWarn && !requestLines[rec.Message] {
		r.Record(h.event(ctx, rec))
	}
	if !h.next.Enabled(ctx, rec.Level) {
		return nil
	}
	return h.next.Handle(ctx, rec)
}

func (h *LogHandler) event(ctx context.Context, rec slog.Record) Event {
	all := maps.Clone(h.attrs)
	if all == nil {
		all = map[string]any{}
	}
	rec.Attrs(func(a slog.Attr) bool {
		all[a.Key] = a.Value.Resolve().Any()
		return true
	})
	str := func(keys ...string) string {
		for _, k := range keys {
			if v, ok := all[k]; ok {
				if s := slog.AnyValue(v).String(); s != "" {
					return s
				}
			}
		}
		return ""
	}
	e := Event{Source: SourceLog, Level: LevelWarn, Step: rec.Message, RequestID: str("request_id")}
	if rec.Level >= slog.LevelError {
		e.Level = LevelError
	}
	if e.RequestID == "" {
		e.RequestID = h.reqID(ctx)
	}
	e.Detail = str("error", "panic", "parse_error")
	e.Class = str("message_key", "error_key")
	if e.Class == "" {
		e.Class = Template(e.Detail)
	}
	if k := str("kind"); k != "" {
		e.Class = k + ": " + e.Class
	}
	if rec.PC != 0 {
		f, _ := runtime.CallersFrames([]uintptr{rec.PC}).Next()
		e.Frame = FuncName(f.Function)
	}
	e.Attrs = map[string]any{}
	for k, v := range all {
		if logAttrs[k] {
			e.Attrs[k] = scalar(v)
			if k == "provider_request_id" { // a long token, but not a secret
				e.Attrs[k] = clip(slog.AnyValue(v).String(), 100)
			}
		}
	}
	if e.Frame != "" {
		e.Attrs["frame"] = e.Frame
	}
	return e
}

// scalar keeps numbers and booleans and turns anything else into short
// scrubbed text.
func scalar(v any) any {
	switch sv := slog.AnyValue(v); sv.Kind() {
	case slog.KindInt64, slog.KindUint64, slog.KindFloat64, slog.KindBool:
		return sv.Any()
	default:
		return Scrub(sv.String())
	}
}

// WithAttrs implements slog.Handler.
func (h *LogHandler) WithAttrs(as []slog.Attr) slog.Handler {
	c := *h
	c.next, c.attrs = h.next.WithAttrs(as), maps.Clone(h.attrs)
	if c.attrs == nil {
		c.attrs = map[string]any{}
	}
	for _, a := range as {
		c.attrs[a.Key] = a.Value.Resolve().Any()
	}
	return &c
}

// WithGroup implements slog.Handler.
func (h *LogHandler) WithGroup(name string) slog.Handler {
	c := *h
	c.next = h.next.WithGroup(name)
	return &c
}
