package version

import (
	"fmt"
	"math"
	"strings"
)

// Operator represents a comparison or range operator in a version constraint.
type Operator int

const (
	opInvalid            Operator = iota
	OpEqual                       // =, ==, or implicit
	OpNotEqual                    // !=
	OpLessThan                    // <
	OpLessThanOrEqual             // <=
	OpGreaterThan                 // >
	OpGreaterThanOrEqual          // >=
	OpPessimistic                 // ~>
	OpTilde                       // ~
	OpCaret                       // ^
	OpWildcard                    // *, 1.*, 1.2.x (also = 1.2.*)
	OpNotWildcard                 // != *, != 1.*, != 1.2.x
)

var operatorNames = [...]string{
	opInvalid:            "",
	OpEqual:              "=",
	OpNotEqual:           "!=",
	OpLessThan:           "<",
	OpLessThanOrEqual:    "<=",
	OpGreaterThan:        ">",
	OpGreaterThanOrEqual: ">=",
	OpPessimistic:        "~>",
	OpTilde:              "~",
	OpCaret:              "^",
	OpWildcard:           "=",
	OpNotWildcard:        "!=",
}

// String returns the canonical textual representation of the operator.
func (op Operator) String() string {
	if op > opInvalid && int(op) < len(operatorNames) {
		return operatorNames[op]
	}
	return fmt.Sprintf("Operator(%d)", int(op))
}

// CheckOptions configures how version constraints are evaluated against candidate versions.
type CheckOptions struct {
	// IncludePrerelease disables the default SemVer prerelease opt-in guard.
	// When false (default), a prerelease candidate version only satisfies an AND-group
	// if at least one comparator in that group specifies a prerelease with the same
	// numeric core version.
	IncludePrerelease bool
}

// Constraint represents a single immutable atomic version constraint
// (for example ">= 1.2.0" or "~> 1.2") produced by parsing a constraint expression.
type Constraint struct {
	op       Operator
	version  *Version // target version (nil for bare wildcard "*" / "x")
	original string   // original text slice for this atomic constraint
	pos      int      // 0-based start byte offset in the input string

	upperBuf   [4]uint64
	upperExtra []uint64
	hasUpper   bool
}

// Op returns the comparison or range operator of this constraint.
func (c Constraint) Op() Operator {
	return c.op
}

// Version returns an independent copy of the constraint's target version,
// or nil for bare wildcard constraints ("*" / "x") and zero-value Constraints.
func (c Constraint) Version() *Version {
	return c.version.clone()
}

// Original returns the original text slice for this atomic constraint.
func (c Constraint) Original() string {
	return c.original
}

// Pos returns the 0-based start byte offset of this constraint in the input string.
func (c Constraint) Pos() int {
	return c.pos
}

// String returns the canonical string representation of this constraint.
func (c Constraint) String() string {
	switch c.op {
	case opInvalid:
		return ""
	case OpWildcard:
		if c.version == nil {
			return "*"
		}
		return c.version.String() + ".*"
	case OpNotWildcard:
		if c.version == nil {
			return "!= *"
		}
		return "!= " + c.version.String() + ".*"
	default:
		return c.op.String() + " " + c.version.String()
	}
}

// MarshalText implements encoding.TextMarshaler for Constraint.
func (c Constraint) MarshalText() ([]byte, error) {
	return []byte(c.String()), nil
}

// Check reports whether v satisfies this single constraint using default CheckOptions.
func (c Constraint) Check(v *Version) bool {
	return c.CheckWithOptions(v, CheckOptions{})
}

// CheckWithOptions reports whether v satisfies this single constraint under opts.
func (c Constraint) CheckWithOptions(v *Version, opts CheckOptions) bool {
	if c.op == opInvalid || v == nil || v.segLen == 0 {
		return false
	}
	if !opts.IncludePrerelease && len(v.prerelease) > 0 {
		if c.version == nil || len(c.version.prerelease) == 0 || !c.version.CoreEqual(v) {
			return false
		}
	}
	return c.matchRaw(v)
}

