package benchmarks

import (
	"fmt"
	"math/rand"
	"sort"
	"testing"

	msemver "github.com/Masterminds/semver/v3"
	csemver "github.com/coreos/go-semver/semver"
	hversion "github.com/hashicorp/go-version"
	"github.com/kaiiak/version"
	xsemver "golang.org/x/mod/semver"
)

func BenchmarkParseSimple(b *testing.B) {
	const raw = "1.2.3"
	const rawV = "v1.2.3"

	b.Run("kaiiak/version", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			if _, err := version.Parse(raw); err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("kaiiak/version(Strict)", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			if _, err := version.ParseStrict(raw); err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("hashicorp/go-version", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			if _, err := hversion.NewVersion(raw); err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("Masterminds/semver", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			if _, err := msemver.NewVersion(raw); err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("coreos/go-semver", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			if _, err := csemver.NewVersion(raw); err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("x/mod/semver(IsValid)", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			if !xsemver.IsValid(rawV) {
				b.Fatal("invalid")
			}
		}
	})
}

func BenchmarkParseFullSemVer(b *testing.B) {
	const raw = "1.2.3-alpha.1+exp.sha.5114f85"
	const rawV = "v1.2.3-alpha.1+exp.sha.5114f85"

	b.Run("kaiiak/version", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			if _, err := version.Parse(raw); err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("kaiiak/version(Strict)", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			if _, err := version.ParseStrict(raw); err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("hashicorp/go-version", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			if _, err := hversion.NewVersion(raw); err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("Masterminds/semver", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			if _, err := msemver.NewVersion(raw); err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("coreos/go-semver", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			if _, err := csemver.NewVersion(raw); err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("x/mod/semver(IsValid)", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			if !xsemver.IsValid(rawV) {
				b.Fatal("invalid")
			}
		}
	})
}

func BenchmarkParseLoose(b *testing.B) {
	const raw = "v1.2"

	b.Run("kaiiak/version", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			if _, err := version.Parse(raw); err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("hashicorp/go-version", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			if _, err := hversion.NewVersion(raw); err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("Masterminds/semver", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			if _, err := msemver.NewVersion(raw); err != nil {
				b.Fatal(err)
			}
		}
	})
}

func BenchmarkCompareSimple(b *testing.B) {
	k1, k2 := version.MustParse("1.2.3"), version.MustParse("1.2.4")
	h1, h2 := hversion.Must(hversion.NewVersion("1.2.3")), hversion.Must(hversion.NewVersion("1.2.4"))
	m1, m2 := msemver.MustParse("1.2.3"), msemver.MustParse("1.2.4")
	c1, c2 := *csemver.New("1.2.3"), *csemver.New("1.2.4")

	b.Run("kaiiak/version", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			_ = k1.Compare(k2)
		}
	})

	b.Run("hashicorp/go-version", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			_ = h1.Compare(h2)
		}
	})

	b.Run("Masterminds/semver", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			_ = m1.Compare(m2)
		}
	})

	b.Run("coreos/go-semver", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			_ = c1.Compare(c2)
		}
	})

	b.Run("x/mod/semver", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			_ = xsemver.Compare("v1.2.3", "v1.2.4")
		}
	})
}

func BenchmarkComparePrerelease(b *testing.B) {
	const aStr = "1.2.3-beta.2+build.1"
	const bStr = "1.2.3-beta.11+build.2"

	k1, k2 := version.MustParse(aStr), version.MustParse(bStr)
	h1, h2 := hversion.Must(hversion.NewVersion(aStr)), hversion.Must(hversion.NewVersion(bStr))
	m1, m2 := msemver.MustParse(aStr), msemver.MustParse(bStr)
	c1, c2 := *csemver.New(aStr), *csemver.New(bStr)

	b.Run("kaiiak/version", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			_ = k1.Compare(k2)
		}
	})

	b.Run("hashicorp/go-version", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			_ = h1.Compare(h2)
		}
	})

	b.Run("Masterminds/semver", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			_ = m1.Compare(m2)
		}
	})

	b.Run("coreos/go-semver", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			_ = c1.Compare(c2)
		}
	})

	b.Run("x/mod/semver", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			_ = xsemver.Compare("v"+aStr, "v"+bStr)
		}
	})
}

