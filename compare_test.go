package version

import (
	"sort"
	"testing"
)

func TestCompareSemVerPrecedenceChain(t *testing.T) {
	// Official SemVer 2.0.0 §11 precedence order (strictly ascending).
	ordered := []string{
		"1.0.0-alpha",
		"1.0.0-alpha.1",
		"1.0.0-alpha.beta",
		"1.0.0-beta",
		"1.0.0-beta.2",
		"1.0.0-beta.11",
		"1.0.0-rc.1",
		"1.0.0",
		"1.0.0.1",
		"1.0.1",
		"1.2",
		"1.2.1",
		"1.10.0",
		"2.0.0-alpha",
		"2.0.0",
	}

	versions := make([]*Version, len(ordered))
	for i, s := range ordered {
		versions[i] = MustParse(s)
	}

	for i := 0; i < len(versions); i++ {
		if !versions[i].Equal(versions[i]) {
			t.Errorf("%s should equal itself", versions[i])
		}
		if !versions[i].LessThanOrEqual(versions[i]) || !versions[i].GreaterThanOrEqual(versions[i]) {
			t.Errorf("%s should be <= and >= itself", versions[i])
		}
		for j := i + 1; j < len(versions); j++ {
			a, b := versions[i], versions[j]
			if a.Compare(b) != -1 {
				t.Errorf("Compare(%s, %s) = %d, want -1", a, b, a.Compare(b))
			}
			if b.Compare(a) != 1 {
				t.Errorf("Compare(%s, %s) = %d, want +1", b, a, b.Compare(a))
			}
			if !a.LessThan(b) || !a.LessThanOrEqual(b) || a.GreaterThan(b) || a.GreaterThanOrEqual(b) || a.Equal(b) {
				t.Errorf("comparison predicates inconsistent for %s < %s", a, b)
			}
			if !b.GreaterThan(a) || !b.GreaterThanOrEqual(a) || b.LessThan(a) || b.LessThanOrEqual(a) {
				t.Errorf("comparison predicates inconsistent for %s > %s", b, a)
			}
		}
	}
}

