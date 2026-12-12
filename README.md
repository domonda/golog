# golog

Zero-allocation structured logging for Go. The same logger writes colored text in a terminal and JSON everywhere else.

[![Go](https://github.com/domonda/golog/actions/workflows/go.yml/badge.svg?branch=master)](https://github.com/domonda/golog/actions/workflows/go.yml)
[![Gosec](https://github.com/domonda/golog/actions/workflows/gosec.yml/badge.svg?branch=master)](https://github.com/domonda/golog/actions/workflows/gosec.yml)
[![Release](https://img.shields.io/github/v/release/domonda/golog)](https://github.com/domonda/golog/releases)
![GitHub go.mod Go version](https://img.shields.io/github/go-mod/go-version/domonda/golog)
[![Go Reference](https://pkg.go.dev/badge/github.com/domonda/golog.svg)](https://pkg.go.dev/github.com/domonda/golog)
[![License](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

In production at [domonda](https://www.domonda.com) since 2023.

## Contents

- [Install](#install)
- [Quick Start](#quick-start)
- [Features](#features)
- [Performance](#performance)
- [Configuring a Logger](#configuring-a-logger)
- [Log Levels](#log-levels)
- [Sub-loggers and Context](#sub-loggers-and-context)
- [Multiple Writers and Filtering](#multiple-writers-and-filtering)
- [Terminal Detection](#terminal-detection)
- [Ready-to-Use Logger (`log` subpackage)](#ready-to-use-logger-log-subpackage)
- [Rotating Log Files](#rotating-log-files)
- [Standard Library Integration (`slog`)](#standard-library-integration-slog)
- [Sentry](#sentry)
- [HTTP Middleware](#http-middleware)
- [Advanced Features](#advanced-features)
- [Thread Safety](#thread-safety)
- [Comparison with zerolog and zap](#comparison-with-zerolog-and-zap)
- [API Reference](#api-reference)

## Install

```bash
go get github.com/domonda/golog
```

Requires **Go 1.27 or later** (the first Go release with generic methods, used since v1.5). For Go 1.26 compatibility, use the v1.4 release line:

```bash
go get github.com/domonda/golog@v1.4
```

Optional integrations live in separate modules so the core module stays dependency-light (append `@v1.4` for Go 1.26):

```bash
go get github.com/domonda/golog/goslog     # log/slog backend
go get github.com/domonda/golog/logsentry  # Sentry writer
```

## Quick Start

```go
package main

import (
    "errors"

    "github.com/domonda/golog/log"
)

func main() {
    log.Info("Server started").Int("port", 8080).Log()
    log.Error("Payment failed").Str("order", "A-1001").Err(errors.New("card declined")).Log()
}
```

In a terminal, output is colored text:

```text
2026-10-31 13:24:01.270 |INFO | Server started port=8080
2026-10-31 13:24:01.270 |ERROR| Payment failed order="A-1001" error=`card declined`
```

Piped to a file or log collector, the same program writes JSON:

```json
{"time":"2026-10-31 13:24:01.270","level":"INFO","message":"Server started","port":8080}
{"time":"2026-10-31 13:24:01.270","level":"ERROR","message":"Payment failed","order":"A-1001","error":"card declined"}
```

Set the `LOG_LEVEL` environment variable to `TRACE`, `DEBUG`, `INFO`, `WARN`, `ERROR`, or `FATAL` to choose the minimum level that gets logged (defaults to `DEBUG`).

## Features

- **Zero heap allocations** — 0 allocs/op for JSON and uncolored text output, including errors, `time.Time` fields, sub-loggers, context attributes, and multiple writers. See [Performance](#performance).
- **Generic typed fields (v1.5, Go 1.27)** — pass named types like `type OrderID string` or `[]uuid.UUID` directly to `Str`, `Int`, `UUIDs`, etc. without casts or slice copies, still with 0 allocations. See [Named Types](#named-types).
- **Automatic output format** — the `log` package writes colored text to a terminal and JSON when output is piped, with zero setup.
- **Multiple simultaneous writers** — e.g. colored text on stdout plus warnings and errors as JSON in a size-rotated file, each with its own format and level filter.
- **Sentry integration** — the `logsentry` module promotes errors logged with `Err` to Sentry exceptions while preserving their origin stack trace.
- **Request context propagation** — attributes stored in a `context.Context` are attached to every message logged with it. The HTTP middleware automatically propagates or generates a UUID request ID.
- **Protected inherited keys** — messages cannot duplicate or override keys already set by a logger, sub-logger, or context (such as `service` or `requestID`).
- **Tag-driven struct logging** — reuses `json` tags (or `golog` / `log` tags) with `omitempty`, `omitzero`, `omitnull`, and `redact` (`***REDACTED***`).
- **`log/slog` backend** — the `goslog` module wraps any golog logger as a `slog.Handler` that passes the standard library's `slogtest` suite.
- **Nil-safe logger** — calling level methods or `With` on a nil `*Logger` returns a nil `*Message` that safely logs nothing.
- **Panic- and cycle-safe values** — panics inside methods golog invokes (`Error`, `String`, `Log`, `MarshalJSON`, `MarshalText`) are recovered and logged as error strings. Self-referential values (like a `[]any` containing itself or mutually recursive `Loggable`s) and exponentially nested structures are logged as errors instead of crashing or hanging.

## Performance

**Zero heap allocations per message in both JSON and text. Faster than zap and slog in 6 of 7 benchmarks; zerolog is faster at JSON.**

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="benchmarks/charts/speed-dark.svg">
  <img src="benchmarks/charts/speed-light.svg" alt="Nanoseconds per log message on an Apple M5 Pro. JSON with 4 fields: zerolog 95, golog 216, zap 315, slog 507, logrus 1428. JSON with 10 fields: zerolog 164, golog 296, zap 493, slog 798, logrus 2634. Text without colors: golog 237, zap 323, slog 361, logrus 663, zerolog 1390. Level disabled: zerolog 2.9, slog 25, golog 30, zap 35, logrus 156.">
</picture>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="benchmarks/charts/allocs-dark.svg">
  <img src="benchmarks/charts/allocs-light.svg" alt="Heap allocations per log message. golog: 0 in all 7 scenarios. zerolog: 0, except 42 for text. zap: 0 to 4. slog: 0 to 8. logrus: 6 to 54.">
</picture>

Messages, attributes, and writers are reused from object pools, so logging allocates nothing — even with errors, `time.Time` fields, and sub-logger attributes. Only colored terminal output allocates (a few strings for ANSI color codes).

- **vs. zap and slog**: golog is faster in 6 of 7 scenarios against each. zap is slightly faster with a sub-logger (250 vs. 255 ns), and slog is faster when the level is disabled (25 vs. 30 ns, with 3 allocations).
- **vs. zerolog**: zerolog is about 2.3× faster at JSON (95 vs. 216 ns with 4 fields), and about 6× slower at text (1390 vs. 237 ns, with 42 allocations).

The charts above measure a single writer to match the other libraries. golog also supports multiple writers and context attributes with zero allocations (measured with the same 4 fields):

| golog, 4 fields                                             | per message      |
|-------------------------------------------------------------|------------------|
| One JSON writer                                             | 209 ns, 0 allocs |
| JSON and uncolored text writer in the same call             | 430 ns, 0 allocs |
| Plus 2 attributes from `context.Context`                    | 260 ns, 0 allocs |
| Sub-logger attribute, 2 context attributes, and both writers | 631 ns, 0 allocs |

Comparative benchmarks live in the separate `benchmarks/` module so zerolog, zap, and logrus never become dependencies of golog. Run them from a clone of this repository:

```bash
go test ./benchmarks -bench=. -benchmem -benchtime=2s   # golog vs zerolog, zap, slog, logrus
go test ./goslog -bench=. -benchmem                     # golog as slog.Handler
```

See [benchmarks/README.md](benchmarks/README.md) for all scenarios, raw results, and instructions to regenerate the charts.

## Configuring a Logger

The [`log`](#ready-to-use-logger-log-subpackage) subpackage covers the common case. Use `golog.NewConfig` when you need custom writers, formats, or levels.

### Text Output

```go
package main

import (
    "errors"
    "os"

    "github.com/domonda/golog"
)

func main() {
    config := golog.NewConfig(
        &golog.DefaultLevels,
        golog.AllLevelsActive,
        golog.NewTextWriterConfig(os.Stdout, nil, nil),
    )

    logger := golog.NewLogger(config)

    logger.Info("Hello, World!").Log()
    logger.Error("Something went wrong").Err(errors.New("example error")).Log()
}
```

### JSON Output

```go
config := golog.NewConfig(
    &golog.DefaultLevels,
    golog.AllLevelsActive,
    golog.NewJSONWriterConfig(os.Stdout, nil),
)

logger := golog.NewLogger(config)

start := time.Now()
// ... perform login ...
logger.Info("User login").
    Str("username", "john_doe").
    Str("ip", "192.168.1.1").
    Duration("login_time", time.Since(start)).
    Log()
```

Output (using `NewDefaultFormat`: `"time"` key, `"2006-01-02 15:04:05.000"` layout):

```json
{"time":"2024-01-15 10:30:45.000","level":"INFO","message":"User login","username":"john_doe","ip":"192.168.1.1","login_time":"150ms"}
```

### Typed Fields

```go
requestID := golog.UUIDv4()            // [16]byte UUID
jsonBytes := []byte(`{"key":"value"}`) // Raw JSON

logger.Info("Processing request").
    Str("method", "POST").
    Str("path", "/api/users").
    Int("user_id", 12345).
    Bool("authenticated", true).
    Float("response_time", 0.145).
    UUID("request_id", requestID).
    Time("started_at", time.Now()).
    Strs("tags", []string{"api", "user", "create"}).
    JSON("metadata", jsonBytes).
    Log()
```

### Bytes and `Any`

Byte slices follow one consistent rule across golog (`StrBytes`, `Any`, and `StructFields`): valid UTF-8 is logged as a string, and invalid UTF-8 is encoded with `golog.BinaryEncoder` (which defaults to unpadded URL-safe base64; set it at program startup if you prefer another encoding, e.g. `golog.BinaryEncoder = hex.EncodeToString`).

Dedicated methods and special cases for bytes:

- **Self-formatting byte slice types** (such as `net.IP` or `net.HardwareAddr`) are logged as a single formatted value instead of raw bytes: as `error` or `Loggable`, else via `MarshalJSON`, `MarshalText`, or `String`.
- **`Bytes`** always encodes with `golog.BinaryEncoder`, even when the bytes are valid UTF-8.
- **`JSON`** logs compacted raw JSON.
- **`Uint8s`** logs a `[]uint8` (the same Go type as `[]byte`) as a slice of numbers.
- **Whole structs and maps in `Any`** are encoded by `encoding/json`, which writes byte fields as standard padded base64. Use `StructFields` to log struct fields with golog's rules.

`Any` logs other types consistently with their matching typed methods:

- **`time.Time`**: formatted with the writer's `Format.TimeFormat` and `Format.Location`, and `null` for the zero time (like `Time`).
- **`json.RawMessage`**: logged as compacted JSON (like `JSON`).
- **`[]any`**: each element keeps its own type, so `Any("vals", []any{1, "two", true, nil})` logs `[1,"two",true,null]`.
- **`error`**: logged as its error string, including inside slices (`Any("errs", []error{errors.New("a"), nil})` logs `["a",null]`).
- **`MarshalJSON` / `MarshalText`**: invoked like `encoding/json` (including pointer receivers for addressable values), so types can redact secrets.
- **`[16]byte`**: logged as a UUID, as is a named `[16]byte` UUID type like `github.com/google/uuid.UUID` unless its marshaler formats it differently.

### Types That Log Themselves

Implement `golog.Loggable` with a `Log(*golog.Message)` method to decide which fields of a type belong in logs (for example, to omit personal data):

```go
type User struct {
    ID    int
    Name  string
    Email string
}

// Log implements golog.Loggable without the email address.
func (u User) Log(m *golog.Message) {
    m.Int("id", u.ID).Str("name", u.Name)
}
```

`Loggable` adds the fields directly to the message, while `Any` writes them as a JSON object under a key (including elements of slices and arrays, and behind multiple pointers):

```go
logger.Info("Signed in").Loggable(user).Log()
// {"time":"…","level":"INFO","message":"Signed in","id":7,"name":"Alice"}

logger.Info("Signed in").Any("user", user).Log()
// {"time":"…","level":"INFO","message":"Signed in","user":{"id":7,"name":"Alice"}}

logger.Info("Team").Any("members", []User{alice, bob}).Log()
// {"time":"…","level":"INFO","message":"Team","members":[{"id":7,"name":"Alice"},{"id":8,"name":"Bob"}]}
```

- **Null values**: a nil pointer to a `Loggable`, a nil `golog.LoggableFunc`, or a `Loggable` whose `IsNull() bool` returns `true` (even behind multiple pointers) is logged as `null` by `Any` and omitted by `Loggable`.
- **Adapters**: `golog.LoggableFunc` turns a `func(*golog.Message)` into a `Loggable`, and `golog.Attribs` implements `Loggable`.
- **Value vs. pointer receiver**: declare `Log` with a value receiver as above. A `Log` method on `*User` is only called for `*User`; `Any` encodes a non-pointer `User` with `encoding/json`, which logs all exported fields (`Email` included).
- **Inside structs and maps**: a `Loggable` stored as a field of a struct or value of a map passed wholesale to `Any` is encoded by `encoding/json` without calling `Log` (so it is not redacted).

### Named Types

Since v1.5, `Str`, `Int`, `Uint`, `Float`, and `Bool` (along with their `Ptr` and slice variants), plus `StrMax`, `UUIDPtr`, and `UUIDs`, are generic. Named types need no conversion:

```go
type OrderID string
type Status uint8

logger.Info("Order shipped").
    Str("order_id", order.ID).         // OrderID
    Uint("status", order.Status).      // Status
    Strs("tags", []OrderID{"a", "b"}).
    Log()
```

Keep two rules in mind:

- **Untyped `nil`**: the generic `Ptr` and slice variants cannot infer the type parameter from a literal `nil`. Call `Nil(key)` instead of `IntPtr(key, nil)`, or pass a typed nil such as `(*int)(nil)` or `[]string(nil)`.
- **Underlying value vs. custom formatting**: the method you call decides how a value is logged. Generic typed methods write the underlying primitive value and never call `Log`, `String`, `MarshalText`, or `MarshalJSON`. For example, `Int("timeout", time.Second)` logs `1000000000` and `Uint("mode", os.ModePerm)` logs `511`. Use the method that matches the representation you want:
  - `Duration` for `time.Duration` (logs `"1s"`)
  - `Stringer` for `fmt.Stringer` (e.g. `Stringer("mode", os.ModePerm)` logs `"-rwxrwxrwx"`)
  - `Loggable` or `Any` for `Loggable` types
  - `Any` for types with `MarshalJSON` or `MarshalText` methods

In particular, a password type that redacts itself in `Log` is logged in plain text if passed to `Str`:

```go
type Password string

func (Password) Log(m *golog.Message) { m.Str("password", "***") }

logger.Info("Login").Str("pw", user.Password).Log()  // pw="secret"
logger.Info("Login").Loggable(user.Password).Log()   // password="***"
logger.Info("Login").Any("pw", user.Password).Log()  // pw={"password":"***"}
```

## Log Levels

golog defines six standard log levels in `golog.DefaultLevels`:

| Level     | Value | Purpose                                         |
|-----------|-------|-------------------------------------------------|
| **TRACE** | `-20` | Most verbose, for tracing execution flow        |
| **DEBUG** | `-10` | Debug information for development               |
| **INFO**  | `0`   | General informational messages                  |
| **WARN**  | `10`  | Warnings for potentially harmful situations     |
| **ERROR** | `20`  | Error conditions                                |
| **FATAL** | `30`  | Critical errors (set `GlobalPanicLevel` to panic) |

### Level-Specific Methods

```go
logger.Trace("Entering function").Str("function", "processData").Log()
logger.Debug("Variable state").Int("counter", 42).Log()
logger.Info("Operation completed").Log()
logger.Warn("Deprecated API used").Str("api", "/old/endpoint").Log()
logger.Error("Failed to connect").Err(err).Log()
logger.Fatal("Critical system failure").Log()
```

## Sub-loggers and Context

### Creating Sub-loggers

```go
requestID := golog.UUIDv4()

// Create a sub-logger with shared attributes
subLog := logger.With().
    Str("service", "user-management").
    UUID("request_id", requestID).
    SubLogger()

// All messages from subLog include service and request_id
subLog.Info("User created").Str("username", "john").Log()
subLog.Error("User validation failed").Err(errors.New("invalid email")).Log()
```

### Context Integration

```go
// Add attributes to context
ctx = golog.ContextWithAttribs(ctx,
    golog.NewString("correlation_id", "abc-123"),
    golog.NewString("user_id", "user-456"),
)

// Derive a logger with the context's attributes
ctxLogger := logger.WithCtx(ctx)
ctxLogger.Info("Operation started").Log() // Includes correlation_id and user_id

// Or pass the context directly when logging
logger.InfoCtx(ctx, "Operation started").Log() // Includes correlation_id and user_id
```

`ContextWithAttribs` clones the passed attributes so the caller keeps ownership of them. When constructing attributes inline just for the call, use `ContextWithOwnedAttribs` (or `RequestWithOwnedAttribs`) to transfer ownership directly without cloning:

```go
ctx = golog.ContextWithOwnedAttribs(ctx, golog.NewUUID("requestID", requestID))
```

`SubLoggerContext(ctx)` creates a sub-logger and an updated context that share the union of the recorded attributes and the context's attributes:

```go
subLog, ctx := logger.With().Str("service", "user-management").SubLoggerContext(ctx)
```

### Duplicate-Key Precedence

When multiple sources define the same key on a message, the highest-priority source wins and later duplicates are dropped:

1. **Logger / sub-logger attributes** (`logger.Attribs()`)
2. **Current message context attributes** (e.g. `ctx` passed to `InfoCtx`)
3. **Inherited context attributes** from `SubLoggerContext` (`subLog.CtxAttribs()`)
4. **Explicit `Message.Ctx(ctx)` calls and field methods** on the message

Because inherited context attributes (3) come after the message's own context attributes (2), a sub-logger created from one request's context can safely be reused with another request's context without mislabeling its messages.

Note that field calls within a single message chain are not checked against each other: calling `Str("id", ...)` and a `Loggable` that also logs `"id"` on the same message writes `"id"` twice.

## Multiple Writers and Filtering

```go
logFile, err := os.OpenFile("app.log", os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
if err != nil {
    panic(err)
}
defer logFile.Close()

// Log to multiple outputs with different formats and filters
config := golog.NewConfig(
    &golog.DefaultLevels,
    golog.AllLevelsActive,
    golog.NewTextWriterConfig(os.Stdout, nil, log.NewStyledColorizer()), // github.com/domonda/golog/log
    // Warn=10, so FilterOutBelow filters out Trace=-20, Debug=-10, Info=0
    // Only Warn, Error, and Fatal are written to the file
    golog.NewJSONWriterConfig(logFile, nil, golog.DefaultLevels.Warn.FilterOutBelow()),
)

logger := golog.NewLogger(config)

// Written as colored text on stdout and as JSON in app.log
logger.Error("Database connection failed").Err(errors.New("connection refused")).Log()
```

## Terminal Detection

Switch automatically between human-readable text and machine-readable JSON depending on whether stdout is connected to a terminal (TTY):

```go
config := golog.NewConfig(
    &golog.DefaultLevels,
    golog.AllLevelsActive,
    golog.DecideWriterConfigForTerminal(
        golog.NewTextWriterConfig(os.Stdout, nil, log.NewStyledColorizer()), // Terminal (TTY)
        golog.NewJSONWriterConfig(os.Stdout, nil),                           // Piped / redirected
    ),
)

logger := golog.NewLogger(config)
```

You can also check terminal attachment directly:

```go
if golog.IsTerminal() {
    // Running in a terminal
}
```

## Ready-to-Use Logger (`log` subpackage)

The `log` subpackage provides a pre-configured package-level logger:

```go
import (
    "errors"

    "github.com/domonda/golog/log"
)

func main() {
    log.Info("Application started").Log()
    log.Error("Something went wrong").Err(errors.New("example error")).Log()
    log.Debug("Debug information").Str("key", "value").Log()
}
```

### Default Configuration

- **Log levels**: `golog.DefaultLevels` (`TRACE`, `DEBUG`, `INFO`, `WARN`, `ERROR`, `FATAL`)
- **Level filter**: filters out levels below the `LOG_LEVEL` environment variable (defaults to `DEBUG`)
- **Output**: writes to stdout — colored text on a terminal, JSON otherwise

### Customizing the Default Logger

Reassign `log.Config` at startup (before concurrent logging begins):

```go
import (
    "os"

    "github.com/domonda/golog"
    "github.com/domonda/golog/log"
)

func init() {
    // Info=0, so FilterOutBelow filters out Trace=-20 and Debug=-10
    log.Config = golog.NewConfig(
        log.Levels,
        log.Levels.Info.FilterOutBelow(),
        golog.DecideWriterConfigForTerminal(
            golog.NewTextWriterConfig(os.Stdout, &log.Format, &log.Colorizer),
            golog.NewJSONWriterConfig(os.Stdout, &log.Format),
        ),
    )
}
```

`log.Logger` uses a `golog.DerivedConfig` pointing to `&log.Config`, so updating `log.Config` at startup takes effect immediately without recreating `log.Logger`. Because `DerivedConfig` reads `log.Config` without a mutex, if you need to change configuration concurrently at runtime, initialize `log.Config` at startup to a `*golog.DynDerivedConfig` wrapping a separate base `golog.Config` variable and update it only via `SetParent`, `SetFilter`, or `SetAdditionalWriterConfigs` (never reassign the pointed-to variable concurrently, and never pass `&log.Config` to `NewDynDerivedConfig` and assign the result back to `log.Config`, which causes infinite recursion).

### Available Package-Level Functions

```go
log.Trace("message").Log()
log.Debug("message").Log()
log.Info("message").Log()
log.Warn("message").Log()
log.Error("message").Log()
log.Fatal("message").Log()

// With context — attributes in ctx are automatically included
ctx := golog.ContextWithOwnedAttribs(context.Background(),
    golog.NewString("request_id", "req-123"),
    golog.NewString("user_id", "user-456"),
)
log.InfoCtx(ctx, "processing request").Log()

// Formatted messages
log.Infof("User %s logged in", "john_doe").Log()

// Sub-loggers
subLog := log.With().Str("component", "auth").SubLogger()
```

## Rotating Log Files

The `logfile` subpackage rotates log files automatically when they reach a size threshold:

```go
import (
    "github.com/domonda/golog"
    "github.com/domonda/golog/logfile"
)

// Create a rotating writer that rotates at 10MB
writer, err := logfile.NewRotatingWriter(
    "/var/log/myapp.log",                    // File path
    logfile.RotatingWriterDefaultTimeFormat, // Time format for rotated files
    0644,         // File permissions
    10*1024*1024, // Rotate at 10MB
)
if err != nil {
    panic(err)
}
defer writer.Close()

config := golog.NewConfig(
    &golog.DefaultLevels,
    golog.AllLevelsActive,
    golog.NewJSONWriterConfig(writer, nil),
)

logger := golog.NewLogger(config)
logger.Info("Application started").Log()
```

Before a write that would make the file reach or exceed 10MB:

- The current file is renamed with a timestamp (e.g. `myapp.log.2024-01-15_10:30:45`).
- A new file is created at the original path and receives the triggering write.
- If rotation fails, the write still goes to the current file, `Write` returns a `*logfile.RotateError`, and rotation is retried on the first write at least one minute later.

Additional `logfile` helpers:

- **`NewRotatingWriterWithCallback` / `SetWriteCallback`**: invokes a callback after every write with `(filePath, data, n, err)` so you can alert on errors, retry unwritten bytes `data[n:]`, or monitor disk space.
- **`logsentry.NewLogfileWriteCallback`**: ready-made write callback that reports rotation and write failures to Sentry.
- **`logfile.FreeDiskSpace`**: returns free bytes available to the process on the volume containing a file or directory (Windows and Unix), useful for warning before the disk fills up.

### Multiple Writers with Rotation

```go
fileWriter, err := logfile.NewRotatingWriter("/var/log/app.log", "", 0644, 50*1024*1024)
if err != nil {
    panic(err)
}
defer fileWriter.Close()

config := golog.NewConfig(
    &golog.DefaultLevels,
    golog.AllLevelsActive,
    golog.NewTextWriterConfig(os.Stdout, nil, log.NewStyledColorizer()), // github.com/domonda/golog/log
    golog.NewJSONWriterConfig(fileWriter, nil),
)

logger := golog.NewLogger(config)
```

See [logfile/README.md](logfile/README.md) for full details.

## Standard Library Integration (`slog`)

Use golog as a backend for Go's standard `log/slog` package via the `goslog` module:

```go
import (
    "log/slog"
    "os"

    "github.com/domonda/golog"
    "github.com/domonda/golog/goslog"
)

gologLogger := golog.NewLogger(
    golog.NewConfig(
        &golog.DefaultLevels,
        golog.AllLevelsActive,
        golog.NewJSONWriterConfig(os.Stdout, nil),
    ),
)

handler := goslog.Handler(gologLogger, goslog.ConvertDefaultLevels)
logger := slog.New(handler)
logger.Info("Hello from slog", "key", "value")
```

Existing `slog` code works unchanged while gaining golog's writers, level filters, and context attributes. The handler passes `testing/slogtest`. See [goslog/README.md](goslog/README.md) for details.

## Sentry

The `logsentry` module provides a writer that sends log messages to Sentry:

- Errors logged with `Err` become Sentry exceptions, using the error's own stack trace when it carries one (or the call-site stack if `AttachStacktrace` is enabled).
- Pass `logsentry.WithContextHub()` to route events to the request's own Sentry hub (such as the one `sentryhttp` attaches), preserving per-request user, tags, and breadcrumbs.
- Use `logsentry.NewLogfileWriteCallback` to report failed writes or rotations of a `logfile.RotatingWriter` to Sentry.

See [logsentry/README.md](logsentry/README.md) for full setup and error-routing guides.

## HTTP Middleware

`golog.HTTPMiddlewareHandler` logs incoming requests and attaches a request ID to each request context:

```go
logger := golog.NewLogger(config)

mux := http.NewServeMux()
mux.HandleFunc("/api/users", func(w http.ResponseWriter, r *http.Request) {
    // Automatically includes the requestID attribute set by the middleware
    logger.InfoCtx(r.Context(), "Listing users").Log()
})

handler := golog.HTTPMiddlewareHandler(mux, logger, golog.DefaultLevels.Info, "HTTP request")
http.ListenAndServe(":8080", handler)
```

The middleware:

- Reads the request ID from `X-Request-ID`, falling back to `X-Correlation-ID`; if missing or not a valid UUID, generates a random v4 UUID.
- Stores it as the `requestID` attribute in the request context and sets the `X-Request-ID` response header.
- Logs the remote address, method, URI, content length (if positive), and headers; pass specific header names after the message to log only those, or `golog.HTTPNoHeaders` to log none.

`golog.HTTPMiddlewareFunc` returns the same middleware as `func(http.Handler) http.Handler` for routers like `gorilla/mux`.

## Advanced Features

### Custom Colorizers

```go
colorizer := log.NewStyledColorizer() // github.com/domonda/golog/log
// or implement the golog.Colorizer interface yourself

config := golog.NewConfig(
    &golog.DefaultLevels,
    golog.AllLevelsActive,
    golog.NewTextWriterConfig(os.Stdout, nil, colorizer),
)
```

`log.NewStyledColorizer` respects the `NO_COLOR` and `CLICOLOR`/`CLICOLOR_FORCE` environment variables.

### Call Stack Logging

```go
defer func() {
    if r := recover(); r != nil {
        log.Error("Panic recovered").
            CallStack("stack").
            Any("panic_value", r).
            Log()
    }
}()
```

### Struct Field Logging: Tags and Modifiers

`StructFields` and `TaggedStructFields` walk a struct via reflection and log each matching exported field as an attribute. Modifiers mirror `encoding/json.Marshal` semantics plus golog-specific additions.

#### Tag resolution

`StructFields(s)` checks tags in this order (**first match wins**):

1. `golog:"..."`
2. `log:"..."`
3. `json:"..."`

Only the first tag present on a field is consulted; other tags on that field are ignored. Fields with **none** of those tags are skipped (unlike `encoding/json.Marshal`, golog avoids accidentally leaking untagged internal fields into logs).

`TaggedStructFields(s, "json")` checks only a single caller-chosen tag.

**Wildcard escape hatch:** `TaggedStructFields(s, "")` logs every exported field under its Go field name, ignoring struct tags and modifiers.

#### Tag value grammar

Each tag value has the form `name,mod1,mod2,...`:

| Tag value                 | Log key       | Notes                                |
|---------------------------|---------------|--------------------------------------|
| `"field_name"`            | `field_name`  | explicit name                        |
| `""`                      | Go field name | empty → fall back to Go field name   |
| `",omitempty"`            | Go field name | empty name + modifier → fall back    |
| `"-"` (bare, no comma)    | *skipped*     | only the bare form skips the field   |
| `"-,..."` (comma follows) | `-`           | literal field name `-` + modifiers   |

Whitespace around the name and each modifier is trimmed. Unknown modifier tokens are ignored silently, so `json:"name,omitnull"` works with both `encoding/json.Marshal` and golog.

#### Modifiers

| Modifier    | Behavior |
|-------------|----------|
| `omitempty` | Suppresses `false`, `0`, nil pointer/interface, and empty array/slice/map/string. Matches `encoding/json.Marshal`. Does **not** catch zero structs or `time.Time{}`. |
| `omitzero`  | Suppresses when `IsZero() bool` returns `true` **or** `reflect.Value.IsZero()` is `true`. Catches `time.Time{}` and zero structs (strict superset of Go 1.24's `encoding/json` `omitzero`). Honors both value- and pointer-receiver `IsZero` methods. |
| `omitnull`  | Suppresses when `IsNull() bool` returns `true`, falling back to `omitzero` if the type has no `IsNull` method. Useful for nullable wrappers like `golog.Timestamp` where "null" is richer than "all zero bytes". Honors both value- and pointer-receiver `IsNull` methods. |
| `redact`    | Replaces the value with `"***REDACTED***"` before it reaches the writer (also spelled `redacted`). Suppression modifiers take precedence: `json:",redact,omitempty"` on an empty string emits nothing. |

Suppression modifiers OR together — any matching check suppresses the field.

> **Redaction scope**: `,redact` is enforced only by `StructFields` and non-wildcard `TaggedStructFields` on top-level fields and leaf fields promoted from anonymous-embedded structs (a tag on an embedded struct field itself is ignored, and `TaggedStructFields(s, "")` ignores all tags and modifiers). Other paths — `Message.AsJSON`, `encoding/json.Marshal`, `Message.Any`, and non-anonymous nested struct fields or maps/slices of structs — ignore `,redact`. To protect secrets across `encoding/json.Marshal`, `Message.AsJSON`, maps, and arbitrary nesting, use `json:"-"` or implement `json.Marshaler` / `encoding.TextMarshaler` with a **value receiver** (a pointer receiver is skipped on non-addressable map values and value structs; implementing `Loggable` with a value receiver covers only direct `Message.Loggable`, `Message.Any`, slices/arrays passed to `Message.Any`, and direct fields of `StructFields`).

> **Example of `omitnull` vs. `omitzero`**: for a type `NullString struct { String string; Valid bool }` with `func (n NullString) IsNull() bool { return !n.Valid }`, the value `NullString{String: "stale", Valid: false}` is null but not the Go zero value — `omitnull` suppresses it, while `omitzero` keeps it. Types without `IsNull` (such as `sql.NullString`) fall back to `omitzero`.

#### Complete example

```go
type User struct {
    ID        int             `json:"id"`
    Name      string          `json:"name,omitempty"`
    APIKey    string          `json:",redact"`
    CreatedAt time.Time       `json:"created_at,omitzero"`
    DeletedAt golog.Timestamp `json:"deleted_at,omitnull"`
    Internal  string          // no json/log/golog tag → never logged
}

user := User{
    ID:        123,
    Name:      "john_doe",
    APIKey:    "sk-abc123",
    CreatedAt: time.Now(),
    // DeletedAt left as zero Timestamp
    Internal:  "debug-only",
}

log.Info("user").TaggedStructFields(user, "json").Log()
// Output: ... id=123 name="john_doe" APIKey="***REDACTED***" created_at="2026-04-14T..."
// (DeletedAt suppressed by omitnull; Internal skipped because untagged.)
```

> **Changed in v1.0.6**
>
> - `log:"redact"` (bare, no comma) **no longer triggers redaction** — under the unified parser it names the field `"redact"`. Put the modifier after a comma: `log:",redact"` or `golog:",redact"` (combinable with other modifiers: `golog:",redact,omitempty"`).
> - `StructFields(s)` on an untagged struct now logs **nothing** (previously it logged every exported field). Use `TaggedStructFields(s, "")` as the wildcard escape hatch, or opt in per field with `json:""` / `golog:""`.
> - `TaggedStructFields(s, "json")` with `json:""` now logs the field under its Go name (matching `encoding/json.Marshal`).

### Custom Levels

```go
customLevels := &golog.Levels{
    Trace: -20,
    Debug: -10,
    Info:  0,
    Warn:  10,
    Error: 20,
    Fatal: 30,
    Names: map[golog.Level]string{
        -20: "TRACE",
        -10: "DEBUG",
        0:   "INFO",
        10:  "WARN",
        20:  "ERROR",
        30:  "FATAL",
    },
}
```

### Level Filtering

Log levels are numeric, where lower values are more verbose and higher values are more severe:
`Trace=-20 < Debug=-10 < Info=0 < Warn=10 < Error=20 < Fatal=30`

```go
// Filter out less severe levels (Trace, Debug, Info); only Warn, Error, Fatal are logged
filter := golog.DefaultLevels.Warn.FilterOutBelow()

// Filter out only DEBUG
debugFilter := golog.DefaultLevels.Debug.FilterOut()

// Filter out everything except INFO
infoOnlyFilter := golog.DefaultLevels.Info.FilterOutAllOther()

// Combine multiple filters (OR'd together — filters out both Trace and Debug)
combinedFilter := golog.JoinLevelFilters(
    golog.DefaultLevels.Trace.FilterOut(),
    golog.DefaultLevels.Debug.FilterOut(),
)
```

### Logging in a Fixed Timezone

Set `Format.Location` to format every time value — both the log-line timestamp and structured `time.Time` attributes — in a fixed timezone via `time.Time.In`. Leave it `nil` (the default) to keep each value's original location.

```go
tokyo, _ := time.LoadLocation("Asia/Tokyo")

format := golog.NewDefaultFormat()
format.Location = tokyo

config := golog.NewConfig(
    &golog.DefaultLevels,
    golog.AllLevelsActive,
    golog.NewJSONWriterConfig(os.Stdout, format),
)
```

### Parsing Log Timestamps

Use `golog.Timestamp` to read log timestamps back out of JSON, a database column, or any source with varying layouts. It wraps `time.Time` with JSON marshalling, `sql.Scanner`, `driver.Valuer`, and null semantics:

```go
// JSON unmarshal accepts RFC3339(+nano), golog's "2006-01-02 15:04:05.000",
// Apache/NGINX CLF, RFC1123(Z), syslog Stamp, compact ISO 8601, Go stdlib log,
// or a JSON integer (Unix epoch seconds). JSON null unmarshals to zero.
type logLine struct {
    Time    golog.Timestamp `json:"time"`
    Level   string          `json:"level"`
    Message string          `json:"message"`
}

// Directly parse a string with any supported layout:
ts, err := golog.ParseTimestamp("2024-01-15 10:30:45.000")

// Use with database/sql — SQL NULL maps to the zero value:
var ts golog.Timestamp
err = db.QueryRow("SELECT logged_at FROM events WHERE id = $1", id).Scan(&ts)
if ts.IsNull() {
    // column was NULL
}
```

The accepted layouts live in `golog.TimestampFormats` and can be extended or replaced at startup if needed. `MarshalJSON` emits `DefaultTimeFormat` (`time.RFC3339Nano`), or `null` when zero.

To attach an event timestamp to a `context.Context`, use `golog.ContextWithTimestamp(ctx, t)` with `golog.TimestampFromContextOrNow(ctx)` (returns `time.Now()` when unset or zero).

> **Changed in v1.0.6:** the old `golog.Timestamp(ctx context.Context) time.Time` helper was renamed to `golog.TimestampFromContextOrNow(ctx)` to free the `Timestamp` identifier for the struct type. `ContextWithTimestamp` is generic over `time.Time | golog.Timestamp`.

## Thread Safety

A `Logger` is safe for concurrent use: multiple goroutines can log with the same logger, derive sub-loggers, and share contexts carrying attributes without external locking, provided you follow these rules:

- **Single-use messages**: a `Message` belongs to the goroutine that created it. Do not use it after `Log()`, `LogAndPanic()`, `SubLogger()`, or `SubLoggerContext()`.
- **Concurrent `io.Writer`s**: the `io.Writer` passed to `NewJSONWriterConfig` or `NewTextWriterConfig` receives one `Write` call per message concurrently from all logging goroutines. `*os.File` and `logfile.RotatingWriter` are safe for this; wrap writers like `bytes.Buffer` with a mutex.
- **Concurrent callbacks**: the callback passed to `NewCallbackWriterConfig` is invoked concurrently.
- **`Logger.RemoveAttribs`**: returns attributes to the memory pool; call it only when no other goroutine is using the logger.
- **Startup-only package variables**: `golog.GlobalPanicLevel`, `golog.FilterHTTPHeaders`, `golog.BinaryEncoder`, `golog.TrimCallStackPathPrefix`, `golog.TimestampFormats`, and the exported variables of the `log` package are read without synchronization — set them before logging starts. Use `golog.DynDerivedConfig` to change a logger's parent, level filter, or writer configs concurrently at runtime. `golog.SetErrorHandler` is safe to call at any time.

## Comparison with zerolog and zap

| Behavior                                                           | zerolog              | zap           | golog |
|--------------------------------------------------------------------|----------------------|---------------|-------|
| Zero allocations, JSON with fields                                 | Yes                  | No (1 alloc)  | Yes   |
| Zero allocations, uncolored text output                            | No (42 allocs)       | No (4 allocs) | Yes   |
| Drops message keys that repeat a logger, sub-logger, or context key | No                   | No            | Yes   |
| Merges attributes stored in `context.Context`                      | No (stores a logger) | No            | Yes   |

All three support multiple outputs: zerolog via `MultiLevelWriter`, zap via `zapcore.NewTee`, and golog by passing multiple writer configs to `NewConfig`.

Choose another library when:

- **zerolog**: raw JSON throughput is the top priority. It is ~2.3× faster than golog at JSON (95 vs. 216 ns with 4 fields), though its `ConsoleWriter` text output is ~6× slower (1390 vs. 237 ns).
- **zap**: you prefer typed `zap.Field` variadic arguments over a fluent builder.
- **slog**: you want zero dependencies beyond the standard library. You can still adopt golog later as a `slog` backend via `goslog`.

## API Reference

### Core Types

- **`Logger`**: The logger; its level methods and `With` are safe to call on a nil `*Logger`
- **`Message`**: Fluent message builder returned by level methods and `Logger.With`
- **`Loggable`**: Interface for types that log their own fields via `Log(*Message)`; `LoggableFunc` adapts a function
- **`Attrib`, `Attribs`**: Pooled attributes for sub-loggers and contexts; `Attribs` implements `Loggable`
- **`Config`**: Configuration interface created with `NewConfig`
- **`DerivedConfig`, `DynDerivedConfig`**: Derived configurations (immutable vs. mutex-protected runtime-mutable)
- **`WriterConfig`**: Factory interface for an output writer with its format and level filter
- **`Level`**: Numeric log level (`int8`, valid range `-32..31`)
- **`LevelFilter`**: 64-bit bitmask of levels to filter out
- **`Format`**: Layout config for timestamp/level/message keys, timestamp layouts, structured `time.Time` layout, and optional fixed `*time.Location`
- **`Timestamp`**: `time.Time` wrapper with JSON, `database/sql.Scanner`/`driver.Valuer`, and null semantics for parsing log timestamps

### Writer Types

- **`JSONWriter`**: Structured JSON output
- **`TextWriter`**: Human-readable text output (with optional `Colorizer`)
- **`CallbackWriter`**: Custom callback-based writer
- **`NopWriter`**: No-operation writer for testing

To write to multiple outputs, pass multiple `WriterConfig` values to `NewConfig`.

For full API docs, see [pkg.go.dev](https://pkg.go.dev/github.com/domonda/golog). Release history is in [CHANGELOG.md](CHANGELOG.md).

## Contributing

This repository is a multi-module Go workspace. Run `./test-workspace.sh` to build, vet, and test every module except `tools/`, and run gosec on those same modules except `examples/`. See [AGENTS.md](AGENTS.md) for the workspace layout and conventions.

## License

This project is licensed under the MIT License — see [LICENSE](LICENSE) for details.
