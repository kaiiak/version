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

// parser parses version strings and version constraint expressions from an embedded lexer.
type parser struct {
	lex   lexer
	input string
	opts  ParseOptions
	cur   token
	peek  token
}

func (p *parser) advance() {
	p.cur = p.peek
	p.peek = p.lex.nextToken()
}

func (p *parser) skipSpaces() {
	for p.cur.typ == tokSpace {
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
	p := parser{lex: lexer{input: s}, input: s, opts: opts}
	p.advance()
	p.advance()
	return p.parseVersion()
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

// parseVersion parses a single standalone version from the parser's token stream.
// The entire stream must be consumed; any leading/trailing whitespace or extra tokens fail.
func (p *parser) parseVersion() (*Version, error) {
	if p.cur.typ == tokEOF {
		return nil, newParseError(p.input, p.cur.pos, 0, ErrEmptyInput, "empty version string")
	}
	if p.cur.typ == tokSpace {
		if p.peek.typ == tokEOF {
			return nil, newParseError(p.input, p.cur.pos, len(p.cur.literal), ErrEmptyInput, "empty version string")
		}
		return nil, newParseError(p.input, p.cur.pos, len(p.cur.literal), ErrSyntax, "unexpected leading whitespace")
	}

	v, _, err := p.parseVersionInStream(false)
	if err != nil {
		return nil, err
	}

	if p.cur.typ != tokEOF {
		if p.cur.typ == tokIllegal {
			return nil, newParseError(p.input, p.cur.pos, len(p.cur.literal), ErrLexical, "unexpected character %q", p.cur.literal)
		}
		if p.cur.typ == tokSpace {
			return nil, newParseError(p.input, p.cur.pos, len(p.cur.literal), ErrSyntax, "unexpected whitespace inside or after version")
		}
		return nil, newParseError(p.input, p.cur.pos, len(p.cur.literal), ErrSyntax, "unexpected trailing token %q", p.cur.literal)
	}

	return v, nil
}

// parseVersionInStream parses a version starting at p.cur.
// When allowWildcard is true, wildcard forms ("*", "x", "X", "1.*", "1.2.x") are also accepted.
// For bare wildcard ("*" / "x" / "X"), it returns (nil, true, nil).
// For prefix wildcard ("1.2.*"), it returns a *Version with segments [1, 2] and wildcard=true.
func (p *parser) parseVersionInStream(allowWildcard bool) (*Version, bool, error) {
	startPos := p.cur.pos
	endPos := startPos

	// Bare wildcard: "*", "x", "X", "*.*.*", "x.x.x"
	if allowWildcard && isWildcardToken(p.cur) {
		endPos = p.cur.end()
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
	if p.cur.typ == tokIdent && (p.cur.literal == "v" || p.cur.literal == "V") {
		if !p.opts.AllowVPrefix {
			return nil, false, newParseError(p.input, p.cur.pos, len(p.cur.literal), ErrSyntax, "version prefix %q is not allowed", p.cur.literal)
		}
		prefixLit := p.cur.literal
		prefixPos := p.cur.pos
		p.advance()
		if p.cur.typ == tokSpace {
			return nil, false, newParseError(p.input, p.cur.pos, len(p.cur.literal), ErrSyntax, "unexpected whitespace after %q prefix", prefixLit)
		}
		if p.cur.typ != tokNumber {
			if p.cur.typ == tokEOF {
				return nil, false, newParseError(p.input, prefixPos, len(prefixLit), ErrSyntax, "expected version number after %q prefix", prefixLit)
			}
			if p.cur.typ == tokIllegal {
				return nil, false, newParseError(p.input, p.cur.pos, len(p.cur.literal), ErrLexical, "unexpected character %q after %q prefix", p.cur.literal, prefixLit)
			}
			return nil, false, newParseError(p.input, p.cur.pos, len(p.cur.literal), ErrSyntax, "expected version number after %q prefix, got %q", prefixLit, p.cur.literal)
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
	endPos = p.cur.end()
	p.advance()

	isWildcard := false
	for p.cur.typ == tokDot {
		dotPos := p.cur.pos
		if !p.opts.AllowArbitrarySegments && v.segLen >= 3 {
			return nil, false, newParseError(p.input, dotPos, 1, ErrSyntax, "strict SemVer allows at most 3 core segments")
		}
		p.advance()

		if allowWildcard && isWildcardToken(p.cur) {
			isWildcard = true
			endPos = p.cur.end()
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

		if p.cur.typ == tokDot {
			return nil, false, newParseError(p.input, p.cur.pos, len(p.cur.literal), ErrSyntax, "empty version segment")
		}
		if p.cur.typ == tokEOF {
			return nil, false, newParseError(p.input, dotPos, 1, ErrSyntax, "trailing dot with missing version segment")
		}
		if p.cur.typ == tokSpace {
			return nil, false, newParseError(p.input, p.cur.pos, len(p.cur.literal), ErrSyntax, "unexpected whitespace after '.'")
		}

		seg, err = p.parseCoreSegment()
		if err != nil {
			return nil, false, err
		}
		if v.segLen >= maxVersionSegments {
			return nil, false, newParseError(p.input, p.cur.pos, len(p.cur.literal), ErrOverflow, "version segment count exceeds maximum (%d)", maxVersionSegments)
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
		endPos = p.cur.end()
		p.advance()
	}

	if !isWildcard && !p.opts.AllowArbitrarySegments && v.segLen != 3 {
		if p.cur.typ == tokIllegal {
			return nil, false, newParseError(p.input, p.cur.pos, len(p.cur.literal), ErrLexical, "unexpected character %q", p.cur.literal)
		}
		return nil, false, newParseError(p.input, startPos, endPos-startPos, ErrSyntax, "strict SemVer requires exactly 3 numeric segments, got %d", v.segLen)
	}

	if !isWildcard && p.cur.typ == tokHyphen {
		p.advance()
		var preEnd int
		v.prerelease, v.prereleaseRaw, preEnd, err = p.parsePrerelease()
		if err != nil {
			return nil, false, err
		}
		endPos = preEnd
	}

	if !isWildcard && p.cur.typ == tokPlus {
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

func (p *parser) consumeTrailingWildcards(currentSegs int) (int, error) {
	endPos := 0
	totalSegs := currentSegs
	for p.cur.typ == tokDot {
		dotPos := p.cur.pos
		if !p.opts.AllowArbitrarySegments && totalSegs >= 3 {
			return 0, newParseError(p.input, dotPos, 1, ErrSyntax, "strict SemVer allows at most 3 segments in a wildcard")
		}
		p.advance()
		if !isWildcardToken(p.cur) {
			if p.cur.typ == tokEOF {
				return 0, newParseError(p.input, dotPos, 1, ErrSyntax, "trailing dot after wildcard")
			}
			if p.cur.typ == tokIllegal {
				return 0, newParseError(p.input, p.cur.pos, len(p.cur.literal), ErrLexical, "unexpected character %q", p.cur.literal)
			}
			return 0, newParseError(p.input, p.cur.pos, len(p.cur.literal), ErrSyntax, "wildcard must be followed only by wildcard segments, got %q", p.cur.literal)
		}
		endPos = p.cur.end()
		totalSegs++
		p.advance()
	}
	if err := p.validateAfterWildcard(); err != nil {
		return 0, err
	}
	return endPos, nil
}

func (p *parser) validateAfterWildcard() error {
	switch p.cur.typ {
	case tokHyphen, tokPlus:
		return newParseError(p.input, p.cur.pos, len(p.cur.literal), ErrSyntax, "prerelease or build metadata cannot follow a wildcard")
	case tokNumber, tokIdent, tokWildcard:
		return newParseError(p.input, p.cur.pos, len(p.cur.literal), ErrSyntax, "unexpected token %q after wildcard", p.cur.literal)
	case tokIllegal:
		return newParseError(p.input, p.cur.pos, len(p.cur.literal), ErrLexical, "unexpected character %q", p.cur.literal)
	default:
		return nil
	}
}

func isWildcardToken(tok token) bool {
	if tok.typ == tokWildcard {
		return true
	}
	return tok.typ == tokIdent && (tok.literal == "x" || tok.literal == "X")
}

func (p *parser) parseCoreSegment() (uint64, error) {
	if p.cur.typ == tokIllegal {
		return 0, newParseError(p.input, p.cur.pos, len(p.cur.literal), ErrLexical, "unexpected character %q", p.cur.literal)
	}
	if p.cur.typ == tokEOF {
		return 0, newParseError(p.input, p.cur.pos, 0, ErrSyntax, "expected numeric version segment, got end of input")
	}
	if p.cur.typ != tokNumber {
		return 0, newParseError(p.input, p.cur.pos, len(p.cur.literal), ErrSyntax, "expected numeric version segment, got %q", p.cur.literal)
	}
	lit := p.cur.literal
	if !p.opts.AllowLeadingZeros && len(lit) > 1 && lit[0] == '0' {
		return 0, newParseError(p.input, p.cur.pos, len(lit), ErrSyntax, "leading zero in numeric segment %q is not allowed", lit)
	}
	val, ok := parseUintFast(trimLeadingZeros(lit))
	if !ok {
		return 0, newParseError(p.input, p.cur.pos, len(lit), ErrOverflow, "numeric segment %q overflows uint64", lit)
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

func isIdentPart(t tokenType) bool {
	return t == tokNumber || t == tokIdent || t == tokHyphen
}

func (p *parser) parsePrerelease() ([]PrereleaseIdent, string, int, error) {
	preStart := p.cur.pos
	idents := make([]PrereleaseIdent, 0, 2)
	lastEnd := preStart

	for {
		if !isIdentPart(p.cur.typ) {
			if p.cur.typ == tokIllegal {
				return nil, "", 0, newParseError(p.input, p.cur.pos, len(p.cur.literal), ErrLexical, "unexpected character %q in prerelease", p.cur.literal)
			}
			return nil, "", 0, newParseError(p.input, p.cur.pos, len(p.cur.literal), ErrSyntax, "empty prerelease identifier")
		}

		idStart := p.cur.pos
		firstType := p.cur.typ
		tokenCount := 0
		idEnd := idStart

		for isIdentPart(p.cur.typ) {
			idEnd = p.cur.end()
			tokenCount++
			p.advance()
		}

		raw := p.input[idStart:idEnd]
		var ident PrereleaseIdent
		if tokenCount == 1 && firstType == tokNumber {
			if !p.opts.AllowLeadingZeros && len(raw) > 1 && raw[0] == '0' {
				return nil, "", 0, newParseError(p.input, idStart, len(raw), ErrSyntax, "leading zero in numeric prerelease identifier %q is not allowed", raw)
			}
			ident = newNumericPrereleaseIdent(raw)
		} else {
			ident = newAlphanumericPrereleaseIdent(raw)
		}

		idents = append(idents, ident)
		lastEnd = idEnd

		if p.cur.typ == tokDot {
			p.advance()
			continue
		}
		break
	}

	return idents, p.input[preStart:lastEnd], lastEnd, nil
}

func (p *parser) parseMetadata() ([]string, string, int, error) {
	metaStart := p.cur.pos
	idents := make([]string, 0, 4)
	lastEnd := metaStart

	for {
		if !isIdentPart(p.cur.typ) {
			if p.cur.typ == tokIllegal {
				return nil, "", 0, newParseError(p.input, p.cur.pos, len(p.cur.literal), ErrLexical, "unexpected character %q in build metadata", p.cur.literal)
			}
			return nil, "", 0, newParseError(p.input, p.cur.pos, len(p.cur.literal), ErrSyntax, "empty build metadata identifier")
		}

		idStart := p.cur.pos
		idEnd := idStart
		for isIdentPart(p.cur.typ) {
			idEnd = p.cur.end()
			p.advance()
		}

		idents = append(idents, p.input[idStart:idEnd])
		lastEnd = idEnd

		if p.cur.typ == tokDot {
			p.advance()
			continue
		}
		break
	}

	return idents, p.input[metaStart:lastEnd], lastEnd, nil
}
