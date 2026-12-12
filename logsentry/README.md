# logsentry

Sentry integration for [golog](https://github.com/domonda/golog). Implements `golog.Writer` and `golog.WriterConfig` to send structured log events and errors to Sentry.

## Contents

- [Install](#install)
- [Features](#features)
- [Quick Start](#quick-start)
- [Log Level Mapping](#log-level-mapping)
- [Error Reporting](#error-reporting)
- [Structured Data Handling](#structured-data-handling)
- [Context Control](#context-control)
- [Configuration Options](#configuration-options)
- [Report Log File Errors to Sentry](#report-log-file-errors-to-sentry)
- [Route Sentry Logging Errors to Your Normal Logs](#route-sentry-logging-errors-to-your-normal-logs)
- [Runtime Behavior and Limitations](#runtime-behavior-and-limitations)
- [Troubleshooting](#troubleshooting)
- [Complete Examples](#complete-examples)

## Install

```bash
go get github.com/domonda/golog/logsentry
```

Requires **Go 1.27 or later** (for Go 1.26 compatibility, use `go get github.com/domonda/golog/logsentry@v1.4`).

Direct dependencies: `github.com/domonda/golog` and `github.com/getsentry/sentry-go`.

## Features

- **Automatic level mapping** — maps golog levels to Sentry event levels.
- **Exception promotion** — errors logged with `Message.Err` become Sentry exceptions so the error text appears as the issue subtitle (instead of `"(No error message)"`) and origin stack traces are preserved.
- **Typed structured context** — key-value pairs populate a Sentry `log` context (times formatted via `golog.Format`, numbers/bools kept native, JSON kept structured).
- **Clean stack traces** — filters out `github.com/domonda/golog` internal frames.
- **Object pooling** — pools writers and value maps to minimize allocations.
- **Per-context control** — disable Sentry logging for a context with `ContextWithoutLogging`, or route events to per-request hubs (such as `sentryhttp`) with `WithContextHub`.
- **Log file error reporting** — `NewLogfileWriteCallback` sends failed writes and rotations from `logfile.RotatingWriter` to Sentry with rate limiting.

## Quick Start

### Basic Setup

```go
package main

import (
    "errors"
    "os"
    "time"

    "github.com/getsentry/sentry-go"

    "github.com/domonda/golog"
    "github.com/domonda/golog/logsentry"
)

func main() {
    err := sentry.Init(sentry.ClientOptions{
        Dsn:              os.Getenv("SENTRY_DSN"),
        AttachStacktrace: true,
        SampleRate:       1.0,
    })
    if err != nil {
        panic("sentry.Init: " + err.Error())
    }
    defer sentry.Flush(2 * time.Second)

    sentryWriter := logsentry.NewWriterConfig(
        sentry.CurrentHub(),
        golog.NewDefaultFormat(),
        golog.DefaultLevels.Error.FilterOutBelow(), // Only send ERROR and FATAL to Sentry
        false,                                      // Keep fields in "log" context, not message text
        map[string]any{
            "service": "my-app",
            "version": "1.0.0",
        },
    )

    logger := golog.NewLogger(golog.NewConfig(
        &golog.DefaultLevels,
        golog.AllLevelsActive,
        golog.NewTextWriterConfig(os.Stdout, nil, nil),
        sentryWriter,
    ))

    logger.Info("Application started").
        Str("port", "8080").
        Str("environment", "production").
        Log()

    logger.Error("Database connection failed").
        Err(errors.New("connection timeout")).
        Str("host", "db.example.com").
        Int("port", 5432).
        Log()
}
```

## Log Level Mapping

| golog Level    | Sentry Level | Notes                                                   |
|----------------|--------------|---------------------------------------------------------|
| `TRACE` (-20)  | `DEBUG`      | Most verbose tracing                                    |
| `DEBUG` (-10)  | `DEBUG`      | Development debugging                                   |
| `INFO` (0)     | `INFO`       | Informational messages                                  |
| `WARN` (10)    | `WARNING`    | Warnings                                                |
| `ERROR` (20)   | `ERROR`      | Errors                                                  |
| `FATAL` (30)   | `FATAL`      | Critical errors                                         |
| Custom / Other | `ERROR`      | Fallback controlled by `logsentry.UnknownLevel`         |

## Error Reporting

An error logged with `Message.Err` (the shortcut for `Error("error", err)`) is promoted to a Sentry **exception** rather than stored only as text in the `log` context:

```go
logger.Error("Failed to sync email message").
    Err(errors.New("connection refused")).
    Log()
```

This creates a Sentry event whose exception has:

- **Type**: `"Failed to sync email message"` — the log message, shown as the **issue title**.
- **Value**: `"connection refused"` — the error text, shown as the **issue subtitle**.
- **Stacktrace**: the error's own origin stack when it carries one (extracted via `sentry.ExtractStacktrace`, which supports `StackTrace()`, `StackFrames()`, and `GetStackTracer()`), otherwise the current call-site stack when `AttachStacktrace` is enabled (trimmed to the panic origin when logging during panic recovery). Internal `golog` frames are filtered out either way.

The error string is also kept under `error` in the `log` context.

Only a standalone `Err` / `Error("error", …)` is promoted to an exception. Errors logged as a slice (`Errs` / `Errors`) or under another key stay in the `log` context so issue titles and grouping remain clean.

## Structured Data Handling

All golog key-value pairs are attached under a Sentry event `log` context (since `sentry-go` v0.46.0 removed `Event.Extra`):

```go
logger.Error("User authentication failed").
    Str("username", "john_doe").
    Str("ip_address", "192.168.1.100").
    Int("attempt_count", 3).
    Bool("account_locked", false).
    Float("response_time", 0.145).
    Log()
```

This produces a Sentry event with:

- **Message**: `"User authentication failed"`
- **Level**: `ERROR`
- **Context (`log`)**: `username`, `ip_address`, `attempt_count`, `account_locked`, `response_time`

> **Reserved key note:** Sentry reserves `"type"` inside every context object to identify the context kind. Any value logged under `"type"` is automatically stored as `"type_"` so it remains visible as data.

- **Slices** (`Strs`, `Ints`, etc.) are stored as arrays in the `log` context.
- **Raw JSON** (`JSON`) is preserved as `json.RawMessage` so Sentry stores structured data.
- **Times** (`Time`) are formatted using the writer's `golog.Format` (`TimeFormat` and `Location`).

## Context Control

### Disabling Sentry Logging

Disable Sentry logging for a specific context (for example, in tests or sensitive code paths):

```go
ctx := logsentry.ContextWithoutLogging(context.Background())

// Not sent to Sentry (still written to other writers like stdout)
logger.ErrorCtx(ctx, "This won't go to Sentry").Log()

if logsentry.IsContextWithoutLogging(ctx) {
    // Sentry logging is disabled for ctx
}
```

### Request-Scoped Hubs

Sentry HTTP integrations like `sentryhttp` clone the hub per request — attaching request data, user, tags, and breadcrumbs to that clone's scope — and store it in the request context. By default, `logsentry` sends every event to the hub passed to `NewWriterConfig`, missing that per-request scope.

Pass `logsentry.WithContextHub()` so messages logged with a context carrying a Sentry hub (`sentry.GetHubFromContext`) are sent to that hub instead (falling back to the configured hub when none is in the context):

```go
sentryWriter := logsentry.NewWriterConfig(
    sentry.CurrentHub(),
    golog.NewDefaultFormat(),
    golog.DefaultLevels.Error.FilterOutBelow(),
    false,
    nil,
    logsentry.WithContextHub(),
)

func handler(w http.ResponseWriter, r *http.Request) {
    // Event inherits the request hub's scope set by sentryhttp
    logger.ErrorCtx(r.Context(), "request failed").Err(err).Log()
}
```

Avoid mutating a shared hub like `sentry.CurrentHub()` per request — concurrent requests overwrite each other's scope.

A context hub bound to a different Sentry client sends events to that client's project. `FlushUnderlying` flushes only the client of the hub passed to `NewWriterConfig`; hubs cloned with `Hub.Clone` (like `sentryhttp`'s) share that client and are flushed with it.

## Configuration Options

### `NewWriterConfig`

```go
func NewWriterConfig(
    hub *sentry.Hub,
    format *golog.Format,
    filter golog.LevelFilter,
    valsAsMsg bool,
    extra map[string]any,
    opts ...Option,
) *WriterConfig
```

- **`hub`**: Target Sentry hub (e.g. `sentry.CurrentHub()`). Must not be `nil` (panics if `nil`).
- **`format`**: Format used for prefixes and structured `time.Time` fields (e.g. `golog.NewDefaultFormat()`). Must not be `nil` (panics if `nil`).
- **`filter`**: Level filter controlling which levels reach Sentry (e.g. `golog.DefaultLevels.Error.FilterOutBelow()` or `golog.AllLevelsActive`).
- **`valsAsMsg`**: If `true`, appends key-value pairs to the event message text in addition to the `log` context. If `false`, sends them only in the `log` context.
- **`extra`**: Static metadata copied into the `log` context of every event. The map is shallow-copied; do not mutate reference values inside it afterwards.
- **`opts`**:
  - `WithErrorHandler(func(error))` — route writer-side errors to a custom handler (defaults to `golog.ErrorHandler()`).
  - `WithContextHub()` — send events to the Sentry hub stored in the message's `context.Context`.

### Package Variables

Set these at startup before logging begins (they are read without synchronization):

```go
logsentry.UnknownLevel = sentry.LevelWarning     // Default: sentry.LevelError
logsentry.FlushTimeout = 5 * time.Second         // Default: 3s
logsentry.LogfileUnwrittenMaxBytes = 4096        // Default: 4096
```

## Report Log File Errors to Sentry

`NewLogfileWriteCallback` returns a `logfile.WriteCallback` for `logfile.RotatingWriter` that sends failed rotations and failed writes as Sentry error events so full disks or permission issues don't go unnoticed:

```go
fileWriter, err := logfile.NewRotatingWriterWithCallback(
    "/var/log/app.log", "", 0644, 10*1024*1024,
    logsentry.NewLogfileWriteCallback(sentry.CurrentHub(), time.Minute),
)
```

- **Event title**: `"error rotating log file"` if only rotation failed (data was still written), or `"error writing log file"` if data was not written completely.
- **`logfile` context**: includes `file_path`, `bytes_total`, `bytes_written`, `rotate_failed`, `write_failed`, and (for failed writes) the start of the `unwritten` log data (up to `LogfileUnwrittenMaxBytes`, default 4096 bytes).
- **Rate limiting**: `minInterval` limits reports to at most one event per interval (preventing event storms on a full disk). Suppressed errors are counted and reported as `skipped_errors` on the next event. Pass `0` to send every error.
- **Default hub**: passing a `nil` hub uses `sentry.CurrentHub()` at error time.

> Do not route Sentry's `DebugWriter` into a logger that writes to the same log file: a failed send would trigger the write callback again.

## Route Sentry Logging Errors to Your Normal Logs

By default, failures while logging to Sentry can go unnoticed: writer-side failures go to `golog.ErrorHandler()` (stderr), and asynchronous transport failures (HTTP 413, 5xx, network errors) stay inside the Sentry SDK. Wire both hooks to route all Sentry errors into your normal, non-Sentry logs:

| Source           | What it catches                               | Hook                   |
|------------------|-----------------------------------------------|------------------------|
| Writer side      | Recovered panics while building/sending event | `WithErrorHandler`     |
| Sentry transport | Async delivery failures (413, 5xx, network)   | `NewSentryDebugWriter` |

### Full Example

```go
package main

import (
    "fmt"
    "os"
    "time"

    "github.com/getsentry/sentry-go"

    "github.com/domonda/golog"
    "github.com/domonda/golog/logsentry"
)

func main() {
    // Reuse one handler for both error sources.
    // Never log back through the Sentry-backed logger (that would loop under backpressure).
    onSentryError := func(err error) {
        fmt.Fprintln(os.Stderr, "sentry logging error:", err)
    }

    // Debug: true is required — sentry-go ignores DebugWriter otherwise.
    err := sentry.Init(sentry.ClientOptions{
        Dsn:         os.Getenv("SENTRY_DSN"),
        Debug:       true,
        DebugWriter: logsentry.NewSentryDebugWriter(onSentryError),
    })
    if err != nil {
        panic("sentry.Init: " + err.Error())
    }
    defer sentry.Flush(2 * time.Second)

    sentryWriter := logsentry.NewWriterConfig(
        sentry.CurrentHub(),
        golog.NewDefaultFormat(),
        golog.DefaultLevels.Error.FilterOutBelow(),
        false,
        nil,
        logsentry.WithErrorHandler(onSentryError),
    )

    logger := golog.NewLogger(golog.NewConfig(
        &golog.DefaultLevels,
        golog.AllLevelsActive,
        sentryWriter,
    ))

    logger.Error("something broke").Log()
}
```

### Using a Process-Wide Default Handler

If you omit `WithErrorHandler`, writer-side errors fall back to `golog.ErrorHandler()`. You can set it once at startup with `golog.SetErrorHandler` (passing `nil` disables handling) and reuse the same function in `NewSentryDebugWriter`. Write directly to a non-golog sink such as `os.Stderr` inside `golog.SetErrorHandler` — never call back into any `*golog.Logger`, because a failure on that logger's writer would invoke `golog.ErrorHandler()` recursively until the stack overflows:

```go
onError := func(err error) {
    fmt.Fprintln(os.Stderr, "logging error:", err)
}
golog.SetErrorHandler(onError)
```

### Verification

Point `SENTRY_DSN` at an unreachable host and run the program:

```bash
SENTRY_DSN="https://public@10.255.255.1/1" go run .
```

During `sentry.Flush`, your handler prints a line such as:

```text
sentry logging error: sentry: error sending envelope: ...
```

## Runtime Behavior and Limitations

- **Memory pooling**: `Writer` instances and their internal value maps are pooled via `mempool`. Each captured Sentry event receives a fresh `sentry.Context` copy so asynchronous serialization in `sentry-go` never races with pooled reuse.
- **Asynchronous delivery**: by default, `sentry-go` transmits and batches events asynchronously. Call `logger.Flush()` or `sentry.Flush(...)` on shutdown so pending events are sent.
- **No retries or local disk queue**: failed transmissions are not retried or buffered on disk by `logsentry`; Sentry's own rate limits, payload size limits, and `SampleRate` apply.
- **Level mapping**: only standard levels (`TRACE`..`FATAL`) have built-in mappings; custom levels map to `logsentry.UnknownLevel`.
- **Context propagation**: `ContextWithoutLogging` and `WithContextHub` only apply to messages logged with that context (e.g. `logger.ErrorCtx(ctx, ...)`).
- **Stack trace filtering**: removes frames whose module prefix is `github.com/domonda/golog`; frames from other wrapper packages remain visible.

## Troubleshooting

- **Events not appearing in Sentry**: check `SENTRY_DSN`, network access, project settings, `SampleRate`, and whether the writer's `LevelFilter` or `ContextWithoutLogging` filtered the message out.
- **Missing stack traces**: enable `AttachStacktrace: true` in `sentry.ClientOptions`, or log errors that carry a stack trace.
- **Issue subtitle shows `"(No error message)"`**: attach the cause with `Err(err)` so it is promoted to a Sentry exception. Errors logged via `Errs` or under a non-`"error"` key stay in the `log` context only.
- **No transport errors from `NewSentryDebugWriter`**: make sure `Debug: true` is set in `sentry.ClientOptions`; `sentry-go` ignores `DebugWriter` otherwise. Also note that intentional drops (`SampleRate`, `BeforeSend`) and routine debug lines are filtered out on purpose.
- **Duplicate errors or log storms**: your error handler is logging back into the same Sentry-backed logger (or, inside `golog.SetErrorHandler`, into any `*golog.Logger`). Route `golog.SetErrorHandler` directly to a non-golog sink such as `os.Stderr` or a file, and restrict console-only `*golog.Logger` fallbacks to `logsentry.WithErrorHandler` / `logsentry.NewSentryDebugWriter`.
- **Application logs flagged as Sentry errors**: with `Debug: true`, `sentry-go` echoes Sentry structured logs to `DebugWriter`, so an application log containing a marker phrase like `"HTTP request failed"` will be forwarded as a delivery failure.

## Complete Examples

### Web Application Integration

```go
package main

import (
    "context"
    "errors"
    "net/http"
    "os"
    "time"

    "github.com/getsentry/sentry-go"

    "github.com/domonda/golog"
    "github.com/domonda/golog/logsentry"
)

func main() {
    if err := sentry.Init(sentry.ClientOptions{
        Dsn:              os.Getenv("SENTRY_DSN"),
        AttachStacktrace: true,
    }); err != nil {
        panic("sentry.Init: " + err.Error())
    }
    defer sentry.Flush(2 * time.Second)

    sentryWriter := logsentry.NewWriterConfig(
        sentry.CurrentHub(),
        golog.NewDefaultFormat(),
        golog.DefaultLevels.Error.FilterOutBelow(), // Send only ERROR and FATAL to Sentry
        false,
        map[string]any{
            "service": "web-api",
            "version": "1.0.0",
        },
        logsentry.WithContextHub(), // Uses hub from ctx when set by callers/middleware, else CurrentHub()
    )

    logger := golog.NewLogger(golog.NewConfig(
        &golog.DefaultLevels,
        golog.AllLevelsActive,
        golog.NewJSONWriterConfig(os.Stdout, nil),
        sentryWriter,
    ))

    http.HandleFunc("/api/users", func(w http.ResponseWriter, r *http.Request) {
        start := time.Now()
        // Use any request-scoped hub installed by middleware (e.g. sentryhttp),
        // or clone one onto ctx so logsentry.WithContextHub() isolates per-request scope.
        ctx := r.Context()
        if sentry.GetHubFromContext(ctx) == nil {
            ctx = sentry.SetHubOnContext(ctx, sentry.CurrentHub().Clone())
        }

        logger.InfoCtx(ctx, "Request started").
            Str("method", r.Method).
            Str("path", r.URL.Path).
            Str("ip", r.RemoteAddr).
            Log()

        if err := loadUsers(ctx); err != nil {
            logger.ErrorCtx(ctx, "Failed to load users").
                Err(err).
                Duration("duration", time.Since(start)).
                Log()
            http.Error(w, "internal error", http.StatusInternalServerError)
            return
        }

        logger.InfoCtx(ctx, "Request completed").
            Duration("duration", time.Since(start)).
            Int("status", http.StatusOK).
            Log()
    })

    logger.Info("Server starting").Str("port", "8080").Log()
    if err := http.ListenAndServe(":8080", nil); err != nil {
        logger.Fatal("Server failed").Err(err).Log()
    }
}

func loadUsers(_ context.Context) error { return errors.New("db unavailable") }
```

### Microservice Integration

```go
package main

import (
    "context"
    "os"

    "github.com/getsentry/sentry-go"

    "github.com/domonda/golog"
    "github.com/domonda/golog/logsentry"
)

type Service struct {
    logger *golog.Logger
}

// NewService creates a Service wired to an already-initialized Sentry hub
// (call sentry.Init once in main() and pass sentry.CurrentHub() or a dedicated hub).
func NewService(hub *sentry.Hub) *Service {
    sentryWriter := logsentry.NewWriterConfig(
        hub,
        golog.NewDefaultFormat(),
        golog.DefaultLevels.Warn.FilterOutBelow(), // Warnings and above to Sentry
        false,
        map[string]any{
            "service":     "user-service",
            "version":     os.Getenv("VERSION"),
            "environment": os.Getenv("ENVIRONMENT"),
        },
        logsentry.WithContextHub(), // Uses hub from ctx when set by callers/middleware, else hub
    )

    logger := golog.NewLogger(golog.NewConfig(
        &golog.DefaultLevels,
        golog.AllLevelsActive,
        golog.NewJSONWriterConfig(os.Stdout, nil),
        sentryWriter,
    ))

    return &Service{logger: logger}
}

func (s *Service) Close() {
    // Flushes all writers, including the Sentry hub (up to logsentry.FlushTimeout).
    s.logger.Flush()
}

func (s *Service) ProcessUser(ctx context.Context, userID string) error {
    s.logger.InfoCtx(ctx, "Processing user").
        Str("user_id", userID).
        Log()

    if err := doWork(ctx, userID); err != nil {
        s.logger.ErrorCtx(ctx, "User processing failed").
            Str("user_id", userID).
            Err(err).
            Log()
        return err
    }

    s.logger.InfoCtx(ctx, "User processed successfully").
        Str("user_id", userID).
        Log()

    return nil
}

func doWork(ctx context.Context, userID string) error { return nil }
```

## License

This package is part of the [golog](https://github.com/domonda/golog) project and is licensed under the MIT License.
