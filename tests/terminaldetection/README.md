# Terminal Detection Integration Test

Docker-based integration test verifying that `golog.DecideWriterConfigForTerminal` switches between text and JSON output depending on whether stdout is connected to a terminal (TTY).

- **With a terminal (TTY)**: outputs human-readable text format.
- **Without a terminal**: outputs machine-readable JSON format.

## Components

1. **Test program ([`main.go`](main.go))**: Configures a logger with `golog.DecideWriterConfigForTerminal`, logs messages at `INFO`, `WARN`, `ERROR`, and `DEBUG`, and exits.
2. **Container definition ([`Dockerfile`](Dockerfile))**: Builds the test binary on `golang:1.27-alpine`.
3. **Go integration test (`TestTerminalDetection` in [`../../writerconfig_test.go`](../../writerconfig_test.go))**: Builds the image, runs the container with (`docker run --rm -t`) and without (`docker run --rm`) a pseudo-TTY, and asserts the output format. Skipped automatically if Docker is unavailable.

## Running the Test

### Prerequisites

- Docker installed and running
- Go 1.27 or later

### Via `go test`

From the repository root:

```bash
go test -v -run TestTerminalDetection
```

### Expected Output

With a terminal (text format):

```text
2026-01-28 12:34:56.789 |INFO | This is an info message
2026-01-28 12:34:56.790 |WARN | This is a warning message
2026-01-28 12:34:56.791 |ERROR| This is an error message
2026-01-28 12:34:56.792 |DEBUG| This is a debug message
```

Without a terminal (JSON format):

```json
{"time":"2026-01-28 12:34:56.789","level":"INFO","message":"This is an info message"}
{"time":"2026-01-28 12:34:56.790","level":"WARN","message":"This is a warning message"}
{"time":"2026-01-28 12:34:56.791","level":"ERROR","message":"This is an error message"}
{"time":"2026-01-28 12:34:56.792","level":"DEBUG","message":"This is a debug message"}
```

## Manual Testing

From the repository root:

```bash
# Build the image
docker build -t golog-terminaldetection-test -f tests/terminaldetection/Dockerfile .

# Run with a terminal (text output)
docker run --rm -t golog-terminaldetection-test

# Run without a terminal (JSON output)
docker run --rm golog-terminaldetection-test
```

## How It Works

`golog.IsTerminal()` calls `golang.org/x/term.IsTerminal(int(os.Stdout.Fd()))` to check whether stdout is attached to a TTY. `golog.DecideWriterConfigForTerminal` in [`writerconfig.go`](../../writerconfig.go) selects the writer configuration based on that check:

```go
func DecideWriterConfigForTerminal(terminalWriter WriterConfig, nonTerminalWriter WriterConfig) WriterConfig {
	if IsTerminal() {
		return terminalWriter
	}
	return nonTerminalWriter
}
```
