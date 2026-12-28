package benchmarks

import (
	"fmt"
	"math/rand"
	"runtime"
	"sort"
	"sync"
	"testing"
	"time"

	msemver "github.com/Masterminds/semver/v3"
	csemver "github.com/coreos/go-semver/semver"
	hversion "github.com/hashicorp/go-version"
	"github.com/kaiiak/version"
	xsemver "golang.org/x/mod/semver"
)

func generateStrictSemVerCorpus(seed int64, count int) []string {
	rng := rand.New(rand.NewSource(seed))
	out := make([]string, count)
	labels := []string{"alpha", "beta", "rc", "dev"}
	for i := 0; i < count; i++ {
		s := fmt.Sprintf("%d.%d.%d", rng.Intn(6), rng.Intn(10), rng.Intn(15))
		if rng.Intn(3) == 0 {
			switch rng.Intn(3) {
			case 0:
				s += fmt.Sprintf("-%s.%d", labels[rng.Intn(len(labels))], rng.Intn(20))
			case 1:
				s += fmt.Sprintf("-%s", labels[rng.Intn(len(labels))])
			default:
				s += fmt.Sprintf("-%d", rng.Intn(50))
			}
		}
		if rng.Intn(4) == 0 {
			s += fmt.Sprintf("+build.%d", rng.Intn(500))
		}
		out[i] = s
	}
	return out
}

// TestStressCrossLibraryConsistency verifies that kaiiak/version produces 100%
// identical pairwise SemVer 2.0.0 ordering as Masterminds/semver, coreos/go-semver,
// golang.org/x/mod/semver, and hashicorp/go-version across thousands of versions.
func TestStressCrossLibraryConsistency(t *testing.T) {
	count := 1000
	if testing.Short() {
		count = 200
	}
	corpus := generateStrictSemVerCorpus(2026, count)

	kVs := make([]*version.Version, count)
	mVs := make([]*msemver.Version, count)
	cVs := make([]*csemver.Version, count)
	hVs := make([]*hversion.Version, count)
	xVs := make([]string, count)

	for i, s := range corpus {
		var err error
		if kVs[i], err = version.ParseStrict(s); err != nil {
			t.Fatalf("kaiiak/version ParseStrict(%q): %v", s, err)
		}
		if mVs[i], err = msemver.StrictNewVersion(s); err != nil {
			t.Fatalf("Masterminds/semver StrictNewVersion(%q): %v", s, err)
		}
		if cVs[i], err = csemver.NewVersion(s); err != nil {
			t.Fatalf("coreos/go-semver NewVersion(%q): %v", s, err)
		}
		if hVs[i], err = hversion.NewSemver(s); err != nil {
			t.Fatalf("hashicorp/go-version NewSemver(%q): %v", s, err)
		}
		xVs[i] = "v" + s
		if !xsemver.IsValid(xVs[i]) {
			t.Fatalf("x/mod/semver rejected %q", xVs[i])
		}
	}

	rng := rand.New(rand.NewSource(888))
	pairs := 50000
	if testing.Short() {
		pairs = 5000
	}
	for n := 0; n < pairs; n++ {
		i := rng.Intn(count)
		j := rng.Intn(count)

		kc := kVs[i].Compare(kVs[j])
		mc := mVs[i].Compare(mVs[j])
		cc := cVs[i].Compare(*cVs[j])
		hc := hVs[i].Compare(hVs[j])
		xc := xsemver.Compare(xVs[i], xVs[j])

		if kc != mc || kc != cc || kc != hc || kc != xc {
			t.Fatalf("compare divergence for %q vs %q: kaiiak=%d masterminds=%d coreos=%d hashicorp=%d xmod=%d",
				corpus[i], corpus[j], kc, mc, cc, hc, xc)
		}
	}

	// Verify sorted canonical sequences match across all libraries.
	version.Sort(kVs)
	sort.Sort(msemver.Collection(mVs))
	csemver.Sort(cVs)
	sort.Sort(hversion.Collection(hVs))
	xsemver.Sort(xVs)

	for i := 0; i < count; i++ {
		// Versions with identical precedence may only differ in build metadata; check precedence equality.
		if kVs[i].Compare(version.MustParse(mVs[i].Original())) != 0 {
			t.Fatalf("sort mismatch vs Masterminds at %d: %s vs %s", i, kVs[i], mVs[i])
		}
		if kVs[i].Compare(version.MustParse(cVs[i].String())) != 0 {
			t.Fatalf("sort mismatch vs coreos at %d: %s vs %s", i, kVs[i], cVs[i])
		}
		if kVs[i].Compare(version.MustParse(hVs[i].Original())) != 0 {
			t.Fatalf("sort mismatch vs hashicorp at %d: %s vs %s", i, kVs[i], hVs[i])
		}
		if kVs[i].Compare(version.MustParse(xVs[i])) != 0 {
			t.Fatalf("sort mismatch vs x/mod/semver at %d: %s vs %s", i, kVs[i], xVs[i])
		}
	}
}

