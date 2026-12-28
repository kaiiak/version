package version

import (
	"encoding/json"
	"errors"
	"testing"
)

func TestConstraintsEvaluation(t *testing.T) {
	tests := []struct {
		constraint string
		ver        string
		want       bool
	}{
		// Basic equality & inequality
		{"1.2.3", "1.2.3", true},
		{"1.2.3", "v1.2.3+build.1", true},
		{"1.2.3", "1.2.4", false},
		{"= 1.2", "1.2.0", true},
		{"== 1.2.0", "1.2", true},
		{"!= 1.5", "1.5.0", false},
		{"!= 1.5", "1.5.1", true},

		// Range operators
		{">= 1.0, < 2.0", "1.0.0", true},
		{">= 1.0, < 2.0", "1.9.9", true},
		{">= 1.0, < 2.0", "2.0.0", false},
		{">= 1.0, < 2.0", "0.9.9", false},
		{"> 1.0, <= 2.0, != 1.5", "1.0.0", false},
		{"> 1.0, <= 2.0, != 1.5", "1.5.0", false},
		{"> 1.0, <= 2.0, != 1.5", "2.0.0", true},

		// Pessimistic operator (~>)
		{"~> 1", "1.0.0", true},
		{"~> 1", "1.9.9", true},
		{"~> 1", "2.0.0", false},
		{"~> 1.2", "1.2.0", true},
		{"~> 1.2", "1.9.9", true},
		{"~> 1.2", "2.0.0", false},
		{"~> 1.2", "1.1.9", false},
		{"~> 1.2.3", "1.2.3", true},
		{"~> 1.2.3", "1.2.9", true},
		{"~> 1.2.3", "1.3.0", false},
		{"~> 1.2.3", "1.2.2", false},
		{"~> 1.2.3.4", "1.2.3.4", true},
		{"~> 1.2.3.4", "1.2.3.99", true},
		{"~> 1.2.3.4", "1.2.4.0", false},

		// Tilde operator (~)
		{"~1", "1.5.0", true},
		{"~1", "2.0.0", false},
		{"~1.2", "1.2.0", true},
		{"~1.2", "1.2.9", true},
		{"~1.2", "1.3.0", false},
		{"~1.2.3", "1.2.3", true},
		{"~1.2.3", "1.2.9", true},
		{"~1.2.3", "1.3.0", false},
		{"~0.2.3", "0.2.9", true},
		{"~0.2.3", "0.3.0", false},

		// Caret operator (^)
		{"^1.2.3", "1.2.3", true},
		{"^1.2.3", "1.9.9", true},
		{"^1.2.3", "2.0.0", false},
		{"^0.2.3", "0.2.3", true},
		{"^0.2.3", "0.2.9", true},
		{"^0.2.3", "0.3.0", false},
		{"^0.0.3", "0.0.3", true},
		{"^0.0.3", "0.0.4", false},
		{"^0.0.0", "0.0.0", true},
		{"^0.0.0", "0.0.1", false},
		{"^0.0", "0.0.9", true},
		{"^0.0", "0.1.0", false},
		{"^0", "0.9.9", true},
		{"^0", "1.0.0", false},

		// Wildcards
		{"*", "0.0.0", true},
		{"*", "9.9.9", true},
		{"x", "1.2.3", true},
		{"X", "1.2.3", true},
		{"1.*", "1.0.0", true},
		{"1.*", "1.9.9", true},
		{"1.*", "2.0.0", false},
		{"1.2.x", "1.2.0", true},
		{"1.2.x", "1.2.99", true},
		{"1.2.x", "1.3.0", false},
		{"v1.2.*", "1.2.5", true},
		{"!= 1.2.*", "1.1.9", true},
		{"!= 1.2.*", "1.2.0", false},
		{"!= 1.2.*", "1.2.5", false},
		{"!= 1.2.*", "1.3.0", true},
		{"!= *", "1.0.0", false},

		// Logical OR (||) and precedence with AND (,)
		{">= 1.0, < 2.0 || >= 3.0, < 4.0", "1.5.0", true},
		{">= 1.0, < 2.0 || >= 3.0, < 4.0", "2.5.0", false},
		{">= 1.0, < 2.0 || >= 3.0, < 4.0", "3.5.0", true},
		{">= 1.0, < 2.0 || >= 3.0, < 4.0", "4.0.0", false},

		// Prerelease opt-in rules (default Check)
		{">= 1.0.0, < 2.0.0", "1.5.0-alpha.1", false},
		{">= 1.0.0, < 2.0.0", "2.0.0-alpha.1", false},
		{"~> 1.2", "1.5.0-alpha.1", false},
		{"~> 1.2", "2.0.0-alpha.1", false},
		{"*", "1.0.0-alpha.1", false},
		{">= 1.2.3-alpha.1, < 2.0.0", "1.2.3-beta.1", true},
		{">= 1.2.3-alpha.1, < 2.0.0", "1.2.3-alpha.0", false},
		{">= 1.2.3-alpha.1, < 2.0.0", "1.2.3", true},
		{">= 1.2.3-alpha.1, < 2.0.0", "1.5.0-alpha.1", false},
		{">= 1.2.3-alpha.1, < 2.0.0", "2.0.0-alpha.1", false},
		{">= 1.0.0, < 2.0.0-rc.1", "2.0.0-alpha.1", true},
		{">= 1.0.0, < 2.0.0-rc.1", "2.0.0-rc.1", false},
		{">= 1.0.0, < 2.0.0-rc.1", "2.0.0", false},
		{"~> 1.2.3-alpha.1", "1.2.3-beta.2", true},
		{"~> 1.2.3-alpha.1", "1.2.4", true},
		{"~> 1.2.3-alpha.1", "1.2.4-alpha.1", false},
		{"~> 1.2.3-alpha.1", "1.3.0-alpha.1", false},
		{"= 1.2.3-alpha.1", "1.2.3-alpha.1", true},
	}

	for _, tc := range tests {
		cs, err := ParseConstraints(tc.constraint)
		if err != nil {
			t.Fatalf("ParseConstraints(%q) unexpected error: %v", tc.constraint, err)
		}
		v := MustParse(tc.ver)
		if got := cs.Check(v); got != tc.want {
			t.Errorf("Constraints(%q).Check(%q) = %v, want %v", tc.constraint, tc.ver, got, tc.want)
		}
	}
}

