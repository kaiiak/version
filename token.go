package version

// tokenType identifies the internal lexical category of a token.
type tokenType int

const (
	tokIllegal tokenType = iota
	tokEOF

	tokSpace  // one or more ASCII whitespace characters (' ', '\t', '\r', '\n')
	tokNumber // one or more ASCII digits ([0-9]+)
	tokIdent  // one or more ASCII letters ([A-Za-z]+)

	// Version delimiters.
	tokDot    // "."
	tokHyphen // "-"
	tokPlus   // "+"

	// Constraint delimiters and operators.
	tokComma       // ","
	tokEq          // "=" or "=="
	tokNeq         // "!="
	tokLt          // "<"
	tokLte         // "<="
	tokGt          // ">"
	tokGte         // ">="
	tokPessimistic // "~>"
	tokTilde       // "~"
	tokCaret       // "^"
	tokOr          // "||"
	tokWildcard    // "*"
)

// token represents a single lexical token scanned from an input string.
type token struct {
	typ     tokenType
	literal string
	pos     int // 0-based byte offset in the input string
}

// end returns the exclusive end byte offset of the token in the input string.
func (t token) end() int {
	return t.pos + len(t.literal)
}
