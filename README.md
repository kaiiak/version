# version

A zero-dependency Go library with an explicit **Lexer + Parser** architecture for parsing version strings, comparing version precedence, and evaluating version constraint expressions.

## Features

- **Explicit Lexer & Token Stream**: `Lexer` scans version and constraint strings into position-tracked `Token`s (`Pos`, `End()`, `Literal`, `Type`), preserving whitespace losslessly for unambiguous grammar rules.
- **Loose & Strict SemVer Parsing**:
  - `Parse`: Loose SemVer supporting optional `v`/`V` prefix, arbitrary numeric core segments (`1`, `1.2`, `1.2.3.4`), prerelease identifiers, build metadata, and leading zeros (`2026.01.05`).
  - `ParseStrict`: Strict SemVer 2.0.0 (`MAJOR.MINOR.PATCH[-prerelease][+build]`).
  - `ParseWithOptions`: Fine-grained toggle of `AllowVPrefix`, `AllowArbitrarySegments`, and `AllowLeadingZeros`.
- **Precise Position Errors**: Returns `*ParseError` with exact 0-based byte offset (`Pos`), offending token length, and wrapped sentinel errors (`ErrEmptyInput`, `ErrLexical`, `ErrSyntax`, `ErrOverflow`).
- **Comparison & Sorting Interfaces** (0 allocs/op):
  - `Comparer` interface implemented by `*Version`: `Compare`, `Equal`, `LessThan`, `LessThanOrEqual`, `GreaterThan`, `GreaterThanOrEqual`.
  - `Compare(a, b)`, `CompareStrings(a, b)`, `Collection` (`sort.Interface`), and zero-allocation introsort `Sort`.
  - Full SemVer 2.0.0 precedence semantics (numeric vs. ASCII prerelease ordering, arbitrary-precision numeric prerelease IDs, build metadata ignored).
- **Version Constraint Expressions** (0 allocs/op on `Check`):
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

### Test Environment

| Item | Details |
| --- | --- |
| CPU | Apple M3 Pro (`darwin/arm64`, 11 logical CPUs) |
| Go Version | `go1.27.5` |
| Statement Coverage | **100.0%** (`go test -race -cover ./...`, 0 uncovered statements) |
| Static Analysis | `go vet ./...` clean (root + `benchmarks` sub-module) |
| Libraries Compared | `github.com/kaiiak/version`, `github.com/hashicorp/go-version v1.7.0`, `github.com/Masterminds/semver/v3 v3.3.0`, `github.com/coreos/go-semver v0.3.1`, `golang.org/x/mod/semver v0.17.0` |

### 1. Standalone Stress & Edge-Case Suite (`edge_cases_test.go`, `stress_test.go`, `benchmarks/compare_stress_test.go`)

| Test Suite | Workload / Boundary Scope | Verification | Result |
| --- | --- | --- | --- |
| `TestEdgeCases*` ([edge_cases_test.go](edge_cases_test.go)) | Nil/zero receivers, `NewParser(nil)`, manual `Constraint{Version:nil}`, `MaxUint64`/`MaxUint64+1`, 25+ digit leading zeros, BOM/NUL/NBSP/invalid UTF-8, negative/malformed ops, `0.*`/`^0`/`~> 0`, `0.x.x`/`1.*.*`, hyphen ranges `1.0.0 - 2.0.0`, third-party corpus from all 4 libraries, all-equal/all-nil/mixed-nil/organ-pipe `Sort` | Zero panics, exact `*ParseError` offsets & sentinels, exact range/sort invariants | **PASS** |
| `Fuzz*` ([fuzz_test.go](fuzz_test.go)) | Coverage-guided Go native fuzzing (`FuzzLexer`, `FuzzParse`, `FuzzParseStrict`, `FuzzParseConstraints`, 786k+ execs) | Lossless lexing, canonical `String()` round-trip, zero panics | **PASS** |
| `TestStressConcurrentParseAndCompare` | 44 goroutines × 5,000 ops (220,000 ops) under `-race` | Concurrent `Tokenize`/`Parse`/round-trip/`Compare`/`Check`, antisymmetry, zero data races | **PASS** |
| `TestStressStrictWeakOrderingProperty` | 1,500 random versions, 20,000 triplet checks under `-race` | Reflexivity, antisymmetry, transitivity, build-metadata invariance | **PASS** |
| `TestStressAdversarialAndFuzzInputs` | 20,000 random/mutated/overlong (4 KB)/invalid UTF-8 inputs | 0 panics, 0 hangs, lossless lexer byte coverage (`End() == len(input)`) | **PASS** |
| `TestStressLargeScaleBatchFilterAndSort` | 30,000 versions sorted + 9 range-operator equivalence checks | Monotonic order + 100% equivalence of `~>`/`~`/`^`/`*` vs explicit `>=, <` bounds | **PASS** |
| `TestStressCrossLibraryConsistency` | 1,000 SemVer 2.0.0 versions × 50,000 random pairs + full sort | 100% identical ordering across all 5 Go libraries | **PASS** |
| `TestStressCrossLibraryConstraintConsistency` | 2,000 SemVer versions across shared constraint expressions | 100% agreement with `Masterminds/semver/v3` and `hashicorp/go-version` | **PASS** |

