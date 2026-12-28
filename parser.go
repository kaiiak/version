package version

import "math"

// maxVersionSegments caps parsed core segments so int32 segLen can never overflow.
// Declared as a package variable so unit tests can exercise the limit without multi-GB inputs.
var maxVersionSegments int32 = math.MaxInt32

// ParseOptions configures how version strings are validated during parsing.
type ParseOptions struct {
	// AllowVPrefix allows an optional leading "v" or "V" prefix (e.g. "v1.2.3").
	AllowVPrefix bool
	// AllowArbitrarySegments allows 1 or more numeric core segments (e.g. "1", "1.2", "1.2.3.4").
	// When false, exactly 3 segments (MAJOR.MINOR.PATCH) are required.
	AllowArbitrarySegments bool
	// AllowLeadingZeros allows leading zeros in numeric core segments and numeric prerelease identifiers.
	// When false, leading zeros are rejected per SemVer 2.0.0.
	AllowLeadingZeros bool
}

// LooseOptions returns the default loose SemVer options:
// allows optional "v"/"V" prefix, arbitrary numeric segment count, and leading zeros.
func LooseOptions() ParseOptions {
	return ParseOptions{
		AllowVPrefix:           true,
		AllowArbitrarySegments: true,
		AllowLeadingZeros:      true,
	}
}

// StrictOptions returns strict SemVer 2.0.0 parsing options:
// rejects "v" prefix, requires MAJOR.MINOR.PATCH, and rejects leading zeros in numeric segments/prerelease.
func StrictOptions() ParseOptions {
	return ParseOptions{
		AllowVPrefix:           false,
		AllowArbitrarySegments: false,
		AllowLeadingZeros:      false,
	}
}

// Parser parses version strings and version constraint expressions from a Lexer token stream.
type Parser struct {
	lexer      *Lexer
	lexerEpoch uint64
	local      Lexer
	input      string
	opts       ParseOptions
	cur        Token
	peek       Token
}

// NewParser constructs a Parser backed by the given Lexer and ParseOptions.
// If lexer is nil, an empty Lexer is used.
func NewParser(lexer *Lexer, opts ParseOptions) *Parser {
	if lexer == nil {
		lexer = NewLexer("")
	}
	p := &Parser{
		lexer:      lexer,
		lexerEpoch: lexer.epoch,
		input:      lexer.Input(),
		opts:       opts,
	}
	// Prime the 2-token lookahead window.
	p.advance()
	p.advance()
	return p
}

// syncLexer resynchronizes the lookahead window if the backing Lexer was reset externally.
func (p *Parser) syncLexer() {
	if p.lexer != nil && p.lexerEpoch != p.lexer.epoch {
		p.lexerEpoch = p.lexer.epoch
		p.cur = p.lexer.NextToken()
		p.peek = p.lexer.NextToken()
	}
}

func (p *Parser) advance() {
	p.cur = p.peek
	if p.lexer != nil {
		p.peek = p.lexer.NextToken()
	} else {
		p.peek = p.local.NextToken()
	}
}

func (p *Parser) skipSpaces() {
	for p.cur.Type == TokenSpace {
		p.advance()
	}
}

// Parse parses a version string using loose SemVer rules (optional v/V prefix,
// arbitrary numeric segments, prerelease, and build metadata).
func Parse(s string) (*Version, error) {
	return ParseWithOptions(s, LooseOptions())
}

// ParseStrict parses a version string strictly conforming to SemVer 2.0.0.
func ParseStrict(s string) (*Version, error) {
	return ParseWithOptions(s, StrictOptions())
}

// ParseWithOptions parses a version string with the specified ParseOptions.
func ParseWithOptions(s string, opts ParseOptions) (*Version, error) {
	p := Parser{local: Lexer{input: s}, input: s, opts: opts}
	p.advance()
	p.advance()
	return p.ParseVersion()
}

// MustParse parses a version string using Parse and panics on error.
func MustParse(s string) *Version {
	v, err := Parse(s)
	if err != nil {
		panic(err)
	}
	return v
}

// MustParseStrict parses a version string using ParseStrict and panics on error.
func MustParseStrict(s string) *Version {
	v, err := ParseStrict(s)
	if err != nil {
		panic(err)
	}
	return v
}

