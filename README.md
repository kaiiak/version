# version

A zero-dependency Go library with an explicit **Lexer + Parser** architecture for parsing version strings, comparing version precedence, and evaluating version constraint expressions.

## Features

- **Explicit Lexer & Token Stream**: `Lexer` scans version and constraint strings into position-tracked `Token`s (`Pos`, `End()`, `Literal`, `Type`), preserving whitespace losslessly for unambiguous grammar rules.
- **Loose & Strict SemVer Parsing**:
  - `Parse`: Loose SemVer supporting optional `v`/`V` prefix, arbitrary numeric core segments (`1`, `1.2`, `1.2.3.4`), prerelease identifiers, build metadata, and leading zeros (`2026.01.05`).
  - `ParseStrict`: Strict SemVer 2.0.0 (`MAJOR.MINOR.PATCH[-prerelease][+build]`).
  - `ParseWithOptions`: Fine-grained toggle of `AllowVPrefix`, `AllowArbitrarySegments`, and `AllowLeadingZeros`.
- **Precise Position Errors**: Returns `*ParseError` with exact 0-based byte offset (`Pos`), offending token length, and wrapped sentinel errors (`ErrEmptyInput`, `ErrLexical`, `ErrSyntax`, `ErrOverflow`).
- **Comparison & Sorting Interfaces**:
  - `Comparer` interface implemented by `*Version` (`0 allocs/op`): `Compare`, `Equal`, `LessThan`, `LessThanOrEqual`, `GreaterThan`, `GreaterThanOrEqual`.
  - `Compare(a, b)` (`0 allocs/op`), zero-allocation introsort `Sort` (`0 allocs/op`), plus `CompareStrings(a, b)` and `Collection` (`sort.Interface`).
  - Full SemVer 2.0.0 precedence semantics (numeric vs. ASCII prerelease ordering, arbitrary-precision numeric prerelease IDs, build metadata ignored).
- **Version Constraint Expressions** (`0 allocs/op` on `Constraints.Check`):
  - Comparison operators: `=`, `==`, `!=`, `<`, `<=`, `>`, `>=` (omitted operator implies `=`).
  - Range operators: pessimistic `~>`, tilde `~`, caret `^`.
  - Wildcards: `*`, `x`, `X`, `*.*.*`, `1.*`, `1.2.x`, `0.x.x`, `1.*.*` (with optional `=`/`==`/`!=`).
  - Hyphen ranges: `1.0.0 - 2.0.0` (inclusive `>= 1.0.0, <= 2.0.0`, unambiguously distinguished from prereleases like `1.0.0-alpha` via whitespace-preserving lexing).
  - Logical combinators: `,` (AND) and `||` (OR), with SemVer prerelease opt-in safety by default and `CheckOptions{IncludePrerelease: true}` when needed.
- **Encoding Support**: `encoding.TextMarshaler` / `encoding.TextUnmarshaler` on `*Version` and `*Constraints` (works directly with `encoding/json`).

## Usage

### Lexing

```go
tokens := version.Tokenize(">= v1.2.3-rc.1, < 2.0")
for _, tok := range tokens {
    fmt.Println(tok) // e.g. GTE(">=")@0, IDENT("v")@3, NUMBER("1")@4 ...
}
```

### Parsing & Comparing Versions

```go
v1, err := version.Parse("v1.2.0-beta.2")
v2, err := version.Parse("1.2.0-beta.11")
v3, err := version.Parse("1.2")

v1.LessThan(v2) // true (2 < 11 numerically)
v2.LessThan(v3) // true (prerelease < release)

// Sorting (in-place, 0 allocs/op)
versions := []*version.Version{v3, v2, v1}
version.Sort(versions)
```

### Evaluating Constraints

```go
c, err := version.ParseConstraints(">= 1.0, < 2.0, != 1.5.0")
c.Check(version.MustParse("1.2.3")) // true
c.Check(version.MustParse("1.5"))   // false

pessimistic := version.MustParseConstraints("~> 1.2")
pessimistic.Check(version.MustParse("1.9.5")) // true
pessimistic.Check(version.MustParse("2.0.0")) // false

orExpr := version.MustParseConstraints(">= 1.0, < 2.0 || ^3.1.0")
orExpr.Check(version.MustParse("3.4.0")) // true
```

## Running Tests, Stress Tests & Benchmarks