func TestConstraintsIncludePrereleaseOption(t *testing.T) {
	opts := CheckOptions{IncludePrerelease: true}

	// Explicit < 2.0.0 matches 1.5.0-alpha and 2.0.0-alpha when IncludePrerelease is true.
	cs := MustParseConstraints(">= 1.0.0, < 2.0.0")
	if !cs.CheckWithOptions(MustParse("1.5.0-alpha"), opts) {
		t.Error("expected 1.5.0-alpha to match >= 1.0.0, < 2.0.0 with IncludePrerelease")
	}
	if !cs.CheckWithOptions(MustParse("2.0.0-alpha"), opts) {
		t.Error("expected 2.0.0-alpha to match >= 1.0.0, < 2.0.0 with IncludePrerelease")
	}

	// Range operators (~>, ~, ^, 1.*) MUST NOT match prereleases of the exclusive upper major/minor (2.0.0-alpha).
	for _, expr := range []string{"~> 1.2", "^1.2.0", "1.*"} {
		r := MustParseConstraints(expr)
		if !r.CheckWithOptions(MustParse("1.5.0-alpha"), opts) {
			t.Errorf("%q with IncludePrerelease should match 1.5.0-alpha", expr)
		}
		if r.CheckWithOptions(MustParse("2.0.0-alpha"), opts) {
			t.Errorf("%q with IncludePrerelease must NOT match 2.0.0-alpha", expr)
		}
	}
}

func TestConstraintsUpperBoundOverflowSafety(t *testing.T) {
	// MaxUint64 = 18446744073709551615
	// ~> 1.18446744073709551615.0 carries to < 2
	c1 := MustParseConstraints("~> 1.18446744073709551615.0")
	if !c1.Check(MustParse("1.18446744073709551615.99")) {
		t.Error("expected 1.MaxUint64.99 to match")
	}
	if c1.Check(MustParse("2.0.0")) {
		t.Error("expected 2.0.0 not to match")
	}

	// ~> 18446744073709551615 is unbounded above (no uint64 exceeds MaxUint64)
	c2 := MustParseConstraints("~> 18446744073709551615")
	if !c2.Check(MustParse("18446744073709551615.999")) {
		t.Error("expected MaxUint64.999 to match")
	}
	if c2.Check(MustParse("18446744073709551614.999")) {
		t.Error("expected (MaxUint64-1).999 not to match")
	}

	// Wildcard on MaxUint64 is also unbounded above (hasUpper == false).
	c3 := MustParseConstraints("18446744073709551615.*")
	if !c3.Check(MustParse("18446744073709551615.42")) {
		t.Error("expected MaxUint64.42 to match MaxUint64.*")
	}
	if c3.Check(MustParse("18446744073709551614.42")) {
		t.Error("expected (MaxUint64-1).42 not to match MaxUint64.*")
	}

	// Carry across extraSegs -> segBuf[3]: ~> 1.2.3.4.MaxUint64.6 => < 1.2.3.5
	cCarry := MustParseConstraints("~> 1.2.3.4.18446744073709551615.6")
	if !cCarry.Check(MustParse("1.2.3.4.18446744073709551615.9")) || cCarry.Check(MustParse("1.2.3.5.0.0")) {
		t.Error("carry across extraSegs -> segBuf failed")
	}
	// Caret with leading zeros across segBuf into extraSegs: ^0.0.0.0.1 => >= 0.0.0.0.1, < 0.0.0.0.2
	cExtraCaret := MustParseConstraints("^0.0.0.0.1")
	if !cExtraCaret.Check(MustParse("0.0.0.0.1.9")) || cExtraCaret.Check(MustParse("0.0.0.0.2")) {
		t.Error("caret with non-zero extraSeg failed")
	}
}

