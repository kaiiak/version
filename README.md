# version

A zero-dependency Go library built on an internal zero-regex **lexer + recursive-descent parser** for parsing version strings, comparing version precedence, and evaluating version constraint expressions through a minimal, immutable public API.

## Features

- **Encapsulated Lexer & Parser, Immutable Value Types**: Internal lexical scanning and parsing stay unexported; parsed `Version`, `PrereleaseIdent`, `Constraints`, and `Constraint` values expose read-only accessors so invariants and precomputed bounds cannot be corrupted externally.
- **Loose & Strict SemVer Parsing**:
  - `Parse`: Loose SemVer supporting optional `v`/`V` prefix, arbitrary numeric core segments (`1`, `1.2`, `1.2.3.4`), prerelease identifiers, build metadata, and leading zeros (`2026.01.05`).
  - `ParseStrict`: Strict SemVer 2.0.0 (`MAJOR.MINOR.PATCH[-prerelease][+build]`).
  - `ParseWithOptions`: Fine-grained toggle of `AllowVPrefix`, `AllowArbitrarySegments`, and `AllowLeadingZeros`.
- **Precise Position Errors**: Returns `*ParseError` with exact 0-based byte offset (`Pos`), offending token length, and wrapped sentinel errors (`ErrEmptyInput`, `ErrLexical`, `ErrSyntax`, `ErrOverflow`, `ErrNilReceiver`).
- **Comparison & Sorting Interfaces**:
  - `Comparer` interface implemented by `*Version` (`0 allocs/op`): `Compare`, `Equal`, `LessThan`, `LessThanOrEqual`, `GreaterThan`, `GreaterThanOrEqual`.
  - `Compare(a, b)` (`0 allocs/op`), zero-allocation introsort `Sort` (`0 allocs/op`), plus `CompareStrings(a, b)` and `Collection` (`sort.Interface`).
  - Full SemVer 2.0.0 precedence semantics (numeric vs. ASCII prerelease ordering, arbitrary-precision numeric prerelease IDs, build metadata ignored).
- **Version Constraint Expressions** (`0 allocs/op` on `Constraints.Check` and `Constraint.Check`):
  - Comparison operators: `=`, `==`, `!=`, `<`, `<=`, `>`, `>=` (omitted operator implies `=`).
  - Range operators: pessimistic `~>`, tilde `~`, caret `^`.
  - Wildcards: `*`, `x`, `X`, `*.*.*`, `1.*`, `1.2.x`, `0.x.x`, `1.*.*` (with optional `=`/`==`/`!=`).
  - Hyphen ranges: `1.0.0 - 2.0.0` (inclusive `>= 1.0.0, <= 2.0.0`, unambiguously distinguished from prereleases like `1.0.0-alpha` via whitespace-preserving internal lexing).
  - Logical combinators: `,` (AND) and `||` (OR), with SemVer prerelease opt-in safety by default and `CheckOptions{IncludePrerelease: true}` when needed.
- **Encoding Support**: `encoding.TextMarshaler` / `encoding.TextUnmarshaler` on `Version` and `Constraints`, plus read-only `encoding.TextMarshaler` on `PrereleaseIdent` and `Constraint` (works directly with `encoding/json`).

## Usage

### Parsing & Comparing Versions

