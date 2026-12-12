package logsentry

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"runtime/debug"
	"strings"
	"time"

	"github.com/getsentry/sentry-go"

	"github.com/domonda/golog"
	"github.com/domonda/golog/mempool"
)

var (
	_ golog.Writer       = new(Writer)
	_ golog.WriterConfig = new(WriterConfig)
)

// WriterConfig implements golog.WriterConfig and serves as a factory for
// creating Writer instances that send log messages to Sentry.
//
// It maintains configuration for Sentry integration including the Sentry hub,
// message formatting, level filtering, and object pooling for efficient
// memory usage. WriterConfig instances are typically created once and reused
// across multiple log operations.
//
// The config determines:
//   - Which Sentry project receives events (via hub)
//   - How messages are formatted (via format)
//   - Which log levels are sent to Sentry (via filter)
//   - Whether values appear in message text (via valsAsMsg)
//   - Additional metadata included with every event (via extra)
//   - Where errors that occur while logging to Sentry are reported
//     (via [WithErrorHandler]; defaults to [golog.ErrorHandler])
//   - Whether a hub of the message context is used instead of the hub
//     of the config (via [WithContextHub])
//
// Example usage:
//
//	config := logsentry.NewWriterConfig(
//	    sentry.CurrentHub(),
//	    golog.NewDefaultFormat(),
//	    golog.DefaultLevels.Error.FilterOutBelow(),
//	    false,
//	    map[string]any{"service": "my-app"},
//	)
type WriterConfig struct {
	hub        *sentry.Hub
	format     *golog.Format
	filter     golog.LevelFilter
	valsAsMsg  bool
	extra      map[string]any
	onError    func(error)
	contextHub bool // Set by WithContextHub
	writerPool mempool.Pointer[Writer]
}

// NewWriterConfig returns a new WriterConfig for a sentry.Hub.
// Panics if hub or format is nil.
// Any values passed as extra will be added to the "log" context of every event.
// The map is copied, so changing it afterwards has no effect,
// but the values in it are shared with every event and must not be changed.
//
// Errors that occur while writing to Sentry (recovered panics in the writer)
// are reported to the handler set via [WithErrorHandler], or to
// [golog.ErrorHandler] when no option is given. To also route Sentry's own
// asynchronous transport errors (e.g. HTTP 413, network failures) into the
// same handler, pass [NewSentryDebugWriter] as sentry.ClientOptions.DebugWriter
// (with Debug: true) when constructing the client.
func NewWriterConfig(hub *sentry.Hub, format *golog.Format, filter golog.LevelFilter, valsAsMsg bool, extra map[string]any, opts ...Option) *WriterConfig {
	if hub == nil {
		panic("logsentry.NewWriterConfig: hub must not be nil")
	}
	if format == nil {
		panic("logsentry.NewWriterConfig: format must not be nil")
	}
	c := &WriterConfig{
		hub:       hub,
		format:    format,
		filter:    filter,
		valsAsMsg: valsAsMsg,
		extra:     maps.Clone(extra), // Changing the caller's map would race with logging
	}
	for _, opt := range opts {
		opt(c)
	}
	return c
}

// WithContextHub makes the writer send the events of messages logged with
// a context that has a Sentry hub (see sentry.GetHubFromContext) to that hub
// instead of the hub passed to [NewWriterConfig], which is still used
// for messages logged with a context without a hub.
//
// Sentry HTTP integrations like sentryhttp put a clone of the hub
// with the scope of the request (request data, user, tags, breadcrumbs)
// in the request context, so with this option the events of messages logged
// with the request context get that scope, like the events that the
// application captures itself with the hub of the context.
// Without it, data that an application sets on the scope of a shared hub
// per request ends up in the events of other concurrent requests.
//
// The hub of a context can be bound to a different client than the hub
// passed to NewWriterConfig, which sends the events to the project of that
// client. [WriterConfig.FlushUnderlying] only flushes the client of the hub
// passed to NewWriterConfig. Hubs cloned with sentry.Hub.Clone share the
// client of the original hub, so they are flushed with it.
func WithContextHub() Option {
	return func(c *WriterConfig) { c.contextHub = true }
}