// ParseVersion parses a single standalone version from the parser's token stream.
// The entire stream must be consumed; any leading/trailing whitespace or extra tokens fail.
func (p *Parser) ParseVersion() (*Version, error) {
	p.syncLexer()
	if p.input == "" || p.cur.Type == TokenEOF {
		return nil, newParseError(p.input, p.cur.Pos, 0, ErrEmptyInput, "empty version string")
	}
	if p.cur.Type == TokenSpace {
		if p.peek.Type == TokenEOF {
			return nil, newParseError(p.input, p.cur.Pos, len(p.cur.Literal), ErrEmptyInput, "empty version string")
		}
		return nil, newParseError(p.input, p.cur.Pos, len(p.cur.Literal), ErrSyntax, "unexpected leading whitespace")
	}

	v, _, err := p.parseVersionInStream(false)
	if err != nil {
		return nil, err
	}

	if p.cur.Type != TokenEOF {
		if p.cur.Type == TokenIllegal {
			return nil, newParseError(p.input, p.cur.Pos, len(p.cur.Literal), ErrLexical, "unexpected character %q", p.cur.Literal)
		}
		if p.cur.Type == TokenSpace {
			return nil, newParseError(p.input, p.cur.Pos, len(p.cur.Literal), ErrSyntax, "unexpected whitespace inside or after version")
		}
		return nil, newParseError(p.input, p.cur.Pos, len(p.cur.Literal), ErrSyntax, "unexpected trailing token %q", p.cur.Literal)
	}

	return v, nil
}

// parseVersionInStream parses a version starting at p.cur.
// When allowWildcard is true, wildcard forms ("*", "x", "X", "1.*", "1.2.x") are also accepted.
// For bare wildcard ("*" / "x" / "X"), it returns (nil, true, nil).
// For prefix wildcard ("1.2.*"), it returns a *Version with segments [1, 2] and wildcard=true.
func (p *Parser) parseVersionInStream(allowWildcard bool) (*Version, bool, error) {
	startPos := p.cur.Pos
	endPos := startPos

	// Bare wildcard: "*", "x", "X", "*.*.*", "x.x.x"
	if allowWildcard && isWildcardToken(p.cur) {
		endPos = p.cur.End()
		p.advance()
		tailEnd, err := p.consumeTrailingWildcards(1)
		if err != nil {
			return nil, false, err
		}
		if tailEnd > endPos {
			endPos = tailEnd
		}
		return nil, true, nil
	}

	vPrefix := false
	if p.cur.Type == TokenIdent && (p.cur.Literal == "v" || p.cur.Literal == "V") {
		if !p.opts.AllowVPrefix {
			return nil, false, newParseError(p.input, p.cur.Pos, len(p.cur.Literal), ErrSyntax, "version prefix %q is not allowed", p.cur.Literal)
		}
		prefixLit := p.cur.Literal
		prefixPos := p.cur.Pos
		p.advance()
		if p.cur.Type == TokenSpace {
			return nil, false, newParseError(p.input, p.cur.Pos, len(p.cur.Literal), ErrSyntax, "unexpected whitespace after %q prefix", prefixLit)
		}
		if p.cur.Type != TokenNumber {
			if p.cur.Type == TokenEOF {
				return nil, false, newParseError(p.input, prefixPos, len(prefixLit), ErrSyntax, "expected version number after %q prefix", prefixLit)
			}
			if p.cur.Type == TokenIllegal {
				return nil, false, newParseError(p.input, p.cur.Pos, len(p.cur.Literal), ErrLexical, "unexpected character %q after %q prefix", p.cur.Literal, prefixLit)
			}
			return nil, false, newParseError(p.input, p.cur.Pos, len(p.cur.Literal), ErrSyntax, "expected version number after %q prefix, got %q", prefixLit, p.cur.Literal)
		}
		vPrefix = true
	}

	// First numeric core segment is mandatory.
	seg, err := p.parseCoreSegment()
	if err != nil {
		return nil, false, err
	}
	v := &Version{vPrefix: vPrefix, segLen: 1}
	v.segBuf[0] = seg
	endPos = p.cur.End()
	p.advance()

	isWildcard := false
	for p.cur.Type == TokenDot {
		dotPos := p.cur.Pos
		if !p.opts.AllowArbitrarySegments && v.segLen >= 3 {
			return nil, false, newParseError(p.input, dotPos, 1, ErrSyntax, "strict SemVer allows at most 3 core segments")
		}
		p.advance()

		if allowWildcard && isWildcardToken(p.cur) {
			isWildcard = true
			endPos = p.cur.End()
			p.advance()
			tailEnd, err := p.consumeTrailingWildcards(int(v.segLen) + 1)
			if err != nil {
				return nil, false, err
			}
			if tailEnd > endPos {
				endPos = tailEnd
			}
			break
		}

		if p.cur.Type == TokenDot {
			return nil, false, newParseError(p.input, p.cur.Pos, len(p.cur.Literal), ErrSyntax, "empty version segment")
		}
		if p.cur.Type == TokenEOF {
			return nil, false, newParseError(p.input, dotPos, 1, ErrSyntax, "trailing dot with missing version segment")
		}
		if p.cur.Type == TokenSpace {
			return nil, false, newParseError(p.input, p.cur.Pos, len(p.cur.Literal), ErrSyntax, "unexpected whitespace after '.'")
		}

		seg, err = p.parseCoreSegment()
		if err != nil {
			return nil, false, err
		}
		if v.segLen >= maxVersionSegments {
			return nil, false, newParseError(p.input, p.cur.Pos, len(p.cur.Literal), ErrOverflow, "version segment count exceeds maximum (%d)", maxVersionSegments)
		}
		if v.segLen < 4 {
			v.segBuf[v.segLen] = seg
		} else if seg != 0 {
			// Keep extraSegs normalized with no trailing zeros so comparisons stay O(min(nonZeroLen)).
			need := int(v.segLen) - 3
			if cap(v.extraSegs) < need {
				newCap := cap(v.extraSegs) * 2
				if newCap < need {
					newCap = need
				}
				grown := make([]uint64, need, newCap)
				copy(grown, v.extraSegs)
				v.extraSegs = grown
			} else {
				v.extraSegs = v.extraSegs[:need]
			}
			v.extraSegs[need-1] = seg
		}
		v.segLen++
		endPos = p.cur.End()
		p.advance()
	}

	if !isWildcard && !p.opts.AllowArbitrarySegments && v.segLen != 3 {
		return nil, false, newParseError(p.input, startPos, endPos-startPos, ErrSyntax, "strict SemVer requires exactly 3 numeric segments, got %d", v.segLen)
	}

	if !isWildcard && p.cur.Type == TokenHyphen {
		p.advance()
		var preEnd int
		v.prerelease, v.prereleaseRaw, preEnd, err = p.parsePrerelease()
		if err != nil {
			return nil, false, err
		}
		endPos = preEnd
	}

	if !isWildcard && p.cur.Type == TokenPlus {
		p.advance()
		var metaEnd int
		v.metadata, v.metadataRaw, metaEnd, err = p.parseMetadata()
		if err != nil {
			return nil, false, err
		}
		endPos = metaEnd
	}

	v.original = p.input[startPos:endPos]
	return v, isWildcard, nil
}

