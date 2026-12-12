# logfile

Size-based rotating log file writer (`io.WriteCloser`) and free disk space helper for [golog](https://github.com/domonda/golog).

`logfile` is a subpackage of the root `github.com/domonda/golog` module (no extra `go.mod` or external dependencies).

## Contents

- [Features](#features)
- [Install](#install)
- [Quick Start](#quick-start)
- [How Rotation Works](#how-rotation-works)
- [Configuration Options](#configuration-options)
- [Write Callback](#write-callback)
- [Low Disk Space Warning](#low-disk-space-warning)
- [Thread Safety](#thread-safety)
- [Methods](#methods)
- [Standard Library Integration](#standard-library-integration)

## Features

- **Size-based rotation** — rotates log files automatically before they reach or exceed a configured byte threshold.
- **Timestamped archive names** — rotated files get timestamp suffixes (plus numeric suffixes on same-second collisions).
- **Resilient error handling** — failed rotations don't drop log data, and transient open errors recover automatically on the next write.
- **Thread-safe** — `Write`, `Sync`, `Close`, and `SetWriteCallback` are safe for concurrent use.
- **Write callbacks** — get notified after every write with `(filePath, data, n, err)` to alert on errors, redirect unwritten bytes, or check free disk space.
- **Cross-platform free disk space** — `FreeDiskSpace` reports writable free space on Windows and Unix systems.
- **Standard `io.WriteCloser`** — works with golog or any library accepting an `io.Writer`.

## Install

```bash
go get github.com/domonda/golog
```

Import `"github.com/domonda/golog/logfile"`.

## Quick Start

### Basic Usage

```go
package main

import (
    "github.com/domonda/golog"
    "github.com/domonda/golog/logfile"
)

func main() {
    writer, err := logfile.NewRotatingWriter(
        "/var/log/myapp.log",                    // File path
        logfile.RotatingWriterDefaultTimeFormat, // Rotated filename timestamp layout
        0644,         // File permissions
        10*1024*1024, // Rotate at 10 MiB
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
}
```

### Multiple Writers (Console + Rotating File)

```go
package main

import (
    "os"

    "github.com/domonda/golog"
    "github.com/domonda/golog/log"
    "github.com/domonda/golog/logfile"
)

func main() {
    fileWriter, err := logfile.NewRotatingWriter(
        "/var/log/myapp.log",
        "",          // Empty uses RotatingWriterDefaultTimeFormat
        0644,
        5*1024*1024, // Rotate at 5 MiB
    )
    if err != nil {
        panic(err)
    }
    defer fileWriter.Close()

    config := golog.NewConfig(
        &golog.DefaultLevels,
        golog.AllLevelsActive,
        golog.NewTextWriterConfig(os.Stdout, nil, log.NewStyledColorizer()),
        golog.NewJSONWriterConfig(fileWriter, nil),
    )

    logger := golog.NewLogger(config)
    logger.Info("Server starting").Str("host", "localhost").Int("port", 8080).Log()
}
```

### Splitting Levels Across Files

```go
allLogsWriter, err := logfile.NewRotatingWriter("/var/log/myapp.log", "", 0644, 10*1024*1024)
if err != nil {
    panic(err)
}
defer allLogsWriter.Close()

errorLogsWriter, err := logfile.NewRotatingWriter("/var/log/myapp-errors.log", "", 0644, 5*1024*1024)
if err != nil {
    panic(err)
}
defer errorLogsWriter.Close()

config := golog.NewConfig(
    &golog.DefaultLevels,
    golog.AllLevelsActive,
    golog.NewJSONWriterConfig(allLogsWriter, nil),
    golog.NewJSONWriterConfig(errorLogsWriter, nil, golog.DefaultLevels.Error.FilterOutBelow()),
)

logger := golog.NewLogger(config)
logger.Info("Written to myapp.log only").Log()
logger.Error("Written to both myapp.log and myapp-errors.log").Log()
```

## How Rotation Works

Before any write that would cause the file to reach or exceed `rotateSize`:

1. The current file is closed.
2. It is renamed with a timestamp suffix (e.g. `myapp.log.2024-01-15_10:30:45`).
3. If that name already exists, a numeric suffix is appended (e.g. `myapp.log.2024-01-15_10:30:45.1`).
4. A new file is created at the original path.
5. The triggering write goes into the new file.

Rotated files therefore stay just under `rotateSize`:

```text
# Before rotation
myapp.log                        (just under 10 MiB)

# After first rotation
myapp.log                        (the triggering message)
myapp.log.2024-01-15_10:30:45    (just under 10 MiB)

# After second rotation within the same second
myapp.log                        (the triggering message)
myapp.log.2024-01-15_10:30:45    (just under 10 MiB)
myapp.log.2024-01-15_10:30:45.1  (just under 10 MiB)
```

### Failed Rotations

If rotation fails (for example, because the log directory is not writable), no log data is lost:

- The triggering write still goes to the current log file, which continues growing past `rotateSize` until rotation succeeds.
- `Write` returns a `*logfile.RotateError` wrapping the close or rename error (joined with `errors.Join` if writing the data also failed).
- Rotation is retried on the first write at least **one minute** after the failure, avoiding repeated failed syscalls on every write.
- If reopening the log file after a rotation fails, subsequent writes keep attempting to reopen it so the writer recovers once the underlying issue is fixed.

## Configuration Options

### Constructors

```go
func NewRotatingWriter(
    filePath string,      // Path to log file (created if missing, appended if existing)
    timeFormat string,    // Go time layout for rotated files ("" = RotatingWriterDefaultTimeFormat)
    filePerm os.FileMode, // File permissions (e.g. 0644)
    rotateSize int64,     // Rotation threshold in bytes (<= 0 disables rotation)
) (*RotatingWriter, error)

func NewRotatingWriterWithCallback(
    filePath string,
    timeFormat string,
    filePerm os.FileMode,
    rotateSize int64,
    writeCallback WriteCallback, // Set before the first write (nil = no callback)
) (*RotatingWriter, error)
```

### Time Format Examples

`timeFormat` uses Go's reference time layout:

```go
logfile.RotatingWriterDefaultTimeFormat // "2006-01-02_15:04:05" → myapp.log.2024-01-15_10:30:45
"2006-01-02"                            // Date only           → myapp.log.2024-01-15
"2006-01-02_15"                         // Date and hour       → myapp.log.2024-01-15_10
"2006-01-02_15-04-05"                   // Windows-safe        → myapp.log.2024-01-15_10-30-45
```

> On Windows, avoid colons (`:`) in `timeFormat` since colons are not allowed in filenames.

### Common Rotation Sizes

```go
0                   // Rotation disabled (file grows indefinitely)
1024 * 1024         // 1 MiB
5 * 1024 * 1024     // 5 MiB
10 * 1024 * 1024    // 10 MiB
100 * 1024 * 1024   // 100 MiB
1024 * 1024 * 1024  // 1 GiB
```

## Write Callback

Register a `WriteCallback` with `NewRotatingWriterWithCallback` or `SetWriteCallback` (pass `nil` to remove it). It is invoked after every `Write`, including writes that triggered a rotation:

```go
type WriteCallback func(filePath string, data []byte, n int, err error)
```

- **`filePath`**: path of the log file.
- **`data`**: slice passed to `Write`.
- **`n`**: number of bytes written to the file (`len(data)` on success).
- **`err`**: error returned by `Write`, or `nil` on success.
  - On rotation failure, `err` is (or wraps) `*logfile.RotateError`, and `n` is still `len(data)` unless the write also failed.
  - On open/write failure, `data[:n]` reached the file and `data[n:]` did not (`n < len(data)`).

```go
writer.SetWriteCallback(func(filePath string, data []byte, n int, err error) {
    if rotateErr, ok := errors.AsType[*logfile.RotateError](err); ok {
        // Data was written, but the log file is growing past rotateSize
        fmt.Fprintf(os.Stderr, "can't rotate log file: %s\n", rotateErr)
    }
    if n < len(data) {
        // Report only the unwritten tail so written bytes aren't duplicated
        fmt.Fprintf(os.Stderr, "error writing log file %s: %s\n%s", filePath, err, data[n:])
        return
    }
    warnIfLowDiskSpace(filePath)
})
```

### Callback Rules

- **Runs unlocked and concurrently**: invoked after the writer's mutex is released, so it may call methods like `Sync`, and runs concurrently when `Write` is called concurrently.
- **Panic recovery**: panics inside the callback are recovered and passed to `golog.ErrorHandler()` (stderr by default) without changing the return value of `Write`.
- **No recursive writes**: never write back to the same `RotatingWriter` (e.g. through a logger backed by it) — that causes infinite recursion.
- **Runs synchronously**: `Write` does not return until the callback finishes. Offload slow work (like network alerts) to a worker goroutine.
- **Do not retain `data`**: the caller of `Write` may reuse the buffer once `Write` returns. Copy with `bytes.Clone` before sending to another goroutine or storing it.

### Offloading Slow Work to a Worker Goroutine

Do not spawn a new goroutine per failed write — when a disk fills up, every log line fails and would spawn unbounded goroutines. Instead, feed a single worker goroutine via a bounded buffered channel:

```go
type failedWrite struct {
    filePath string
    data     []byte
    err      error
}

var (
    failedWrites = make(chan failedWrite, 100) // Buffer for bursts
    dropped      atomic.Int64                  // Failed writes dropped when buffer is full
    stopWorker   = make(chan struct{})
    workerDone   = make(chan struct{})
)

handleFailedWrite := func(w failedWrite) {
    defer func() {
        if r := recover(); r != nil {
            fmt.Fprintln(os.Stderr, "panic while handling failed log write:", r)
        }
    }()
    sendAlarm(w.filePath, w.data, w.err) // Slow work, e.g. HTTP alert
}

go func() {
    defer close(workerDone)
    for {
        select {
        case w := <-failedWrites:
            handleFailedWrite(w)
        case <-stopWorker:
            for {
                select {
                case w := <-failedWrites:
                    handleFailedWrite(w)
                default:
                    return
                }
            }
        }
    }
}()

writer.SetWriteCallback(func(filePath string, data []byte, n int, err error) {
    if err == nil {
        return
    }
    select {
    case failedWrites <- failedWrite{filePath: filePath, data: bytes.Clone(data[n:]), err: err}:
    default:
        dropped.Add(1) // Never block logging callers
    }
})

// Shutdown: remove callback, then stop and drain the worker
writer.SetWriteCallback(nil)
close(stopWorker)
<-workerDone
```

Key design points:

- **Single worker goroutine** bounds memory and goroutines when every write fails, processing callbacks in arrival order (note that under concurrent writes, callback order can differ from write order because the mutex is released before invoking the callback).
- **`bytes.Clone(data[n:])`** copies only the unwritten tail and only on failure, avoiding allocations on the happy path.
- **Non-blocking send** drops excess alerts instead of stalling application goroutines.
- **Worker-side `recover`** catches panics in the background goroutine (`RotatingWriter` only recovers panics in the callback itself).
- **Never close `failedWrites`**: an in-flight `Write` can still invoke the callback after `SetWriteCallback(nil)` returns, and sending on a closed channel panics. Use `stopWorker` instead.

See the runnable version `ExampleRotatingWriter_SetWriteCallback` in [example_test.go](example_test.go).

## Low Disk Space Warning

`FreeDiskSpace(path)` returns the bytes writable by the current process on the volume containing `path` (a file or directory), excluding space reserved for the superuser. Supported on Windows and Unix (Linux, macOS, BSDs, Solaris, illumos, AIX); returns an error wrapping `errors.ErrUnsupported` on unsupported platforms.

Use it in a write callback to alert before the volume fills up completely:

```go
const (
    rotateSize   = 10 * 1024 * 1024   // Rotate at 10 MiB
    minFreeSpace = 1024 * 1024 * 1024 // Warn below 1 GiB free (room for ~100 rotated files)
)

var reported atomic.Bool

writer, err := logfile.NewRotatingWriterWithCallback(
    "/var/log/app.log", "", 0644, rotateSize,
    func(filePath string, data []byte, n int, err error) {
        if reported.Load() {
            return
        }
        free, checkErr := logfile.FreeDiskSpace(filePath)
        if checkErr == nil && free >= minFreeSpace {
            return
        }
        if reported.Swap(true) {
            return // Another goroutine already reported it
        }
        if checkErr != nil {
            fmt.Fprintln(os.Stderr, "can't check free disk space for the log file:", checkErr)
            return
        }
        fmt.Fprintf(os.Stderr, "the volume of %s has only %d MiB free\n", filePath, free/(1024*1024))
    },
)
```

- Uses `atomic.Bool.Swap(true)` so the warning fires only once, even under concurrent writes.
- Costs one or two syscalls per write until the threshold is crossed.
- Writes the warning to stderr (or a worker goroutine) rather than back to `RotatingWriter`.

See runnable examples `ExampleFreeDiskSpace` and `ExampleFreeDiskSpace_opsHubWarning` in [example_test.go](example_test.go).

## Thread Safety

`RotatingWriter` is safe for concurrent use across goroutines. `Write`, `Sync`, `Close`, and `SetWriteCallback` synchronize file access with an internal mutex (and `Write` releases the mutex before invoking the write callback).

## Methods

| Method                                     | Description |
|--------------------------------------------|-------------|
| `Write(msg []byte) (int, error)`           | Writes `msg`, rotating first if the file would reach or exceed `rotateSize`. |
| `SetWriteCallback(callback WriteCallback)` | Registers or clears (`nil`) the post-write callback. |
| `Sync() error`                             | Calls `os.File.Sync` to flush OS buffers to storage (no-op if no file is currently open). |
| `Close() error`                            | Closes the underlying file and prevents subsequent writes from reopening it. Does **not** call `Sync`; call `Sync()` first if you need durability guarantees before closing. |
| `FilePath() string`                        | Returns the cleaned log file path. |
| `TimeFormat() string`                      | Returns the timestamp layout used for rotated filenames. |
| `RotateSize() int64`                       | Returns the rotation threshold in bytes (`<= 0` means rotation is disabled). |

```go
defer func() {
    _ = writer.Sync()  // Flush buffered data to storage
    _ = writer.Close() // Close the file descriptor
}()
```

## Standard Library Integration

Because `RotatingWriter` implements `io.Writer`, it works with the standard `log` package as well:

```go
import "log"

writer, err := logfile.NewRotatingWriter("/var/log/app.log", "", 0644, 10*1024*1024)
if err != nil {
    panic(err)
}
defer writer.Close()

log.SetOutput(writer)
log.Println("Written to a rotating log file")
```

## See Also

- [golog pkg.go.dev documentation](https://pkg.go.dev/github.com/domonda/golog)
- [Main golog README](../README.md)
- [`logsentry` module](../logsentry/README.md) — `NewLogfileWriteCallback` for reporting log file errors to Sentry

## License

This package is part of the [golog](https://github.com/domonda/golog) project and is licensed under the MIT License.