func TestCompareEquivalenceAndEdgeCases(t *testing.T) {
	tests := []struct {
		a, b string
		want int
	}{
		// Missing trailing segments equal 0
		{"1", "1.0", 0},
		{"1.2", "1.2.0", 0},
		{"1.2", "1.2.0.0", 0},
		{"v1.2.0", "1.2", 0},
		{"1.2.0.1", "1.2", 1},
		{"1.2", "1.2.0.1", -1},
		{"1.2.3.4.5", "1.2.3.4.6", -1},
		{"1.2.3.4.6", "1.2.3.4.5", 1},
		{"1.2.3.4.5", "1.2.3.4", 1},
		{"1.2.3.4", "1.2.3.4.5", -1},
		{"1.2.3.4.0", "1.2.3.4", 0},

		// Build metadata is ignored in precedence
		{"1.0.0+20130313144700", "1.0.0+exp.sha.5114f85", 0},
		{"1.0.0-alpha+001", "1.0.0-alpha+002", 0},

		// Numeric vs non-numeric prerelease
		{"1.0.0-1", "1.0.0-alpha", -1},
		{"1.0.0-999", "1.0.0-a", -1},
		{"1.0.0-alpha", "1.0.0-1", 1},
		{"1.0.0-01", "1.0.0-1", 0},
		{"1.0.0-Alpha", "1.0.0-alpha", -1}, // ASCII 'A' < 'a'

		// Arbitrary precision numeric prerelease (> uint64)
		{"1.0.0-18446744073709551615", "1.0.0-18446744073709551616", -1},
		{"1.0.0-18446744073709551616", "1.0.0-18446744073709551617", -1},
		{"1.0.0-18446744073709551617", "1.0.0-18446744073709551616", 1},
		{"1.0.0-0018446744073709551616", "1.0.0-18446744073709551616", 0},
		{"1.0.0-9999999999999999999999999", "1.0.0-10000000000000000000000000", -1},
		{"1.0.0-10000000000000000000000000", "1.0.0-9999999999999999999999999", 1},

		// Prerelease vs padded release
		{"1.2-alpha", "1.2.0", -1},

		// Numeric 0 is strictly less than any non-numeric prerelease (including "-")
		{"1.0.0-0", "1.0.0--", -1},
		{"1.0.0-alpha", "1.0.0-alpha-1", -1},
	}

	for _, tc := range tests {
		got, err := CompareStrings(tc.a, tc.b)
		if err != nil {
			t.Fatalf("CompareStrings(%q, %q) error: %v", tc.a, tc.b, err)
		}
		if got != tc.want {
			t.Errorf("CompareStrings(%q, %q) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}

	if _, err := CompareStrings("bad", "1.0.0"); err == nil {
		t.Error("CompareStrings with invalid first arg should fail")
	}
	if _, err := CompareStrings("1.0.0", "bad"); err == nil {
		t.Error("CompareStrings with invalid second arg should fail")
	}
}

func TestCompareNilSafetyAndInterface(t *testing.T) {
	v := MustParse("1.0.0")
	var nilV *Version

	if Compare(nilV, nilV) != 0 {
		t.Error("Compare(nil, nil) != 0")
	}
	if Compare(nilV, v) != -1 {
		t.Error("Compare(nil, v) != -1")
	}
	if Compare(v, nilV) != 1 {
		t.Error("Compare(v, nil) != 1")
	}
	if !v.CoreEqual(v) || !nilV.CoreEqual(nilV) || v.CoreEqual(nilV) || nilV.CoreEqual(v) {
		t.Error("CoreEqual nil/self behavior incorrect")
	}
	if !MustParse("1.2.3.4.0").CoreEqual(MustParse("1.2.3.4")) || MustParse("1.2.3.4.5").CoreEqual(MustParse("1.2.3.4.6")) {
		t.Error("CoreEqual 5-segment behavior incorrect")
	}

	// Verify Comparer interface usage.
	var c Comparer = v
	if !c.GreaterThan(MustParse("0.9.9")) {
		t.Error("Comparer.GreaterThan failed")
	}
}

func TestSortCollection(t *testing.T) {
	// Edge cases: empty and single element.
	Sort(nil)
	Sort([]*Version{MustParse("1.0.0")})

	raw := []string{"1.10.0", "1.2.0", "1.2.0-rc.1", "1.2.0-alpha", "2.0", "0.1.0", "1.2.0.1"}
	vs := make([]*Version, len(raw))
	for i, s := range raw {
		vs[i] = MustParse(s)
	}
	want := []string{"0.1.0", "1.2.0-alpha", "1.2.0-rc.1", "1.2.0", "1.2.0.1", "1.10.0", "2.0"}

	Sort(vs)
	for i, w := range want {
		if vs[i].String() != w {
			t.Errorf("Sort[%d] = %q, want %q", i, vs[i].String(), w)
		}
	}

	// Verify sort.Interface implementation on Collection directly.
	col := make(Collection, len(raw))
	for i, s := range raw {
		col[i] = MustParse(s)
	}
	sort.Sort(col)
	for i, w := range want {
		if col[i].String() != w {
			t.Errorf("Collection[%d] = %q, want %q", i, col[i].String(), w)
		}
	}

	// Verify worst-case depth=0 heapSort fallback in introSort.
	big := make([]*Version, 32)
	for i := range big {
		big[i] = MustParse("1.0." + string(rune('0'+(31-i)%10)))
	}
	big[0] = MustParse("9.0.0")
	big[1] = MustParse("2.0.0")
	big[2] = MustParse("0.0.1")
	introSort(big, 0)
	for i := 1; i < len(big); i++ {
		if big[i-1].GreaterThan(big[i]) {
			t.Fatalf("heapSort fallback failed at %d: %s > %s", i, big[i-1], big[i])
		}
	}
}