func (c *WriterConfig) WriterForNewMessage(ctx context.Context, level golog.Level) golog.Writer {
	if c.filter.IsInactive(ctx, level) || IsContextWithoutLogging(ctx) {
		return nil
	}
	w := c.writerPool.GetOrNew()
	w.config = c
	w.hub = c.hub
	if c.contextHub {
		if hub := sentry.GetHubFromContext(ctx); hub != nil {
			w.hub = hub
		}
	}
	return w
}

func (c *WriterConfig) FlushUnderlying() {
	defer func() {
		if r := recover(); r != nil {
			c.handleError(fmt.Errorf("logsentry.WriterConfig.FlushUnderlying recovered panic: %v\n%s", r, debug.Stack()))
		}
	}()

	c.hub.Flush(FlushTimeout)
}

///////////////////////////////////////////////////////////////////////////////

// Writer implements golog.Writer and handles the actual writing of log
// messages to Sentry. It accumulates log data during the logging process
// and sends it as a Sentry event when CommitMessage() is called.
//
// Writer instances are designed to be reused through object pooling to
// minimize memory allocations and improve performance. Each Writer
// accumulates:
//   - Message text and timestamp
//   - Sentry level (mapped from golog level)
//   - Key-value pairs as a Sentry event "log" context
//   - Optional stack trace information
//
// The Writer automatically maps golog levels to Sentry levels:
//
//	TRACE/DEBUG -> DEBUG, INFO -> INFO, WARN -> WARNING, ERROR -> ERROR, FATAL -> FATAL
//
// Sentry reserves the key "type" inside every context object to denote the
// context type, so a value logged under the key "type" is remapped to "type_"
// to keep it visible as data (see [copyContextValues]).
//
// Example usage through golog:
//
//	logger.Error("Database error").Str("query", sql).Err(err).Log()
//	// Creates Sentry event with level=ERROR, message="Database error",
//	// and a "log" context: {"query": sql, "error": err.Error()}
type Writer struct {
	config    *WriterConfig
	hub       *sentry.Hub // Hub of the config or of the message context, see WithContextHub
	timestamp time.Time
	level     sentry.Level
	message   strings.Builder
	values    map[string]any
	key       string
	slice     []any
	err       error // primary logged error (from .Err), surfaced as a Sentry exception
}

func (w *Writer) BeginMessage(config golog.Config, timestamp time.Time, level golog.Level, prefix, text string) {
	w.timestamp = timestamp

	levels := config.Levels()
	switch level {
	case levels.Fatal:
		w.level = sentry.LevelFatal
	case levels.Error:
		w.level = sentry.LevelError
	case levels.Warn:
		w.level = sentry.LevelWarning
	case levels.Info:
		w.level = sentry.LevelInfo
	case levels.Debug:
		w.level = sentry.LevelDebug
	case levels.Trace:
		w.level = sentry.LevelDebug
	default:
		w.level = UnknownLevel
	}

	if prefix != "" {
		fmt.Fprintf(&w.message, w.config.format.PrefixFmt, prefix, text)
	} else {
		w.message.WriteString(text)
	}
}

