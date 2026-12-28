package version

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"
)

func TestParseLoose(t *testing.T) {
	type wantIdent struct {
		raw       string
		isNumeric bool
		num       uint64
		numValid  bool
	}
	tests := []struct {
		input      string
		wantStr    string
		wantSegs   []uint64
		wantVPref  bool
		wantPre    string
		wantMeta   string
		wantPreIDs []wantIdent
	}{
		{
			input:    "1",
			wantStr:  "1",
			wantSegs: []uint64{1},
		},
		{
			input:    "1.2",
			wantStr:  "1.2",
			wantSegs: []uint64{1, 2},
		},
		{
			input:    "1.2.3",
			wantStr:  "1.2.3",
			wantSegs: []uint64{1, 2, 3},
		},
		{
			input:    "1.2.3.4.5",
			wantStr:  "1.2.3.4.5",
			wantSegs: []uint64{1, 2, 3, 4, 5},
		},
		{
			input:     "v1.2.3",
			wantStr:   "1.2.3",
			wantSegs:  []uint64{1, 2, 3},
			wantVPref: true,
		},
		{
			input:     "V2.0",
			wantStr:   "2.0",
			wantSegs:  []uint64{2, 0},
			wantVPref: true,
		},
		{
			input:    "2026.01.05",
			wantStr:  "2026.1.5",
			wantSegs: []uint64{2026, 1, 5},
		},
		{
			input:    "1.2.3-alpha.1",
			wantStr:  "1.2.3-alpha.1",
			wantSegs: []uint64{1, 2, 3},
			wantPre:  "alpha.1",
			wantPreIDs: []wantIdent{
				{raw: "alpha", isNumeric: false},
				{raw: "1", isNumeric: true, num: 1, numValid: true},
			},
		},
		{
			input:    "1.0.0-x-y-z.--",
			wantStr:  "1.0.0-x-y-z.--",
			wantSegs: []uint64{1, 0, 0},
			wantPre:  "x-y-z.--",
			wantPreIDs: []wantIdent{
				{raw: "x-y-z", isNumeric: false},
				{raw: "--", isNumeric: false},
			},
		},
		{
			input:    "1.0.0-01a.1-2.01",
			wantStr:  "1.0.0-01a.1-2.01",
			wantSegs: []uint64{1, 0, 0},
			wantPre:  "01a.1-2.01",
			wantPreIDs: []wantIdent{
				{raw: "01a", isNumeric: false},
				{raw: "1-2", isNumeric: false},
				{raw: "01", isNumeric: true, num: 1, numValid: true},
			},
		},
		{
			input:    "1.0.0--",
			wantStr:  "1.0.0--",
			wantSegs: []uint64{1, 0, 0},
			wantPre:  "-",
			wantPreIDs: []wantIdent{
				{raw: "-", isNumeric: false},
			},
		},
		{
			input:     "v1.2.3-beta.2+exp.sha.5114f85-001",
			wantStr:   "1.2.3-beta.2+exp.sha.5114f85-001",
			wantSegs:  []uint64{1, 2, 3},
			wantVPref: true,
			wantPre:   "beta.2",
			wantMeta:  "exp.sha.5114f85-001",
		},
		{
			input:    "1.0.0+001",
			wantStr:  "1.0.0+001",
			wantSegs: []uint64{1, 0, 0},
			wantMeta: "001",
		},
		{
			input:    "1.0.0-99999999999999999999999999999",
			wantStr:  "1.0.0-99999999999999999999999999999",
			wantSegs: []uint64{1, 0, 0},
			wantPre:  "99999999999999999999999999999",
			wantPreIDs: []wantIdent{
				{raw: "99999999999999999999999999999", isNumeric: true, num: 0, numValid: false},
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.input, func(t *testing.T) {
			v, err := Parse(tc.input)
			if err != nil {
				t.Fatalf("Parse(%q) unexpected error: %v", tc.input, err)
			}
			if v.Original() != tc.input {
				t.Errorf("Original() = %q, want %q", v.Original(), tc.input)
			}
			if v.String() != tc.wantStr {
				t.Errorf("String() = %q, want %q", v.String(), tc.wantStr)
			}
			if !reflect.DeepEqual(v.Segments(), tc.wantSegs) {
				t.Errorf("Segments() = %v, want %v", v.Segments(), tc.wantSegs)
			}
			if v.SegmentCount() != len(tc.wantSegs) {
				t.Errorf("SegmentCount() = %d, want %d", v.SegmentCount(), len(tc.wantSegs))
			}
			if v.HasVPrefix() != tc.wantVPref {
				t.Errorf("HasVPrefix() = %v, want %v", v.HasVPrefix(), tc.wantVPref)
			}
			if v.Prerelease() != tc.wantPre {
				t.Errorf("Prerelease() = %q, want %q", v.Prerelease(), tc.wantPre)
			}
			if v.IsPrerelease() != (tc.wantPre != "") {
				t.Errorf("IsPrerelease() = %v, want %v", v.IsPrerelease(), tc.wantPre != "")
			}
			if v.Metadata() != tc.wantMeta {
				t.Errorf("Metadata() = %q, want %q", v.Metadata(), tc.wantMeta)
			}
			if tc.wantPreIDs != nil {
				gotIDs := v.PrereleaseIdents()
				if len(gotIDs) != len(tc.wantPreIDs) {
					t.Errorf("PrereleaseIdents() len = %d, want %d", len(gotIDs), len(tc.wantPreIDs))
				} else {
					for i := range gotIDs {
						gotNum, gotOK := gotIDs[i].Uint64()
						if gotIDs[i].Raw() != tc.wantPreIDs[i].raw ||
							gotIDs[i].IsNumeric() != tc.wantPreIDs[i].isNumeric ||
							gotNum != tc.wantPreIDs[i].num ||
							gotOK != tc.wantPreIDs[i].numValid {
							t.Errorf("PrereleaseIdents()[%d] = {%q,%v,%d,%v}, want {%q,%v,%d,%v}",
								i, gotIDs[i].Raw(), gotIDs[i].IsNumeric(), gotNum, gotOK,
								tc.wantPreIDs[i].raw, tc.wantPreIDs[i].isNumeric, tc.wantPreIDs[i].num, tc.wantPreIDs[i].numValid)
						}
					}
				}
			}
		})
	}
}

func TestParseLooseErrors(t *testing.T) {
	tests := []struct {
		input    string
		wantPos  int
		sentinel error
	}{
		{input: "", wantPos: 0, sentinel: ErrEmptyInput},
		{input: " 1.2.3", wantPos: 0, sentinel: ErrSyntax},
		{input: "1.2.3 ", wantPos: 5, sentinel: ErrSyntax},
		{input: "1. 2.3", wantPos: 2, sentinel: ErrSyntax},
		{input: "v 1.2.3", wantPos: 1, sentinel: ErrSyntax},
		{input: "v", wantPos: 0, sentinel: ErrSyntax},
		{input: "vv1.2.3", wantPos: 0, sentinel: ErrSyntax},
		{input: "v.1.2", wantPos: 1, sentinel: ErrSyntax},
		{input: ".1.2", wantPos: 0, sentinel: ErrSyntax},
		{input: "1.", wantPos: 1, sentinel: ErrSyntax},
		{input: "1..2", wantPos: 2, sentinel: ErrSyntax},
		{input: "1.2.x", wantPos: 4, sentinel: ErrSyntax},
		{input: "1.2.*", wantPos: 4, sentinel: ErrSyntax},
		{input: "1.2.3a", wantPos: 5, sentinel: ErrSyntax},
		{input: "1.2.3-", wantPos: 6, sentinel: ErrSyntax},
		{input: "1.2.3-alpha.", wantPos: 12, sentinel: ErrSyntax},
		{input: "1.2.3-alpha..1", wantPos: 12, sentinel: ErrSyntax},
		{input: "1.2.3-+build", wantPos: 6, sentinel: ErrSyntax},
		{input: "1.2.3+", wantPos: 6, sentinel: ErrSyntax},
		{input: "1.2.3+build.", wantPos: 12, sentinel: ErrSyntax},
		{input: "1.2.3+a..b", wantPos: 8, sentinel: ErrSyntax},
		{input: "1.2.3+a+b", wantPos: 7, sentinel: ErrSyntax},
		{input: "1.2.3-alpha_1", wantPos: 11, sentinel: ErrLexical},
		{input: "1.2.3+build@1", wantPos: 11, sentinel: ErrLexical},
		{input: "1.2.3-中文", wantPos: 6, sentinel: ErrLexical},
		{input: "v@", wantPos: 1, sentinel: ErrLexical},
		{input: "@1.2", wantPos: 0, sentinel: ErrLexical},
		{input: "1.@", wantPos: 2, sentinel: ErrLexical},
		{input: "1.2.3+@", wantPos: 6, sentinel: ErrLexical},
		{input: "999999999999999999999999.0.0", wantPos: 0, sentinel: ErrOverflow},
	}

	for _, tc := range tests {
		t.Run(tc.input, func(t *testing.T) {
			v, err := Parse(tc.input)
			if err == nil {
				t.Fatalf("Parse(%q) succeeded with %v, want error", tc.input, v)
			}
			var perr *ParseError
			if !errors.As(err, &perr) {
				t.Fatalf("Parse(%q) error type = %T, want *ParseError", tc.input, err)
			}
			if perr.Pos != tc.wantPos {
				t.Errorf("Parse(%q) error offset = %d, want %d (err: %v)", tc.input, perr.Pos, tc.wantPos, err)
			}
			if !errors.Is(err, tc.sentinel) {
				t.Errorf("Parse(%q) errors.Is(..., %v) = false (err: %v)", tc.input, tc.sentinel, err)
			}
		})
	}
}

func TestParseStrict(t *testing.T) {
	valid := []string{
		"0.0.0",
		"1.2.3",
		"10.20.30",
		"1.0.0-0",
		"1.0.0-alpha.1",
		"1.0.0-01a",
		"1.0.0-0-1",
		"1.0.0+001",
		"1.0.0-beta+exp.sha.5114f85",
	}
	for _, s := range valid {
		if _, err := ParseStrict(s); err != nil {
			t.Errorf("ParseStrict(%q) unexpected error: %v", s, err)
		}
	}

	invalid := []struct {
		input   string
		wantPos int
	}{
		{"v1.2.3", 0},
		{"1.2", 0},
		{"1.2.3.4", 5},
		{"01.2.3", 0},
		{"1.02.3", 2},
		{"1.2.03", 4},
		{"1.2.3-01", 6},
		{"1.2.3-alpha.01", 12},
	}
	for _, tc := range invalid {
		if v, err := ParseStrict(tc.input); err == nil {
			t.Errorf("ParseStrict(%q) succeeded with %v, want error", tc.input, v)
		} else {
			var perr *ParseError
			if !errors.As(err, &perr) || perr.Pos != tc.wantPos {
				t.Errorf("ParseStrict(%q) error = %v (pos %d), want pos %d", tc.input, err, perr.Pos, tc.wantPos)
			}
		}
	}
}

func TestVersionAccessorsAndTextMarshaling(t *testing.T) {
	v := MustParse("v1.2-rc.1+meta.42")
	if v.Major() != 1 || v.Minor() != 2 || v.Patch() != 0 {
		t.Fatalf("Major/Minor/Patch = %d.%d.%d, want 1.2.0", v.Major(), v.Minor(), v.Patch())
	}
	if !reflect.DeepEqual(v.MetadataIdents(), []string{"meta", "42"}) {
		t.Errorf("MetadataIdents() = %v", v.MetadataIdents())
	}

	core := v.Core()
	if core.String() != "1.2" || core.IsPrerelease() || core.Metadata() != "" {
		t.Errorf("Core() = %q (pre=%v, meta=%q)", core.String(), core.IsPrerelease(), core.Metadata())
	}

	// Ensure defensive copies cannot mutate Version internals.
	segs := v.Segments()
	segs[0] = 999
	if v.Major() != 1 {
		t.Fatalf("mutating Segments() affected Version.Major()")
	}

	// JSON round-trip via MarshalText / UnmarshalText.
	type payload struct {
		Ver *Version `json:"ver"`
	}
	data, err := json.Marshal(payload{Ver: v})
	if err != nil {
		t.Fatalf("json.Marshal error: %v", err)
	}
	if string(data) != `{"ver":"1.2-rc.1+meta.42"}` {
		t.Fatalf("json.Marshal = %s", string(data))
	}
	var decoded payload
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("json.Unmarshal error: %v", err)
	}
	if !decoded.Ver.Equal(v) || decoded.Ver.Metadata() != "meta.42" {
		t.Fatalf("decoded = %v, want %v", decoded.Ver, v)
	}

	// 5-segment version (> inline segBuf) Core & UnmarshalText.
	v5 := MustParse("1.2.3.4.5-alpha.1")
	if v5.Core().String() != "1.2.3.4.5" {
		t.Errorf("v5.Core() = %q", v5.Core().String())
	}
	if got := v5.PrereleaseIdents()[0].String(); got != "alpha" {
		t.Errorf("PrereleaseIdent.String() = %q, want %q", got, "alpha")
	}
	if rawPre, err := json.Marshal(v5.PrereleaseIdents()); err != nil || string(rawPre) != `["alpha","1"]` {
		t.Errorf("json.Marshal(PrereleaseIdents()) = (%s, %v), want [\"alpha\",\"1\"]", string(rawPre), err)
	}
	var u5 Version
	if err := u5.UnmarshalText([]byte("1.2.3.4.5")); err != nil || u5.String() != "1.2.3.4.5" {
		t.Errorf("UnmarshalText 5 segments failed: %v %q", err, u5.String())
	}
	if err := u5.UnmarshalText([]byte("invalid")); err == nil {
		t.Error("UnmarshalText invalid should return error")
	}
}

