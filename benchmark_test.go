package version

import (
	"fmt"
	"math/rand"
	"testing"
)

func BenchmarkLexer(b *testing.B) {
	cases := []struct {
		name  string
		input string
	}{
		{"Simple", "1.2.3"},
		{"FullSemVer", "v1.2.3-alpha.1+exp.sha.5114f85"},
		{"ComplexConstraint", ">= v1.0.0-alpha.1, < 2.0.0, != 1.5.0 || ~> 3.2.1 || ^4.0.0"},
	}

	for _, tc := range cases {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			b.SetBytes(int64(len(tc.input)))
			for i := 0; i < b.N; i++ {
				_ = Tokenize(tc.input)
			}
		})
	}

	b.Run("StreamNextToken", func(b *testing.B) {
		input := "v1.2.3-alpha.1+exp.sha.5114f85"
		b.ReportAllocs()
		b.SetBytes(int64(len(input)))
		for i := 0; i < b.N; i++ {
			l := NewLexer(input)
			for l.NextToken().Type != TokenEOF {
			}
		}
	})
}

func BenchmarkParse(b *testing.B) {
	cases := []struct {
		name   string
		input  string
		strict bool
		valid  bool
	}{
		{"Simple", "1.2.3", false, true},
		{"VPrefix", "v1.2.3", false, true},
		{"LooseMultiSegment", "1.2.3.4", false, true},
		{"FullSemVer", "v1.2.3-alpha.1+exp.sha.5114f85", false, true},
		{"StrictSemVer", "1.2.3-alpha.1+exp.sha.5114f85", true, true},
		{"InvalidInput", "1.2.3-alpha..1", false, false},
	}

	for _, tc := range cases {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			b.SetBytes(int64(len(tc.input)))
			for i := 0; i < b.N; i++ {
				var err error
				if tc.strict {
					_, err = ParseStrict(tc.input)
				} else {
					_, err = Parse(tc.input)
				}
				if tc.valid && err != nil {
					b.Fatal(err)
				}
				if !tc.valid && err == nil {
					b.Fatal("expected error")
				}
			}
		})
	}
}

func BenchmarkCompare(b *testing.B) {
	cases := []struct {
		name string
		a, b *Version
	}{
		{"Equal", MustParse("1.2.3"), MustParse("1.2.3")},
		{"CoreDiff", MustParse("1.2.3"), MustParse("1.2.4")},
		{"MultiSegment", MustParse("1.2"), MustParse("1.2.0.1")},
		{"PrereleaseNumeric", MustParse("1.2.3-beta.2+build.1"), MustParse("1.2.3-beta.11+build.2")},
		{"PrereleaseAlpha", MustParse("1.2.3-alpha.beta.1"), MustParse("1.2.3-alpha.gamma.1")},
		{"HugePrerelease", MustParse("1.0.0-18446744073709551616"), MustParse("1.0.0-18446744073709551617")},
	}

	for _, tc := range cases {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				_ = tc.a.Compare(tc.b)
			}
		})
	}
}

func BenchmarkSort(b *testing.B) {
	for _, size := range []int{100, 1000, 10000} {
		b.Run(fmt.Sprintf("N=%d", size), func(b *testing.B) {
			rng := rand.New(rand.NewSource(42))
			base := make([]*Version, size)
			for i := range base {
				s := fmt.Sprintf("%d.%d.%d", rng.Intn(20), rng.Intn(50), rng.Intn(100))
				if rng.Intn(4) == 0 {
					s += fmt.Sprintf("-rc.%d", rng.Intn(20))
				}
				base[i] = MustParse(s)
			}
			work := make([]*Version, size)
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				copy(work, base)
				Sort(work)
			}
		})
	}
}

func BenchmarkConstraintsParse(b *testing.B) {
	cases := []struct {
		name string
		expr string
	}{
		{"Simple", ">= 1.2.3"},
		{"RangeAndNot", ">= 1.0.0, < 2.0.0, != 1.5.0"},
		{"Pessimistic", "~> 1.2.3"},
		{"ComplexOrAnd", ">= 1.0.0, < 2.0.0, != 1.5.0 || ~> 3.2 || ^4.1.0 || 5.2.*"},
	}

	for _, tc := range cases {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			b.SetBytes(int64(len(tc.expr)))
			for i := 0; i < b.N; i++ {
				if _, err := ParseConstraints(tc.expr); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func BenchmarkConstraintsCheck(b *testing.B) {
	v := MustParse("1.8.4")
	cases := []struct {
		name string
		cs   *Constraints
	}{
		{"SimpleRange", MustParseConstraints(">= 1.0.0, < 2.0.0")},
		{"Pessimistic", MustParseConstraints("~> 1.2")},
		{"Tilde", MustParseConstraints("~1.8.0")},
		{"Caret", MustParseConstraints("^1.2.3")},
		{"Wildcard", MustParseConstraints("1.8.*")},
		{"ComplexOrAnd", MustParseConstraints(">= 1.0.0, < 2.0.0, != 1.5.0 || ~> 3.2 || ^4.1.0")},
	}

	for _, tc := range cases {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				_ = tc.cs.Check(v)
			}
		})
	}
}

func BenchmarkParallel(b *testing.B) {
	b.Run("Parse", func(b *testing.B) {
		b.ReportAllocs()
		b.RunParallel(func(pb *testing.PB) {
			for pb.Next() {
				if _, err := Parse("v1.2.3-alpha.1+build.42"); err != nil {
					b.Error(err)
				}
			}
		})
	})

	b.Run("Compare", func(b *testing.B) {
		v1 := MustParse("1.2.3-beta.2+build.1")
		v2 := MustParse("1.2.3-beta.11+build.2")
		b.ReportAllocs()
		b.RunParallel(func(pb *testing.PB) {
			for pb.Next() {
				_ = v1.Compare(v2)
			}
		})
	})

	b.Run("ConstraintsCheck", func(b *testing.B) {
		cs := MustParseConstraints(">= 1.0.0, < 2.0.0, != 1.5.0 || ~> 3.2")
		v := MustParse("1.8.4")
		b.ReportAllocs()
		b.RunParallel(func(pb *testing.PB) {
			for pb.Next() {
				_ = cs.Check(v)
			}
		})
	})
}