// CommitMessage implements golog.Writer and finalizes the log message
// by sending it to Sentry as an event. This method is called at the end
// of each log operation after all data has been written.
//
// The method creates a Sentry event with:
//   - The accumulated message text
//   - The mapped Sentry level
//   - The original timestamp
//   - All key-value pairs as a "log" context (from both config.extra and
//     values), with the Sentry-reserved "type" key remapped to "type_"
//   - An exception built from the error logged via Message.Err (if any), whose
//     value becomes the issue subtitle instead of "(No error message)"
//   - A stack trace: the logged error's own origin stack when it carries one,
//     otherwise the current call stack if enabled in Sentry options (when
//     logging while a panic unwinds, e.g. from a deferred or recover handler,
//     sentry-go cuts that stack at the panic origin). It is attached to the
//     exception when present, else as a thread.
//   - A fingerprint based on the message for grouping
//
// After sending the event, the Writer is reset and returned to the object
// pool for reuse, ensuring efficient memory management.
func (w *Writer) CommitMessage() {
	defer func() {
		if r := recover(); r != nil {
			w.config.handleError(fmt.Errorf("logsentry.Writer.CommitMessage recovered panic: %v\n%s", r, debug.Stack()))
		}

		// Reset and return to pool
		w.message.Reset()
		if w.values != nil {
			valueMapPool.ClearAndPutBack(w.values)
			w.values = nil
		}
		w.slice = nil
		w.err = nil
		w.key = ""
		w.hub = nil
		w.config.writerPool.PutBack(w)
	}()

	// Flush w.message
	if w.message.Len() > 0 {
		event := sentry.NewEvent()
		event.Timestamp = w.timestamp
		event.Level = w.level
		event.Message = w.message.String()
		event.Fingerprint = []string{event.Message}
		// sentry-go v0.46.0 removed Event.Extra; attach the key-value pairs
		// as a named context instead (sentry.Context is map[string]any).
		// The Sentry client may serialize the event after CaptureEvent
		// returned, on another goroutine, so the event must not reference
		// anything that the writer reuses: logCtx is a fresh map,
		// independent of w.values, so returning w.values to valueMapPool
		// in the deferred cleanup cannot mutate the captured event.
		logCtx := make(sentry.Context, len(w.config.extra)+len(w.values))
		copyContextValues(logCtx, w.config.extra)
		copyContextValues(logCtx, w.values)
		if len(logCtx) > 0 {
			event.Contexts["log"] = logCtx
		}

		// Resolve a stack trace. Prefer one carried by the logged error itself
		// (a pkg/errors-style StackTrace()/StackFrames() method), which points at
		// the error's origin rather than this log call site;
		// sentry.ExtractStacktrace returns nil when the error carries none. Fall
		// back to the current call stack when the client has AttachStacktrace
		// enabled.
		var stackTrace *sentry.Stacktrace
		if w.err != nil {
			stackTrace = sentry.ExtractStacktrace(w.err)
		}
		if stackTrace == nil {
			if client := w.hub.Client(); client.IsEnabled() && client.Options().AttachStacktrace {
				stackTrace = sentry.NewStacktrace()
			}
		}
		if stackTrace != nil {
			stackTrace.Frames = filterFrames(stackTrace.Frames)
		}

		if w.err != nil {
			// Surface the logged error as a Sentry exception so its message
			// shows as the issue subtitle instead of "(No error message)". Type
			// keeps the human-readable log message as the issue title (per the
			// sentry.Exception field semantics); Value is the actual error text.
			event.Exception = []sentry.Exception{{
				Type:       event.Message,
				Value:      w.err.Error(),
				Stacktrace: stackTrace,
			}}
		} else if stackTrace != nil {
			event.Threads = []sentry.Thread{{
				Stacktrace: stackTrace,
				Current:    true,
			}}
		}
		w.hub.CaptureEvent(event)
	}
}

const (
	// errorContextKey is the golog attribute key used by Message.Err (a shortcut
	// for Error("error", val)). The error logged under this key is promoted to a
	// Sentry exception so its message becomes the issue subtitle.
	errorContextKey = "error"

	// reservedContextKey is the key Sentry reserves inside every context
	// object to identify the context's type. Within our "log" context it
	// defaults to "log" when absent; a value logged under this key would be
	// consumed as the context type instead of being shown as data.
	// See https://develop.sentry.dev/sdk/data-model/event-payloads/contexts/.
	reservedContextKey = "type"

	// remappedContextKey is where a logged "type" value is stored instead, so
	// it survives as ordinary context data. The Event.Extra map removed in
	// sentry-go v0.46.0 had no reserved keys, so this collision is unique to
	// the context-based encoding.
	remappedContextKey = "type_"
)

// copyContextValues copies src into dst, remapping the Sentry-reserved
// [reservedContextKey] ("type") to [remappedContextKey] ("type_") so a golog
// value logged under "type" is preserved as data rather than swallowed by
// Sentry as the context type. In the unlikely case a caller logs both "type"
// and "type_", they collide under "type_" with last-writer-wins.
func copyContextValues(dst, src map[string]any) {
	for k, v := range src {
		if k == reservedContextKey {
			k = remappedContextKey
		}
		dst[k] = v
	}
}

