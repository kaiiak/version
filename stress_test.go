package version

import (
	"fmt"
	"math/rand"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

func generateRandomVersionString(rng *rand.Rand) string {
	var b strings.Builder
	if rng.Intn(3) == 0 {
		if rng.Intn(2) == 0 {
			b.WriteByte('v')
		} else {
			b.WriteByte('V')
		}
	}
	segCount := 1 + rng.Intn(5)
	for i := 0; i < segCount; i++ {
		if i > 0 {
			b.WriteByte('.')
		}
		fmt.Fprintf(&b, "%d", rng.Intn(50))
	}
	if rng.Intn(3) == 0 {
		b.WriteByte('-')
		preParts := 1 + rng.Intn(3)
		labels := []string{"alpha", "beta", "rc", "dev", "x-y", "01a", "a-1"}
		for i := 0; i < preParts; i++ {
			if i > 0 {
				b.WriteByte('.')
			}
			switch rng.Intn(4) {
			case 0:
				fmt.Fprintf(&b, "%d", rng.Intn(100))
			case 1:
				b.WriteString(labels[rng.Intn(len(labels))])
			case 2:
				// Occasionally generate > uint64 numeric prerelease identifiers.
				fmt.Fprintf(&b, "184467440737095516%02d", 10+rng.Intn(89))
			default:
				fmt.Fprintf(&b, "%s%d", labels[rng.Intn(3)], rng.Intn(20))
			}
		}
	}
	if rng.Intn(4) == 0 {
		fmt.Fprintf(&b, "+build.%d.sha%x", rng.Intn(1000), rng.Intn(0xffff))
	}
	return b.String()
}

// TestStressConcurrentParseAndCompare exercises high-concurrency parsing,
// comparison, sorting, and constraint evaluation on shared immutable objects.
func TestStressConcurrentParseAndCompare(t *testing.T) {
	workers := runtime.GOMAXPROCS(0) * 4
	if workers < 8 {
		workers = 8
	}
	itersPerWorker := 5000
	if testing.Short() {
		itersPerWorker = 500
	}

	sharedVersions := []*Version{
		MustParse("0.1.0"),
		MustParse("1.0.0-alpha.1"),
		MustParse("1.0.0-beta.2"),
		MustParse("1.0.0-beta.11"),
		MustParse("1.0.0"),
		MustParse("1.2"),
		MustParse("1.2.3.4"),
		MustParse("1.5.0+build.1"),
		MustParse("1.9.9"),
		MustParse("2.0.0-alpha.1"),
		MustParse("2.0.0"),
		MustParse("3.4.5"),
	}
	sharedConstraints := []*Constraints{
		MustParseConstraints(">= 1.0, < 2.0, != 1.5"),
		MustParseConstraints("~> 1.2"),
		MustParseConstraints("^1.0.0 || ~> 3.4"),
		MustParseConstraints("1.2.* || >= 2.0.0"),
		MustParseConstraints(">= 1.0.0-alpha.1, < 2.0.0"),
	}

	var totalOps uint64
	var wg sync.WaitGroup
	errCh := make(chan error, workers)

	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			rng := rand.New(rand.NewSource(int64(1000 + id)))
			for i := 0; i < itersPerWorker; i++ {
				s := generateRandomVersionString(rng)
				toks := Tokenize(s)
				if len(toks) == 0 || toks[len(toks)-1].Type != TokenEOF {
					errCh <- fmt.Errorf("worker %d: invalid token stream for %q", id, s)
					return
				}

				v, err := Parse(s)
				if err != nil {
					errCh <- fmt.Errorf("worker %d: Parse(%q) failed: %v", id, s, err)
					return
				}

				// Round-trip canonical form must parse to an equal version.
				v2, err := Parse(v.String())
				if err != nil || !v.Equal(v2) {
					errCh <- fmt.Errorf("worker %d: round-trip mismatch %q -> %q: %v", id, s, v.String(), err)
					return
				}

				// Concurrent comparisons against shared versions.
				other := sharedVersions[rng.Intn(len(sharedVersions))]
				c1 := v.Compare(other)
				c2 := other.Compare(v)
				if c1 != -c2 {
					errCh <- fmt.Errorf("worker %d: antisymmetry violated for %s vs %s (%d vs %d)", id, v, other, c1, c2)
					return
				}

				// Concurrent constraint evaluations against shared Constraints.
				cs := sharedConstraints[rng.Intn(len(sharedConstraints))]
				_ = cs.Check(v)
				_ = cs.CheckWithOptions(v, CheckOptions{IncludePrerelease: true})

				atomic.AddUint64(&totalOps, 1)
			}
		}(w)
	}

	wg.Wait()
	close(errCh)
	for err := range errCh {
		t.Fatal(err)
	}

	wantOps := uint64(workers * itersPerWorker)
	if got := atomic.LoadUint64(&totalOps); got != wantOps {
		t.Fatalf("totalOps = %d, want %d", got, wantOps)
	}
}