// TestStressCrossLibraryConstraintConsistency verifies constraint matching consistency
// between kaiiak/version, Masterminds/semver/v3, and hashicorp/go-version.
func TestStressCrossLibraryConstraintConsistency(t *testing.T) {
	count := 2000
	if testing.Short() {
		count = 300
	}
	corpus := generateStrictSemVerCorpus(4242, count)

	// Shared expressions valid in Masterminds/semver and kaiiak/version.
	// Note: Masterminds/semver v3 requires every comparator in an AND group to carry a
	// prerelease tag in order to match prereleases (e.g. "< 2.0.0-0" rather than "< 2.0.0").
	mastermindsExprs := []string{
		">= 1.0.0, < 2.0.0, != 1.5.0",
		"~1.2.3",
		"^1.2.3",
		"^0.2.3",
		"1.2.*",
		">= 1.0.0, < 2.0.0 || >= 3.0.0, < 4.0.0",
		">= 1.2.3-alpha.1, < 1.2.3-z",
	}

	for _, expr := range mastermindsExprs {
		kc := version.MustParseConstraints(expr)
		mc, err := msemver.NewConstraint(expr)
		if err != nil {
			t.Fatalf("Masterminds NewConstraint(%q): %v", expr, err)
		}
		for _, s := range corpus {
			kv := version.MustParse(s)
			mv := msemver.MustParse(s)
			if kc.Check(kv) != mc.Check(mv) {
				t.Fatalf("constraint %q mismatch on %q: kaiiak=%v, masterminds=%v",
					expr, s, kc.Check(kv), mc.Check(mv))
			}
		}
	}

	// Shared expressions valid in hashicorp/go-version and kaiiak/version (checked on stable releases).
	hashicorpExprs := []string{
		">= 1.0.0, < 2.0.0, != 1.5.0",
		"~> 1.2",
		"~> 1.2.3",
		"> 2.0.0, <= 4.5.0",
	}
	for _, expr := range hashicorpExprs {
		kc := version.MustParseConstraints(expr)
		hc, err := hversion.NewConstraint(expr)
		if err != nil {
			t.Fatalf("hashicorp NewConstraint(%q): %v", expr, err)
		}
		for _, s := range corpus {
			kv := version.MustParse(s)
			if kv.IsPrerelease() {
				continue // hashicorp/go-version differs on prerelease opt-in semantics for ranges
			}
			hv := hversion.Must(hversion.NewVersion(s))
			if kc.Check(kv) != hc.Check(hv) {
				t.Fatalf("constraint %q mismatch on %q: kaiiak=%v, hashicorp=%v",
					expr, s, kc.Check(kv), hc.Check(hv))
			}
		}
	}
}