### 2. Concurrent Throughput Stress Comparison (`TestStressConcurrentThroughputComparison`, 11 Workers)

`kaiiak/version` outperforms both `hashicorp/go-version` and `Masterminds/semver/v3` across **all 5 concurrent stress dimensions**:

| Stress Scenario (11 Workers) | `kaiiak/version` | `hashicorp/go-version` | `Masterminds/semver/v3` | Speedup vs HashiCorp | Speedup vs Masterminds |
| --- | ---: | ---: | ---: | ---: | ---: |
| **Parse Full SemVer** (`11 × 50k` ops) | **6.56M ops/s** (83.8 ms, 304 B/op) | 2.59M ops/s (212.4 ms, 561 B/op) | 2.84M ops/s (193.5 ms, 508 B/op) | **2.53×** | **2.31×** |
| **Compare Prerelease** (`11 × 500k` ops) | **220.7M ops/s** (24.9 ms, **0 B/op**) | 2.62M ops/s (2101.6 ms, 513 B/op) | 28.1M ops/s (196.0 ms, 64 B/op) | **84.3×** | **7.87×** |
| **Constraint Check** (`11 × 300k` ops) | **303.7M ops/s** (10.9 ms, **0 B/op**) | 1.65M ops/s (2001.0 ms, 1057 B/op) | 90.2M ops/s (36.6 ms, 0 B/op) | **184.1×** | **3.37×** |
| **Constraint Parse** (`11 × 25k` ops) | **1.72M ops/s** (159.9 ms, 1184 B/op) | 0.42M ops/s (661.9 ms, 3322 B/op) | 0.25M ops/s (1099.1 ms, 4412 B/op) | **4.14×** | **6.88×** |
| **Sort 500 Versions** (`11 × 200` ops) | **185.5k ops/s** (11.9 ms, 21 B/op) | 0.97k ops/s (2270.4 ms, 1.70 MB/op) | 139.9k ops/s (15.7 ms, 1152 B/op) | **191.4×** | **1.33×** |

Additional baselines recorded in the same concurrent run:
- `coreos/go-semver`: Parse Full `5.13M ops/s` (176 B/op; `kaiiak/version` is **1.28×** faster), Compare Prerelease `11.30M ops/s` (168 B/op; `kaiiak/version` is **19.5×** faster).
- `golang.org/x/mod/semver`: `IsValid` `102.4M ops/s` (string validation only, no AST/constraints), Compare Prerelease `54.48M ops/s` (`kaiiak/version` is **4.05×** faster).

### 3. Head-to-Head Microbenchmark Comparison (`benchmarks/compare_bench_test.go`)

| Benchmark | `kaiiak/version` | `hashicorp/go-version` | `Masterminds/semver/v3` | `coreos/go-semver` | `x/mod/semver` |
| --- | ---: | ---: | ---: | ---: | ---: |
| Parse Simple (`1.2.3`) | **93.1 ns** (160 B, 1 alloc) | 613.8 ns (538 B, 5 allocs) | 500.1 ns (402 B, 3 allocs) | 156.5 ns (176 B, 4 allocs) | 8.6 ns* (0 allocs) |
| Parse Strict (`1.2.3`) | **90.9 ns** (160 B, 1 alloc) | — | — | — | — |
| Parse Full (`1.2.3-alpha.1+exp.sha.5114f85`) | **245.5 ns** (304 B, 3 allocs) | 1043 ns (539 B, 5 allocs) | 842.3 ns (483 B, 5 allocs) | 520.8 ns (176 B, 4 allocs) | 37.7 ns* (0 allocs) |
| Parse Loose (`v1.2`) | **89.7 ns** (160 B, 1 alloc) | 492.5 ns (548 B, 6 allocs) | 311.7 ns (402 B, 3 allocs) | N/A | N/A |
| Compare Simple (`1.2.3` vs `1.2.4`) | **3.16 ns** (0 allocs) | 271.2 ns (352 B, 10 allocs) | 3.11 ns (0 allocs) | 10.44 ns (0 allocs) | 26.02 ns (0 allocs) |
| Compare Prerelease (`beta.2` vs `beta.11`) | **14.89 ns** (0 allocs) | 520.5 ns (512 B, 16 allocs) | 67.09 ns (64 B, 2 allocs) | 154.0 ns (168 B, 6 allocs) | 86.02 ns (0 allocs) |
| Sort 1,000 Versions | **44.1 µs** (**0 B, 0 allocs**) | 3683 µs (3.73 MB, 108k allocs) | 73.8 µs (24 B, 1 alloc) | 131.9 µs (536 B, 17 allocs) | 561.3 µs (24 B, 1 alloc) |
| Constraint Parse (`>= 1.0.0, < 2.0.0, != 1.5.0`) | **765.2 ns** (1184 B, 7 allocs) | 4728 ns (3182 B, 26 allocs) | 10062 ns (4175 B, 38 allocs) | N/A | N/A |
| Constraint Check (`>= 1.0.0, < 2.0.0, != 1.5.0`) | **15.39 ns** (**0 B, 0 allocs**) | 800.1 ns (1056 B, 30 allocs) | 48.14 ns (0 allocs) | N/A | N/A |
| Constraint Check OR (`... \|\| ^3.2.0`) | **22.08 ns** (**0 B, 0 allocs**) | N/A | 358.3 ns (197 B, 6 allocs) | N/A | N/A |