// TestStressStrictWeakOrderingProperty verifies reflexivity, antisymmetry,
// transitivity, and metadata invariance across a large randomized version pool.
func TestStressStrictWeakOrderingProperty(t *testing.T) {
	poolSize := 1500
	if testing.Short() {
		poolSize = 300
	}

	rng := rand.New(rand.NewSource(20261228))
	versions := make([]*Version, poolSize)
	for i := 0; i < poolSize; i++ {
		s := generateRandomVersionString(rng)
		versions[i] = MustParse(s)
	}

	Sort(versions)

	// Verify monotonic non-decreasing order and metadata invariance.
	for i := 0; i < len(versions); i++ {
		if versions[i].Compare(versions[i]) != 0 {
			t.Fatalf("reflexivity failed for %s", versions[i])
		}
		if i > 0 && versions[i-1].Compare(versions[i]) > 0 {
			t.Fatalf("sort order broken at %d: %s > %s", i, versions[i-1], versions[i])
		}
		// Metadata invariance: appending different build metadata must compare equal.
		base := versions[i].String()
		if idx := strings.IndexByte(base, '+'); idx >= 0 {
			base = base[:idx]
		}
		m1 := MustParse(base + "+meta.aaa")
		m2 := MustParse(base + "+meta.zzz.999")
		if !m1.Equal(m2) || !m1.Equal(versions[i]) {
			t.Fatalf("metadata invariance failed for %s", versions[i])
		}
	}

	// Sampled triplet transitivity and pairwise antisymmetry checks.
	checks := 20000
	if testing.Short() {
		checks = 2000
	}
	for n := 0; n < checks; n++ {
		i := rng.Intn(len(versions))
		j := rng.Intn(len(versions))
		k := rng.Intn(len(versions))
		if i > j {
			i, j = j, i
		}
		if j > k {
			j, k = k, j
		}
		if i > j {
			i, j = j, i
		}
		a, b, c := versions[i], versions[j], versions[k]
		if a.Compare(b) > 0 || b.Compare(c) > 0 || a.Compare(c) > 0 {
			t.Fatalf("transitivity failed on sorted indices (%d,%d,%d): %s, %s, %s", i, j, k, a, b, c)
		}
		if a.Compare(c) != -c.Compare(a) {
			t.Fatalf("antisymmetry failed for %s vs %s", a, c)
		}
	}
}

