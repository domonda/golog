# golog Comparative Benchmarks

Comparative benchmarks of golog against other Go structured logging libraries, run on the same scenarios and machine.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="charts/speed-dark.svg">
  <img src="charts/speed-light.svg" alt="Nanoseconds per log message for golog, zerolog, zap, slog and logrus in four scenarios; the numbers are listed under Benchmark Results.">
</picture>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="charts/allocs-dark.svg">
  <img src="charts/allocs-light.svg" alt="Heap allocations per log message for golog, zerolog, zap, slog and logrus in seven scenarios; the numbers are listed under Benchmark Results.">
</picture>

## Libraries Compared

- **golog** — This library
- **zerolog** — High-performance structured logging
- **zap** — Uber's fast, structured, leveled logger
- **slog** — Go standard library structured logging (Go 1.21+)
- **logrus** — Popular structured logger

## Running the Benchmarks

The benchmarks live in a separate Go module (`benchmarks/`) so zerolog, zap, and logrus never become dependencies of the core golog module. The module uses a `replace` directive pointing at the local root module.

From the repository root:

```bash
go test ./benchmarks -bench=. -benchmem -benchtime=2s
```

Or from `benchmarks/`:

```bash
cd benchmarks
go test -bench=. -benchmem -benchtime=2s
```

Run a single scenario:

```bash
go test ./benchmarks -bench=BenchmarkSimpleMessage -benchmem
```

## Redrawing the Charts

`results.txt` stores the raw benchmark output shown below. Regenerate the SVG charts in `charts/` using the median of 6 runs:

```bash
cd benchmarks
go test -run '^$' -bench=. -benchmem -benchtime=2s -count=6 > results.txt
go run ./cmd/benchcharts results.txt charts
```

## Benchmark Scenarios

| Scenario                          | What It Measures |
|-----------------------------------|------------------|
| `BenchmarkSimpleMessage`          | Baseline JSON log message with no fields. |
| `BenchmarkWithFields`             | JSON log message with 4 fields (`string`, `int`, `float64`, `bool`). |
| `BenchmarkWithManyFields`         | JSON log message with 10 fields (strings, ints, floats, bools). |
| `BenchmarkWithAccumulatedContext` | Sub-logger with 2 pre-attached fields plus 2 per-message fields (JSON). |
| `BenchmarkDisabled`               | Overhead of a `Debug` call with 2 fields when the active level is `Warn`. |
| `BenchmarkComplexFields`          | JSON error log with 4 fields (`string`, `int`, `error`, `time.Time`). |
| `BenchmarkTextOutput`             | Uncolored text/console output with 2 fields (`string`, `int`). |

## Benchmark Results

Results from an Apple M5 Pro with Go 1.27.4, median of 6 runs of `go test -bench=. -benchmem -benchtime=2s -count=6` (18 CPUs):

