package version

import (
	"errors"
	"fmt"
)

var (
	// ErrEmptyInput indicates an empty or whitespace-only version or constraint input.
	ErrEmptyInput = errors.New("empty input")

	// ErrLexical indicates an unrecognized or malformed lexical token.
	ErrLexical = errors.New("lexical error")

	// ErrSyntax indicates a grammatical error while parsing tokens.
	ErrSyntax = errors.New("syntax error")

	// ErrOverflow indicates a numeric version segment exceeds uint64 range.
	ErrOverflow = errors.New("numeric overflow")

	// ErrNilReceiver indicates UnmarshalText was invoked on a nil pointer receiver.
	ErrNilReceiver = errors.New("unmarshal into nil receiver")
)

// ParseError represents a lexical or syntactic error with exact byte position context.
type ParseError struct {
	Input   string
	Pos     int // 0-based byte offset in Input
	Length  int // byte length of the offending token (0 if at EOF)
	Message string
	Err     error
}

// Error implements the error interface.
func (e *ParseError) Error() string {
	if e == nil {
		return "<nil>"
	}
	if e.Input == "" {
		return fmt.Sprintf("parse error at offset %d: %s", e.Pos, e.Message)
	}
	return fmt.Sprintf("parse %q at offset %d: %s", e.Input, e.Pos, e.Message)
}

// Unwrap returns the underlying sentinel error for errors.Is / errors.As matching.
func (e *ParseError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

func newParseError(input string, pos, length int, sentinel error, format string, args ...interface{}) *ParseError {
	return &ParseError{
		Input:   input,
		Pos:     pos,
		Length:  length,
		Message: fmt.Sprintf(format, args...),
		Err:     sentinel,
	}
}