The root module stays **zero-dependency**. Third-party comparison benchmarks and cross-library stress tests live in the isolated [benchmarks](benchmarks/go.mod) sub-module.

```bash
# Unit tests + race detector + coverage (100.0% statements)
go test -race -cover ./...

# Standalone stress tests (concurrency, strict-weak-ordering proofs, fuzz/adversarial inputs, batch sort/filter)
go test -v -race -run TestStress ./...

# Native Go fuzzing (Go 1.18+)
go test -fuzz='^FuzzParse$' -fuzztime=10s -run='^$' .
go test -fuzz='^FuzzParseConstraints$' -fuzztime=10s -run='^$' .

# Standalone benchmarks (Lexer, Parser, Compare, Sort, Constraints, Parallel)
go test -bench=. -benchmem -run=^$ ./...

# Third-party library consistency, concurrent throughput stress tests, and head-to-head benchmarks
(cd benchmarks && go test -v ./... && go test -bench=. -benchmem -run=^$ ./...)
```

---

## Test, Benchmark & Stress Test Report

### Test Summary

| Item | Details |
| --- | --- |
| Statement Coverage | **100.0%** (`go test -race -cover ./...`, 0 uncovered statements) |
| Static Analysis | `go vet ./...` clean (root + `benchmarks` sub-module) |
| Libraries Compared | `github.com/kaiiak/version`, `github.com/hashicorp/go-version v1.7.0`, `github.com/Masterminds/semver/v3 v3.3.0`, `github.com/coreos/go-semver v0.3.1`, `golang.org/x/mod/semver v0.17.0` |

### 1. Standalone Stress & Edge-Case Suite (`edge_cases_test.go`, `stress_test.go`, `benchmarks/compare_stress_test.go`)

| Test Suite | Workload / Boundary Scope | Verification | Result |
| --- | --- | --- | --- |
| `TestEdgeCases*` ([edge_cases_test.go](edge_cases_test.go)) | Nil/zero receivers, `NewParser(nil)`, manual `Constraint{Version:nil}`, `MaxUint64`/`MaxUint64+1`, 25+ digit leading zeros, BOM/NUL/NBSP/invalid UTF-8, negative/malformed ops, `0.*`/`^0`/`~> 0`, `0.x.x`/`1.*.*`, hyphen ranges `1.0.0 - 2.0.0`, third-party corpus from all 4 libraries, all-equal/all-nil/mixed-nil/organ-pipe `Sort` | Zero panics, exact `*ParseError` offsets & sentinels, exact range/sort invariants | **PASS** |
| `Fuzz*` ([fuzz_test.go](fuzz_test.go)) | Coverage-guided Go native fuzzing (`FuzzLexer`, `FuzzParse`, `FuzzParseStrict`, `FuzzParseConstraints`, 786k+ execs) | Lossless lexing, canonical `String()` round-trip, zero panics | **PASS** |
| `TestStressConcurrentParseAndCompare` | `GOMAXPROCS × 4` goroutines × 5,000 ops/worker under `-race` | Concurrent `Tokenize`/`Parse`/round-trip/`Compare`/`Check`, antisymmetry, zero data races | **PASS** |
| `TestStressStrictWeakOrderingProperty` | 1,500 random versions, 20,000 triplet checks under `-race` | Reflexivity, antisymmetry, transitivity, build-metadata invariance | **PASS** |
| `TestStressAdversarialAndFuzzInputs` | 20,000 random/mutated/overlong (4 KB)/invalid UTF-8 inputs | 0 panics, 0 hangs, lossless lexer byte coverage (`End() == len(input)`) | **PASS** |
| `TestStressLargeScaleBatchFilterAndSort` | 30,000 versions sorted + 9 range-operator equivalence checks | Monotonic order + 100% equivalence of `~>`/`~`/`^`/`*` vs explicit `>=, <` bounds | **PASS** |
| `TestStressCrossLibraryConsistency` | 1,000 SemVer 2.0.0 versions × 50,000 random pairs + full sort | 100% identical ordering across all 5 Go libraries | **PASS** |
| `TestStressCrossLibraryConstraintConsistency` | 2,000 SemVer versions across shared constraint expressions | 100% agreement with `Masterminds/semver/v3` and `hashicorp/go-version` | **PASS** |

