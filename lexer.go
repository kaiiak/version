package version

import "unicode/utf8"

// lexer scans a version or version-constraint string into a stream of tokens.
// Whitespace is preserved as tokSpace so that the parser can distinguish
// adjacent version tokens (e.g. "v1.2.3", "1.0-alpha") from separated tokens.
type lexer struct {
	input string
	pos   int // current byte offset in input
}

// nextToken scans and returns the next lexical token from the input.
func (l *lexer) nextToken() token {
	if l.pos >= len(l.input) {
		return token{typ: tokEOF, pos: len(l.input)}
	}

	start := l.pos
	ch := l.input[l.pos]

	switch {
	case isSpace(ch):
		l.pos++
		for l.pos < len(l.input) && isSpace(l.input[l.pos]) {
			l.pos++
		}
		return token{typ: tokSpace, literal: l.input[start:l.pos], pos: start}

	case isDigit(ch):
		l.pos++
		for l.pos < len(l.input) && isDigit(l.input[l.pos]) {
			l.pos++
		}
		return token{typ: tokNumber, literal: l.input[start:l.pos], pos: start}

	case isLetter(ch):
		l.pos++
		for l.pos < len(l.input) && isLetter(l.input[l.pos]) {
			l.pos++
		}
		return token{typ: tokIdent, literal: l.input[start:l.pos], pos: start}
	}

	switch ch {
	case '.':
		l.pos++
		return token{typ: tokDot, literal: ".", pos: start}
	case '-':
		l.pos++
		return token{typ: tokHyphen, literal: "-", pos: start}
	case '+':
		l.pos++
		return token{typ: tokPlus, literal: "+", pos: start}
	case ',':
		l.pos++
		return token{typ: tokComma, literal: ",", pos: start}
	case '^':
		l.pos++
		return token{typ: tokCaret, literal: "^", pos: start}
	case '*':
		l.pos++
		return token{typ: tokWildcard, literal: "*", pos: start}
	case '=':
		l.pos++
		if l.pos < len(l.input) && l.input[l.pos] == '=' {
			l.pos++
			return token{typ: tokEq, literal: "==", pos: start}
		}
		return token{typ: tokEq, literal: "=", pos: start}
	case '!':
		l.pos++
		if l.pos < len(l.input) && l.input[l.pos] == '=' {
			l.pos++
			return token{typ: tokNeq, literal: "!=", pos: start}
		}
		return token{typ: tokIllegal, literal: "!", pos: start}
	case '<':
		l.pos++
		if l.pos < len(l.input) && l.input[l.pos] == '=' {
			l.pos++
			return token{typ: tokLte, literal: "<=", pos: start}
		}
		return token{typ: tokLt, literal: "<", pos: start}
	case '>':
		l.pos++
		if l.pos < len(l.input) && l.input[l.pos] == '=' {
			l.pos++
			return token{typ: tokGte, literal: ">=", pos: start}
		}
		return token{typ: tokGt, literal: ">", pos: start}
	case '~':
		l.pos++
		if l.pos < len(l.input) && l.input[l.pos] == '>' {
			l.pos++
			return token{typ: tokPessimistic, literal: "~>", pos: start}
		}
		return token{typ: tokTilde, literal: "~", pos: start}
	case '|':
		l.pos++
		if l.pos < len(l.input) && l.input[l.pos] == '|' {
			l.pos++
			return token{typ: tokOr, literal: "||", pos: start}
		}
		return token{typ: tokIllegal, literal: "|", pos: start}
	default:
		_, size := utf8.DecodeRuneInString(l.input[l.pos:])
		l.pos += size
		return token{typ: tokIllegal, literal: l.input[start:l.pos], pos: start}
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