func TestConstraintsParseErrors(t *testing.T) {
	tests := []struct {
		input    string
		wantPos  int
		sentinel error
	}{
		{"", 0, ErrEmptyInput},
		{"   \t ", 5, ErrEmptyInput},
		{">= ", 3, ErrSyntax},
		{", >= 1.0", 0, ErrSyntax},
		{">= 1.0,", 6, ErrSyntax},
		{">= 1.0, || < 2.0", 6, ErrSyntax},
		{"|| >= 1.0", 0, ErrSyntax},
		{">= 1.0 ||", 7, ErrSyntax},
		{">= 1.0 < 2.0", 7, ErrSyntax},
		{">= 1.2.3a", 8, ErrSyntax},
		{">= 1.2.*", 3, ErrSyntax},
		{"~> 1.*", 3, ErrSyntax},
		{"^1.x", 1, ErrSyntax},
		{"1.*.2", 4, ErrSyntax},
		{"1.2.*-alpha", 5, ErrSyntax},
		{"x1.2", 1, ErrSyntax},
		{"! 1.0", 0, ErrLexical},
		{">= 1.0 | < 2.0", 7, ErrLexical},
		{"~ > 1.0", 2, ErrSyntax},
		{">= 1.2.3-, < 2.0", 9, ErrSyntax},
		{">= 1.2.3+, < 2.0", 9, ErrSyntax},
		{">= 1.2.3+a+b", 10, ErrSyntax},
		{">= 1.2.3_1", 8, ErrLexical},
		{"*@", 1, ErrLexical},
		{"1.*@", 3, ErrLexical},
	}

	for _, tc := range tests {
		t.Run(tc.input, func(t *testing.T) {
			c, err := ParseConstraints(tc.input)
			if err == nil {
				t.Fatalf("ParseConstraints(%q) succeeded with %v, want error", tc.input, c)
			}
			var perr *ParseError
			if !errors.As(err, &perr) {
				t.Fatalf("ParseConstraints(%q) error type = %T, want *ParseError", tc.input, err)
			}
			if perr.Pos != tc.wantPos {
				t.Errorf("ParseConstraints(%q) offset = %d, want %d (err: %v)", tc.input, perr.Pos, tc.wantPos, err)
			}
			if !errors.Is(err, tc.sentinel) {
				t.Errorf("ParseConstraints(%q) errors.Is(..., %v) = false (err: %v)", tc.input, tc.sentinel, err)
			}
		})
	}
}