```text
goos: darwin
goarch: arm64
cpu: Apple M5 Pro

BenchmarkSimpleMessage/golog-18         	 15091907	       151 ns/op	       0 B/op	       0 allocs/op
BenchmarkSimpleMessage/zerolog-18       	 73926669	        32 ns/op	       0 B/op	       0 allocs/op
BenchmarkSimpleMessage/zap-18           	 11950158	       180 ns/op	       0 B/op	       0 allocs/op
BenchmarkSimpleMessage/slog-18          	  9700477	       228 ns/op	       0 B/op	       0 allocs/op
BenchmarkSimpleMessage/logrus-18        	  3728339	       632 ns/op	     778 B/op	      19 allocs/op

BenchmarkWithFields/golog-18            	 10245143	       216 ns/op	       0 B/op	       0 allocs/op
BenchmarkWithFields/zerolog-18          	 21385627	        95 ns/op	       0 B/op	       0 allocs/op
BenchmarkWithFields/zap-18              	  7280741	       315 ns/op	     256 B/op	       1 allocs/op
BenchmarkWithFields/slog-18             	  4601128	       507 ns/op	     104 B/op	       8 allocs/op
BenchmarkWithFields/logrus-18           	  1671499	      1428 ns/op	    1653 B/op	      34 allocs/op

BenchmarkWithManyFields/golog-18        	  7540453	       296 ns/op	       0 B/op	       0 allocs/op
BenchmarkWithManyFields/zerolog-18      	 12920101	       164 ns/op	       0 B/op	       0 allocs/op
BenchmarkWithManyFields/zap-18          	  4768491	       493 ns/op	     705 B/op	       1 allocs/op
BenchmarkWithManyFields/slog-18         	  2958619	       798 ns/op	     240 B/op	       5 allocs/op
BenchmarkWithManyFields/logrus-18       	   906701	      2634 ns/op	    3403 B/op	      54 allocs/op

BenchmarkWithAccumulatedContext/golog-18	  8872511	       255 ns/op	       0 B/op	       0 allocs/op
BenchmarkWithAccumulatedContext/zerolog-18	 43425163	        54 ns/op	       0 B/op	       0 allocs/op
BenchmarkWithAccumulatedContext/zap-18  	  9319576	       250 ns/op	     128 B/op	       1 allocs/op
BenchmarkWithAccumulatedContext/slog-18 	  6791569	       338 ns/op	      48 B/op	       3 allocs/op
BenchmarkWithAccumulatedContext/logrus-18	  1750000	      1362 ns/op	    1612 B/op	      32 allocs/op

BenchmarkDisabled/golog-18              	 79390591	        30 ns/op	       0 B/op	       0 allocs/op
BenchmarkDisabled/zerolog-18            	804224467	       2.9 ns/op	       0 B/op	       0 allocs/op
BenchmarkDisabled/zap-18                	 68885992	        35 ns/op	     128 B/op	       1 allocs/op
BenchmarkDisabled/slog-18               	 96233388	        25 ns/op	      48 B/op	       3 allocs/op
BenchmarkDisabled/logrus-18             	 13297892	       156 ns/op	     528 B/op	       6 allocs/op

BenchmarkComplexFields/golog-18         	  9862886	       224 ns/op	       0 B/op	       0 allocs/op
BenchmarkComplexFields/zerolog-18       	 26880876	        89 ns/op	       0 B/op	       0 allocs/op
BenchmarkComplexFields/zap-18           	  6901563	       325 ns/op	     256 B/op	       1 allocs/op
BenchmarkComplexFields/slog-18          	  5031416	       456 ns/op	     104 B/op	       6 allocs/op
BenchmarkComplexFields/logrus-18        	  1694711	      1398 ns/op	    1734 B/op	      36 allocs/op

BenchmarkTextOutput/golog-18            	  9273329	       237 ns/op	       0 B/op	       0 allocs/op
BenchmarkTextOutput/zerolog-18          	  1721596	      1390 ns/op	    1631 B/op	      42 allocs/op
BenchmarkTextOutput/zap-18              	  6966953	       323 ns/op	     192 B/op	       4 allocs/op
BenchmarkTextOutput/slog-18             	  6373942	       361 ns/op	      48 B/op	       3 allocs/op
BenchmarkTextOutput/logrus-18           	  3524602	       663 ns/op	    1169 B/op	      15 allocs/op
```

### golog Summary

| Scenario                     | ns/op  | B/op | allocs/op |
|------------------------------|--------|------|-----------|
| Simple Message               | 151    | 0    | 0         |
| With Fields (4 fields)       | 216    | 0    | 0         |
| Many Fields (10 fields)      | 296    | 0    | 0         |
| Accumulated Context          | 255    | 0    | 0         |
| Complex Fields (error, time) | 224    | 0    | 0         |
| Text Output                  | 237    | 0    | 0         |
| **Disabled Logging**         | **30** | **0** | **0**    |

### Allocation Comparison (Selected Scenarios)

| Library     | Simple Message      | With Fields          | Disabled           |
|-------------|---------------------|----------------------|--------------------|
| **golog**   | 0 B/op, 0 allocs    | 0 B/op, 0 allocs     | 0 B/op, 0 allocs   |
| **zerolog** | 0 B/op, 0 allocs    | 0 B/op, 0 allocs     | 0 B/op, 0 allocs   |
| **zap**     | 0 B/op, 0 allocs    | 256 B/op, 1 alloc    | 128 B/op, 1 alloc  |
| **slog**    | 0 B/op, 0 allocs    | 104 B/op, 8 allocs   | 48 B/op, 3 allocs  |
| **logrus**  | 778 B/op, 19 allocs | 1653 B/op, 34 allocs | 528 B/op, 6 allocs |

