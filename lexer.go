package version

import "unicode/utf8"

// Lexer scans a version or version-constraint string into a stream of Tokens.
// Whitespace is preserved as TokenSpace so that the parser can distinguish
// adjacent version tokens (e.g. "v1.2.3", "1.0-alpha") from separated tokens.
type Lexer struct {
	input string
	pos   int    // current byte offset in input
	epoch uint64 // incremented on Reset so attached Parsers resync their lookahead
}

// NewLexer creates a new Lexer for the given input string.
func NewLexer(input string) *Lexer {
	return &Lexer{input: input}
}

// Input returns the original input string held by the Lexer.
func (l *Lexer) Input() string {
	return l.input
}

// Reset resets the lexer position back to the start of the input.
func (l *Lexer) Reset() {
	l.pos = 0
	l.epoch++
}

// Tokenize scans the entire input and returns all tokens including the trailing TokenEOF.
func Tokenize(input string) []Token {
	return NewLexer(input).Tokenize()
}

// Tokenize scans from the current position until TokenEOF and returns all scanned tokens.
func (l *Lexer) Tokenize() []Token {
	// Pre-size for typical version/constraint strings in one allocation,
	// capped to avoid excessive up-front allocation on large single-token inputs.
	const maxInitialTokenCap = 64
	rem := len(l.input) - l.pos
	capHint := rem/2 + 8
	if capHint > maxInitialTokenCap {
		capHint = maxInitialTokenCap
	}
	tokens := make([]Token, 0, capHint)
	for {
		tok := l.NextToken()
		tokens = append(tokens, tok)
		if tok.Type == TokenEOF {
			return tokens
		}
	}
}

// NextToken scans and returns the next lexical token from the input.
func (l *Lexer) NextToken() Token {
	if l.pos >= len(l.input) {
		return Token{Type: TokenEOF, Pos: len(l.input)}
	}

	start := l.pos
	ch := l.input[l.pos]

	switch {
	case isSpace(ch):
		l.pos++
		for l.pos < len(l.input) && isSpace(l.input[l.pos]) {
			l.pos++
		}
		return Token{Type: TokenSpace, Literal: l.input[start:l.pos], Pos: start}

	case isDigit(ch):
		l.pos++
		for l.pos < len(l.input) && isDigit(l.input[l.pos]) {
			l.pos++
		}
		return Token{Type: TokenNumber, Literal: l.input[start:l.pos], Pos: start}

	case isLetter(ch):
		l.pos++
		for l.pos < len(l.input) && isLetter(l.input[l.pos]) {
			l.pos++
		}
		return Token{Type: TokenIdent, Literal: l.input[start:l.pos], Pos: start}
	}

	switch ch {
	case '.':
		l.pos++
		return Token{Type: TokenDot, Literal: ".", Pos: start}
	case '-':
		l.pos++
		return Token{Type: TokenHyphen, Literal: "-", Pos: start}
	case '+':
		l.pos++
		return Token{Type: TokenPlus, Literal: "+", Pos: start}
	case ',':
		l.pos++
		return Token{Type: TokenComma, Literal: ",", Pos: start}
	case '^':
		l.pos++
		return Token{Type: TokenCaret, Literal: "^", Pos: start}
	case '*':
		l.pos++
		return Token{Type: TokenWildcard, Literal: "*", Pos: start}
	case '=':
		l.pos++
		if l.pos < len(l.input) && l.input[l.pos] == '=' {
			l.pos++
			return Token{Type: TokenEq, Literal: "==", Pos: start}
		}
		return Token{Type: TokenEq, Literal: "=", Pos: start}
	case '!':
		l.pos++
		if l.pos < len(l.input) && l.input[l.pos] == '=' {
			l.pos++
			return Token{Type: TokenNeq, Literal: "!=", Pos: start}
		}
		return Token{Type: TokenIllegal, Literal: "!", Pos: start}
	case '<':
		l.pos++
		if l.pos < len(l.input) && l.input[l.pos] == '=' {
			l.pos++
			return Token{Type: TokenLte, Literal: "<=", Pos: start}
		}
		return Token{Type: TokenLt, Literal: "<", Pos: start}
	case '>':
		l.pos++
		if l.pos < len(l.input) && l.input[l.pos] == '=' {
			l.pos++
			return Token{Type: TokenGte, Literal: ">=", Pos: start}
		}
		return Token{Type: TokenGt, Literal: ">", Pos: start}
	case '~':
		l.pos++
		if l.pos < len(l.input) && l.input[l.pos] == '>' {
			l.pos++
			return Token{Type: TokenPessimistic, Literal: "~>", Pos: start}
		}
		return Token{Type: TokenTilde, Literal: "~", Pos: start}
	case '|':
		l.pos++
		if l.pos < len(l.input) && l.input[l.pos] == '|' {
			l.pos++
			return Token{Type: TokenOr, Literal: "||", Pos: start}
		}
		return Token{Type: TokenIllegal, Literal: "|", Pos: start}
	default:
		_, size := utf8.DecodeRuneInString(l.input[l.pos:])
		l.pos += size
		return Token{Type: TokenIllegal, Literal: l.input[start:l.pos], Pos: start}
	}
}

func isSpace(b byte) bool {
	return b == ' ' || b == '\t' || b == '\r' || b == '\n'
}

func isDigit(b byte) bool {
	return b >= '0' && b <= '9'
}

func isLetter(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}
