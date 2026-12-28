package version

import (
	"bytes"
	"encoding/json"
	"errors"
	"math"
	"strconv"
	"strings"
	"testing"
)

func TestEdgeCasesNilAndZeroValues(t *testing.T) {
	// NewParser(nil, ...) must not panic and should behave like an empty input stream.
	p := NewParser(nil, LooseOptions())
	if _, err := p.ParseVersion(); !errors.Is(err, ErrEmptyInput) {
		t.Fatalf("NewParser(nil).ParseVersion() err = %v, want ErrEmptyInput", err)
	}
	// Reusing an exhausted parser must return ErrEmptyInput cleanly.
	p2 := NewParser(NewLexer("1.2.3"), LooseOptions())
	if v, err := p2.ParseVersion(); err != nil || v.String() != "1.2.3" {
		t.Fatalf("first ParseVersion() = (%v, %v)", v, err)
	}
	if _, err := p2.ParseVersion(); !errors.Is(err, ErrEmptyInput) {
		t.Fatalf("second ParseVersion() err = %v, want ErrEmptyInput", err)
	}

	// Nil receiver UnmarshalText must return ErrNilReceiver rather than panicking.
	var nilV *Version
	if err := nilV.UnmarshalText([]byte("1.2.3")); !errors.Is(err, ErrNilReceiver) {
		t.Fatalf("(*Version)(nil).UnmarshalText() = %v, want ErrNilReceiver", err)
	}
	var nilCS *Constraints
	if err := nilCS.UnmarshalText([]byte(">= 1.0")); !errors.Is(err, ErrNilReceiver) {
		t.Fatalf("(*Constraints)(nil).UnmarshalText() = %v, want ErrNilReceiver", err)
	}

	// Manually constructed Constraint with nil Version must never panic on Check.
	target := MustParse("1.2.3")
	for _, op := range []Operator{
		OpEqual, OpNotEqual, OpLessThan, OpLessThanOrEqual,
		OpGreaterThan, OpGreaterThanOrEqual, OpPessimistic, OpTilde, OpCaret,
	} {
		c := Constraint{Op: op}
		if c.Check(target) {
			t.Errorf("Constraint{Op:%s, Version:nil}.Check(%s) = true, want false", op, target)
		}
	}
	// Bare wildcard with nil Version is valid and matches non-prerelease versions.
	if !(Constraint{Op: OpWildcard}).Check(target) {
		t.Error("Constraint{Op:OpWildcard}.Check(1.2.3) should be true")
	}
	if (Constraint{Op: OpNotWildcard}).Check(target) {
		t.Error("Constraint{Op:OpNotWildcard}.Check(1.2.3) should be false")
	}

	// Zero-value &Version{} safety and reuse via UnmarshalText.
	var zeroV Version
	if zeroV.String() != "" || zeroV.Core().String() != "" {
		t.Errorf("zero Version unexpected string: %q", zeroV.String())
	}
	if err := zeroV.UnmarshalText([]byte("1.2.3.4.5")); err != nil || zeroV.SegmentCount() != 5 {
		t.Fatalf("UnmarshalText 5-seg failed: %v", err)
	}
	// Overwrite 5-segment version with 2-segment version; segBuf must rebind cleanly.
	if err := zeroV.UnmarshalText([]byte("2.3")); err != nil || zeroV.String() != "2.3" || !zeroV.Equal(MustParse("2.3.0")) {
		t.Fatalf("UnmarshalText overwrite 5->2 failed: %v %q", err, zeroV.String())
	}
}

func TestEdgeCasesNumericBoundaries(t *testing.T) {
	maxStr := strconv.FormatUint(math.MaxUint64, 10) // "18446744073709551615" (20 digits)
	overStr := "18446744073709551616"                // MaxUint64 + 1

	// Exact MaxUint64 core segment is valid in both loose and strict modes.
	vMax, err := ParseStrict(maxStr + ".0.0")
	if err != nil || vMax.Major() != math.MaxUint64 {
		t.Fatalf("ParseStrict(MaxUint64.0.0) = (%v, %v)", vMax, err)
	}
	// MaxUint64 + 1 overflows.
	if _, err := Parse(overStr + ".0.0"); !errors.Is(err, ErrOverflow) {
		t.Fatalf("Parse(MaxUint64+1) err = %v, want ErrOverflow", err)
	}

	// >19 digits with leading zeros that still fit in uint64 (loose mode only).
	paddedOne := strings.Repeat("0", 25) + "1"
	vPad, err := Parse(paddedOne + ".0.0")
	if err != nil || vPad.Major() != 1 || vPad.String() != "1.0.0" {
		t.Fatalf("Parse(000...001.0.0) = (%v, %v)", vPad, err)
	}
	if _, err := ParseStrict(paddedOne + ".0.0"); !errors.Is(err, ErrSyntax) {
		t.Fatalf("ParseStrict(000...001.0.0) err = %v, want ErrSyntax", err)
	}

	// Prerelease numeric boundaries: MaxUint64 vs MaxUint64+1 vs padded zeros.
	pMax := MustParse("1.0.0-" + maxStr)
	pOver := MustParse("1.0.0-" + overStr)
	pPaddedOver := MustParse("1.0.0-00000" + overStr)
	pSmall := MustParse("1.0.0-1")
	pZeroPadded := MustParse("1.0.0-" + strings.Repeat("0", 30))

	if !pMax.LessThan(pOver) || !pSmall.LessThan(pOver) || !pOver.Equal(pPaddedOver) {
		t.Fatal("huge numeric prerelease comparisons inconsistent")
	}
	if !pZeroPadded.Equal(MustParse("1.0.0-0")) {
		t.Fatal("30-zero prerelease should equal 1.0.0-0")
	}
	// Empty PrereleaseIdent trimLeadingZeros safety.
	if trimLeadingZeros("") != "" {
		t.Fatal("trimLeadingZeros(\"\") != \"\"")
	}
}

func TestEdgeCasesInvalidEncodingsControlCharsAndOperators(t *testing.T) {
	badVersions := []struct {
		name     string
		input    string
		sentinel error
	}{
		{"NUL byte prefix", "\x001.2.3", ErrLexical},
		{"NUL byte suffix", "1.2.3\x00", ErrLexical},
		{"UTF-8 BOM prefix", "\uFEFF1.2.3", ErrLexical},
		{"NBSP space", "\u00A01.2.3", ErrLexical},
		{"Full-width space", "\u30001.2.3", ErrLexical},
		{"Vertical tab", "\v1.2.3", ErrLexical},
		{"Form feed", "\f1.2.3", ErrLexical},
		{"Invalid UTF-8 bytes", string([]byte{0xff, 0xfe, '1', '.', '0'}), ErrLexical},
		{"Negative major", "-1.2.3", ErrSyntax},
		{"Leading plus", "+1.2.3", ErrSyntax},
		{"Negative minor", "1.-2.3", ErrSyntax},
		{"Negative patch", "1.2.-3", ErrSyntax},
		{"Strict 00.0.0", "00.0.0", ErrSyntax},
	}

	for _, tc := range badVersions {
		t.Run("Version/"+tc.name, func(t *testing.T) {
			var err error
			if tc.name == "Strict 00.0.0" {
				_, err = ParseStrict(tc.input)
			} else {
				_, err = Parse(tc.input)
			}
			if !errors.Is(err, tc.sentinel) {
				t.Errorf("Parse(%q) err = %v, want sentinel %v", tc.input, err, tc.sentinel)
			}
		})
	}

	badConstraints := []struct {
		input    string
		sentinel error
	}{
		{">= = 1.0", ErrSyntax},
		{"== = 1.0", ErrSyntax},
		{"=== 1.0", ErrSyntax},
		{"~>> 1.0", ErrSyntax},
		{"~~ 1.0", ErrSyntax},
		{"^^ 1.0", ErrSyntax},
		{"1.0 ||| 2.0", ErrLexical},
		{"1.0,,,,2.0", ErrSyntax},
		{"1.0 || || 2.0", ErrSyntax},
		{"1.2., < 2.0", ErrSyntax},
		{"v*", ErrSyntax},
		{"vx", ErrSyntax},
		{"-1.0.0", ErrSyntax},
		{"+1.0.0", ErrSyntax},
		{"\uFEFF>= 1.0", ErrLexical},
	}

	for _, tc := range badConstraints {
		t.Run("Constraint/"+tc.input, func(t *testing.T) {
			if c, err := ParseConstraints(tc.input); err == nil {
				t.Errorf("ParseConstraints(%q) succeeded with %q, want error", tc.input, c)
			} else if !errors.Is(err, tc.sentinel) {
				t.Errorf("ParseConstraints(%q) err = %v, want sentinel %v", tc.input, err, tc.sentinel)
			}
		})
	}
}