func (c *Constraint) matchRaw(v *Version) bool {
	switch c.op {
	case OpEqual:
		return compareNonNil(v, c.version) == 0
	case OpNotEqual:
		return compareNonNil(v, c.version) != 0
	case OpLessThan:
		return compareNonNil(v, c.version) < 0
	case OpLessThanOrEqual:
		return compareNonNil(v, c.version) <= 0
	case OpGreaterThan:
		return compareNonNil(v, c.version) > 0
	case OpGreaterThanOrEqual:
		return compareNonNil(v, c.version) >= 0
	case OpPessimistic, OpTilde, OpCaret:
		if compareNonNil(v, c.version) < 0 {
			return false
		}
		return c.belowUpper(v)
	case OpWildcard:
		return c.matchWildcardRaw(v)
	default: // OpNotWildcard
		return !c.matchWildcardRaw(v)
	}
}

func (c *Constraint) belowUpper(v *Version) bool {
	if !c.hasUpper {
		return true
	}
	if v.segBuf[0] != c.upperBuf[0] {
		return v.segBuf[0] < c.upperBuf[0]
	}
	if v.segBuf[1] != c.upperBuf[1] {
		return v.segBuf[1] < c.upperBuf[1]
	}
	if v.segBuf[2] != c.upperBuf[2] {
		return v.segBuf[2] < c.upperBuf[2]
	}
	if v.segBuf[3] != c.upperBuf[3] {
		return v.segBuf[3] < c.upperBuf[3]
	}
	if len(v.extraSegs) == 0 && len(c.upperExtra) == 0 {
		return false
	}
	return compareSegments(v.extraSegs, c.upperExtra) < 0
}

func (c *Constraint) matchWildcardRaw(v *Version) bool {
	if c.version == nil {
		return true
	}
	if compareCoreNonNil(v, c.version) < 0 {
		return false
	}
	return c.belowUpper(v)
}

type constraintGroup struct {
	items         []Constraint
	hasPrerelease bool
}

// Constraints represents a parsed version constraint expression in Disjunctive Normal Form:
// comma-separated constraints within a group are ANDed, and "||"-separated groups are ORed.
type Constraints struct {
	groups   []constraintGroup
	original string
}

// ParseConstraints parses a version constraint expression using loose SemVer rules.
//
// Supported syntax:
//   - Operators: =, ==, !=, <, <=, >, >=, ~>, ~, ^ (omitting operator implies =)
//   - Wildcards: *, x, X, *.*.*, 1.*, 1.2.x, 0.x.x (with optional =, ==, or !=)
//   - Hyphen ranges: 1.0.0 - 2.0.0 (inclusive >= 1.0.0, <= 2.0.0)
//   - Combinators: ',' for logical AND, '||' for logical OR (AND binds tighter than OR)
func ParseConstraints(s string) (*Constraints, error) {
	return ParseConstraintsWithOptions(s, LooseOptions())
}

// ParseConstraintsWithOptions parses a version constraint expression using custom ParseOptions.
func ParseConstraintsWithOptions(s string, opts ParseOptions) (*Constraints, error) {
	p := parser{lex: lexer{input: s}, input: s, opts: opts}
	p.advance()
	p.advance()
	return p.parseConstraints()
}

// MustParseConstraints parses a constraint expression using ParseConstraints and panics on error.
func MustParseConstraints(s string) *Constraints {
	c, err := ParseConstraints(s)
	if err != nil {
		panic(err)
	}
	return c
}

// parseConstraints parses a full constraint expression from the parser's token stream.
func (p *parser) parseConstraints() (*Constraints, error) {
	p.skipSpaces()
	if p.cur.typ == tokEOF {
		return nil, newParseError(p.input, p.cur.pos, 0, ErrEmptyInput, "empty constraint expression")
	}

	groups := make([]constraintGroup, 0, 1)
	for {
		group, err := p.parseConstraintGroup()
		if err != nil {
			return nil, err
		}
		groups = append(groups, group)

		p.skipSpaces()
		if p.cur.typ == tokOr {
			orPos := p.cur.pos
			p.advance()
			p.skipSpaces()
			if p.cur.typ == tokEOF {
				return nil, newParseError(p.input, orPos, 2, ErrSyntax, "expected constraint after '||'")
			}
			continue
		}
		if p.cur.typ != tokEOF {
			if p.cur.typ == tokIllegal {
				return nil, newParseError(p.input, p.cur.pos, len(p.cur.literal), ErrLexical, "unexpected character %q", p.cur.literal)
			}
			return nil, newParseError(p.input, p.cur.pos, len(p.cur.literal), ErrSyntax, "expected ',' or '||' between constraints, got %q", p.cur.literal)
		}
		break
	}

	return &Constraints{
		groups:   groups,
		original: p.input,
	}, nil
}