func (p *Parser) consumeTrailingWildcards(currentSegs int) (int, error) {
	endPos := 0
	totalSegs := currentSegs
	for p.cur.Type == TokenDot {
		dotPos := p.cur.Pos
		if !p.opts.AllowArbitrarySegments && totalSegs >= 3 {
			return 0, newParseError(p.input, dotPos, 1, ErrSyntax, "strict SemVer allows at most 3 segments in a wildcard")
		}
		p.advance()
		if !isWildcardToken(p.cur) {
			if p.cur.Type == TokenEOF {
				return 0, newParseError(p.input, dotPos, 1, ErrSyntax, "trailing dot after wildcard")
			}
			if p.cur.Type == TokenIllegal {
				return 0, newParseError(p.input, p.cur.Pos, len(p.cur.Literal), ErrLexical, "unexpected character %q", p.cur.Literal)
			}
			return 0, newParseError(p.input, p.cur.Pos, len(p.cur.Literal), ErrSyntax, "wildcard must be followed only by wildcard segments, got %q", p.cur.Literal)
		}
		endPos = p.cur.End()
		totalSegs++
		p.advance()
	}
	if err := p.validateAfterWildcard(); err != nil {
		return 0, err
	}
	return endPos, nil
}

func (p *Parser) validateAfterWildcard() error {
	switch p.cur.Type {
	case TokenHyphen, TokenPlus:
		return newParseError(p.input, p.cur.Pos, len(p.cur.Literal), ErrSyntax, "prerelease or build metadata cannot follow a wildcard")
	case TokenNumber, TokenIdent, TokenWildcard:
		return newParseError(p.input, p.cur.Pos, len(p.cur.Literal), ErrSyntax, "unexpected token %q after wildcard", p.cur.Literal)
	case TokenIllegal:
		return newParseError(p.input, p.cur.Pos, len(p.cur.Literal), ErrLexical, "unexpected character %q", p.cur.Literal)
	default:
		return nil
	}
}

func isWildcardToken(tok Token) bool {
	if tok.Type == TokenWildcard {
		return true
	}
	return tok.Type == TokenIdent && (tok.Literal == "x" || tok.Literal == "X")
}

