//go:build go1.18
// +build go1.18

package version

import "testing"

func FuzzLexer(f *testing.F) {
	seeds := []string{
		"", " ", "1.2.3", "v1.2.3-alpha.1+build.42", ">= 1.0, < 2.0 || ~> 3.2",
		"1.0.0 - 2.0.0", "0.x.x", "!|@中文🚀", "......", "1.2.3-alpha.-1",
	}
	for _, s := range seeds {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, input string) {
		toks := Tokenize(input)
		if len(toks) == 0 || toks[len(toks)-1].Type != TokenEOF {
			t.Fatalf("missing EOF for %q", input)
		}
		offset := 0
		for _, tok := range toks {
			if tok.Pos != offset {
				t.Fatalf("gap in token offsets for %q: got %d, want %d", input, tok.Pos, offset)
			}
			offset = tok.End()
		}
		if offset != len(input) {
			t.Fatalf("lossy lexing for %q: end=%d, len=%d", input, offset, len(input))
		}
	})
}

func FuzzParse(f *testing.F) {
	seeds := []string{
		"1", "1.2", "v1.2.3", "1.2.3-alpha.1+exp.sha.5114f85", "1.2.3-alpha.-1",
		"20221209-update-renovatejson-v4", "17.03.0-ce", " ", "......", "0x1.2.3",
	}
	for _, s := range seeds {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, input string) {
		v, err := Parse(input)
		if err != nil {
			return
		}
		v2, err := Parse(v.String())
		if err != nil {
			t.Fatalf("canonical String() %q failed to re-parse: %v", v.String(), err)
		}
		if !v.Equal(v2) {
			t.Fatalf("round-trip inequality for %q -> %q", input, v.String())
		}
	})
}

func FuzzParseStrict(f *testing.F) {
	seeds := []string{
		"0.0.0", "1.2.3", "1.2.3-alpha.1+001", "1.2.3-01", "v1.2.3", "1.2", "1.2.3.4",
	}
	for _, s := range seeds {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, input string) {
		v, err := ParseStrict(input)
		if err != nil {
			return
		}
		if v.SegmentCount() != 3 || v.HasVPrefix() {
			t.Fatalf("strict invariant broken for %q", input)
		}
		if _, err := Parse(input); err != nil {
			t.Fatalf("strict-valid %q rejected by loose Parse: %v", input, err)
		}
	})
}

func FuzzParseConstraints(f *testing.F) {
	seeds := []string{
		"*", "0.x.x", "1.*.*", ">= 1.0, < 2.0, != 1.5", "~> 1.2.3",
		"^0.2.3 || ~1.4.0", "1.0.0 - 2.0.0", "1.0.0 - 2.0.0, != 1.5.0",
		" ", "......", ">= bar", "1.2.3.4.5.6",
	}
	for _, s := range seeds {
		f.Add(s)
	}
	probe := MustParse("1.2.3")
	probePre := MustParse("1.2.3-alpha.1")
	f.Fuzz(func(t *testing.T, input string) {
		cs, err := ParseConstraints(input)
		if err != nil {
			return
		}
		_ = cs.Check(probe)
		_ = cs.Check(probePre)
		_ = cs.CheckWithOptions(probePre, CheckOptions{IncludePrerelease: true})
		if _, err := ParseConstraints(cs.String()); err != nil {
			t.Fatalf("canonical constraint String() %q failed to re-parse: %v", cs.String(), err)
		}
	})
}