func TestEdgeCasesZeroRangesAndSortDegenerates(t *testing.T) {
	// Zero-version boundary behavior for ~>, ~, ^, *.
	zeroCases := []struct {
		expr string
		pass []string
		fail []string
	}{
		{"~> 0", []string{"0.0.0", "0.9.9"}, []string{"1.0.0"}},
		{"~> 0.0", []string{"0.0.0", "0.9.9"}, []string{"1.0.0"}},
		{"~> 0.0.0", []string{"0.0.0", "0.0.9"}, []string{"0.1.0"}},
		{"~0", []string{"0.0.0", "0.9.9"}, []string{"1.0.0"}},
		{"~0.0", []string{"0.0.0", "0.0.9"}, []string{"0.1.0"}},
		{"~0.0.0", []string{"0.0.0", "0.0.9"}, []string{"0.1.0"}},
		{"^0", []string{"0.0.0", "0.9.9"}, []string{"1.0.0"}},
		{"^0.0", []string{"0.0.0", "0.0.9"}, []string{"0.1.0"}},
		{"^0.0.0", []string{"0.0.0"}, []string{"0.0.1"}},
		{"0.*", []string{"0.0.0", "0.9.9"}, []string{"1.0.0"}},
		{"0.0.*", []string{"0.0.0", "0.0.9"}, []string{"0.1.0"}},
		{"0.0.0.*", []string{"0.0.0", "0.0.0.9"}, []string{"0.0.1"}},
	}
	for _, tc := range zeroCases {
		cs := MustParseConstraints(tc.expr)
		for _, v := range tc.pass {
			if !cs.Check(MustParse(v)) {
				t.Errorf("%q should match %s", tc.expr, v)
			}
		}
		for _, v := range tc.fail {
			if cs.Check(MustParse(v)) {
				t.Errorf("%q should NOT match %s", tc.expr, v)
			}
		}
	}

	// Degenerate Sort inputs: all-equal (metadata variants), all-nil, mixed-nil, reverse-sorted, organ-pipe.
	t.Run("SortAllEqual", func(t *testing.T) {
		const n = 2000
		vs := make([]*Version, n)
		for i := range vs {
			vs[i] = MustParse("1.0.0+build." + strconv.Itoa(i))
		}
		Sort(vs)
		for i := 1; i < n; i++ {
			if !vs[i-1].Equal(vs[i]) {
				t.Fatalf("all-equal sort corrupted at %d", i)
			}
		}
	})

	t.Run("SortAllNilAndMixedNil", func(t *testing.T) {
		allNil := make([]*Version, 64)
		Sort(allNil)
		for i, v := range allNil {
			if v != nil {
				t.Fatalf("allNil[%d] != nil", i)
			}
		}

		mixed := make([]*Version, 64)
		for i := 0; i < 64; i++ {
			if i%3 == 0 {
				mixed[i] = nil
			} else {
				mixed[i] = MustParse("1.0." + strconv.Itoa(64-i))
			}
		}
		Sort(mixed)
		for i := 1; i < len(mixed); i++ {
			if Compare(mixed[i-1], mixed[i]) > 0 {
				t.Fatalf("mixed nil sort order broken at %d: %v > %v", i, mixed[i-1], mixed[i])
			}
		}
	})

	t.Run("SortReverseAndOrganPipe", func(t *testing.T) {
		const n = 500
		rev := make([]*Version, n)
		pipe := make([]*Version, n)
		for i := 0; i < n; i++ {
			rev[i] = MustParse("1.0." + strconv.Itoa(n-i))
			if i < n/2 {
				pipe[i] = MustParse("1.0." + strconv.Itoa(i))
			} else {
				pipe[i] = MustParse("1.0." + strconv.Itoa(n-i))
			}
		}
		Sort(rev)
		Sort(pipe)
		for i := 1; i < n; i++ {
			if rev[i-1].GreaterThan(rev[i]) {
				t.Fatalf("reverse sort failed at %d", i)
			}
			if pipe[i-1].GreaterThan(pipe[i]) {
				t.Fatalf("organ-pipe sort failed at %d", i)
			}
		}
	})
}