### 2. Concurrent Throughput Stress Comparison (`TestStressConcurrentThroughputComparison`)

`kaiiak/version` outperforms both `hashicorp/go-version` and `Masterminds/semver/v3` across **all 5 concurrent stress dimensions** (run with `GOMAXPROCS` concurrent workers):

| Stress Scenario | `kaiiak/version` | `hashicorp/go-version` | `Masterminds/semver/v3` | Speedup vs HashiCorp | Speedup vs Masterminds |
| --- | ---: | ---: | ---: | ---: | ---: |
| **Parse Full SemVer** (`50k` ops/worker) | **5.31M ops/s** (103.5 ms, 352 B/op) | 2.50M ops/s (220.3 ms, 562 B/op) | 2.32M ops/s (237.2 ms, 503 B/op) | **2.13×** | **2.29×** |
| **Compare Prerelease** (`500k` ops/worker) | **43.1M ops/s** (127.6 ms, **0 B/op**) | 2.66M ops/s (2064.5 ms, 513 B/op) | 22.3M ops/s (247.0 ms, 64 B/op) | **16.2×** | **1.94×** |
| **Constraint Check** (`300k` ops/worker) | **125.8M ops/s** (26.2 ms, **0 B/op**) | 1.59M ops/s (2075.2 ms, 1057 B/op) | 101.1M ops/s (32.6 ms, 0 B/op) | **79.1×** | **1.24×** |
| **Constraint Parse** (`25k` ops/worker) | **1.36M ops/s** (202.3 ms, 1184 B/op) | 0.13M ops/s (2047.1 ms, 3298 B/op) | 0.17M ops/s (1575.3 ms, 4396 B/op) | **10.1×** | **7.79×** |
| **Sort 500 Versions** (`200` ops/worker) | **111.2k ops/s** (19.8 ms, 21 B/op) | 0.73k ops/s (3024.3 ms, 1.70 MB/op) | 103.9k ops/s (21.2 ms, 1151 B/op) | **153.0×** | **1.07×** |

Additional baselines recorded in the same concurrent run:
- `coreos/go-semver`: Parse Full `1.88M ops/s` (176 B/op; `kaiiak/version` is **2.83×** faster), Compare Prerelease `8.24M ops/s` (168 B/op; `kaiiak/version` is **5.23×** faster).
- `golang.org/x/mod/semver`: `IsValid` `3.73M ops/s` (string validation only, no AST/constraints), Compare Prerelease `21.50M ops/s` (`kaiiak/version` is **2.01×** faster).

### 3. Head-to-Head Microbenchmark Comparison (`benchmarks/compare_bench_test.go`)

| Benchmark | `kaiiak/version` | `hashicorp/go-version` | `Masterminds/semver/v3` | `coreos/go-semver` | `x/mod/semver` |
| --- | ---: | ---: | ---: | ---: | ---: |
| Parse Simple (`1.2.3`) | **98.1 ns** (160 B, 1 alloc) | 603.2 ns (538 B, 5 allocs) | 350.7 ns (401 B, 3 allocs) | 126.9 ns (176 B, 4 allocs) | 8.3 ns* (0 allocs) |
| Parse Strict (`1.2.3`) | **92.6 ns** (160 B, 1 alloc) | — | — | — | — |
| Parse Full (`1.2.3-alpha.1+exp.sha.5114f85`) | **305.4 ns** (352 B, 3 allocs) | 1082 ns (538 B, 5 allocs) | 1122 ns (482 B, 5 allocs) | 589.9 ns (176 B, 4 allocs) | 38.8 ns* (0 allocs) |
| Parse Loose (`v1.2`) | **85.7 ns** (160 B, 1 alloc) | 525.3 ns (547 B, 6 allocs) | 372.6 ns (402 B, 3 allocs) | N/A | N/A |
| Compare Simple (`1.2.3` vs `1.2.4`) | **4.04 ns** (0 allocs) | 266.8 ns (352 B, 10 allocs) | 3.05 ns (0 allocs) | 10.28 ns (0 allocs) | 28.38 ns (0 allocs) |
| Compare Prerelease (`beta.2` vs `beta.11`) | **25.73 ns** (0 allocs) | 693.0 ns (512 B, 16 allocs) | 216.2 ns (64 B, 2 allocs) | 151.1 ns (168 B, 6 allocs) | 89.09 ns (0 allocs) |
| Sort 1,000 Versions | **80.1 µs** (**0 B, 0 allocs**) | 4497 µs (3.73 MB, 108k allocs) | 64.3 µs (24 B, 1 alloc) | 160.7 µs (536 B, 17 allocs) | 516.4 µs (24 B, 1 alloc) |
| Constraint Parse (`>= 1.0.0, < 2.0.0, != 1.5.0`) | **648.7 ns** (1184 B, 7 allocs) | 4800 ns (3182 B, 26 allocs) | 9912 ns (4175 B, 38 allocs) | N/A | N/A |
| Constraint Check (`>= 1.0.0, < 2.0.0, != 1.5.0`) | **17.29 ns** (**0 B, 0 allocs**) | 933.1 ns (1056 B, 30 allocs) | 75.38 ns (0 allocs) | N/A | N/A |
| Constraint Check OR (`... \|\| ^3.2.0`) | **31.76 ns** (**0 B, 0 allocs**) | N/A | 434.8 ns (197 B, 6 allocs) | N/A | N/A |