// filterFrames removes golog internal frames from stack traces to provide
// cleaner Sentry debugging information by focusing on application code.
func filterFrames(frames []sentry.Frame) []sentry.Frame {
	filtered := make([]sentry.Frame, 0, len(frames))
	for _, frame := range frames {
		if !strings.HasPrefix(frame.Module, "github.com/domonda/golog") {
			filtered = append(filtered, frame)
		}
	}
	return filtered
}

func (w *Writer) String() string {
	return w.message.String()
}

func (w *Writer) WriteKey(key string) {
	w.key = key

	if w.config.valsAsMsg {
		fmt.Fprintf(&w.message, " %s=", key)
	}
}

func (w *Writer) WriteSliceKey(key string) {
	w.key = key
	w.slice = make([]any, 0)

	if w.config.valsAsMsg {
		fmt.Fprintf(&w.message, " %s=[", key)
	}
}

func (w *Writer) WriteSliceEnd() {
	w.writeFinalVal(w.slice)
	w.slice = nil

	if w.config.valsAsMsg {
		w.message.WriteByte(']')
	}
}

func (w *Writer) WriteNil() {
	w.writeVal(nil)
}

func (w *Writer) WriteBool(val bool) {
	w.writeVal(val)
}

func (w *Writer) WriteInt(val int64) {
	w.writeVal(val)
}

func (w *Writer) WriteUint(val uint64) {
	w.writeVal(val)
}

func (w *Writer) WriteFloat(val float64) {
	w.writeVal(val)
}

func (w *Writer) WriteString(val string) {
	w.writeVal(val)
}

func (w *Writer) WriteError(val error) {
	if val == nil {
		w.WriteNil()
		return
	}
	// Capture the first standalone error logged under the reserved
	// errorContextKey (i.e. via Message.Err) so CommitMessage can surface it as
	// a proper Sentry exception. Errors inside a slice (Message.Errs) or under
	// other keys stay context data only, to keep the issue title/grouping clean.
	// Call Error first, so a panic of it doesn't leave
	// an error that panics again in CommitMessage
	str := val.Error()
	if w.err == nil && w.slice == nil && w.key == errorContextKey {
		w.err = val
	}
	w.writeVal(str)
}

func (w *Writer) WriteTime(val time.Time) {
	// Format the time using the configured Format (matching JSONWriter and
	// TextWriter) so structured time values honor Format.TimeFormat and
	// Format.Location instead of sentry's default time.Time JSON marshaling.
	format := w.config.format.TimeFormat
	if format == "" {
		format = golog.DefaultTimeFormat
	}
	if w.config.format.Location != nil {
		val = val.In(w.config.format.Location)
	}
	w.writeVal(val.Format(format))
}

func (w *Writer) WriteUUID(val [16]byte) {
	w.writeVal(golog.FormatUUID(val))
}

func (w *Writer) WriteJSON(val []byte) {
	w.writeVal(json.RawMessage(val))
}

func (w *Writer) writeVal(val any) {
	if w.slice != nil {
		w.slice = append(w.slice, val)
	} else {
		w.writeFinalVal(val)
	}

	if w.config.valsAsMsg {
		if len(w.slice) > 1 {
			w.message.WriteByte(',')
		}
		switch x := val.(type) {
		case json.RawMessage:
			w.message.Write(x)
		case string:
			fmt.Fprintf(&w.message, "%q", val)
		default:
			fmt.Fprintf(&w.message, "%v", val)
		}
	}
}

// valueMapPool is a global pool for reusing the map[string]any
// instances that store the key-value pairs of a Writer.
var valueMapPool mempool.Map[string, any]

// writeFinalVal stores val with the current key in the Writer's values map,
// taking the map from valueMapPool for the first value of a message.
func (w *Writer) writeFinalVal(val any) {
	if w.values == nil {
		w.values = valueMapPool.GetOrMake()
	}
	w.values[w.key] = val
}