// TestEdgeCasesThirdPartyCorpus verifies tricky real-world cases drawn from the test
// suites of hashicorp/go-version, Masterminds/semver/v3, coreos/go-semver, and golang.org/x/mod/semver.
func TestEdgeCasesThirdPartyCorpus(t *testing.T) {
	// Strict-valid SemVer 2.0.0 cases (including >MaxInt32, MaxInt64, hyphenated negative-like prerelease, long metadata).
	strictValid := []string{
		"1.2.3-alpha.-1",
		"1.2.3+test.01",
		"1.2.0-x.Y.0+metadata-width-hyphen",
		"1.2.0-7.Y.0",
		"1.2.2147483648",
		"1.2147483648.3",
		"2147483648.3.0",
		"1.4.9223372036854775807",
		"1.2.3+meta-pre.sha.256a",
		"1.2.3+al-pha.1Phe70CgWe050H9K1mJwRUqTNQXZRERwLOEg37wpXUb4JgzgaD5YkL52ABnoyiE",
	}
	for _, s := range strictValid {
		if _, err := ParseStrict(s); err != nil {
			t.Errorf("ParseStrict(%q) unexpected error: %v", s, err)
		}
	}

	// Loose-valid but strict-invalid cases (Docker CalVer, single-segment CalVer, Go pseudo-version, v-prefix partial).
	looseOnly := []string{
		"17.03.0-ce",
		"20221209-update-renovatejson-v4",
		"v2.3.5-20161202202307-sha.e8fc5e5",
		"v1-alpha.beta.gamma",
		"v1-pre",
		"v1+meta",
		"v1-pre+meta",
		"v1.2-pre",
		"v1.2+meta",
		"v1.2-pre+meta",
	}
	for _, s := range looseOnly {
		if _, err := Parse(s); err != nil {
			t.Errorf("Parse(%q) unexpected error: %v", s, err)
		}
		if _, err := ParseStrict(s); err == nil {
			t.Errorf("ParseStrict(%q) succeeded, want error", s)
		}
	}

	// Invalid inputs from third-party suites (hex literal, underscores, variation selector emoji, leading newline, dangling hyphen).
	invalidBoth := []string{
		"0x1.3.4",
		"1.2.3x",
		"0.88.0-11_e4e5dcabb",
		"0.88.0+11_e4e5dcabb",
		"1.2.3-foo☃︎",
		"1.2.3+foo☃︎",
		"\n1.2",
		"\nv1.2",
		"foo1.2.3",
		"1.2.beta",
		"1.21.beta",
		"1.0-",
		"v1.0.3-",
	}
	for _, s := range invalidBoth {
		if _, err := Parse(s); err == nil {
			t.Errorf("Parse(%q) succeeded, want error", s)
		}
	}

	// Ordering subtleties from Masterminds/semver, coreos/go-semver, hashicorp/go-version, and x/mod/semver.
	orderPairs := [][2]string{
		{"0.0.0-foo", "0.0.0"},
		{"1.0.0-beta.4", "1.0.0-beta.-2"},  // numeric 4 < alphanumeric "-2"
		{"1.0.0-beta.-2", "1.0.0-beta.-3"}, // ASCII "-2" < "-3"
		{"1.0.0-beta.5", "1.0.0-beta.-3"},  // numeric 5 < alphanumeric "-3"
		{"1.2.3-5", "1.2.3-5-foo"},         // numeric < alphanumeric
		{"1.2.3-5-Foo", "1.2.3-5-foo"},     // ASCII 'F' < 'f'
		{"1.2.3-a.b.c.5.d.100", "1.2.3-a.b.c.10.d.5"},
		{"1.2.3-rc.2", "1.2.3-rc.1-1-1hash"}, // numeric 2 < alphanumeric "1-1-1hash"
		{"v3.2-rc.2", "v3.2-rc.1-1-g123"},
		{"7.43.0-SNAPSHOT.99", "7.43.0-SNAPSHOT.103"},
		{"7.43.0-SNAPSHOT.103", "7.43.0-SNAPSHOT.BAR"},
		{"7.43.0-SNAPSHOT.BAR", "7.43.0-SNAPSHOT.FOO"},
		{"v1.2.3-456", "v1.2.3-456.789"},
		{"v1.2.3-456.789", "v1.2.3-456-789"},
		{"v1.2.3-456-789", "v1.2.3-456a"},
		{"v1.2.3-456a", "v1.2.3-pre"},
		{"v1.2.3-pre", "v1.2.3-pre.1"},
		{"v1.2.3-pre.1", "v1.2.3-zzz"},
		{"v1.2.3-zzz", "v1.2.3"},
	}
	for _, pair := range orderPairs {
		a, b := MustParse(pair[0]), MustParse(pair[1])
		if !a.LessThan(b) || !b.GreaterThan(a) {
			t.Errorf("expected %s < %s (got cmp=%d)", a, b, a.Compare(b))
		}
	}

	// Prerelease and 4-segment constraint subtleties from hashicorp/go-version & Masterminds/semver.
	constraintCases := []struct {
		expr string
		ver  string
		want bool
	}{
		{"~> 1.0.9.5", "1.0.9.5.0", true},
		{"~> 1.0.9.5", "1.0.9.5.1", true},
		{"~> 1.0.9.5", "1.0.9.6", true},
		{"~> 1.0.9.5", "1.0.9.4", false},
		{"~> 1.0.9.5", "1.0.10.0", false},
		{"<= 2.1.0-a", "2.0.0", true},
		{">= 2.1.0-a", "2.1.0", true},
		{">= 2.1.0-a", "2.1.0-beta", true},
		{">= 2.1.0-a", "2.1.1-beta", false},
		{"<0", "0.0.0-alpha", false},
		{"<0-z", "0.0.0-alpha", true},
		{">=0-0", "0.0.0-alpha", true},
		{">=0.0.0-0", "0.0.0-alpha", true},
	}
	for _, tc := range constraintCases {
		cs := MustParseConstraints(tc.expr)
		if got := cs.Check(MustParse(tc.ver)); got != tc.want {
			t.Errorf("Constraints(%q).Check(%q) = %v, want %v", tc.expr, tc.ver, got, tc.want)
		}
	}

	// Out-of-bounds constraint number from hashicorp/go-version.
	if _, err := ParseConstraints("11387778780781445675529500000000000000000"); !errors.Is(err, ErrOverflow) {
		t.Errorf("expected ErrOverflow for huge constraint number, got %v", err)
	}
}

func TestEdgeCasesMultiWildcardAndHyphenRanges(t *testing.T) {
	// Multi-segment trailing wildcards & hyphen ranges.
	cases := []struct {
		expr string
		ver  string
		want bool
	}{
		{"*.*.*", "1.2.3", true},
		{"x.x.x", "9.8.7", true},
		{"!= *.*.*", "1.0.0", false},
		{"0.x.x", "0.5.1", true},
		{"0.x.x", "1.2.3", false},
		{"1.x.x", "1.0.0", true},
		{"1.x.x", "1.9.9", true},
		{"1.x.x", "2.0.0", false},
		{"1.*.*", "1.4.2", true},
		{"!= 1.*.*", "1.4.2", false},
		{"!= 1.*.*", "2.0.0", true},

		// Hyphen ranges: "<lower> - <upper>" => ">= <lower>, <= <upper>"
		{"1.0.0 - 2.0.0", "0.9.9", false},
		{"1.0.0 - 2.0.0", "1.0.0", true},
		{"1.0.0 - 2.0.0", "1.5.0", true},
		{"1.0.0 - 2.0.0", "2.0.0", true},
		{"1.0.0 - 2.0.0", "2.0.1", false},
		{"1.0.0 - 2.0.0", "1.5.0-alpha", false},
		{"1.0.0-alpha.1 - 1.0.0-rc.1", "1.0.0-beta.2", true},
		{"1.0.0-alpha.1 - 1.0.0-rc.1", "1.0.0", false},
		{"1.0.0 - 2.0.0, != 1.5.0", "1.5.0", false},
		{"1.0.0 - 2.0.0, != 1.5.0", "1.6.0", true},
		{"1.0.0 - 2.0.0 || 3.0.0 - 4.0.0", "2.5.0", false},
		{"1.0.0 - 2.0.0 || 3.0.0 - 4.0.0", "3.5.0", true},
		// No space around '-': prerelease, NOT hyphen range.
		{"1.1-3", "1.1.0-3", true},
		{"1.1-3", "1.1.0", false},
	}

	for _, tc := range cases {
		cs, err := ParseConstraints(tc.expr)
		if err != nil {
			t.Fatalf("ParseConstraints(%q) unexpected error: %v", tc.expr, err)
		}
		if got := cs.Check(MustParse(tc.ver)); got != tc.want {
			t.Errorf("Constraints(%q).Check(%q) = %v, want %v", tc.expr, tc.ver, got, tc.want)
		}
	}

	// Invalid multi-wildcard and hyphen-range forms.
	invalid := []struct {
		expr     string
		sentinel error
	}{
		{"1.*.", ErrSyntax},
		{"*.", ErrSyntax},
		{"1.*.@ ", ErrLexical},
		{"1.*.2", ErrSyntax},
		{"1.x.2", ErrSyntax},
		{"*.1", ErrSyntax},
		{"1.0.0 -", ErrSyntax},
		{"1.0.0 -2.0.0", ErrSyntax},
		{"1.0.0 - ", ErrSyntax},
		{"1.0.0 - bad", ErrSyntax},
		{"1.0.0 - 2.0.0a", ErrSyntax},
		{"1.0.0 - 2.0.0@", ErrLexical},
		{">= 1.0.0 - 2.0.0", ErrSyntax},
		{"1.* - 2.0.0", ErrSyntax},
		{"1.0.0 - 2.*", ErrSyntax},
		{"1.0.0 - 2.0.0 - 3.0.0", ErrSyntax},
	}
	for _, tc := range invalid {
		if cs, err := ParseConstraints(tc.expr); err == nil {
			t.Errorf("ParseConstraints(%q) succeeded with %q, want error", tc.expr, cs)
		} else if !errors.Is(err, tc.sentinel) {
			t.Errorf("ParseConstraints(%q) err = %v, want sentinel %v", tc.expr, err, tc.sentinel)
		}
	}
}