func (p *Parser) parseCoreSegment() (uint64, error) {
	if p.cur.Type == TokenIllegal {
		return 0, newParseError(p.input, p.cur.Pos, len(p.cur.Literal), ErrLexical, "unexpected character %q", p.cur.Literal)
	}
	if p.cur.Type == TokenEOF {
		return 0, newParseError(p.input, p.cur.Pos, 0, ErrSyntax, "expected numeric version segment, got end of input")
	}
	if p.cur.Type != TokenNumber {
		return 0, newParseError(p.input, p.cur.Pos, len(p.cur.Literal), ErrSyntax, "expected numeric version segment, got %q", p.cur.Literal)
	}
	lit := p.cur.Literal
	if !p.opts.AllowLeadingZeros && len(lit) > 1 && lit[0] == '0' {
		return 0, newParseError(p.input, p.cur.Pos, len(lit), ErrSyntax, "leading zero in numeric segment %q is not allowed", lit)
	}
	val, ok := parseUintFast(trimLeadingZeros(lit))
	if !ok {
		return 0, newParseError(p.input, p.cur.Pos, len(lit), ErrOverflow, "numeric segment %q overflows uint64", lit)
	}
	return val, nil
}

// parseUintFast parses a normalized (no leading zeros, except "0") non-empty string
// of ASCII digits into uint64 with zero heap allocations.
func parseUintFast(s string) (uint64, bool) {
	if len(s) > 20 || (len(s) == 20 && s > "18446744073709551615") {
		return 0, false
	}
	var n uint64
	for i := 0; i < len(s); i++ {
		n = n*10 + uint64(s[i]-'0')
	}
	return n, true
}

func isIdentPart(t TokenType) bool {
	return t == TokenNumber || t == TokenIdent || t == TokenHyphen
}

func (p *Parser) parsePrerelease() ([]PrereleaseIdent, string, int, error) {
	preStart := p.cur.Pos
	idents := make([]PrereleaseIdent, 0, 2)
	lastEnd := preStart

	for {
		if !isIdentPart(p.cur.Type) {
			if p.cur.Type == TokenIllegal {
				return nil, "", 0, newParseError(p.input, p.cur.Pos, len(p.cur.Literal), ErrLexical, "unexpected character %q in prerelease", p.cur.Literal)
			}
			return nil, "", 0, newParseError(p.input, p.cur.Pos, len(p.cur.Literal), ErrSyntax, "empty prerelease identifier")
		}

		idStart := p.cur.Pos
		firstType := p.cur.Type
		tokenCount := 0
		idEnd := idStart

		for isIdentPart(p.cur.Type) {
			idEnd = p.cur.End()
			tokenCount++
			p.advance()
		}

		raw := p.input[idStart:idEnd]
		var ident PrereleaseIdent
		if tokenCount == 1 && firstType == TokenNumber {
			if !p.opts.AllowLeadingZeros && len(raw) > 1 && raw[0] == '0' {
				return nil, "", 0, newParseError(p.input, idStart, len(raw), ErrSyntax, "leading zero in numeric prerelease identifier %q is not allowed", raw)
			}
			ident = newNumericPrereleaseIdent(raw)
		} else {
			ident = newAlphanumericPrereleaseIdent(raw)
		}

		idents = append(idents, ident)
		lastEnd = idEnd

		if p.cur.Type == TokenDot {
			p.advance()
			continue
		}
		break
	}

	return idents, p.input[preStart:lastEnd], lastEnd, nil
}

func (p *Parser) parseMetadata() ([]string, string, int, error) {
	metaStart := p.cur.Pos
	idents := make([]string, 0, 4)
	lastEnd := metaStart

	for {
		if !isIdentPart(p.cur.Type) {
			if p.cur.Type == TokenIllegal {
				return nil, "", 0, newParseError(p.input, p.cur.Pos, len(p.cur.Literal), ErrLexical, "unexpected character %q in build metadata", p.cur.Literal)
			}
			return nil, "", 0, newParseError(p.input, p.cur.Pos, len(p.cur.Literal), ErrSyntax, "empty build metadata identifier")
		}

		idStart := p.cur.Pos
		idEnd := idStart
		for isIdentPart(p.cur.Type) {
			idEnd = p.cur.End()
			p.advance()
		}

		idents = append(idents, p.input[idStart:idEnd])
		lastEnd = idEnd

		if p.cur.Type == TokenDot {
			p.advance()
			continue
		}
		break
	}

	return idents, p.input[metaStart:lastEnd], lastEnd, nil
}