### What golog Does Beyond the Comparison

`BenchmarkGologFeatures` measures golog features not exercised in the single-writer comparison above, each with the same 4 fields as `BenchmarkWithFields`:

| Sub-benchmark                              | What It Adds                                                      | ns/op | allocs/op |
|--------------------------------------------|-------------------------------------------------------------------|-------|-----------|
| `one-writer`                               | Baseline: one JSON writer                                         | 209   | 0         |
| `json-and-text-writers`                    | Adds a text writer written in the same call                       | 430   | 0         |
| `context-attribs`                          | Adds 2 attributes from the message's `context.Context`            | 260   | 0         |
| `recorded-and-context-attribs-two-writers` | Adds a sub-logger attribute, 2 context attributes, and both writers | 631   | 0         |

## Performance Analysis

### Speed Rankings (Fastest to Slowest)

**JSON output:**

1. **zerolog** — Fastest for JSON across all scenarios (32–164 ns/op).
2. **golog** — Faster than zap in every JSON scenario except accumulated context (151–296 ns/op).
3. **zap** — Strong JSON performance (180–493 ns/op).
4. **slog** — Solid standard library performance (228–798 ns/op).
5. **logrus** — Slowest of the tested libraries (632–2634 ns/op).

**Text/console output:**

1. **golog** — Fastest for text output (237 ns/op, 0 allocs).
2. **zap** — 323 ns/op (4 allocs).
3. **slog** — 361 ns/op (3 allocs).
4. **logrus** — 663 ns/op (15 allocs).
5. **zerolog** — `ConsoleWriter` is much slower (1390 ns/op, 42 allocs).

**Memory allocations (lowest to highest):**

1. **golog** — 0 allocs/op across all 7 scenarios (JSON, text, complex fields, sub-loggers, disabled).
2. **zerolog** — 0 allocs/op in all JSON and disabled scenarios, 42 allocs/op for text output.
3. **zap** — 0–4 allocs/op (0–705 B/op).
4. **slog** — 0–8 allocs/op (0–240 B/op).
5. **logrus** — 6–54 allocs/op (528–3403 B/op).

### Key Takeaways

- **golog**: Zero allocations across all 7 scenarios — including text output, complex fields (`error`, `time.Time`), sub-loggers, context attributes, and multi-writer output. Faster than zap and slog in 6 of 7 scenarios, and fastest overall for uncolored text output (237 ns/op).
- **zerolog**: Fastest for pure JSON logging (32–164 ns/op, 0 allocs) and disabled levels (2.9 ns/op), but `ConsoleWriter` text output is ~6× slower than golog (1390 ns/op, 42 allocs).
- **zap**: Balanced speed and features across JSON (180–493 ns/op) and text (323 ns/op), edging out golog slightly on accumulated context (250 vs. 255 ns/op) with 1 allocation.
- **slog**: Built into Go's standard library (zero external dependencies), faster than golog when disabled (25 vs. 30 ns/op, though with 3 allocations), and solid text output (361 ns/op).
- **logrus**: Mature and widely adopted, but substantially slower and higher-allocating than modern alternatives.

## When to Choose Each Library

- **golog**: You want zero-allocation logging for both JSON and text, multiple simultaneous writers, `context.Context` attribute merging, protected inherited keys, or generic typed field methods.
- **zerolog**: Raw JSON throughput is the primary requirement and text/console speed is not a bottleneck.
- **zap**: You prefer variadic typed `zap.Field` arguments and zap's ecosystem.
- **slog**: You want zero third-party dependencies (you can also adopt golog later as a `slog` backend via `goslog`).
- **logrus**: You maintain an existing codebase already built around logrus and its hooks.

## References

- [Better Stack Go Logging Benchmarks](https://betterstack.com/community/guides/logging/best-golang-logging-libraries/)
- [Better Stack Go Logging Benchmarks Repository](https://github.com/betterstack-community/go-logging-benchmarks)
- [Zerolog Repository](https://github.com/rs/zerolog)
- [Zap Repository](https://github.com/uber-go/zap)
- [Slog Documentation](https://pkg.go.dev/log/slog)
- [Logrus Repository](https://github.com/sirupsen/logrus)