\* `golang.org/x/mod/semver.IsValid` only validates string format without constructing a structured version object or supporting constraint expressions.

### 4. Standalone Core Package Benchmarks (`benchmark_test.go`)

| Category | Benchmark | Latency | Throughput / Memory |
| --- | --- | ---: | ---: |
| Lexer | `BenchmarkLexer/StreamNextToken` | 75.27 ns/op | 398.55 MB/s, 0 B/op, 0 allocs/op |
| Lexer | `BenchmarkLexer/FullSemVer` | 197.4 ns/op | 152.00 MB/s, 768 B/op, 1 alloc/op |
| Parser | `BenchmarkParse/Simple` | 90.14 ns/op | 55.47 MB/s, 160 B/op, 1 alloc/op |
| Parser | `BenchmarkParse/FullSemVer` | 234.2 ns/op | 128.10 MB/s, 304 B/op, 3 allocs/op |
| Compare | `BenchmarkCompare/CoreDiff` | 3.14 ns/op | 0 B/op, 0 allocs/op |
| Compare | `BenchmarkCompare/PrereleaseNumeric` | 15.89 ns/op | 0 B/op, 0 allocs/op |
| Compare | `BenchmarkCompare/HugePrerelease` | 11.29 ns/op | 0 B/op, 0 allocs/op |
| Sort | `BenchmarkSort/N=100` / `N=1000` / `N=10000` | 2.58 µs / 45.4 µs / 1.10 ms | 0 B/op, 0 allocs/op |
| Constraints | `BenchmarkConstraintsCheck/Caret` | 7.68 ns/op | 0 B/op, 0 allocs/op |
| Constraints | `BenchmarkConstraintsCheck/Pessimistic` | 8.60 ns/op | 0 B/op, 0 allocs/op |
| Parallel | `BenchmarkParallel/Compare` | 2.94 ns/op | 0 B/op, 0 allocs/op |
| Parallel | `BenchmarkParallel/ConstraintsCheck` | 2.84 ns/op | 0 B/op, 0 allocs/op |

### Key Performance Optimizations

1. **Zero-Regex Lexer + Stack-Local Parser**: Eliminates `regexp` overhead entirely; `ParseWithOptions` and `ParseConstraintsWithOptions` embed `Lexer` by value inside a stack-allocated `Parser` (0 heap allocations for lexer/parser state), paired with a branch-free 1–19 digit `parseUintFast` scanner.
2. **Cache-Line Aligned Inline Core Buffer**: `Version` places `segBuf [4]uint64` first with unused slots guaranteed `0`, allowing 1–4 segment versions to parse in **1 heap allocation** and compare in ~3 ns with zero loop/bounds-check overhead while seamlessly falling back to arbitrary-length segments for 5+ segments.
3. **Zero-Allocation Constraint Evaluation**: Precomputes range upper bounds (`upperBuf [4]uint64`) and per-group prerelease flags at parse time, and iterates constraints by pointer to eliminate struct value copies on the hot path.
4. **Zero-Allocation Introsort (`Sort`)**: Uses Hoare two-pointer partitioning around a median-of-three pivot + insertion sort (`n ≤ 16`) + heapsort fallback directly on `[]*Version`, avoiding `sort.Interface` boxing and staying balanced even on all-equal or heavy-duplicate slices.
