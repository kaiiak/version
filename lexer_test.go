package version

import (
	"reflect"
	"testing"
)

func tokenize(input string) []token {
	l := lexer{input: input}
	var tokens []token
	for {
		tok := l.nextToken()
		tokens = append(tokens, tok)
		if tok.typ == tokEOF {
			return tokens
		}
	}
}

func TestLexerTokenize(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  []token
	}{
		{
			name:  "empty",
			input: "",
			want: []token{
				{typ: tokEOF, literal: "", pos: 0},
			},
		},
		{
			name:  "simple semver",
			input: "1.2.3",
			want: []token{
				{typ: tokNumber, literal: "1", pos: 0},
				{typ: tokDot, literal: ".", pos: 1},
				{typ: tokNumber, literal: "2", pos: 2},
				{typ: tokDot, literal: ".", pos: 3},
				{typ: tokNumber, literal: "3", pos: 4},
				{typ: tokEOF, literal: "", pos: 5},
			},
		},
		{
			name:  "full semver with v prefix prerelease and metadata",
			input: "v1.2.3-alpha.1+exp.sha.5114f85",
			want: []token{
				{typ: tokIdent, literal: "v", pos: 0},
				{typ: tokNumber, literal: "1", pos: 1},
				{typ: tokDot, literal: ".", pos: 2},
				{typ: tokNumber, literal: "2", pos: 3},
				{typ: tokDot, literal: ".", pos: 4},
				{typ: tokNumber, literal: "3", pos: 5},
				{typ: tokHyphen, literal: "-", pos: 6},
				{typ: tokIdent, literal: "alpha", pos: 7},
				{typ: tokDot, literal: ".", pos: 12},
				{typ: tokNumber, literal: "1", pos: 13},
				{typ: tokPlus, literal: "+", pos: 14},
				{typ: tokIdent, literal: "exp", pos: 15},
				{typ: tokDot, literal: ".", pos: 18},
				{typ: tokIdent, literal: "sha", pos: 19},
				{typ: tokDot, literal: ".", pos: 22},
				{typ: tokNumber, literal: "5114", pos: 23},
				{typ: tokIdent, literal: "f", pos: 27},
				{typ: tokNumber, literal: "85", pos: 28},
				{typ: tokEOF, literal: "", pos: 30},
			},
		},
		{
			name:  "constraint operators",
			input: "= == != < <= > >= ~> ~ ^ || , *",
			want: []token{
				{typ: tokEq, literal: "=", pos: 0},
				{typ: tokSpace, literal: " ", pos: 1},
				{typ: tokEq, literal: "==", pos: 2},
				{typ: tokSpace, literal: " ", pos: 4},
				{typ: tokNeq, literal: "!=", pos: 5},
				{typ: tokSpace, literal: " ", pos: 7},
				{typ: tokLt, literal: "<", pos: 8},
				{typ: tokSpace, literal: " ", pos: 9},
				{typ: tokLte, literal: "<=", pos: 10},
				{typ: tokSpace, literal: " ", pos: 12},
				{typ: tokGt, literal: ">", pos: 13},
				{typ: tokSpace, literal: " ", pos: 14},
				{typ: tokGte, literal: ">=", pos: 15},
				{typ: tokSpace, literal: " ", pos: 17},
				{typ: tokPessimistic, literal: "~>", pos: 18},
				{typ: tokSpace, literal: " ", pos: 20},
				{typ: tokTilde, literal: "~", pos: 21},
				{typ: tokSpace, literal: " ", pos: 22},
				{typ: tokCaret, literal: "^", pos: 23},
				{typ: tokSpace, literal: " ", pos: 24},
				{typ: tokOr, literal: "||", pos: 25},
				{typ: tokSpace, literal: " ", pos: 27},
				{typ: tokComma, literal: ",", pos: 28},
				{typ: tokSpace, literal: " ", pos: 29},
				{typ: tokWildcard, literal: "*", pos: 30},
				{typ: tokEOF, literal: "", pos: 31},
			},
		},
		{
			name:  "illegal tokens including incomplete ops and utf8 runes",
			input: "!|@中文",
			want: []token{
				{typ: tokIllegal, literal: "!", pos: 0},
				{typ: tokIllegal, literal: "|", pos: 1},
				{typ: tokIllegal, literal: "@", pos: 2},
				{typ: tokIllegal, literal: "中", pos: 3},
				{typ: tokIllegal, literal: "文", pos: 6},
				{typ: tokEOF, literal: "", pos: 9},
			},
		},
		{
			name:  "whitespace variants collapsed",
			input: " \t\r\n1.0",
			want: []token{
				{typ: tokSpace, literal: " \t\r\n", pos: 0},
				{typ: tokNumber, literal: "1", pos: 4},
				{typ: tokDot, literal: ".", pos: 5},
				{typ: tokNumber, literal: "0", pos: 6},
				{typ: tokEOF, literal: "", pos: 7},
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := tokenize(tc.input)
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("tokenize(%q)\ngot:  %#v\nwant: %#v", tc.input, got, tc.want)
			}
			// Verify end() invariant and lossless coverage of all input bytes.
			offset := 0
			for _, tok := range got {
				if tok.pos != offset {
					t.Errorf("token %+v: pos=%d, want %d", tok, tok.pos, offset)
				}
				offset = tok.end()
			}
			if offset != len(tc.input) {
				t.Errorf("final end()=%d, want len(input)=%d", offset, len(tc.input))
			}
		})
	}
}

func TestLexerRepeatedEOF(t *testing.T) {
	l := lexer{input: "v1.0"}
	for l.nextToken().typ != tokEOF {
	}
	// Repeated nextToken after EOF keeps returning EOF at len(input).
	if eof := l.nextToken(); eof.typ != tokEOF || eof.pos != len(l.input) {
		t.Fatalf("expected EOF@%d, got %+v", len(l.input), eof)
	}
}