```go
v1, err := version.Parse("v1.2.0-beta.2")
v2, err := version.Parse("1.2.0-beta.11")
v3, err := version.Parse("1.2")

v1.LessThan(v2) // true (2 < 11 numerically)
v2.LessThan(v3) // true (prerelease < release)

// Inspect immutable prerelease identifiers
for _, id := range v1.PrereleaseIdents() {
    num, ok := id.Uint64()
    fmt.Printf("%s numeric=%v num=%d(%v)\n", id.Raw(), id.IsNumeric(), num, ok)
}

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

// Inspect immutable atomic constraints (OR of AND-groups)
for _, group := range orExpr.Groups() {
    for _, atom := range group {
        fmt.Printf("%s (op=%s, ver=%s)\n", atom.Original(), atom.Op(), atom.Version())
    }
}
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

# Standalone benchmarks (Lexer, Parse, Compare, Sort, Constraints, Parallel)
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
| `TestEdgeCases*` ([edge_cases_test.go](edge_cases_test.go)) | Nil/zero receivers, zero-value `Version{}`/`Constraint{}`/`PrereleaseIdent{}` immutability, `MaxUint64`/`MaxUint64+1`, 25+ digit leading zeros, 50k-digit prerelease 0-alloc comparisons, BOM/NUL/NBSP/invalid UTF-8, negative/malformed ops, `0.*`/`^0`/`~> 0`, `0.x.x`/`1.*.*`, hyphen ranges `1.0.0 - 2.0.0`, third-party corpus from all 4 libraries, all-equal/all-nil/mixed-nil/organ-pipe `Sort` | Zero panics, exact `*ParseError` offsets & sentinels, exact range/immutability/sort invariants | **PASS** |
| `Fuzz*` ([fuzz_test.go](fuzz_test.go)) | Coverage-guided Go native fuzzing (`FuzzLexer`, `FuzzParse`, `FuzzParseStrict`, `FuzzParseConstraints`) | Lossless internal lexing, canonical `String()` round-trip, zero panics | **PASS** |
| `TestStressConcurrentParseAndCompare` | `GOMAXPROCS × 4` goroutines × 5,000 ops/worker under `-race` | Concurrent lexing/`Parse`/round-trip/`Compare`/`Check`, antisymmetry, zero data races | **PASS** |
| `TestStressStrictWeakOrderingProperty` | 1,500 random versions, 20,000 triplet checks under `-race` | Reflexivity, antisymmetry, transitivity, build-metadata invariance | **PASS** |
| `TestStressAdversarialAndFuzzInputs` | 20,000 random/mutated/overlong (4 KB)/invalid UTF-8 inputs | 0 panics, 0 hangs, lossless lexer byte coverage | **PASS** |
| `TestStressLargeScaleBatchFilterAndSort` | 30,000 versions sorted + 9 range-operator equivalence checks | Monotonic order + 100% equivalence of `~>`/`~`/`^`/`*` vs explicit `>=, <` bounds | **PASS** |
| `TestStressCrossLibraryConsistency` | 1,000 SemVer 2.0.0 versions × 50,000 random pairs + full sort | 100% identical ordering across all 5 Go libraries | **PASS** |
| `TestStressCrossLibraryConstraintConsistency` | 2,000 SemVer versions across shared constraint expressions | 100% agreement with `Masterminds/semver/v3` and `hashicorp/go-version` | **PASS** |

### 2. Concurrent Throughput Stress Comparison (`TestStressConcurrentThroughputComparison`)

`kaiiak/version` outperforms both `hashicorp/go-version` and `Masterminds/semver/v3` across **all 5 concurrent stress dimensions** (run with `GOMAXPROCS` concurrent workers):

| Stress Scenario | `kaiiak/version` | `hashicorp/go-version` | `Masterminds/semver/v3` | Speedup vs HashiCorp | Speedup vs Masterminds |
| --- | ---: | ---: | ---: | ---: | ---: |
| **Parse Full SemVer** (`50k` ops/worker) | **6.40M ops/s** (85.9 ms, 304 B/op) | 2.50M ops/s (219.6 ms, 562 B/op) | 2.76M ops/s (199.6 ms, 507 B/op) | **2.56×** | **2.32×** |
| **Compare Prerelease** (`500k` ops/worker) | **326.8M ops/s** (16.8 ms, **0 B/op**) | 3.20M ops/s (1717.6 ms, 513 B/op) | 26.5M ops/s (207.8 ms, 64 B/op) | **102.0×** | **12.3×** |
| **Constraint Check** (`300k` ops/worker) | **218.0M ops/s** (15.1 ms, **0 B/op**) | 1.92M ops/s (1714.9 ms, 1057 B/op) | 90.3M ops/s (36.6 ms, 0 B/op) | **113.3×** | **2.41×** |
| **Constraint Parse** (`25k` ops/worker) | **1.92M ops/s** (143.2 ms, 1184 B/op) | 0.45M ops/s (610.8 ms, 3321 B/op) | 0.26M ops/s (1041.7 ms, 4432 B/op) | **4.27×** | **7.27×** |
| **Sort 500 Versions** (`200` ops/worker) | **137.2k ops/s** (16.0 ms, 23 B/op) | 0.98k ops/s (2239.5 ms, 1.70 MB/op) | 126.9k ops/s (17.3 ms, 1150 B/op) | **139.8×** | **1.08×** |

Additional baselines recorded in the same concurrent run:
- `coreos/go-semver`: Parse Full `6.09M ops/s` (176 B/op; `kaiiak/version` is **1.05×** faster), Compare Prerelease `11.6M ops/s` (168 B/op; `kaiiak/version` is **28.2×** faster).
- `golang.org/x/mod/semver`: `IsValid` `166.4M ops/s` (string validation only, no AST/constraints), Compare Prerelease `65.2M ops/s` (`kaiiak/version` is **5.01×** faster).

### 3. Head-to-Head Microbenchmark Comparison (`benchmarks/compare_bench_test.go`)

| Benchmark | `kaiiak/version` | `hashicorp/go-version` | `Masterminds/semver/v3` | `coreos/go-semver` | `x/mod/semver` |
| --- | ---: | ---: | ---: | ---: | ---: |
| Parse Simple (`1.2.3`) | **96.9 ns** (160 B, 1 alloc) | 642.7 ns (538 B, 5 allocs) | 349.0 ns (402 B, 3 allocs) | 132.6 ns (176 B, 4 allocs) | 9.0 ns* (0 allocs) |
| Parse Strict (`1.2.3`) | **91.1 ns** (160 B, 1 alloc) | — | — | — | — |
| Parse Full (`1.2.3-alpha.1+exp.sha.5114f85`) | **215.3 ns** (304 B, 3 allocs) | 1154 ns (538 B, 5 allocs) | 923.0 ns (482 B, 5 allocs) | 566.6 ns (176 B, 4 allocs) | 38.0 ns* (0 allocs) |
| Parse Loose (`v1.2`) | **74.0 ns** (160 B, 1 alloc) | 501.1 ns (547 B, 6 allocs) | 288.4 ns (402 B, 3 allocs) | N/A | N/A |
| Compare Simple (`1.2.3` vs `1.2.4`) | **3.89 ns** (0 allocs) | 288.0 ns (352 B, 10 allocs) | 2.78 ns (0 allocs) | 9.49 ns (0 allocs) | 28.56 ns (0 allocs) |
| Compare Prerelease (`beta.2` vs `beta.11`) | **15.10 ns** (0 allocs) | 527.4 ns (512 B, 16 allocs) | 67.74 ns (64 B, 2 allocs) | 143.0 ns (168 B, 6 allocs) | 94.44 ns (0 allocs) |
| Sort 1,000 Versions | **63.9 µs** (**0 B, 0 allocs**) | 3664 µs (3.73 MB, 108k allocs) | 58.3 µs (24 B, 1 alloc) | 122.3 µs (536 B, 17 allocs) | 524.1 µs (24 B, 1 alloc) |
| Constraint Parse (`>= 1.0.0, < 2.0.0, != 1.5.0`) | **615.3 ns** (1184 B, 7 allocs) | 4942 ns (3180 B, 26 allocs) | 10123 ns (4169 B, 38 allocs) | N/A | N/A |
| Constraint Check (`>= 1.0.0, < 2.0.0, != 1.5.0`) | **18.11 ns** (**0 B, 0 allocs**) | 847.7 ns (1056 B, 30 allocs) | 48.76 ns (0 allocs) | N/A | N/A |
| Constraint Check OR (`... \|\| ^3.2.0`) | **23.06 ns** (**0 B, 0 allocs**) | N/A | 305.5 ns (197 B, 6 allocs) | N/A | N/A |

\* `golang.org/x/mod/semver.IsValid` only validates string format without constructing a structured version object or supporting constraint expressions.

### 4. Standalone Core Package Benchmarks (`benchmark_test.go`)

| Category | Benchmark | Latency | Throughput / Memory |
| --- | --- | ---: | ---: |
| Lexer | `BenchmarkLexer/Simple` | 19.45 ns/op | 257.08 MB/s, 0 B/op, 0 allocs/op |
| Lexer | `BenchmarkLexer/FullSemVer` | 75.91 ns/op | 395.18 MB/s, 0 B/op, 0 allocs/op |
| Parser | `BenchmarkParse/Simple` | 85.57 ns/op | 58.43 MB/s, 160 B/op, 1 alloc/op |
| Parser | `BenchmarkParse/FullSemVer` | 215.7 ns/op | 139.09 MB/s, 304 B/op, 3 allocs/op |
| Compare | `BenchmarkCompare/CoreDiff` | 3.84 ns/op | 0 B/op, 0 allocs/op |
| Compare | `BenchmarkCompare/PrereleaseNumeric` | 15.37 ns/op | 0 B/op, 0 allocs/op |
| Compare | `BenchmarkCompare/HugePrerelease` | 10.44 ns/op | 0 B/op, 0 allocs/op |
| Sort | `BenchmarkSort/N=100` / `N=1000` / `N=10000` | 4.03 µs / 60.5 µs / 1.38 ms | 0 B/op, 0 allocs/op |
| Constraints | `BenchmarkConstraintsCheck/Pessimistic` | 7.77 ns/op | 0 B/op, 0 allocs/op |
| Constraints | `BenchmarkConstraintsCheck/Tilde` | 7.62 ns/op | 0 B/op, 0 allocs/op |
| Parallel | `BenchmarkParallel/Compare` | 3.70 ns/op | 0 B/op, 0 allocs/op |
| Parallel | `BenchmarkParallel/ConstraintsCheck` | 4.15 ns/op | 0 B/op, 0 allocs/op |

### Key Performance Optimizations

1. **Zero-Regex Internal Lexer + Stack-Local Parser**: Eliminates `regexp` overhead entirely; `ParseWithOptions` and `ParseConstraintsWithOptions` embed the internal `lexer` by value inside a stack-allocated `parser` (0 heap allocations for lexer/parser state), paired with a zero-allocation 1–20 digit `parseUintFast` scanner.
2. **Cache-Line Aligned Inline Core Buffer**: `Version` places `segBuf [4]uint64` first with unused slots guaranteed `0`, allowing 1–4 segment versions to parse in **1 heap allocation** and compare in ~3–4 ns with zero loop/bounds-check overhead while seamlessly falling back to arbitrary-length segments for 5+ segments.
3. **Immutable Compact Value Types**: Read-only encapsulation allows `PrereleaseIdent` (40 B) and `Constraint` to rely directly on parse-time normalized numeric fields and precomputed range upper bounds (`upperBuf [4]uint64`) without runtime defensive rescans or recomputation.
4. **Zero-Allocation Introsort (`Sort`)**: Uses Hoare two-pointer partitioning around a median-of-three pivot + insertion sort (`n ≤ 16`) + heapsort fallback directly on `[]*Version`, avoiding `sort.Interface` boxing and staying balanced even on all-equal or heavy-duplicate slices.