func BenchmarkSort1000(b *testing.B) {
	const n = 1000
	rng := rand.New(rand.NewSource(42))
	raws := make([]string, n)
	for i := 0; i < n; i++ {
		s := fmt.Sprintf("%d.%d.%d", rng.Intn(20), rng.Intn(50), rng.Intn(100))
		if rng.Intn(3) == 0 {
			s += fmt.Sprintf("-rc.%d", rng.Intn(30))
		}
		raws[i] = s
	}

	b.Run("kaiiak/version", func(b *testing.B) {
		base := make([]*version.Version, n)
		for i, s := range raws {
			base[i] = version.MustParse(s)
		}
		work := make([]*version.Version, n)
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			copy(work, base)
			version.Sort(work)
		}
	})

	b.Run("hashicorp/go-version", func(b *testing.B) {
		base := make([]*hversion.Version, n)
		for i, s := range raws {
			base[i] = hversion.Must(hversion.NewVersion(s))
		}
		work := make([]*hversion.Version, n)
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			copy(work, base)
			sort.Sort(hversion.Collection(work))
		}
	})

	b.Run("Masterminds/semver", func(b *testing.B) {
		base := make([]*msemver.Version, n)
		for i, s := range raws {
			base[i] = msemver.MustParse(s)
		}
		work := make([]*msemver.Version, n)
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			copy(work, base)
			sort.Sort(msemver.Collection(work))
		}
	})

	b.Run("coreos/go-semver", func(b *testing.B) {
		base := make([]*csemver.Version, n)
		for i, s := range raws {
			base[i] = csemver.New(s)
		}
		work := make([]*csemver.Version, n)
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			copy(work, base)
			csemver.Sort(work)
		}
	})

	b.Run("x/mod/semver", func(b *testing.B) {
		base := make([]string, n)
		for i, s := range raws {
			base[i] = "v" + s
		}
		work := make([]string, n)
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			copy(work, base)
			xsemver.Sort(work)
		}
	})
}

func BenchmarkConstraintParse(b *testing.B) {
	const expr = ">= 1.0.0, < 2.0.0, != 1.5.0"

	b.Run("kaiiak/version", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			if _, err := version.ParseConstraints(expr); err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("hashicorp/go-version", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			if _, err := hversion.NewConstraint(expr); err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("Masterminds/semver", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			if _, err := msemver.NewConstraint(expr); err != nil {
				b.Fatal(err)
			}
		}
	})
}

func BenchmarkConstraintCheck(b *testing.B) {
	const expr = ">= 1.0.0, < 2.0.0, != 1.5.0"
	const target = "1.8.4"

	kc := version.MustParseConstraints(expr)
	kv := version.MustParse(target)

	hc, err := hversion.NewConstraint(expr)
	if err != nil {
		b.Fatal(err)
	}
	hv := hversion.Must(hversion.NewVersion(target))

	mc, err := msemver.NewConstraint(expr)
	if err != nil {
		b.Fatal(err)
	}
	mv := msemver.MustParse(target)

	b.Run("kaiiak/version", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			if !kc.Check(kv) {
				b.Fatal("expected match")
			}
		}
	})

	b.Run("hashicorp/go-version", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			if !hc.Check(hv) {
				b.Fatal("expected match")
			}
		}
	})

	b.Run("Masterminds/semver", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			if !mc.Check(mv) {
				b.Fatal("expected match")
			}
		}
	})
}

func BenchmarkConstraintCheckComplexOR(b *testing.B) {
	const expr = ">= 1.0.0, < 2.0.0, != 1.5.0 || ^3.2.0"
	const target = "3.4.5"

	kc := version.MustParseConstraints(expr)
	kv := version.MustParse(target)

	mc, err := msemver.NewConstraint(expr)
	if err != nil {
		b.Fatal(err)
	}
	mv := msemver.MustParse(target)

	b.Run("kaiiak/version", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			if !kc.Check(kv) {
				b.Fatal("expected match")
			}
		}
	})

	b.Run("Masterminds/semver", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			if !mc.Check(mv) {
				b.Fatal("expected match")
			}
		}
	})
}