func TestConstraintsASTAndMarshaling(t *testing.T) {
	cs := MustParseConstraints("  >= v1.0, < 2.0 || ~> 3.1  ")
	if cs.Original() != "  >= v1.0, < 2.0 || ~> 3.1  " {
		t.Errorf("Original() = %q", cs.Original())
	}
	if cs.String() != ">= 1.0, < 2.0 || ~> 3.1" {
		t.Errorf("String() = %q", cs.String())
	}

	groups := cs.Groups()
	if len(groups) != 2 || len(groups[0]) != 2 || len(groups[1]) != 1 {
		t.Fatalf("unexpected Groups() shape: %#v", groups)
	}
	if groups[0][0].Op() != OpGreaterThanOrEqual || groups[0][0].Original() != ">= v1.0" || groups[0][0].Pos() != 2 {
		t.Errorf("unexpected groups[0][0]: op=%v orig=%q pos=%d", groups[0][0].Op(), groups[0][0].Original(), groups[0][0].Pos())
	}
	if !groups[1][0].Check(MustParse("3.9.0")) || groups[1][0].Check(MustParse("4.0.0")) {
		t.Error("single Constraint.Check failed")
	}
	if b, err := groups[1][0].MarshalText(); err != nil || string(b) != "~> 3.1" {
		t.Errorf("Constraint.MarshalText = (%q, %v), want (\"~> 3.1\", nil)", string(b), err)
	}

	// JSON round-trip.
	type cfg struct {
		Requires *Constraints `json:"requires"`
	}
	raw, err := json.Marshal(cfg{Requires: cs})
	if err != nil {
		t.Fatalf("json.Marshal error: %v", err)
	}
	var out cfg
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("json.Unmarshal error: %v", err)
	}
	if out.Requires.String() != cs.String() {
		t.Errorf("round-trip = %q, want %q", out.Requires.String(), cs.String())
	}

	// Nil safety and strict constraint options.
	var nilCS *Constraints
	if nilCS.Check(MustParse("1.0.0")) || nilCS.CheckWithOptions(MustParse("1.0.0"), CheckOptions{IncludePrerelease: true}) {
		t.Error("nil Constraints.Check should return false")
	}
	if cs.CheckWithOptions(nil, CheckOptions{IncludePrerelease: true}) {
		t.Error("Constraints.CheckWithOptions(nil) should return false")
	}
	// 5+ segment upper bound fallback in belowUpper.
	cDeep := MustParseConstraints("~> 1.2.3.4.5.6")
	if !cDeep.Check(MustParse("1.2.3.4.5.9")) || cDeep.Check(MustParse("1.2.3.4.6.0")) {
		t.Error("6-segment pessimistic constraint failed")
	}
	if nilCS.Groups() != nil || nilCS.Original() != "" || nilCS.String() != "" {
		t.Error("nil Constraints accessors should return zero values")
	}
	if _, err := (Constraints{}).MarshalText(); !errors.Is(err, ErrEmptyInput) {
		t.Errorf("zero Constraints.MarshalText err = %v, want ErrEmptyInput", err)
	}
	var badCS Constraints
	if err := badCS.UnmarshalText([]byte("invalid!!")); err == nil {
		t.Error("UnmarshalText invalid should return error")
	}
	if cs.Check(nil) {
		t.Error("Constraints.Check(nil) should return false")
	}
	if groups[0][0].Check(nil) {
		t.Error("Constraint.Check(nil) should return false")
	}
	// Single constraint prerelease guard rejection.
	if groups[0][0].Check(MustParse("1.5.0-alpha.1")) {
		t.Error("single non-prerelease Constraint.Check should reject prerelease candidate")
	}
	// Unknown & zero operator formatting.
	if got := Operator(0).String(); got != "Operator(0)" {
		t.Errorf("Operator(0).String() = %q", got)
	}
	if got := Operator(999).String(); got != "Operator(999)" {
		t.Errorf("Operator(999).String() = %q", got)
	}
	// Zero-value Constraint safety.
	var zeroC Constraint
	if zeroC.Op() != 0 || zeroC.Version() != nil || zeroC.Original() != "" || zeroC.Pos() != 0 || zeroC.String() != "" {
		t.Errorf("zero Constraint returned unexpected values: op=%v ver=%v orig=%q pos=%d str=%q",
			zeroC.Op(), zeroC.Version(), zeroC.Original(), zeroC.Pos(), zeroC.String())
	}
	if zeroC.Check(MustParse("1.0.0")) || zeroC.CheckWithOptions(MustParse("1.0.0"), CheckOptions{IncludePrerelease: true}) {
		t.Error("zero Constraint.Check should return false")
	}

	// Constraint.String() variants including wildcards.
	strCases := []struct {
		expr string
		want string
	}{
		{"*", "*"},
		{"1.2.x", "1.2.*"},
		{"!= *", "!= *"},
		{"!= 1.2.*", "!= 1.2.*"},
	}
	for _, sc := range strCases {
		if got := MustParseConstraints(sc.expr).String(); got != sc.want {
			t.Errorf("MustParseConstraints(%q).String() = %q, want %q", sc.expr, got, sc.want)
		}
	}

	if _, err := ParseConstraintsWithOptions(">= 1.2", StrictOptions()); err == nil {
		t.Error("strict ParseConstraintsWithOptions should reject 2-segment version")
	}
	if strictCS, err := ParseConstraintsWithOptions(">= 1.2.0, < 2.0.0", StrictOptions()); err != nil || !strictCS.Check(MustParseStrict("1.5.0")) {
		t.Errorf("strict ParseConstraintsWithOptions failed: %v", err)
	}

	// MustParseConstraints panic path.
	func() {
		defer func() {
			if r := recover(); r == nil {
				t.Error("MustParseConstraints did not panic on invalid input")
			}
		}()
		MustParseConstraints(">>>")
	}()
}
