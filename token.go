package version

import "fmt"

// TokenType identifies the lexical category of a Token.
type TokenType int

const (
	// TokenIllegal marks an unrecognized character or incomplete operator.
	TokenIllegal TokenType = iota
	// TokenEOF marks the end of the input string.
	TokenEOF

	// TokenSpace matches one or more ASCII whitespace characters (' ', '\t', '\r', '\n').
	TokenSpace
	// TokenNumber matches one or more ASCII digits ([0-9]+).
	TokenNumber
	// TokenIdent matches one or more ASCII letters ([A-Za-z]+).
	TokenIdent

	// Version delimiters.
	TokenDot    // "."
	TokenHyphen // "-"
	TokenPlus   // "+"

	// Constraint delimiters and operators.
	TokenComma       // ","
	TokenEq          // "=" or "=="
	TokenNeq         // "!="
	TokenLt          // "<"
	TokenLte         // "<="
	TokenGt          // ">"
	TokenGte         // ">="
	TokenPessimistic // "~>"
	TokenTilde       // "~"
	TokenCaret       // "^"
	TokenOr          // "||"
	TokenWildcard    // "*"
)

var tokenTypeNames = [...]string{
	TokenIllegal:     "ILLEGAL",
	TokenEOF:         "EOF",
	TokenSpace:       "SPACE",
	TokenNumber:      "NUMBER",
	TokenIdent:       "IDENT",
	TokenDot:         "DOT",
	TokenHyphen:      "HYPHEN",
	TokenPlus:        "PLUS",
	TokenComma:       "COMMA",
	TokenEq:          "EQ",
	TokenNeq:         "NEQ",
	TokenLt:          "LT",
	TokenLte:         "LTE",
	TokenGt:          "GT",
	TokenGte:         "GTE",
	TokenPessimistic: "PESSIMISTIC",
	TokenTilde:       "TILDE",
	TokenCaret:       "CARET",
	TokenOr:          "OR",
	TokenWildcard:    "WILDCARD",
}

// String returns the human-readable name of the token type.
func (t TokenType) String() string {
	if int(t) >= 0 && int(t) < len(tokenTypeNames) {
		return tokenTypeNames[t]
	}
	return fmt.Sprintf("TokenType(%d)", int(t))
}

// Token represents a single lexical token scanned from an input string.
type Token struct {
	Type    TokenType
	Literal string
	Pos     int // 0-based byte offset in the input string
}

// End returns the exclusive end byte offset of the token in the input string.
func (t Token) End() int {
	return t.Pos + len(t.Literal)
}

// String formats the token for debugging and diagnostics.
func (t Token) String() string {
	if t.Type == TokenEOF {
		return fmt.Sprintf("EOF@%d", t.Pos)
	}
	return fmt.Sprintf("%s(%q)@%d", t.Type, t.Literal, t.Pos)
}
