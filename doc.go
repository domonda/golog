/*
Package golog provides fast, zero-allocation structured logging for Go applications.

# Overview

golog is a structured logging library inspired by zerolog, designed for
zero-allocation logging with memory pooling, generic typed field methods,
context attribute propagation, and multiple simultaneous output formats.

# Basic Usage

Create a logger and start logging:

	config := golog.NewConfig(
		&golog.DefaultLevels,
		golog.AllLevelsActive,
		golog.NewTextWriterConfig(os.Stdout, nil, nil),
	)

	logger := golog.NewLogger(config)

	logger.Info("Application started").Log()
	logger.Error("Connection failed").Err(err).Log()

# Structured Logging

Add typed fields to log messages:

	logger.Info("User login").
		Str("username", "john_doe").
		Str("ip", "192.168.1.1").
		Int("user_id", 12345).
		Bool("authenticated", true).
		Duration("login_time", time.Since(start)).
		Log()

Supported field methods include:
  - Str, StrMax, StrPtr, Strs: strings and string slices (including named string types)
  - Int, IntPtr, Ints, Uint, UintPtr, Uints: any signed or unsigned integer type (including uintptr and named integer types)
  - Int8 … Int64, Uint8 … Uint64: fixed-size integers (with Ptr and slice variants)
  - Float, FloatPtr, Floats: float32 and float64 types; Float32 (with Ptr and slice variants)
  - Bool, BoolPtr, Bools: booleans (including named bool types)
  - Time, TimePtr, Times, Duration, DurationPtr, Millis, MillisSince, Micros, MicrosSince: time and duration values
  - UUID, UUIDPtr, UUIDs: [16]byte UUID values (including named [16]byte types for UUIDPtr and UUIDs)
  - StrBytes, StrBytesMax, Bytes, JSON, AsJSON, Uint8s: byte slices and JSON data
  - Err, Error, Errs, Errors: error values and slices
  - Loggable, StructFields, TaggedStructFields: self-logging types and tag-driven struct fields
  - Any: arbitrary values (uses fast paths for common types, reflection otherwise)

# Bytes and Any

Bytes have one meaning everywhere in golog: they are logged as a string if they
are valid UTF-8, otherwise encoded with [BinaryEncoder] (base64.RawURLEncoding
by default), just as [Message.StrBytes] logs them. This applies to byte slices
passed to [Message.Any] and to struct fields logged with [Message.StructFields].

Exceptions and dedicated byte methods:
  - A byte slice type with a format of its own (such as net.IP or net.HardwareAddr)
    is logged as a single value using that format instead of as raw bytes:
    as error or [Loggable], otherwise via its MarshalJSON, MarshalText, or String method.
  - [Message.Bytes] always encodes binary data with [BinaryEncoder], even for valid UTF-8.
  - [Message.JSON] logs compacted raw JSON.
  - [Message.Uint8s] logs a []uint8 (the same Go type as []byte) as a slice of numbers.
  - Structs and maps passed as a whole to [Message.Any] are encoded by encoding/json,
    which encodes byte slices inside them as standard padded base64. Use
    [Message.StructFields] to log struct fields with golog's rules.

[Message.Any] handles other values like their matching typed methods:
  - [time.Time]: formatted with the writer's [Format.TimeFormat] and [Format.Location]
    (and null for the zero time), matching [Message.Time].
  - [encoding/json.RawMessage]: logged as compacted JSON, matching [Message.JSON].
  - []any: each element keeps its own type.
  - error: logged as its error string, including inside slices.
  - MarshalJSON / MarshalText: called like encoding/json (including pointer receivers
    for addressable values), so types can redact secrets.
  - [16]byte (and named [16]byte UUID types without a custom formatter): logged as UUID.

# Safety Against Panics and Cycles

Logging never panics or hangs because of a logged value:
  - Panics in methods golog calls on a value (such as Error, String, Log,
    MarshalJSON, or MarshalText) are recovered and logged as an error string.
  - Self-referential values (such as a []any containing itself, or [Loggable]
    values that log each other) are logged with a cycle error instead of
    recursing until stack overflow.
  - Exponentially fan-out structures are cut off with an error.
  - Nesting deeper than 256 levels through pointers, slices, arrays, maps, and
    Loggables (or deeper than 10,000 when formatted by fmt or marshalled by
    encoding/json) is logged as an error. All limits apply across the entire
    log message.

# Custom Loggable Types

A type implements [Loggable] with a Log(*Message) method to control which fields
are logged (for example, to omit personal data):

	type User struct {
		ID    int
		Name  string
		Email string
	}

	func (u User) Log(m *golog.Message) {
		m.Int("id", u.ID).Str("name", u.Name)
	}

	logger.Info("Signed in").Loggable(user).Log()   // "id":7,"name":"Alice"
	logger.Info("Signed in").Any("user", user).Log() // "user":{"id":7,"name":"Alice"}

[Message.Loggable] writes the fields directly onto the message. [Message.Any]
writes them as a JSON object under the given key, including for slice elements
and values behind multiple pointers.

A nil pointer to a [Loggable], a nil [LoggableFunc], or a [Loggable] whose
IsNull() bool method returns true is written as null by [Message.Any] and
omitted by [Message.Loggable]. [LoggableFunc] adapts a function to [Loggable],
and [Attribs] implements [Loggable] as well.

Declare Log with a value receiver when logging struct values. A Log method on
*User is only called for *User; [Message.Any] encodes a non-pointer User with
encoding/json instead, which logs all exported fields (including Email).
[Message.Any] also encodes a [Loggable] stored inside a struct field or map
value with encoding/json without calling Log.

# Generic Typed Methods

Str, Int, Uint, Float, and Bool (with their Ptr and slice variants), plus
StrMax, UUIDPtr, and UUIDs, are generic. Named types such as custom IDs or enums
can be passed without conversion.

Important rules for generic methods:
  - Ptr and slice variants cannot infer the type parameter from an untyped nil.
    Pass [Message.Nil](key) instead of a literal nil pointer, or pass a typed
    nil such as (*int)(nil) or []string(nil).
  - The method you call determines how a value is logged. Generic typed methods
    always write the underlying primitive value and never call Log, String,
    MarshalText, or MarshalJSON. For example, Int("timeout", time.Second) logs
    1000000000, and Str("pw", password) logs the plain string even if the type
    redacts itself in Log or String.

To format a named type using its own representation, call the matching method:
  - [Message.Duration] for time.Duration (logs "1s")
  - [Message.Stringer] for fmt.Stringer (e.g. "-rwxrwxrwx" for fs.FileMode)
  - [Message.Loggable] or [Message.Any] for [Loggable] types
  - [Message.Any] for types with MarshalJSON or MarshalText methods

# Log Levels

Six standard log levels are provided in [DefaultLevels]:

  - TRACE (-20): Most verbose, for execution flow tracing
  - DEBUG (-10): Debug information for development
  - INFO (0): General information messages
  - WARN (10): Warnings for potentially harmful situations
  - ERROR (20): Error conditions
  - FATAL (30): Critical errors (set [GlobalPanicLevel] to panic after logging)

Level-specific methods:

	logger.Trace("Entering function").Log()
	logger.Debug("Variable state").Int("counter", c).Log()
	logger.Info("Operation completed").Log()
	logger.Warn("Deprecated API used").Log()
	logger.Error("Failed to connect").Err(err).Log()
	logger.Fatal("Critical failure").Log()

# Sub-loggers

Create child loggers with inherited per-message attributes:

	subLog := logger.With().
		Str("service", "user-management").
		UUID("request_id", requestID).
		SubLogger()

	// All messages from subLog include service and request_id
	subLog.Info("User created").Str("username", "john").Log()

# Context Integration

Store and retrieve log attributes in a [context.Context]:

	ctx = golog.ContextWithOwnedAttribs(ctx,
		golog.NewString("correlation_id", corrID),
		golog.NewString("user_id", userID),
	)

	// Derive a logger with the context's attributes
	ctxLogger := logger.WithCtx(ctx)
	ctxLogger.Info("Operation started").Log()

	// Or log directly with context
	logger.InfoCtx(ctx, "Operation started").Log()

[ContextWithAttribs] clones the passed attributes so the caller keeps ownership
of them. For newly constructed attributes passed directly into the call, prefer
[ContextWithOwnedAttribs] or [RequestWithOwnedAttribs] to transfer ownership
without cloning:

	ctx = golog.ContextWithOwnedAttribs(ctx, golog.NewUUID("requestID", requestID))

A sub-logger created with [Message.SubLoggerContext] inherits the attributes of
the passed context and keeps logging them when used with another context. Those
inherited attributes are written after the attributes of the message's own
context, so a newer attribute with the same key from the message's context takes
precedence; see [Logger.CtxAttribs].

Duplicate-key precedence:
 1. Logger / sub-logger attributes ([Logger.Attribs])
 2. Context attributes from the context passed to the message (e.g. InfoCtx)
 3. Context attributes inherited via [Message.SubLoggerContext] ([Logger.CtxAttribs])
 4. Attributes added via [Message.Ctx] or field methods on the message

Once a key is written by an earlier source, later sources drop attributes with
the same key. Fields added within a single message chain are not deduplicated
against each other: setting the same key twice on one message writes it twice.

# JSON Output

Structured JSON logging for machine parsing:

	config := golog.NewConfig(
		&golog.DefaultLevels,
		golog.AllLevelsActive,
		golog.NewJSONWriterConfig(os.Stdout, nil),
	)

Output (using [NewDefaultFormat]):

	{"time":"2024-01-15 10:30:45.000","level":"INFO","message":"User login","username":"john_doe"}

# Text Output

Human-readable text output with optional colors:

	config := golog.NewConfig(
		&golog.DefaultLevels,
		golog.AllLevelsActive,
		golog.NewTextWriterConfig(os.Stdout, nil, log.NewStyledColorizer()), // github.com/domonda/golog/log
	)

# Message Timestamp Formats

[NewDefaultFormat] sets three timestamp-related fields:
  - [Format.TimestampKey]: "time"
  - [Format.TimestampFormat]: "2006-01-02 15:04:05.000"
  - [Format.TimeFormat]: [DefaultTimeFormat] ([time.RFC3339Nano])

The log-line timestamp (the event time from context, written at the start of
each record) is formatted with [Format.TimestampFormat] in both [JSONWriter] and
[TextWriter]. Layouts follow Go's reference time; see [time.Time.Format].

[Format.TimeFormat] applies only to structured [time.Time] attributes on
messages (such as [Message.Time]), not to the log-line timestamp.

Set [Format.Location] to a [*time.Location] (such as [time.UTC] or a location
from [time.LoadLocation]) to render every formatted time value — both the
log-line timestamp and structured [time.Time] attributes — in that timezone via
[time.Time.In]. When nil, times keep their original location.

To parse timestamp strings from logs or databases, use [ParseTimestamp] or
[Timestamp] (which implements JSON marshalling, [database/sql.Scanner], and
[database/sql/driver.Valuer]); they try each layout in [TimestampFormats] in order.

# Multiple Writers

Log to multiple outputs simultaneously by passing multiple [WriterConfig] values
to [NewConfig]:

	config := golog.NewConfig(
		&golog.DefaultLevels,
		golog.AllLevelsActive,
		golog.NewTextWriterConfig(os.Stdout, nil, colorizer),
		golog.NewJSONWriterConfig(logFile, nil),
	)

# Level Filtering

Control which log levels are active globally or per writer:

	// Only log WARN and above to file
	filter := golog.DefaultLevels.Warn.FilterOutBelow()
	fileWriter := golog.NewJSONWriterConfig(logFile, nil, filter)

	// Combine filters: a level filtered out by any filter is inactive
	filter := golog.JoinLevelFilters(
		golog.DefaultLevels.Trace.FilterOut(),
		golog.DefaultLevels.Debug.FilterOut(),
	)

# HTTP Middleware

[HTTPMiddlewareHandler] logs incoming HTTP requests and attaches a UUID
requestID to the request context (taken from X-Request-ID, or X-Correlation-ID
if missing, or generated as a random v4 UUID):

	handler := golog.HTTPMiddlewareHandler(yourHandler, logger, golog.DefaultLevels.Info, "HTTP request")

Or write custom middleware using [Message.Request]:

	func middleware(logger *golog.Logger) func(http.Handler) http.Handler {
		return func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				logger.Info("HTTP request").Request(r).Log()
				next.ServeHTTP(w, r)
			})
		}
	}

# Performance

golog is designed for high-throughput, low-overhead logging:

  - Zero heap allocations per message for JSON and uncolored text output
  - Object pooling for messages, attributes, and writers
  - Fast JSON encoding via go-encjson
  - Minimal overhead when log levels are inactive

In comparative benchmarks, zerolog is faster for JSON output, golog is faster
for text output, and golog allocates zero bytes for both.

# Call Stack Logging

Capture and log call stacks for debugging or panic recovery:

	logger.Error("Panic recovered").
		CallStack("stack").
		Any("panic_value", v).
		Log()

# Custom Colorizers

Implement the [Colorizer] interface for custom text styling. It defines one
method per log-line element (such as ColorizeMsg, ColorizeLevel, ColorizeKey,
and ColorizeError).

Built-in colorizers:
  - [StyledColorizer]: configurable termenv styles per element;
    log.NewStyledColorizer from github.com/domonda/golog/log returns one with default colors
  - [NoColorizer]: plain, uncolored text (zero allocations)

# Nil-Safe Logger

Calling level methods or [Logger.With] on a nil [*Logger] returns a nil
[*Message]. Field methods, [Message.Log], and sub-logger methods on a nil
[*Message] are safe no-ops (note that [Message.LogAndPanic] still panics):

	var logger *golog.Logger
	logger.Info("This is safe").Log() // No panic, no output

# Package Logger

Libraries and packages can create a prefixed package-level logger via the
github.com/domonda/golog/log subpackage:

	import "github.com/domonda/golog/log"

	var logger = log.NewPackageLogger()

	func MyFunction() {
		logger.Info("Function called").Log()
	}

# Error Handling

Internal writer errors are reported to [ErrorHandler] (which prints to stderr by
default). Override it at any time with [SetErrorHandler]:

	golog.SetErrorHandler(func(err error) {
		// Handle logging errors
	})

# Thread Safety

A [Logger] is safe for concurrent use. Multiple goroutines can log with the same
Logger, derive sub-loggers from it, and share contexts carrying attributes
without external synchronization, provided these rules are followed:

  - A [Message] belongs to the goroutine that created it. Do not use it after
    calling [Message.Log], [Message.LogAndPanic], [Message.SubLogger], or
    [Message.SubLoggerContext].
  - The [io.Writer] passed to [NewJSONWriterConfig] or [NewTextWriterConfig]
    receives one Write call per message concurrently from all logging
    goroutines. *os.File and logfile.RotatingWriter are safe for this; guard
    other writers (such as bytes.Buffer) with a mutex.
  - The callback passed to [NewCallbackWriterConfig] is called concurrently.
  - [Logger.RemoveAttribs] returns the logger's attributes to the memory pool;
    call it only when no other goroutine is using the logger.
  - Package variables such as [GlobalPanicLevel], [FilterHTTPHeaders],
    [BinaryEncoder], [TrimCallStackPathPrefix], [TimestampFormats], and the
    exported variables of the log subpackage are read without synchronization:
    set them at startup before logging begins. To change a logger's parent,
    level filter, or writer configs concurrently at runtime, use
    [DynDerivedConfig]. [SetErrorHandler] is safe to call at any time.

# Standard Library Compatibility

golog integrates with Go's standard log/slog package through the separate
github.com/domonda/golog/goslog module.
*/
package golog