func (p *parser) parseConstraintGroup() (constraintGroup, error) {
	g := constraintGroup{
		items: make([]Constraint, 0, 2),
	}
	for {
		p.skipSpaces()
		c, explicitOp, isWildcard, err := p.parseSingleConstraint()
		if err != nil {
			return constraintGroup{}, err
		}

		hadSpace := p.cur.typ == tokSpace
		p.skipSpaces()

		// Hyphen range: "<lower> - <upper>" (spaces around '-' distinguish it from prereleases).
		if hadSpace && p.cur.typ == tokHyphen {
			hyphenPos := p.cur.pos
			if explicitOp {
				return constraintGroup{}, newParseError(p.input, hyphenPos, 1, ErrSyntax, "hyphen range cannot be combined with an explicit operator")
			}
			if isWildcard {
				return constraintGroup{}, newParseError(p.input, hyphenPos, 1, ErrSyntax, "wildcard is not allowed in hyphen range")
			}
			p.advance()
			if p.cur.typ == tokEOF {
				return constraintGroup{}, newParseError(p.input, hyphenPos, 1, ErrSyntax, "expected upper version after '-' in hyphen range")
			}
			if p.cur.typ == tokIllegal {
				return constraintGroup{}, newParseError(p.input, p.cur.pos, len(p.cur.literal), ErrLexical, "unexpected character %q", p.cur.literal)
			}
			if p.cur.typ != tokSpace {
				return constraintGroup{}, newParseError(p.input, p.cur.pos, len(p.cur.literal), ErrSyntax, "expected whitespace after '-' in hyphen range")
			}
			p.skipSpaces()

			upperPos := p.cur.pos
			upperV, upperWild, err := p.parseVersionInStream(true)
			if err != nil {
				return constraintGroup{}, err
			}
			if err := p.validateConstraintVersionEnd(); err != nil {
				return constraintGroup{}, err
			}
			if upperWild {
				return constraintGroup{}, newParseError(p.input, upperPos, p.cur.pos-upperPos, ErrSyntax, "wildcard is not allowed in hyphen range")
			}

			c.op = OpGreaterThanOrEqual
			upperC := Constraint{
				op:       OpLessThanOrEqual,
				version:  upperV,
				original: strings.TrimSpace(p.input[upperPos:p.cur.pos]),
				pos:      upperPos,
			}
			if len(c.version.prerelease) > 0 || len(upperV.prerelease) > 0 {
				g.hasPrerelease = true
			}
			g.items = append(g.items, c, upperC)
			p.skipSpaces()
		} else {
			if c.version != nil && len(c.version.prerelease) > 0 {
				g.hasPrerelease = true
			}
			g.items = append(g.items, c)
		}

		if p.cur.typ == tokComma {
			commaPos := p.cur.pos
			p.advance()
			p.skipSpaces()
			if p.cur.typ == tokEOF || p.cur.typ == tokOr {
				return constraintGroup{}, newParseError(p.input, commaPos, 1, ErrSyntax, "expected constraint after ','")
			}
			continue
		}
		break
	}
	return g, nil
}

func (p *parser) validateConstraintVersionEnd() error {
	switch p.cur.typ {
	case tokSpace, tokComma, tokOr, tokEOF:
		return nil
	case tokIllegal:
		return newParseError(p.input, p.cur.pos, len(p.cur.literal), ErrLexical, "unexpected character %q", p.cur.literal)
	default:
		return newParseError(p.input, p.cur.pos, len(p.cur.literal), ErrSyntax, "unexpected token %q in version", p.cur.literal)
	}
}