// TestStressConcurrentThroughputComparison runs multi-goroutine high-load stress tests
// across all libraries and logs side-by-side throughput (ops/sec) and elapsed latency.
func TestStressConcurrentThroughputComparison(t *testing.T) {
	workers := runtime.GOMAXPROCS(0)
	if workers < 4 {
		workers = 4
	}
	parseOpsPerWorker := 50000
	compareOpsPerWorker := 500000
	checkOpsPerWorker := 300000
	if testing.Short() {
		parseOpsPerWorker = 5000
		compareOpsPerWorker = 50000
		checkOpsPerWorker = 30000
	}

	runConcurrent := func(name string, opsPerWorker int, fn func(workerID int)) {
		runtime.GC()
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		start := time.Now()

		var wg sync.WaitGroup
		wg.Add(workers)
		for w := 0; w < workers; w++ {
			go func(id int) {
				defer wg.Done()
				fn(id)
			}(w)
		}
		wg.Wait()

		elapsed := time.Since(start)
		runtime.ReadMemStats(&after)
		totalOps := float64(workers * opsPerWorker)
		opsPerSec := totalOps / elapsed.Seconds()
		allocBytes := after.TotalAlloc - before.TotalAlloc
		t.Logf("%-38s | %8.2f ms | %12.0f ops/s | %6.1f B/op",
			name, float64(elapsed.Microseconds())/1000.0, opsPerSec, float64(allocBytes)/totalOps)
	}

	const sample = "1.2.3-alpha.1+exp.sha.5114f85"
	const sampleV = "v1.2.3-alpha.1+exp.sha.5114f85"

	t.Logf("=== Concurrent Parse Stress (%d workers x %d ops) ===", workers, parseOpsPerWorker)
	runConcurrent("Parse / kaiiak/version", parseOpsPerWorker, func(_ int) {
		for i := 0; i < parseOpsPerWorker; i++ {
			if _, err := version.Parse(sample); err != nil {
				t.Error(err)
				return
			}
		}
	})
	runConcurrent("Parse / hashicorp/go-version", parseOpsPerWorker, func(_ int) {
		for i := 0; i < parseOpsPerWorker; i++ {
			if _, err := hversion.NewVersion(sample); err != nil {
				t.Error(err)
				return
			}
		}
	})
	runConcurrent("Parse / Masterminds/semver", parseOpsPerWorker, func(_ int) {
		for i := 0; i < parseOpsPerWorker; i++ {
			if _, err := msemver.NewVersion(sample); err != nil {
				t.Error(err)
				return
			}
		}
	})
	runConcurrent("Parse / coreos/go-semver", parseOpsPerWorker, func(_ int) {
		for i := 0; i < parseOpsPerWorker; i++ {
			if _, err := csemver.NewVersion(sample); err != nil {
				t.Error(err)
				return
			}
		}
	})
	runConcurrent("Parse / x/mod/semver(IsValid)", parseOpsPerWorker, func(_ int) {
		for i := 0; i < parseOpsPerWorker; i++ {
			if !xsemver.IsValid(sampleV) {
				t.Error("invalid")
				return
			}
		}
	})

	const aStr = "1.2.3-beta.2+build.1"
	const bStr = "1.2.3-beta.11+build.2"
	k1, k2 := version.MustParse(aStr), version.MustParse(bStr)
	h1, h2 := hversion.Must(hversion.NewVersion(aStr)), hversion.Must(hversion.NewVersion(bStr))
	m1, m2 := msemver.MustParse(aStr), msemver.MustParse(bStr)
	c1, c2 := *csemver.New(aStr), *csemver.New(bStr)

	t.Logf("=== Concurrent Compare Stress (%d workers x %d ops) ===", workers, compareOpsPerWorker)
	runConcurrent("Compare / kaiiak/version", compareOpsPerWorker, func(_ int) {
		for i := 0; i < compareOpsPerWorker; i++ {
			if k1.Compare(k2) >= 0 {
				t.Error("bad compare")
				return
			}
		}
	})
	runConcurrent("Compare / hashicorp/go-version", compareOpsPerWorker, func(_ int) {
		for i := 0; i < compareOpsPerWorker; i++ {
			if h1.Compare(h2) >= 0 {
				t.Error("bad compare")
				return
			}
		}
	})
	runConcurrent("Compare / Masterminds/semver", compareOpsPerWorker, func(_ int) {
		for i := 0; i < compareOpsPerWorker; i++ {
			if m1.Compare(m2) >= 0 {
				t.Error("bad compare")
				return
			}
		}
	})
	runConcurrent("Compare / coreos/go-semver", compareOpsPerWorker, func(_ int) {
		for i := 0; i < compareOpsPerWorker; i++ {
			if c1.Compare(c2) >= 0 {
				t.Error("bad compare")
				return
			}
		}
	})
	runConcurrent("Compare / x/mod/semver", compareOpsPerWorker, func(_ int) {
		for i := 0; i < compareOpsPerWorker; i++ {
			if xsemver.Compare("v"+aStr, "v"+bStr) >= 0 {
				t.Error("bad compare")
				return
			}
		}
	})

	const expr = ">= 1.0.0, < 2.0.0, != 1.5.0"
	const target = "1.8.4"
	kc, kv := version.MustParseConstraints(expr), version.MustParse(target)
	hc, _ := hversion.NewConstraint(expr)
	hv := hversion.Must(hversion.NewVersion(target))
	mc, _ := msemver.NewConstraint(expr)
	mv := msemver.MustParse(target)

	t.Logf("=== Concurrent ConstraintCheck Stress (%d workers x %d ops) ===", workers, checkOpsPerWorker)
	runConcurrent("Check / kaiiak/version", checkOpsPerWorker, func(_ int) {
		for i := 0; i < checkOpsPerWorker; i++ {
			if !kc.Check(kv) {
				t.Error("expected match")
				return
			}
		}
	})
	runConcurrent("Check / hashicorp/go-version", checkOpsPerWorker, func(_ int) {
		for i := 0; i < checkOpsPerWorker; i++ {
			if !hc.Check(hv) {
				t.Error("expected match")
				return
			}
		}
	})
	runConcurrent("Check / Masterminds/semver", checkOpsPerWorker, func(_ int) {
		for i := 0; i < checkOpsPerWorker; i++ {
			if !mc.Check(mv) {
				t.Error("expected match")
				return
			}
		}
	})

	const parseExpr = ">= 1.0.0, < 2.0.0, != 1.5.0"
	cParseOps := parseOpsPerWorker / 2
	t.Logf("=== Concurrent ConstraintParse Stress (%d workers x %d ops) ===", workers, cParseOps)
	runConcurrent("ConstraintParse / kaiiak/version", cParseOps, func(_ int) {
		for i := 0; i < cParseOps; i++ {
			if _, err := version.ParseConstraints(parseExpr); err != nil {
				t.Error(err)
				return
			}
		}
	})
	runConcurrent("ConstraintParse / hashicorp/go-version", cParseOps, func(_ int) {
		for i := 0; i < cParseOps; i++ {
			if _, err := hversion.NewConstraint(parseExpr); err != nil {
				t.Error(err)
				return
			}
		}
	})
	runConcurrent("ConstraintParse / Masterminds/semver", cParseOps, func(_ int) {
		for i := 0; i < cParseOps; i++ {
			if _, err := msemver.NewConstraint(parseExpr); err != nil {
				t.Error(err)
				return
			}
		}
	})

	sortRounds := 200
	if testing.Short() {
		sortRounds = 20
	}
	sortCorpus := generateStrictSemVerCorpus(202601, 500)
	kBase := make([]*version.Version, len(sortCorpus))
	hBase := make([]*hversion.Version, len(sortCorpus))
	mBase := make([]*msemver.Version, len(sortCorpus))
	for i, s := range sortCorpus {
		kBase[i] = version.MustParse(s)
		hBase[i] = hversion.Must(hversion.NewVersion(s))
		mBase[i] = msemver.MustParse(s)
	}
	t.Logf("=== Concurrent Sort(500) Stress (%d workers x %d ops) ===", workers, sortRounds)
	runConcurrent("Sort500 / kaiiak/version", sortRounds, func(_ int) {
		buf := make([]*version.Version, len(kBase))
		for i := 0; i < sortRounds; i++ {
			copy(buf, kBase)
			version.Sort(buf)
		}
	})
	runConcurrent("Sort500 / hashicorp/go-version", sortRounds, func(_ int) {
		buf := make([]*hversion.Version, len(hBase))
		for i := 0; i < sortRounds; i++ {
			copy(buf, hBase)
			sort.Sort(hversion.Collection(buf))
		}
	})
	runConcurrent("Sort500 / Masterminds/semver", sortRounds, func(_ int) {
		buf := make([]*msemver.Version, len(mBase))
		for i := 0; i < sortRounds; i++ {
			copy(buf, mBase)
			sort.Sort(msemver.Collection(buf))
		}
	})
}