func TestVersionNilReceiversAndErrors(t *testing.T) {
	var nilV *Version
	if nilV.Original() != "" || nilV.HasVPrefix() || nilV.Major() != 0 || nilV.Minor() != 0 || nilV.Patch() != 0 ||
		nilV.Segments() != nil || nilV.SegmentCount() != 0 || nilV.Prerelease() != "" ||
		nilV.PrereleaseIdents() != nil || nilV.IsPrerelease() || nilV.Metadata() != "" ||
		nilV.MetadataIdents() != nil || nilV.Core() != nil || nilV.String() != "" {
		t.Fatal("nil *Version accessor returned unexpected non-zero value")
	}
	if b, err := (Version{}).MarshalText(); err != nil || len(b) != 0 {
		t.Fatalf("zero Version.MarshalText = (%q, %v), want (\"\", nil)", string(b), err)
	}

	// ParseError formatting & nil safety.
	var nilErr *ParseError
	if nilErr.Error() != "<nil>" || nilErr.Unwrap() != nil {
		t.Fatalf("nil *ParseError behaved unexpectedly: %q / %v", nilErr.Error(), nilErr.Unwrap())
	}
	emptyInputErr := &ParseError{Pos: 0, Message: "empty version string", Err: ErrEmptyInput}
	if emptyInputErr.Error() != "parse error at offset 0: empty version string" {
		t.Errorf("emptyInputErr.Error() = %q", emptyInputErr.Error())
	}
	withInputErr := &ParseError{Input: "bad", Pos: 0, Length: 3, Message: "unexpected token", Err: ErrSyntax}
	if withInputErr.Error() != `parse "bad" at offset 0: unexpected token` {
		t.Errorf("withInputErr.Error() = %q", withInputErr.Error())
	}

	// MustParse / MustParseStrict panic behavior.
	assertPanics := func(name string, fn func()) {
		t.Helper()
		defer func() {
			if r := recover(); r == nil {
				t.Errorf("%s did not panic", name)
			}
		}()
		fn()
	}
	assertPanics("MustParse", func() { MustParse("not-a-version") })
	assertPanics("MustParseStrict", func() { MustParseStrict("v1.2.3") })
}