func (p *parser) parseSingleConstraint() (Constraint, bool, bool, error) {
	startPos := p.cur.pos
	op := OpEqual
	explicitOp := false
	opLit := ""

	switch p.cur.typ {
	case tokEq:
		op = OpEqual
		explicitOp = true
		opLit = p.cur.literal
		p.advance()
	case tokNeq:
		op = OpNotEqual
		explicitOp = true
		opLit = p.cur.literal
		p.advance()
	case tokLt:
		op = OpLessThan
		explicitOp = true
		opLit = p.cur.literal
		p.advance()
	case tokLte:
		op = OpLessThanOrEqual
		explicitOp = true
		opLit = p.cur.literal
		p.advance()
	case tokGt:
		op = OpGreaterThan
		explicitOp = true
		opLit = p.cur.literal
		p.advance()
	case tokGte:
		op = OpGreaterThanOrEqual
		explicitOp = true
		opLit = p.cur.literal
		p.advance()
	case tokPessimistic:
		op = OpPessimistic
		explicitOp = true
		opLit = p.cur.literal
		p.advance()
	case tokTilde:
		op = OpTilde
		explicitOp = true
		opLit = p.cur.literal
		p.advance()
	case tokCaret:
		op = OpCaret
		explicitOp = true
		opLit = p.cur.literal
		p.advance()
	case tokComma, tokOr:
		return Constraint{}, false, false, newParseError(p.input, p.cur.pos, len(p.cur.literal), ErrSyntax, "unexpected %q before constraint", p.cur.literal)
	case tokIllegal:
		return Constraint{}, false, false, newParseError(p.input, p.cur.pos, len(p.cur.literal), ErrLexical, "unexpected character %q", p.cur.literal)
	}

	if explicitOp {
		p.skipSpaces()
	}

	verPos := p.cur.pos
	v, isWildcard, err := p.parseVersionInStream(true)
	if err != nil {
		return Constraint{}, false, false, err
	}

	// Ensure the version ended cleanly at a delimiter (space, ',', '||', or EOF)
	// rather than an adjacent unexpected token such as "1.2.3a" or "1.2.3+a+b".
	if err := p.validateConstraintVersionEnd(); err != nil {
		return Constraint{}, false, false, err
	}

	endPos := p.cur.pos
	raw := strings.TrimSpace(p.input[startPos:endPos])

	if isWildcard {
		switch op {
		case OpEqual:
			op = OpWildcard
		case OpNotEqual:
			op = OpNotWildcard
		default:
			return Constraint{}, false, false, newParseError(p.input, verPos, endPos-verPos, ErrSyntax, "wildcard is not allowed with operator %q", opLit)
		}
	}

	c := Constraint{
		op:       op,
		version:  v,
		original: raw,
		pos:      startPos,
	}
	c.upperBuf, c.upperExtra, c.hasUpper = computeUpperBound(op, v)
	return c, explicitOp, isWildcard, nil
}

func computeUpperBound(op Operator, v *Version) ([4]uint64, []uint64, bool) {
	if v == nil {
		return [4]uint64{}, nil, false
	}
	segLen := int(v.segLen)
	switch op {
	case OpPessimistic:
		// ~> 1       => < 2
		// ~> 1.2     => < 2
		// ~> 1.2.3   => < 1.3
		// ~> 1.2.3.4 => < 1.2.4
		bumpIdx := 0
		if segLen >= 2 {
			bumpIdx = segLen - 2
		}
		return bumpVersionSegment(v, bumpIdx)

	case OpTilde:
		// ~1       => < 2
		// ~1.2     => < 1.3
		// ~1.2.3   => < 1.3
		// ~1.2.3.4 => < 1.3
		bumpIdx := 0
		if segLen >= 2 {
			bumpIdx = 1
		}
		return bumpVersionSegment(v, bumpIdx)

	case OpCaret:
		// Bump leftmost non-zero segment; if all zero, bump the last specified segment.
		bumpIdx := segLen - 1
		found := false
		limit := segLen
		if limit > 4 {
			limit = 4
		}
		for i := 0; i < limit; i++ {
			if v.segBuf[i] != 0 {
				bumpIdx = i
				found = true
				break
			}
		}
		if !found {
			for i, s := range v.extraSegs {
				if s != 0 {
					bumpIdx = 4 + i
					break
				}
			}
		}
		return bumpVersionSegment(v, bumpIdx)

	case OpWildcard, OpNotWildcard:
		// 1.*   => < 2
		// 1.2.* => < 1.3
		return bumpVersionSegment(v, segLen-1)

	default:
		return [4]uint64{}, nil, false
	}
}