// TestStressAdversarialAndFuzzInputs hammers Lexer, Parse, ParseStrict, and ParseConstraints
// with malformed, adversarial, overlong, and random byte inputs to guarantee zero panics,
// zero hangs, and lossless lexer byte coverage.
func TestStressAdversarialAndFuzzInputs(t *testing.T) {
	corpus := []string{
		"",
		strings.Repeat(" ", 4096),
		strings.Repeat("1.", 2000) + "1",
		"1.2.3-" + strings.Repeat("a.", 1000) + "z",
		"1.2.3+" + strings.Repeat("b.", 1000) + "z",
		"1.2.3-" + strings.Repeat("9", 4096),
		strings.Repeat("9", 4096) + ".0.0",
		strings.Repeat(">= 1.0, ", 500) + "< 2.0",
		strings.Repeat("1.0 || ", 500) + "2.0",
		strings.Repeat("!|~^<>=", 512),
		string([]byte{0xff, 0xfe, 0x00, 0x80, '1', '.', '2', 0xc3, 0x28}),
		"v1.2.3-\x00\xff+日本語🚀",
	}

	rng := rand.New(rand.NewSource(9999))
	alphabet := []byte("0123456789vVxXabc.-+,=!<>&|~^* \t\r\n_@#\x00\xff")
	randomCount := 20000
	if testing.Short() {
		randomCount = 2000
	}

	checkInput := func(s string) {
		toks := Tokenize(s)
		offset := 0
		for _, tok := range toks {
			if tok.Pos != offset {
				t.Fatalf("lexer gap on %q: got pos %d, want %d", s, tok.Pos, offset)
			}
			offset = tok.End()
		}
		if offset != len(s) {
			t.Fatalf("lexer coverage mismatch on %q: end=%d, len=%d", s, offset, len(s))
		}
		if toks[len(toks)-1].Type != TokenEOF {
			t.Fatalf("lexer missing EOF on %q", s)
		}

		// Must never panic or hang regardless of validity.
		if v, err := Parse(s); err == nil {
			_ = v.String()
			_ = v.Compare(v)
		}
		_, _ = ParseStrict(s)
		if cs, err := ParseConstraints(s); err == nil {
			_ = cs.String()
			_ = cs.Check(MustParse("1.2.3"))
		}
	}

	for _, s := range corpus {
		checkInput(s)
	}

	buf := make([]byte, 0, 64)
	for i := 0; i < randomCount; i++ {
		n := rng.Intn(48)
		buf = buf[:n]
		for j := 0; j < n; j++ {
			buf[j] = alphabet[rng.Intn(len(alphabet))]
		}
		checkInput(string(buf))
	}
}

// TestStressLargeScaleBatchFilterAndSort stress-tests sorting and constraint matching
// over a large dataset while cross-checking range operators (~>, ~, ^, *) against
// explicit >= / < boundary pairs.
func TestStressLargeScaleBatchFilterAndSort(t *testing.T) {
	n := 30000
	if testing.Short() {
		n = 3000
	}

	rng := rand.New(rand.NewSource(777))
	versions := make([]*Version, n)
	for i := 0; i < n; i++ {
		s := fmt.Sprintf("%d.%d.%d", rng.Intn(5), rng.Intn(10), rng.Intn(20))
		if rng.Intn(10) == 0 {
			s += fmt.Sprintf("-rc.%d", rng.Intn(5))
		}
		versions[i] = MustParse(s)
	}

	Sort(versions)
	for i := 1; i < len(versions); i++ {
		if versions[i-1].GreaterThan(versions[i]) {
			t.Fatalf("batch sort failed at index %d: %s > %s", i, versions[i-1], versions[i])
		}
	}

	// Verify exact equivalence between shorthand range operators and explicit bounds across all N versions.
	equivalences := [][2]string{
		{"~> 1.2", ">= 1.2.0, < 2.0.0"},
		{"~> 1.2.3", ">= 1.2.3, < 1.3.0"},
		{"~1.2", ">= 1.2.0, < 1.3.0"},
		{"~1.2.3", ">= 1.2.3, < 1.3.0"},
		{"^1.2.3", ">= 1.2.3, < 2.0.0"},
		{"^0.2.3", ">= 0.2.3, < 0.3.0"},
		{"^0.0.3", ">= 0.0.3, < 0.0.4"},
		{"1.2.*", ">= 1.2.0, < 1.3.0"},
		{"1.*", ">= 1.0.0, < 2.0.0"},
	}

	for _, pair := range equivalences {
		a := MustParseConstraints(pair[0])
		b := MustParseConstraints(pair[1])
		for _, v := range versions {
			if a.Check(v) != b.Check(v) {
				t.Fatalf("equivalence mismatch for %s: %q=%v vs %q=%v", v, pair[0], a.Check(v), pair[1], b.Check(v))
			}
		}
	}
}