func TestEdgeCasesJSONEncoding(t *testing.T) {
	// JSON null on pointer & value fields.
	var vp *Version
	if err := json.Unmarshal([]byte("null"), &vp); err != nil || vp != nil {
		t.Fatalf("json.Unmarshal(null, *Version) = (%v, %v)", vp, err)
	}
	// JSON wrong type and empty string.
	var v Version
	if err := json.Unmarshal([]byte("123"), &v); err == nil {
		t.Error("expected error unmarshaling JSON number into Version")
	}
	if err := json.Unmarshal([]byte(`""`), &v); !errors.Is(err, ErrEmptyInput) {
		t.Errorf("expected ErrEmptyInput unmarshaling empty JSON string, got %v", err)
	}

	// Constraints JSON encoding with SetEscapeHTML(false) preserves '<' and '>'.
	cs := MustParseConstraints(">= 1.0.0, < 2.0.0")
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(cs); err != nil {
		t.Fatalf("json.Encoder.Encode failed: %v", err)
	}
	if got := strings.TrimSpace(buf.String()); got != `">= 1.0.0, < 2.0.0"` {
		t.Errorf("encoded constraints = %s, want %q", got, `">= 1.0.0, < 2.0.0"`)
	}
	var decoded Constraints
	if err := json.Unmarshal(buf.Bytes(), &decoded); err != nil || decoded.String() != cs.String() {
		t.Fatalf("round-trip decoded = (%q, %v)", decoded.String(), err)
	}
}

