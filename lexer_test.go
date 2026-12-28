package version

import (
	"reflect"
	"testing"
)

func TestLexerTokenize(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  []Token
	}{
		{
			name:  "empty",
			input: "",
			want: []Token{
				{Type: TokenEOF, Literal: "", Pos: 0},
			},
		},
		{
			name:  "simple semver",
			input: "1.2.3",
			want: []Token{
				{Type: TokenNumber, Literal: "1", Pos: 0},
				{Type: TokenDot, Literal: ".", Pos: 1},
				{Type: TokenNumber, Literal: "2", Pos: 2},
				{Type: TokenDot, Literal: ".", Pos: 3},
				{Type: TokenNumber, Literal: "3", Pos: 4},
				{Type: TokenEOF, Literal: "", Pos: 5},
			},
		},
		{
			name:  "full semver with v prefix prerelease and metadata",
			input: "v1.2.3-alpha.1+exp.sha.5114f85",
			want: []Token{
				{Type: TokenIdent, Literal: "v", Pos: 0},
				{Type: TokenNumber, Literal: "1", Pos: 1},
				{Type: TokenDot, Literal: ".", Pos: 2},
				{Type: TokenNumber, Literal: "2", Pos: 3},
				{Type: TokenDot, Literal: ".", Pos: 4},
				{Type: TokenNumber, Literal: "3", Pos: 5},
				{Type: TokenHyphen, Literal: "-", Pos: 6},
				{Type: TokenIdent, Literal: "alpha", Pos: 7},
				{Type: TokenDot, Literal: ".", Pos: 12},
				{Type: TokenNumber, Literal: "1", Pos: 13},
				{Type: TokenPlus, Literal: "+", Pos: 14},
				{Type: TokenIdent, Literal: "exp", Pos: 15},
				{Type: TokenDot, Literal: ".", Pos: 18},
				{Type: TokenIdent, Literal: "sha", Pos: 19},
				{Type: TokenDot, Literal: ".", Pos: 22},
				{Type: TokenNumber, Literal: "5114", Pos: 23},
				{Type: TokenIdent, Literal: "f", Pos: 27},
				{Type: TokenNumber, Literal: "85", Pos: 28},
				{Type: TokenEOF, Literal: "", Pos: 30},
			},
		},
		{
			name:  "constraint operators",
			input: "= == != < <= > >= ~> ~ ^ || , *",
			want: []Token{
				{Type: TokenEq, Literal: "=", Pos: 0},
				{Type: TokenSpace, Literal: " ", Pos: 1},
				{Type: TokenEq, Literal: "==", Pos: 2},
				{Type: TokenSpace, Literal: " ", Pos: 4},
				{Type: TokenNeq, Literal: "!=", Pos: 5},
				{Type: TokenSpace, Literal: " ", Pos: 7},
				{Type: TokenLt, Literal: "<", Pos: 8},
				{Type: TokenSpace, Literal: " ", Pos: 9},
				{Type: TokenLte, Literal: "<=", Pos: 10},
				{Type: TokenSpace, Literal: " ", Pos: 12},
				{Type: TokenGt, Literal: ">", Pos: 13},
				{Type: TokenSpace, Literal: " ", Pos: 14},
				{Type: TokenGte, Literal: ">=", Pos: 15},
				{Type: TokenSpace, Literal: " ", Pos: 17},
				{Type: TokenPessimistic, Literal: "~>", Pos: 18},
				{Type: TokenSpace, Literal: " ", Pos: 20},
				{Type: TokenTilde, Literal: "~", Pos: 21},
				{Type: TokenSpace, Literal: " ", Pos: 22},
				{Type: TokenCaret, Literal: "^", Pos: 23},
				{Type: TokenSpace, Literal: " ", Pos: 24},
				{Type: TokenOr, Literal: "||", Pos: 25},
				{Type: TokenSpace, Literal: " ", Pos: 27},
				{Type: TokenComma, Literal: ",", Pos: 28},
				{Type: TokenSpace, Literal: " ", Pos: 29},
				{Type: TokenWildcard, Literal: "*", Pos: 30},
				{Type: TokenEOF, Literal: "", Pos: 31},
			},
		},
		{
			name:  "illegal tokens including incomplete ops and utf8 runes",
			input: "!|@中文",
			want: []Token{
				{Type: TokenIllegal, Literal: "!", Pos: 0},
				{Type: TokenIllegal, Literal: "|", Pos: 1},
				{Type: TokenIllegal, Literal: "@", Pos: 2},
				{Type: TokenIllegal, Literal: "中", Pos: 3},
				{Type: TokenIllegal, Literal: "文", Pos: 6},
				{Type: TokenEOF, Literal: "", Pos: 9},
			},
		},
		{
			name:  "whitespace variants collapsed",
			input: " \t\r\n1.0",
			want: []Token{
				{Type: TokenSpace, Literal: " \t\r\n", Pos: 0},
				{Type: TokenNumber, Literal: "1", Pos: 4},
				{Type: TokenDot, Literal: ".", Pos: 5},
				{Type: TokenNumber, Literal: "0", Pos: 6},
				{Type: TokenEOF, Literal: "", Pos: 7},
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := Tokenize(tc.input)
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("Tokenize(%q)\ngot:  %#v\nwant: %#v", tc.input, got, tc.want)
			}
			// Verify End() invariant and lossless coverage of all input bytes.
			offset := 0
			for _, tok := range got {
				if tok.Pos != offset {
					t.Errorf("token %s: Pos=%d, want %d", tok, tok.Pos, offset)
				}
				offset = tok.End()
			}
			if offset != len(tc.input) {
				t.Errorf("final End()=%d, want len(input)=%d", offset, len(tc.input))
			}
		})
	}
}

func TestLexerResetAndTokenFormatting(t *testing.T) {
	l := NewLexer("v1.0")
	first := l.Tokenize()
	l.Reset()
	second := l.Tokenize()
	if !reflect.DeepEqual(first, second) {
		t.Fatalf("Reset() produced different tokens: %v vs %v", first, second)
	}
	// Repeated NextToken after EOF keeps returning EOF at len(input).
	if eof := l.NextToken(); eof.Type != TokenEOF || eof.Pos != len(l.Input()) {
		t.Fatalf("expected EOF@%d, got %s", len(l.Input()), eof)
	}

	if got := (Token{Type: TokenNumber, Literal: "42", Pos: 3}).String(); got != `NUMBER("42")@3` {
		t.Errorf("Token.String() = %q, want %q", got, `NUMBER("42")@3`)
	}
	if got := (Token{Type: TokenEOF, Pos: 5}).String(); got != "EOF@5" {
		t.Errorf("EOF Token.String() = %q, want %q", got, "EOF@5")
	}
	if got := TokenType(999).String(); got != "TokenType(999)" {
		t.Errorf("unknown TokenType.String() = %q", got)
	}
}
