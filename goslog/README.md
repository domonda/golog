# goslog

A `log/slog.Handler` adapter that routes Go's standard `log/slog` records into [golog](https://github.com/domonda/golog).

Keep the standard `slog` API in your application or libraries while gaining golog's zero-allocation writers, colored terminal output, rotating log files, Sentry integration, and context attributes. The handler passes Go's official `testing/slogtest.TestHandler` compliance suite.

## Contents

- [Install](#install)
- [Quick Start](#quick-start)
- [Features](#features)
- [Advanced Usage](#advanced-usage)
- [Migrating from Pure `slog`](#migrating-from-pure-slog)
- [Safety and Performance](#safety-and-performance)
- [Testing](#testing)

## Install

```bash
go get github.com/domonda/golog/goslog
```

Requires **Go 1.27 or later** (for Go 1.26 compatibility, use `go get github.com/domonda/golog/goslog@v1.4`).

## Quick Start

### Basic Usage

```go
package main

import (
    "log/slog"
    "os"

    "github.com/domonda/golog"
    "github.com/domonda/golog/goslog"
)

func main() {
    gologLogger := golog.NewLogger(
        golog.NewConfig(
            &golog.DefaultLevels,
            golog.AllLevelsActive,
            golog.NewJSONWriterConfig(os.Stdout, nil),
        ),
    )

    handler := goslog.Handler(gologLogger, goslog.ConvertDefaultLevels)
    logger := slog.New(handler)

    logger.Info("Application started", "version", "1.0.0")
    logger.Error("Failed to connect", "host", "localhost", "port", 5432)
}
```

### Multiple Output Formats (Console + Rotating File)

```go
import (
    "log/slog"
    "os"

    "github.com/domonda/golog"
    "github.com/domonda/golog/goslog"
    "github.com/domonda/golog/log"
    "github.com/domonda/golog/logfile"
)

fileWriter, err := logfile.NewRotatingWriter("/var/log/app.log", "", 0644, 10*1024*1024)
if err != nil {
    panic(err)
}
defer fileWriter.Close()

gologLogger := golog.NewLogger(
    golog.NewConfig(
        &golog.DefaultLevels,
        golog.AllLevelsActive,
        golog.NewTextWriterConfig(os.Stdout, nil, log.NewStyledColorizer()),
        golog.NewJSONWriterConfig(fileWriter, nil),
    ),
)

logger := slog.New(goslog.Handler(gologLogger, goslog.ConvertDefaultLevels))
logger.Info("Logs to both console and rotating file")
```

### Set as Default `slog` Logger

```go
handler := goslog.Handler(gologLogger, goslog.ConvertDefaultLevels)
slog.SetDefault(slog.New(handler))

// All package-level slog calls now route through golog
slog.Info("Using default logger")
```

## Features

### Level Conversion

`ConvertDefaultLevels` maps `slog.Level` values to `golog.Level` values while preserving relative offsets for custom levels:

| `slog` Level           | `golog` Level                        |
|------------------------|--------------------------------------|
| `LevelDebug` and below | `DefaultLevels.Debug` (-10) and below |
| `LevelInfo`            | `DefaultLevels.Info` (0)             |
| `LevelWarn`            | `DefaultLevels.Warn` (10)            |
| `LevelError` and above | `DefaultLevels.Error` (20) and above |

Levels outside golog's valid range (`golog.LevelMin` `-32` .. `golog.LevelMax` `31`) return `golog.LevelInvalid`.

For custom mappings, pass your own `goslog.ConvertLevelFunc`:

```go
customConverter := func(level slog.Level) golog.Level {
    return golog.DefaultLevels.Info
}

handler := goslog.Handler(gologLogger, customConverter)
```

### Structured Attributes

All `slog` attribute kinds are supported (`String`, `Int64`, `Uint64`, `Float64`, `Bool`, `Time`, `Duration`, `Group`, `LogValuer`, and `Any`):

```go
logger.Info("User action",
    slog.String("username", "john"),
    slog.Int("user_id", 42),
    slog.Bool("authenticated", true),
    slog.Float64("response_time", 0.123),
    slog.Time("timestamp", time.Now()),
    slog.Duration("elapsed", 150*time.Millisecond),
)
```

### Attribute Groups

Groups prefix attribute keys with dot notation (`group.key`):

```go
logger.Info("HTTP request",
    slog.Group("request",
        slog.String("method", "GET"),
        slog.String("path", "/api/users"),
        slog.Int("status", 200),
    ),
    slog.Group("client",
        slog.String("ip", "192.168.1.1"),
        slog.String("user_agent", "Mozilla/5.0"),
    ),
)
```

JSON output:

```json
{"time":"2026-10-31 14:00:59.120","level":"INFO","message":"HTTP request","request.method":"GET","request.path":"/api/users","request.status":200,"client.ip":"192.168.1.1","client.user_agent":"Mozilla/5.0"}
```

### Child Loggers (`With` and `WithGroup`)

Use `slog.Logger.With` (backed by `Handler.WithAttrs`) for shared attributes, and `WithGroup` to prefix all subsequent keys:

```go
baseLogger := slog.New(handler)

// Shared attributes on every message
requestLogger := baseLogger.With(
    slog.String("request_id", "abc-123"),
    slog.String("user_id", "user-456"),
)
requestLogger.Info("Processing request")

// Group prefix on every message
serviceLogger := baseLogger.WithGroup("service")
serviceLogger.Info("Starting", "name", "api", "version", "2.0")
// {"time":"...","level":"INFO","message":"Starting","service.name":"api","service.version":"2.0"}
```

### Lazy Evaluation with `slog.LogValuer`

Types implementing `slog.LogValuer` are resolved only when the log level is active:

```go
type User struct {
    ID   int
    Name string
}

func (u User) LogValue() slog.Value {
    return slog.GroupValue(
        slog.Int("id", u.ID),
        slog.String("name", u.Name),
    )
}

logger.Info("User logged in", "user", User{ID: 42, Name: "John"})
```

## Advanced Usage

### Per-Writer Level Filtering

```go
gologLogger := golog.NewLogger(
    golog.NewConfig(
        &golog.DefaultLevels,
        golog.AllLevelsActive,
        golog.NewTextWriterConfig(os.Stdout, nil, nil),
        golog.NewJSONWriterConfig(fileWriter, nil, golog.DefaultLevels.Warn.FilterOutBelow()),
    ),
)

logger := slog.New(goslog.Handler(gologLogger, goslog.ConvertDefaultLevels))
logger.Info("Console only")
logger.Warn("Both console and file")
```

### Context Integration

`goslog` passes the `context.Context` from `slog`'s `*Context` methods straight through to golog, so golog context attributes (`golog.ContextWithAttribs`), context level deciders (`golog.ContextWithLevelDecider`), and `logsentry.WithContextHub()` work seamlessly:

```go
ctx := golog.ContextWithOwnedAttribs(context.Background(),
    golog.NewString("request_id", "req-123"),
)

logger.InfoContext(ctx, "Operation started", "operation", "backup")
logger.ErrorContext(ctx, "Operation failed", "error", err)
```

## Migrating from Pure `slog`

Before:

```go
logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
logger.Info("Hello, World!")
```

After:

```go
gologLogger := golog.NewLogger(
    golog.NewConfig(
        &golog.DefaultLevels,
        golog.AllLevelsActive,
        golog.NewJSONWriterConfig(os.Stdout, nil),
    ),
)
logger := slog.New(goslog.Handler(gologLogger, goslog.ConvertDefaultLevels))
logger.Info("Hello, World!")
```

All existing `slog` call sites keep working without changes.

## Safety and Performance

- **Panic- and cycle-safe `LogValuer`**: `slog.LogValuer` values are resolved with `slog.Value.Resolve`, which recovers panics in `LogValue`. Nested groups are capped at 64 levels deep and records at 10,000 attributes (excess nesting or attributes are logged as errors instead of overflowing the stack or hanging).
- **Safe concurrent derivation**: sibling handlers created with `WithAttrs` do not share slice backing arrays and are safe for concurrent use. Per the standard `slog.Handler` contract, `WithAttrs` takes ownership of the caller-supplied `attrs` slice (and may prefix keys in place when a group is active), so callers must not reuse or mutate a slice after passing it to `WithAttrs`.
- **Minimal adapter overhead**: level conversion is simple arithmetic and attribute writes delegate directly to golog's `Message` API. For maximum throughput on hot paths, call golog directly instead of going through `slog`.

Run the `goslog` benchmarks from the repository root:

```bash
go test ./goslog -bench=. -benchmem
```

## Testing

The handler is verified against Go's official `testing/slogtest.TestHandler` suite in `handler_test.go` (using the internal `recorder` writer in `recorder.go`):

```go
func TestHandler(t *testing.T) {
    var rec recorder
    config := golog.NewConfig(&golog.DefaultLevels, golog.AllLevelsActive, &rec)

    handler := Handler(golog.NewLogger(config), ConvertDefaultLevels)

    err := slogtest.TestHandler(handler, func() []map[string]any {
        return rec.Result
    })
    if err != nil {
        t.Fatal(err)
    }
}
```

## See Also

- [golog pkg.go.dev documentation](https://pkg.go.dev/github.com/domonda/golog)
- [Main golog README](../README.md)
- [Go `log/slog` documentation](https://pkg.go.dev/log/slog)
- [`logfile` subpackage](../logfile/README.md) — Rotating log files
- [`logsentry` module](../logsentry/README.md) — Sentry integration

## License

This package is part of the [golog](https://github.com/domonda/golog) project and is licensed under the MIT License.