\* `golang.org/x/mod/semver.IsValid` only validates string format without constructing a structured version object or supporting constraint expressions.

### 4. Standalone Core Package Benchmarks (`benchmark_test.go`)

| Category | Benchmark | Latency | Throughput / Memory |
| --- | --- | ---: | ---: |
| Lexer | `BenchmarkLexer/StreamNextToken` | 82.27 ns/op | 364.65 MB/s, 0 B/op, 0 allocs/op |
| Lexer | `BenchmarkLexer/FullSemVer` | 228.0 ns/op | 131.56 MB/s, 768 B/op, 1 alloc/op |
| Parser | `BenchmarkParse/Simple` | 98.48 ns/op | 50.77 MB/s, 160 B/op, 1 alloc/op |
| Parser | `BenchmarkParse/FullSemVer` | 323.0 ns/op | 92.88 MB/s, 352 B/op, 3 allocs/op |
| Compare | `BenchmarkCompare/CoreDiff` | 4.12 ns/op | 0 B/op, 0 allocs/op |
| Compare | `BenchmarkCompare/PrereleaseNumeric` | 24.78 ns/op | 0 B/op, 0 allocs/op |
| Compare | `BenchmarkCompare/HugePrerelease` | 19.46 ns/op | 0 B/op, 0 allocs/op |
| Sort | `BenchmarkSort/N=100` / `N=1000` / `N=10000` | 3.94 µs / 59.2 µs / 1.40 ms | 0 B/op, 0 allocs/op |
| Constraints | `BenchmarkConstraintsCheck/Pessimistic` | 7.96 ns/op | 0 B/op, 0 allocs/op |
| Constraints | `BenchmarkConstraintsCheck/Tilde` | 8.20 ns/op | 0 B/op, 0 allocs/op |
| Parallel | `BenchmarkParallel/Compare` | 5.81 ns/op | 0 B/op, 0 allocs/op |
| Parallel | `BenchmarkParallel/ConstraintsCheck` | 3.26 ns/op | 0 B/op, 0 allocs/op |

### Key Performance Optimizations

1. **Zero-Regex Lexer + Stack-Local Parser**: Eliminates `regexp` overhead entirely; `ParseWithOptions` and `ParseConstraintsWithOptions` embed `Lexer` by value inside a stack-allocated `Parser` (0 heap allocations for lexer/parser state), paired with a zero-allocation 1–20 digit `parseUintFast` scanner.
2. **Cache-Line Aligned Inline Core Buffer**: `Version` places `segBuf [4]uint64` first with unused slots guaranteed `0`, allowing 1–4 segment versions to parse in **1 heap allocation** and compare in ~3 ns with zero loop/bounds-check overhead while seamlessly falling back to arbitrary-length segments for 5+ segments.
3. **Zero-Allocation Constraint Evaluation**: Precomputes range upper bounds (`upperBuf [4]uint64`) and per-group prerelease flags at parse time, and iterates constraints by pointer to eliminate struct value copies on the hot path.
4. **Zero-Allocation Introsort (`Sort`)**: Uses Hoare two-pointer partitioning around a median-of-three pivot + insertion sort (`n ≤ 16`) + heapsort fallback directly on `[]*Version`, avoiding `sort.Interface` boxing and staying balanced even on all-equal or heavy-duplicate slices.