// bumpVersionSegment computes the exclusive upper bound formed by incrementing v's segment
// at idx with carry propagation to prevent uint64 overflow.
// If incrementing overflows all segments back to index 0, it returns hasUpper=false (unbounded above).
func bumpVersionSegment(v *Version, idx int) ([4]uint64, []uint64, bool) {
	for i := idx; i >= 0; i-- {
		var cur uint64
		if i < 4 {
			cur = v.segBuf[i]
		} else if i-4 < len(v.extraSegs) {
			cur = v.extraSegs[i-4]
		}
		if cur < math.MaxUint64 {
			var buf [4]uint64
			if i < 4 {
				copy(buf[:i+1], v.segBuf[:i+1])
				buf[i]++
				return buf, nil, true
			}
			buf = v.segBuf
			extra := make([]uint64, i-3)
			n := len(v.extraSegs)
			if n > len(extra) {
				n = len(extra)
			}
			copy(extra, v.extraSegs[:n])
			extra[i-4]++
			return buf, extra, true
		}
	}
	return [4]uint64{}, nil, false
}

// Check reports whether v satisfies the constraint expression under default CheckOptions.
func (cs *Constraints) Check(v *Version) bool {
	if cs == nil || v == nil || v.segLen == 0 {
		return false
	}
	for i := range cs.groups {
		if checkGroup(&cs.groups[i], v, false) {
			return true
		}
	}
	return false
}

// CheckWithOptions reports whether v satisfies the constraint expression under opts.
func (cs *Constraints) CheckWithOptions(v *Version, opts CheckOptions) bool {
	if cs == nil || v == nil || v.segLen == 0 {
		return false
	}
	for i := range cs.groups {
		if checkGroup(&cs.groups[i], v, opts.IncludePrerelease) {
			return true
		}
	}
	return false
}

func checkGroup(g *constraintGroup, v *Version, includePre bool) bool {
	if !includePre && len(v.prerelease) > 0 {
		if !g.hasPrerelease {
			return false
		}
		allowed := false
		for i := range g.items {
			cv := g.items[i].version
			if cv != nil && len(cv.prerelease) > 0 && cv.CoreEqual(v) {
				allowed = true
				break
			}
		}
		if !allowed {
			return false
		}
	}
	for i := range g.items {
		if !g.items[i].matchRaw(v) {
			return false
		}
	}
	return true
}

// Groups returns a copy of the parsed constraint groups (OR of AND-groups).
// Each returned Constraint is immutable and isolated from mutations.
func (cs *Constraints) Groups() [][]Constraint {
	if cs == nil || len(cs.groups) == 0 {
		return nil
	}
	out := make([][]Constraint, len(cs.groups))
	for i := range cs.groups {
		items := cs.groups[i].items
		cp := make([]Constraint, len(items))
		copy(cp, items)
		out[i] = cp
	}
	return out
}

// Original returns the original constraint expression string.
func (cs *Constraints) Original() string {
	if cs == nil {
		return ""
	}
	return cs.original
}

// String returns the canonical string representation of the constraint expression.
func (cs *Constraints) String() string {
	if cs == nil || len(cs.groups) == 0 {
		return ""
	}
	groupStrs := make([]string, len(cs.groups))
	for i := range cs.groups {
		items := cs.groups[i].items
		parts := make([]string, len(items))
		for j := range items {
			parts[j] = items[j].String()
		}
		groupStrs[i] = strings.Join(parts, ", ")
	}
	return strings.Join(groupStrs, " || ")
}

// MarshalText implements encoding.TextMarshaler for both Constraints values and *Constraints pointers.
// A zero-value Constraints returns ErrEmptyInput rather than emitting empty text that UnmarshalText would reject.
func (cs Constraints) MarshalText() ([]byte, error) {
	if len(cs.groups) == 0 {
		return nil, ErrEmptyInput
	}
	return []byte(cs.String()), nil
}

// UnmarshalText implements encoding.TextUnmarshaler.
func (cs *Constraints) UnmarshalText(text []byte) error {
	if cs == nil {
		return ErrNilReceiver
	}
	parsed, err := ParseConstraints(string(text))
	if err != nil {
		return err
	}
	*cs = *parsed
	return nil
}