// TestEdgeCasesReviewRegressions covers the 5 PR review findings:
//  1. Value-copy safety of Version (no self-referencing segBuf slice).
//  2. Manually constructed range Constraints compute upper bounds on demand.
//  3. Constraints.Groups() returns a true deep copy isolated from mutation.
//  4. Whitespace-only version strings return ErrEmptyInput consistently with ParseConstraints.
//  5. Deep 5+ segment upper-bound comparisons when segBuf matches and extraSegs differs.
func TestEdgeCasesReviewRegressions(t *testing.T) {
	// 1. Version value-copy safety (both <=4 segments and 5+ segments).
	v1 := MustParse("1.2.3-alpha.1+build.1")
	vCopy := *v1
	if err := v1.UnmarshalText([]byte("9.8.7")); err != nil {
		t.Fatalf("v1.UnmarshalText failed: %v", err)
	}
	if vCopy.String() != "1.2.3-alpha.1+build.1" || vCopy.Major() != 1 || !vCopy.Equal(MustParse("1.2.3-alpha.1")) {
		t.Fatalf("value copy corrupted after mutating original: str=%q major=%d", vCopy.String(), vCopy.Major())
	}

	v5 := MustParse("1.2.3.4.5")
	v5Copy := *v5
	if err := v5.UnmarshalText([]byte("9.9.9.9.9")); err != nil {
		t.Fatalf("v5.UnmarshalText failed: %v", err)
	}
	if v5Copy.String() != "1.2.3.4.5" || !v5Copy.Equal(MustParse("1.2.3.4.5")) {
		t.Fatalf("5-segment value copy corrupted: %q", v5Copy.String())
	}

	// 2. Manually constructed range Constraints must enforce upper bounds.
	manualRangeCases := []struct {
		c    Constraint
		pass string
		fail string
	}{
		{Constraint{Op: OpPessimistic, Version: MustParse("1.2")}, "1.9.0", "2.0.0"},
		{Constraint{Op: OpPessimistic, Version: MustParse("1.2.3")}, "1.2.9", "1.3.0"},
		{Constraint{Op: OpTilde, Version: MustParse("1.2.3")}, "1.2.9", "1.3.0"},
		{Constraint{Op: OpCaret, Version: MustParse("1.2.3")}, "1.9.9", "2.0.0"},
		{Constraint{Op: OpCaret, Version: MustParse("0.2.3")}, "0.2.9", "0.3.0"},
		{Constraint{Op: OpWildcard, Version: MustParse("1.2")}, "1.2.9", "1.3.0"},
		{Constraint{Op: OpNotWildcard, Version: MustParse("1.2")}, "1.3.0", "1.2.5"},
	}
	for _, tc := range manualRangeCases {
		if !tc.c.Check(MustParse(tc.pass)) {
			t.Errorf("manual %s should match %s", tc.c, tc.pass)
		}
		if tc.c.Check(MustParse(tc.fail)) {
			t.Errorf("manual %s must NOT match %s", tc.c, tc.fail)
		}
	}

	// 3. Groups() returns a true deep copy: mutating Version or slices cannot affect original Constraints.
	orig := MustParseConstraints("~> 1.2.3.4.5.6-rc.1+meta.1")
	groups := orig.Groups()
	if err := groups[0][0].Version.UnmarshalText([]byte("9.9.9")); err != nil {
		t.Fatalf("mutating copy failed: %v", err)
	}
	if !orig.Check(MustParse("1.2.3.4.5.7")) || orig.Check(MustParse("1.2.3.4.6.0")) {
		t.Fatal("mutating Groups() copy corrupted original Constraints")
	}
	if orig.Groups()[0][0].Version.String() != "1.2.3.4.5.6-rc.1+meta.1" {
		t.Fatalf("original Constraints Version mutated: %q", orig.Groups()[0][0].Version.String())
	}
	// Verify clone of nil *Version returns nil cleanly.
	if MustParseConstraints("*").Groups()[0][0].Version != nil {
		t.Fatal("wildcard '*' Group Version should remain nil")
	}

	// 4. Whitespace-only input returns ErrEmptyInput for both Parse and ParseStrict;
	// leading whitespace before a version still returns ErrSyntax.
	for _, ws := range []string{" ", "   ", "\t\r\n"} {
		if _, err := Parse(ws); !errors.Is(err, ErrEmptyInput) {
			t.Errorf("Parse(%q) err = %v, want ErrEmptyInput", ws, err)
		}
		if _, err := ParseStrict(ws); !errors.Is(err, ErrEmptyInput) {
			t.Errorf("ParseStrict(%q) err = %v, want ErrEmptyInput", ws, err)
		}
	}
	if _, err := Parse(" 1.2.3"); !errors.Is(err, ErrSyntax) {
		t.Errorf("Parse(\" 1.2.3\") err = %v, want ErrSyntax", err)
	}

	// 5. belowUpper when v.segBuf == c.upperBuf and v.extraSegs != nil.
	cUpper := MustParseConstraints("~> 1.2.3")
	if cUpper.Check(MustParse("1.3.0.0.1")) {
		t.Error("~> 1.2.3 must reject 1.3.0.0.1")
	}
	if cUpper.Check(MustParse("1.3.0.0.0")) {
		t.Error("~> 1.2.3 must reject 1.3.0.0.0")
	}
	if !cUpper.Check(MustParse("1.2.9.9.9")) {
		t.Error("~> 1.2.3 should match 1.2.9.9.9")
	}

	// 6. Mutating a Constraint copy's Op or Version recomputes upper bounds accurately.
	mutCopy := MustParseConstraints("~> 1.2").Groups()[0][0]
	mutCopy.Op = OpTilde // ~> 1.2 (< 2.0) changed to ~1.2 (< 1.3)
	if !mutCopy.Check(MustParse("1.2.9")) || mutCopy.Check(MustParse("1.3.0")) {
		t.Fatal("mutating copied Constraint.Op kept stale upper bound")
	}
	if err := mutCopy.Version.UnmarshalText([]byte("3.4")); err != nil {
		t.Fatalf("mutCopy.Version.UnmarshalText failed: %v", err)
	}
	if !mutCopy.Check(MustParse("3.4.5")) || mutCopy.Check(MustParse("3.5.0")) || mutCopy.Check(MustParse("1.2.5")) {
		t.Fatal("mutating copied Constraint.Version kept stale upper bound")
	}

	// 7. Strict SemVer wildcard segment count enforcement (<= 3 total segments).
	for _, okExpr := range []string{"*", "*.*.*", "1.*", "1.x.x", "1.2.*", "!= 1.2.x"} {
		if _, err := ParseConstraintsWithOptions(okExpr, StrictOptions()); err != nil {
			t.Errorf("Strict ParseConstraints(%q) unexpected error: %v", okExpr, err)
		}
	}
	for _, badExpr := range []string{"*.*.*.*", "1.2.3.*", "1.2.x.x", "1.2.3.4.*"} {
		if _, err := ParseConstraintsWithOptions(badExpr, StrictOptions()); !errors.Is(err, ErrSyntax) {
			t.Errorf("Strict ParseConstraints(%q) err = %v, want ErrSyntax", badExpr, err)
		}
		if _, err := ParseConstraints(badExpr); err != nil {
			t.Errorf("Loose ParseConstraints(%q) unexpected error: %v", badExpr, err)
		}
	}

	// 8. JSON marshaling of non-addressable value fields (Version, Constraints) & nil pointers.
	type valueStruct struct {
		V    Version      `json:"v"`
		C    Constraints  `json:"c"`
		NilV *Version     `json:"nil_v"`
		NilC *Constraints `json:"nil_c"`
	}
	valPayload := valueStruct{
		V: *MustParse("1.2.3-rc.1"),
		C: *MustParseConstraints(">= 1.0.0, < 2.0.0"),
	}
	var jbuf bytes.Buffer
	enc := json.NewEncoder(&jbuf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(valPayload); err != nil {
		t.Fatalf("Encode valueStruct failed: %v", err)
	}
	wantJSON := `{"v":"1.2.3-rc.1","c":">= 1.0.0, < 2.0.0","nil_v":null,"nil_c":null}`
	if got := strings.TrimSpace(jbuf.String()); got != wantJSON {
		t.Fatalf("valueStruct JSON = %s, want %s", got, wantJSON)
	}
	var decodedVal valueStruct
	if err := json.Unmarshal(jbuf.Bytes(), &decodedVal); err != nil {
		t.Fatalf("Unmarshal valueStruct failed: %v", err)
	}
	if !decodedVal.V.Equal(MustParse("1.2.3-rc.1")) || decodedVal.C.String() != ">= 1.0.0, < 2.0.0" || decodedVal.NilV != nil || decodedVal.NilC != nil {
		t.Fatalf("round-trip valueStruct mismatch: %+v", decodedVal)
	}

	// 9. Tokenize caps initial allocation on large single-token inputs.
	largeSpaces := strings.Repeat(" ", 1<<20) // 1 MiB -> only 2 tokens (SPACE + EOF)
	toks := Tokenize(largeSpaces)
	if len(toks) != 2 || cap(toks) > 64 {
		t.Fatalf("Tokenize(1MiB spaces): len=%d cap=%d, want len=2 cap<=64", len(toks), cap(toks))
	}

	// 10. Wildcard lower bound includes prereleases of the lower core version when prereleases are permitted.
	preWild := MustParseConstraints("1.2.*, >= 1.2.0-alpha.1")
	if !preWild.Check(MustParse("1.2.0-beta.1")) || preWild.Check(MustParse("1.2.0-alpha.0")) {
		t.Fatal("1.2.*, >= 1.2.0-alpha.1 failed on lower-bound prereleases")
	}
	incPre := CheckOptions{IncludePrerelease: true}
	w12 := MustParseConstraints("1.2.*")
	if !w12.CheckWithOptions(MustParse("1.2.0-alpha"), incPre) ||
		!w12.CheckWithOptions(MustParse("1.2.1-alpha"), incPre) ||
		w12.CheckWithOptions(MustParse("1.3.0-alpha"), incPre) ||
		w12.CheckWithOptions(MustParse("1.1.9"), incPre) {
		t.Fatal("1.2.* with IncludePrerelease failed on boundary prereleases")
	}
	nw12 := MustParseConstraints("!= 1.2.*")
	if nw12.CheckWithOptions(MustParse("1.2.0-alpha"), incPre) || !nw12.CheckWithOptions(MustParse("1.3.0-alpha"), incPre) {
		t.Fatal("!= 1.2.* with IncludePrerelease failed on boundary prereleases")
	}

	// 11. Strict mode rejects a 4th segment immediately at the 3rd dot without scanning remaining segments.
	hugeStrict := "1.2.3." + strings.Repeat("4.", 50000) + "5"
	if _, err := ParseStrict(hugeStrict); !errors.Is(err, ErrSyntax) {
		t.Fatalf("ParseStrict(50000+ segments) err = %v, want ErrSyntax", err)
	} else {
		var perr *ParseError
		if !errors.As(err, &perr) || perr.Pos != 5 {
			t.Fatalf("ParseStrict(50000+ segments) pos = %d, want 5", perr.Pos)
		}
	}
	hugeWild := "*.*.*." + strings.Repeat("*.", 50000) + "*"
	if _, err := ParseConstraintsWithOptions(hugeWild, StrictOptions()); !errors.Is(err, ErrSyntax) {
		t.Fatalf("Strict ParseConstraints(50000+ wildcards) err = %v, want ErrSyntax", err)
	} else {
		var perr *ParseError
		if !errors.As(err, &perr) || perr.Pos != 5 {
			t.Fatalf("Strict ParseConstraints(50000+ wildcards) pos = %d, want 5", perr.Pos)
		}
	}

	// 12. Constraints.Original() excludes tokens already consumed from an external Lexer.
	extLex := NewLexer("prefix >= 1.0, < 2.0")
	_ = extLex.NextToken() // consume "prefix"
	extCS, err := NewParser(extLex, LooseOptions()).ParseConstraints()
	if err != nil {
		t.Fatalf("ParseConstraints after pre-consumed token failed: %v", err)
	}
	if extCS.Original() != " >= 1.0, < 2.0" {
		t.Fatalf("extCS.Original() = %q, want %q", extCS.Original(), " >= 1.0, < 2.0")
	}

	// 13. Zero-value &Version{} in manual Constraint must never lose upper bounds or match arbitrarily.
	zeroVer := &Version{}
	probeVer := MustParse("9.9.9")
	for _, op := range []Operator{
		OpEqual, OpNotEqual, OpLessThan, OpLessThanOrEqual,
		OpGreaterThan, OpGreaterThanOrEqual, OpPessimistic, OpTilde, OpCaret,
		OpWildcard, OpNotWildcard,
	} {
		c := Constraint{Op: op, Version: zeroVer}
		if c.Check(probeVer) || c.Check(MustParse("0.0.0")) {
			t.Errorf("Constraint{Op:%s, Version:&Version{}}.Check should return false", op)
		}
	}

	// 14. Trailing zero extra segments are normalized so Compare/CoreEqual/Check stay O(1) without quadratic rescans.
	manyZeros := MustParse("1.2.3.4." + strings.Repeat("0.", 20000) + "0")
	if len(manyZeros.extraSegs) != 0 {
		t.Fatalf("expected extraSegs to trim trailing zeros, got len=%d", len(manyZeros.extraSegs))
	}
	if manyZeros.SegmentCount() != 20005 || !manyZeros.Equal(MustParse("1.2.3.4")) || !manyZeros.CoreEqual(MustParse("1.2.3.4")) {
		t.Fatal("normalized trailing-zero version broke SegmentCount/Equal/CoreEqual")
	}
	// Verify String(), Segments(), Core(), and range bounds preserve explicit trailing zeros.
	vTrail := MustParse("1.2.3.4.0.5.0.0")
	if vTrail.String() != "1.2.3.4.0.5.0.0" || vTrail.Core().String() != "1.2.3.4.0.5.0.0" {
		t.Fatalf("trailing zero String/Core mismatch: %q / %q", vTrail.String(), vTrail.Core().String())
	}
	if len(vTrail.Segments()) != 8 || vTrail.Segments()[5] != 5 || vTrail.Segments()[7] != 0 {
		t.Fatalf("vTrail.Segments() = %v", vTrail.Segments())
	}
	// Multi-growth extraSegs (8 non-zero segments) and CoreEqual on equal-length extraSegs.
	v8a := MustParse("1.2.3.4.5.6.7.8")
	v8b := MustParse("1.2.3.4.5.6.7.8-rc.1")
	v8c := MustParse("1.2.3.4.5.6.7.9")
	if !v8a.CoreEqual(v8b) || v8a.CoreEqual(v8c) || !v8a.LessThan(v8c) {
		t.Fatal("8-segment CoreEqual/Compare failed")
	}
	if !MustParse("1.2.3.4.5.6").LessThan(v8a) || !v8a.GreaterThan(MustParse("1.2.3.4.5.6")) {
		t.Fatal("different-length extraSegs Compare failed")
	}
	// Range constraints with trailing zero extra segments: ~> 1.2.3.4.0.0 => < 1.2.3.4.1, ^0.0.0.0.0.0 => < 0.0.0.0.0.1.
	cTrailPess := MustParseConstraints("~> 1.2.3.4.0.0")
	if !cTrailPess.Check(MustParse("1.2.3.4.0.9")) || cTrailPess.Check(MustParse("1.2.3.4.1.0")) {
		t.Fatal("~> 1.2.3.4.0.0 range check failed")
	}
	cTrailCaret := MustParseConstraints("^0.0.0.0.0.0")
	if !cTrailCaret.Check(MustParse("0.0.0.0.0.0")) || cTrailCaret.Check(MustParse("0.0.0.0.0.1")) {
		t.Fatal("^0.0.0.0.0.0 range check failed")
	}
	// Repeated constraint check against 20,000-zero version completes rapidly (no quadratic scan).
	manyConstraints := MustParseConstraints(strings.Repeat(">= 1.0.0, ", 500) + "< 2.0.0")
	if !manyConstraints.Check(manyZeros) {
		t.Fatal("manyConstraints should match 1.2.3.4.0...0")
	}

	// 15. Huge numeric PrereleaseIdent preserves comparison order after JSON round-trip.
	bigIdent := MustParse("1.0.0-18446744073709551616").PrereleaseIdents()[0]
	smallIdent := MustParse("1.0.0-2").PrereleaseIdents()[0]
	rawIdentJSON, err := json.Marshal(bigIdent)
	if err != nil {
		t.Fatalf("json.Marshal(PrereleaseIdent) failed: %v", err)
	}
	var roundTrippedIdent PrereleaseIdent
	if err := json.Unmarshal(rawIdentJSON, &roundTrippedIdent); err != nil {
		t.Fatalf("json.Unmarshal(PrereleaseIdent) failed: %v", err)
	}
	if roundTrippedIdent.Compare(smallIdent) <= 0 || smallIdent.Compare(roundTrippedIdent) >= 0 {
		t.Fatalf("JSON round-tripped huge PrereleaseIdent reversed comparison: %d / %d",
			roundTrippedIdent.Compare(smallIdent), smallIdent.Compare(roundTrippedIdent))
	}
	// Manually constructed numeric PrereleaseIdent with Num left at 0 also compares accurately.
	manualBig := PrereleaseIdent{Raw: "42", IsNumeric: true}
	if manualBig.Compare(smallIdent) <= 0 {
		t.Fatal("manual PrereleaseIdent{Raw:\"42\", IsNumeric:true} should be > 2")
	}

	// 16. Manually constructed wildcard Constraints format round-trippable strings (stripping prerelease/metadata, handling zero Version).
	wPre := Constraint{Op: OpWildcard, Version: MustParse("1.2-alpha.1+build.5")}
	if wPre.String() != "1.2.*" {
		t.Fatalf("manual OpWildcard with prerelease String() = %q, want %q", wPre.String(), "1.2.*")
	}
	if _, err := ParseConstraints(wPre.String()); err != nil {
		t.Fatalf("ParseConstraints(%q) failed: %v", wPre.String(), err)
	}
	nwPre := Constraint{Op: OpNotWildcard, Version: MustParse("1.2-alpha.1+build.5")}
	if nwPre.String() != "!= 1.2.*" {
		t.Fatalf("manual OpNotWildcard with prerelease String() = %q, want %q", nwPre.String(), "!= 1.2.*")
	}
	if _, err := ParseConstraints(nwPre.String()); err != nil {
		t.Fatalf("ParseConstraints(%q) failed: %v", nwPre.String(), err)
	}
	if got := (Constraint{Op: OpWildcard, Version: &Version{}}).String(); got != "" {
		t.Fatalf("manual OpWildcard with zero Version String() = %q, want \"\"", got)
	}
	if got := (Constraint{Op: OpNotWildcard, Version: &Version{}}).String(); got != "!=" {
		t.Fatalf("manual OpNotWildcard with zero Version String() = %q, want \"!=\"", got)
	}
	if got := (Constraint{Op: OpGreaterThan, Version: &Version{}}).String(); got != ">" {
		t.Fatalf("manual OpGreaterThan with zero Version String() = %q, want \">\"", got)
	}

	// 17. Zero-value candidate &Version{} must never match any constraint (including *, = 0.0.0, < 1.0.0, != 1.0.0).
	for _, expr := range []string{"*", "= 0.0.0", "< 1.0.0", ">= 0.0.0", "!= 1.0.0"} {
		cs := MustParseConstraints(expr)
		if cs.Check(zeroVer) || cs.CheckWithOptions(zeroVer, incPre) {
			t.Errorf("Constraints(%q).Check(&Version{}) = true, want false", expr)
		}
		single := cs.Groups()[0][0]
		if single.Check(zeroVer) || single.CheckWithOptions(zeroVer, incPre) {
			t.Errorf("Constraint(%q).Check(&Version{}) = true, want false", expr)
		}
	}

	// 18. Manually constructed wildcard with a prerelease Version must not opt into prereleases by default.
	if wPre.Check(MustParse("1.2.0-beta")) {
		t.Fatal("manual OpWildcard with prerelease Version must reject 1.2.0-beta under default Check")
	}
	if !wPre.Check(MustParse("1.2.5")) || wPre.Check(MustParse("1.3.0")) {
		t.Fatal("manual OpWildcard with prerelease Version failed on stable versions")
	}
	if !wPre.CheckWithOptions(MustParse("1.2.0-beta"), incPre) {
		t.Fatal("manual OpWildcard should match 1.2.0-beta with IncludePrerelease")
	}
	if nwPre.Check(MustParse("1.2.0-beta")) {
		t.Fatal("manual OpNotWildcard with prerelease Version must reject 1.2.0-beta under default Check")
	}
	if nwPre.Check(MustParse("1.2.5")) || !nwPre.Check(MustParse("1.3.0")) {
		t.Fatal("manual OpNotWildcard with prerelease Version failed on stable versions")
	}
	if nwPre.CheckWithOptions(MustParse("1.2.0-beta"), incPre) || !nwPre.CheckWithOptions(MustParse("1.3.0-beta"), incPre) {
		t.Fatal("manual OpNotWildcard failed with IncludePrerelease")
	}

	// 19. Long leading-zero numeric prerelease identifiers pre-trim at parse time (no repeated O(L) scan).
	longZeroPre := MustParse("1.0.0-" + strings.Repeat("0", 50000) + "0")
	if !longZeroPre.Equal(MustParse("1.0.0-0")) || !longZeroPre.LessThan(MustParse("1.0.0-1")) {
		t.Fatal("50,000-zero prerelease comparison failed")
	}
	if !longZeroPre.PrereleaseIdents()[0].hasExactNum() {
		t.Fatal("expected parsed all-zero prerelease ident to use O(1) exact numeric fast path")
	}
	longOverPre := MustParse("1.0.0-" + strings.Repeat("0", 50000) + "18446744073709551616")
	if !longOverPre.Equal(MustParse("1.0.0-18446744073709551616")) || !longOverPre.GreaterThan(MustParse("1.0.0-2")) {
		t.Fatal("50,000-leading-zero overflow prerelease comparison failed")
	}
	if got := longOverPre.PrereleaseIdents()[0].normalizedNumeric(); got != "18446744073709551616" {
		t.Fatalf("expected pre-trimmed normalizedNumeric(), got %q", got)
	}
	// Repeated constraint checks against long leading-zero prereleases stay O(1) per check.
	manyPreConstraints := MustParseConstraints(strings.Repeat(">= 1.0.0-0, ", 500) + "< 1.0.0-z")
	if !manyPreConstraints.Check(longZeroPre) || !manyPreConstraints.Check(longOverPre) {
		t.Fatal("manyPreConstraints should match both longZeroPre and longOverPre")
	}
	// JSON round-trip of leading-zero overflow PrereleaseIdent remains accurate.
	rawPadJSON, err := json.Marshal(longOverPre.PrereleaseIdents()[0])
	if err != nil {
		t.Fatalf("json.Marshal(longOverPre ident) failed: %v", err)
	}
	var rtPadIdent PrereleaseIdent
	if err := json.Unmarshal(rawPadJSON, &rtPadIdent); err != nil {
		t.Fatalf("json.Unmarshal(longOverPre ident) failed: %v", err)
	}
	if rtPadIdent.Compare(smallIdent) <= 0 {
		t.Fatal("JSON round-tripped leading-zero overflow ident should remain > 2")
	}

	// 20. Reusing a PrereleaseIdent target across json.Unmarshal (and manual Raw edits) must not leak stale normNum/Num.
	reused := MustParse("1.0.0-00").PrereleaseIdents()[0]
	if err := json.Unmarshal([]byte(`{"Raw":"18446744073709551616","IsNumeric":true,"Num":0}`), &reused); err != nil {
		t.Fatalf("reused UnmarshalJSON(overflow) failed: %v", err)
	}
	if reused.Compare(smallIdent) <= 0 || smallIdent.Compare(reused) >= 0 {
		t.Fatal("reused PrereleaseIdent after unmarshaling overflow over \"00\" compared incorrectly")
	}
	reusedNum := MustParse("1.0.0-5").PrereleaseIdents()[0]
	if err := json.Unmarshal([]byte(`{"Raw":"18446744073709551616","IsNumeric":true}`), &reusedNum); err != nil {
		t.Fatalf("reused UnmarshalJSON(omitted Num) failed: %v", err)
	}
	if reusedNum.Num != 0 || reusedNum.Compare(smallIdent) <= 0 {
		t.Fatal("reused PrereleaseIdent retained stale Num when omitted in JSON")
	}
	reusedPad := MustParse("1.0.0-0018446744073709551616").PrereleaseIdents()[0]
	if err := json.Unmarshal([]byte(`{"Raw":"9999999999999999999999","IsNumeric":true,"Num":0}`), &reusedPad); err != nil {
		t.Fatalf("reusedPad UnmarshalJSON failed: %v", err)
	}
	if reusedPad.Compare(bigIdent) <= 0 {
		t.Fatal("reusedPad retained stale normNum from previous value")
	}
	if err := json.Unmarshal([]byte(`{"Raw":"alpha","IsNumeric":false,"Num":99}`), &reusedPad); err != nil || reusedPad.IsNumeric || reusedPad.Raw != "alpha" || reusedPad.Num != 0 {
		t.Fatalf("reusedPad UnmarshalJSON(alpha) failed: %+v %v", reusedPad, err)
	}
	// Contradictory IsNumeric/Raw combinations in JSON must be rejected with ErrSyntax.
	for _, badJSON := range []string{
		`{"Raw":"","IsNumeric":true}`,
		`{"Raw":"1a","IsNumeric":true,"Num":5}`,
		`{"Raw":"123","IsNumeric":false}`,
	} {
		if err := json.Unmarshal([]byte(badJSON), &reusedPad); !errors.Is(err, ErrSyntax) {
			t.Errorf("UnmarshalJSON(%s) err = %v, want ErrSyntax", badJSON, err)
		}
	}
	if err := json.Unmarshal([]byte(`{"Num":"not-a-number"}`), &reusedPad); err == nil {
		t.Fatal("expected error for invalid field type in PrereleaseIdent JSON")
	}
	// Manual Raw mutation without JSON invalidates both normNum and non-zero Num via normSrc check.
	mutIdent := MustParse("1.0.0-00").PrereleaseIdents()[0]
	mutIdent.Raw = "18446744073709551616"
	if mutIdent.Compare(smallIdent) <= 0 {
		t.Fatal("manual Raw mutation on \"00\" ident used stale normNum")
	}
	mutNonZero := MustParse("1.0.0-5").PrereleaseIdents()[0]
	mutNonZero.Raw = "100"
	ident20 := MustParse("1.0.0-20").PrereleaseIdents()[0]
	if mutNonZero.Compare(ident20) <= 0 || ident20.Compare(mutNonZero) >= 0 {
		t.Fatal("manual Raw mutation on \"5\" ident used stale non-zero Num")
	}
	mutNonZero.Raw = "18446744073709551616"
	if mutNonZero.Compare(ident20) <= 0 {
		t.Fatal("manual Raw mutation to overflow used stale non-zero Num")
	}
	// Manually constructed corrupt non-digit ident with IsNumeric:true falls back to non-numeric ordering.
	corrupt := PrereleaseIdent{Raw: "1a", IsNumeric: true}
	if smallIdent.Compare(corrupt) >= 0 || corrupt.Compare(smallIdent) <= 0 || corrupt.Compare(PrereleaseIdent{Raw: "2a"}) >= 0 {
		t.Fatal("corrupt manual PrereleaseIdent{Raw:\"1a\", IsNumeric:true} broke weak ordering")
	}

	// 21. Non-zero leading-zero prerelease (000...0001) compared against overflowing & manual numeric idents stays O(1) and 0-alloc.
	longOnePre := MustParse("1.0.0-" + strings.Repeat("0", 50000) + "1")
	if !longOnePre.LessThan(longOverPre) || !longOverPre.GreaterThan(longOnePre) {
		t.Fatal("000...0001 vs overflow prerelease failed")
	}
	manyOverConstraints := MustParseConstraints(strings.Repeat("< 1.0.0-18446744073709551616, ", 500) + ">= 1.0.0-0")
	if !manyOverConstraints.Check(longOnePre) {
		t.Fatal("manyOverConstraints should match 1.0.0-000...0001")
	}
	// Exact-vs-manual numeric string comparison branches (<, ==, >).
	manual42 := PrereleaseIdent{Raw: "42", IsNumeric: true}
	if MustParse("1.0.0-42").PrereleaseIdents()[0].Compare(manual42) != 0 ||
		MustParse("1.0.0-50").PrereleaseIdents()[0].Compare(manual42) <= 0 ||
		MustParse("1.0.0-10").PrereleaseIdents()[0].Compare(manual42) >= 0 {
		t.Fatal("exact-vs-manual PrereleaseIdent comparisons failed")
	}

	// 22. Zero heap allocations when comparing normal numeric prereleases against huge overflowing prereleases.
	huge50k := MustParse("1.0.0-" + strings.Repeat("9", 50000))
	vNormal1 := MustParse("1.0.0-1")
	cHuge := MustParseConstraints("< 1.0.0-" + strings.Repeat("9", 50000))
	if allocs := testing.AllocsPerRun(100, func() {
		if vNormal1.Compare(huge50k) >= 0 {
			t.Fatal("expected 1.0.0-1 < huge50k")
		}
		if !cHuge.Check(vNormal1) {
			t.Fatal("expected cHuge to match 1.0.0-1")
		}
	}); allocs != 0 {
		t.Fatalf("huge prerelease Compare/Check allocated %.1f allocs/op, want 0", allocs)
	}

	// 23. Mutating exported Num does not corrupt Compare (Raw remains canonical source of truth).
	mutatedNum := MustParse("1.0.0-5").PrereleaseIdents()[0]
	mutatedNum.Num = 100
	if mutatedNum.Compare(ident20) >= 0 || ident20.Compare(mutatedNum) <= 0 {
		t.Fatal("mutating PrereleaseIdent.Num corrupted comparison against 20")
	}
	if mutatedNum.Compare(PrereleaseIdent{Raw: "5", IsNumeric: true}) != 0 {
		t.Fatal("mutating PrereleaseIdent.Num broke equality against manual \"5\"")
	}

	// 24. Empty PrereleaseIdent{Raw:"", IsNumeric:true} preserves strict weak ordering and transitivity.
	zeroParsed := MustParse("1.0.0-0").PrereleaseIdents()[0]
	zeroManual := PrereleaseIdent{Raw: "0", IsNumeric: true}
	emptyNumeric := PrereleaseIdent{Raw: "", IsNumeric: true}
	emptyNonNumeric := PrereleaseIdent{Raw: "", IsNumeric: false}
	alphaIdent := PrereleaseIdent{Raw: "a", IsNumeric: false}
	if zeroParsed.Compare(zeroManual) != 0 {
		t.Fatal("zeroParsed should equal zeroManual")
	}
	if zeroParsed.Compare(emptyNumeric) >= 0 || emptyNumeric.Compare(zeroParsed) <= 0 {
		t.Fatal("numeric 0 must be strictly less than empty Raw ident")
	}
	if zeroManual.Compare(emptyNumeric) >= 0 || emptyNumeric.Compare(zeroManual) <= 0 {
		t.Fatal("manual numeric 0 must be strictly less than empty Raw ident (transitivity)")
	}
	if emptyNumeric.Compare(emptyNonNumeric) != 0 || emptyNumeric.Compare(alphaIdent) >= 0 {
		t.Fatal("empty Raw ident should compare identically to empty non-numeric string")
	}

	// 25. Resetting Lexer and reusing an attached Parser resyncs lookahead cleanly without panicking.
	resetLex := NewLexer("v1.2.3-rc.1")
	resetParser := NewParser(resetLex, LooseOptions())
	resetLex.Reset()
	if v, err := resetParser.ParseVersion(); err != nil || v.String() != "1.2.3-rc.1" {
		t.Fatalf("ParseVersion after immediate Lexer.Reset() = (%v, %v)", v, err)
	}
	resetLex.Reset()
	if v, err := resetParser.ParseVersion(); err != nil || v.String() != "1.2.3-rc.1" {
		t.Fatalf("ParseVersion after post-EOF Lexer.Reset() = (%v, %v)", v, err)
	}
	resetCLex := NewLexer("  >= 1.0, < 2.0")
	resetCParser := NewParser(resetCLex, LooseOptions())
	resetCLex.Reset()
	if cs, err := resetCParser.ParseConstraints(); err != nil || !cs.Check(MustParse("1.5.0")) || cs.Original() != "  >= 1.0, < 2.0" {
		t.Fatalf("ParseConstraints after immediate Lexer.Reset() failed: (%v, %v)", cs, err)
	}
	resetCLex.Reset()
	if cs, err := resetCParser.ParseConstraints(); err != nil || !cs.Check(MustParse("1.5.0")) {
		t.Fatalf("ParseConstraints after post-EOF Lexer.Reset() failed: (%v, %v)", cs, err)
	}

	// 26. Non-numeric PrereleaseIdent.UnmarshalJSON validates SemVer [0-9A-Za-z-]+ syntax.
	for _, badNonNumJSON := range []string{
		`{"Raw":"","IsNumeric":false}`,
		`{"Raw":"a.b","IsNumeric":false}`,
		`{"Raw":"a_b","IsNumeric":false}`,
		`{"Raw":"a b","IsNumeric":false}`,
		`{"Raw":"foo☃︎","IsNumeric":false}`,
	} {
		var tmp PrereleaseIdent
		if err := json.Unmarshal([]byte(badNonNumJSON), &tmp); !errors.Is(err, ErrSyntax) {
			t.Errorf("UnmarshalJSON(%s) err = %v, want ErrSyntax", badNonNumJSON, err)
		}
	}
	var validNonNum PrereleaseIdent
	if err := json.Unmarshal([]byte(`{"Raw":"alpha-1","IsNumeric":false}`), &validNonNum); err != nil || validNonNum.Raw != "alpha-1" || validNonNum.IsNumeric {
		t.Fatalf("UnmarshalJSON(alpha-1) = (%+v, %v)", validNonNum, err)
	}

	// 27. Manual mutations of Raw or IsNumeric keep Compare strictly consistent with Raw.
	mutAlphaToNum := MustParse("1.0.0-alpha").PrereleaseIdents()[0]
	mutAlphaToNum.Raw = "10"
	if mutAlphaToNum.Compare(smallIdent) <= 0 || mutAlphaToNum.Compare(PrereleaseIdent{Raw: "10", IsNumeric: true}) != 0 {
		t.Fatal("mutating alphanumeric Raw to \"10\" failed numeric comparison")
	}
	mutAlphaFlipFlag := MustParse("1.0.0-alpha").PrereleaseIdents()[0]
	mutAlphaFlipFlag.IsNumeric = true
	if mutAlphaFlipFlag.Compare(smallIdent) <= 0 || mutAlphaFlipFlag.Compare(PrereleaseIdent{Raw: "beta"}) >= 0 {
		t.Fatal("mutating IsNumeric=true on \"alpha\" broke non-numeric ordering")
	}
	mutNumToAlpha := MustParse("1.0.0-5").PrereleaseIdents()[0]
	mutNumToAlpha.Raw = "alpha"
	if mutNumToAlpha.Compare(ident20) <= 0 || mutNumToAlpha.Compare(PrereleaseIdent{Raw: "beta"}) >= 0 {
		t.Fatal("mutating numeric Raw to \"alpha\" broke non-numeric ordering")
	}
	if (PrereleaseIdent{Raw: "10"}).Compare(PrereleaseIdent{Raw: "2"}) <= 0 {
		t.Fatal("manual all-digit idents without IsNumeric=true should still compare numerically")
	}

	// 28. Illegal character immediately after '-' in hyphen range returns ErrLexical.
	for _, expr := range []string{"1.0.0 -@", "1.0.0 -中文"} {
		if _, err := ParseConstraints(expr); !errors.Is(err, ErrLexical) {
			t.Errorf("ParseConstraints(%q) err = %v, want ErrLexical", expr, err)
		}
	}

	// 29. Segment count cap prevents int32 segLen overflow.
	origMaxSegs := maxVersionSegments
	maxVersionSegments = 5
	defer func() { maxVersionSegments = origMaxSegs }()
	if v, err := Parse("1.2.3.4.5"); err != nil || v.SegmentCount() != 5 {
		t.Fatalf("Parse at exact maxVersionSegments failed: (%v, %v)", v, err)
	}
	if _, err := Parse("1.2.3.4.5.6"); !errors.Is(err, ErrOverflow) {
		t.Fatalf("Parse exceeding maxVersionSegments err = %v, want ErrOverflow", err)
	}
}
