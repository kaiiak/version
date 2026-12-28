package version

import (
	"encoding/json"
	"strconv"
	"strings"
)

// PrereleaseIdent represents a single dot-separated identifier in a prerelease tag.
type PrereleaseIdent struct {
	Raw           string
	normSrc       string // Raw snapshot for which cached numeric fields were computed
	Num           uint64
	parsedNum     uint64 // immutable internal copy of Num derived from normSrc
	leadZeros     int    // byte offset of first non-zero digit (or last '0') in normSrc
	IsNumeric     bool
	parsedNumeric bool // immutable numeric classification derived from normSrc
	numValid      bool // true iff normSrc[leadZeros:] fits in uint64
}

func newNumericPrereleaseIdent(raw string) PrereleaseIdent {
	norm := trimLeadingZeros(raw)
	num, ok := parseUintFast(norm)
	return PrereleaseIdent{
		Raw:           raw,
		normSrc:       raw,
		Num:           num,
		parsedNum:     num,
		leadZeros:     len(raw) - len(norm),
		IsNumeric:     true,
		parsedNumeric: true,
		numValid:      ok,
	}
}

func newAlphanumericPrereleaseIdent(raw string) PrereleaseIdent {
	return PrereleaseIdent{
		Raw:           raw,
		normSrc:       raw,
		IsNumeric:     false,
		parsedNumeric: false,
	}
}

// String returns the raw identifier text.
func (p PrereleaseIdent) String() string {
	return p.Raw
}

// UnmarshalJSON implements json.Unmarshaler so reusing a PrereleaseIdent target
// resets internal caches and validates SemVer 2.0.0 prerelease syntax and IsNumeric consistency.
func (p *PrereleaseIdent) UnmarshalJSON(data []byte) error {
	var raw struct {
		Raw       string `json:"Raw"`
		IsNumeric bool   `json:"IsNumeric"`
		Num       uint64 `json:"Num"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	if !isValidPrereleaseRaw(raw.Raw) {
		return newParseError(raw.Raw, 0, len(raw.Raw), ErrSyntax, "invalid prerelease identifier %q", raw.Raw)
	}
	allDigits := isAllDigits(raw.Raw)
	if raw.IsNumeric {
		if !allDigits {
			return newParseError(raw.Raw, 0, len(raw.Raw), ErrSyntax, "numeric prerelease identifier %q must contain only ASCII digits", raw.Raw)
		}
		*p = newNumericPrereleaseIdent(raw.Raw)
		return nil
	}
	if allDigits {
		return newParseError(raw.Raw, 0, len(raw.Raw), ErrSyntax, "all-digit prerelease identifier %q must have IsNumeric=true", raw.Raw)
	}
	*p = newAlphanumericPrereleaseIdent(raw.Raw)
	return nil
}

func isValidPrereleaseRaw(s string) bool {
	for i := 0; i < len(s); i++ {
		b := s[i]
		if !isDigit(b) && !isLetter(b) && b != '-' {
			return false
		}
	}
	return len(s) > 0
}

func isAllDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if !isDigit(s[i]) {
			return false
		}
	}
	return len(s) > 0
}

func (p PrereleaseIdent) isEffectiveNumeric() bool {
	if p.Raw == "" {
		return false
	}
	if p.normSrc == p.Raw {
		return p.parsedNumeric
	}
	return isAllDigits(p.Raw)
}

func (p PrereleaseIdent) hasExactNum() bool {
	return p.numValid && p.Raw != "" && p.normSrc == p.Raw
}

func (p PrereleaseIdent) normalizedNumeric() string {
	if p.Raw != "" && p.normSrc == p.Raw {
		return p.Raw[p.leadZeros:]
	}
	return trimLeadingZeros(p.Raw)
}

// Compare compares two prerelease identifiers according to SemVer 2.0.0 §11.4:
//   - Numeric identifiers are compared numerically.
//   - Numeric identifiers always have lower precedence than non-numeric identifiers.
//   - Non-numeric identifiers are compared lexically in ASCII sort order.
func (p PrereleaseIdent) Compare(other PrereleaseIdent) int {
	pNum := p.isEffectiveNumeric()
	oNum := other.isEffectiveNumeric()
	if pNum && oNum {
		pExact := p.hasExactNum()
		oExact := other.hasExactNum()
		switch {
		case pExact && oExact:
			if p.parsedNum < other.parsedNum {
				return -1
			}
			if p.parsedNum > other.parsedNum {
				return 1
			}
			return 0
		case pExact:
			return compareUintAndNumericString(p.parsedNum, other.normalizedNumeric())
		case oExact:
			return -compareUintAndNumericString(other.parsedNum, p.normalizedNumeric())
		default:
			return compareNormalizedNumericStrings(p.normalizedNumeric(), other.normalizedNumeric())
		}
	}
	if pNum {
		return -1
	}
	if oNum {
		return 1
	}
	if p.Raw < other.Raw {
		return -1
	}
	if p.Raw > other.Raw {
		return 1
	}
	return 0
}

func compareUintAndNumericString(n uint64, s string) int {
	other, ok := parseUintFast(s)
	if !ok {
		// s overflows uint64, so any uint64 n is strictly smaller.
		return -1
	}
	if n < other {
		return -1
	}
	if n > other {
		return 1
	}
	return 0
}

// compareNormalizedNumericStrings compares two base-10 non-negative integer strings
// that have already had leading zeros stripped.
func compareNormalizedNumericStrings(a, b string) int {
	if len(a) < len(b) {
		return -1
	}
	if len(a) > len(b) {
		return 1
	}
	if a < b {
		return -1
	}
	if a > b {
		return 1
	}
	return 0
}

func trimLeadingZeros(s string) string {
	i := 0
	for i < len(s)-1 && s[i] == '0' {
		i++
	}
	return s[i:]
}

// Version represents a parsed version string consisting of numeric core segments,
// optional prerelease identifiers, and optional build metadata.
//
// The first 4 numeric segments are stored inline in segBuf (with unused slots always
// zero to match SemVer trailing-zero semantics), and any additional segments beyond
// index 3 are stored in extraSegs. Because Version holds no self-referencing slices,
// copying a Version by value is safe.
type Version struct {
	segBuf        [4]uint64
	extraSegs     []uint64
	prerelease    []PrereleaseIdent
	original      string
	prereleaseRaw string
	metadata      []string
	metadataRaw   string
	segLen        int32
	vPrefix       bool
}

// Original returns the exact raw version string as originally parsed.
func (v *Version) Original() string {
	if v == nil {
		return ""
	}
	return v.original
}

// HasVPrefix reports whether the original version string started with a "v" or "V" prefix.
func (v *Version) HasVPrefix() bool {
	if v == nil {
		return false
	}
	return v.vPrefix
}

// Major returns the first numeric segment (or 0 if nil).
func (v *Version) Major() uint64 {
	if v == nil {
		return 0
	}
	return v.segBuf[0]
}

// Minor returns the second numeric segment (or 0 if omitted or nil).
func (v *Version) Minor() uint64 {
	if v == nil {
		return 0
	}
	return v.segBuf[1]
}

// Patch returns the third numeric segment (or 0 if omitted or nil).
func (v *Version) Patch() uint64 {
	if v == nil {
		return 0
	}
	return v.segBuf[2]
}

// Segments returns a copy of the parsed numeric core segments.
func (v *Version) Segments() []uint64 {
	if v == nil || v.segLen == 0 {
		return nil
	}
	out := make([]uint64, v.segLen)
	n := int(v.segLen)
	if n > 4 {
		n = 4
	}
	copy(out, v.segBuf[:n])
	if len(v.extraSegs) > 0 {
		copy(out[4:], v.extraSegs)
	}
	return out
}

// SegmentCount returns the number of explicitly parsed numeric core segments.
func (v *Version) SegmentCount() int {
	if v == nil {
		return 0
	}
	return int(v.segLen)
}

// Prerelease returns the full prerelease tag without the leading '-'.
func (v *Version) Prerelease() string {
	if v == nil {
		return ""
	}
	return v.prereleaseRaw
}

// PrereleaseIdents returns a copy of the dot-separated prerelease identifiers.
func (v *Version) PrereleaseIdents() []PrereleaseIdent {
	if v == nil || len(v.prerelease) == 0 {
		return nil
	}
	out := make([]PrereleaseIdent, len(v.prerelease))
	copy(out, v.prerelease)
	return out
}

// IsPrerelease reports whether this version carries a prerelease tag.
func (v *Version) IsPrerelease() bool {
	return v != nil && len(v.prerelease) > 0
}

// Metadata returns the full build metadata string without the leading '+'.
func (v *Version) Metadata() string {
	if v == nil {
		return ""
	}
	return v.metadataRaw
}

// MetadataIdents returns a copy of the dot-separated build metadata identifiers.
func (v *Version) MetadataIdents() []string {
	if v == nil || len(v.metadata) == 0 {
		return nil
	}
	out := make([]string, len(v.metadata))
	copy(out, v.metadata)
	return out
}

// Core returns a new Version containing only the numeric core segments,
// stripping any prerelease tag, build metadata, and leading "v" prefix.
func (v *Version) Core() *Version {
	if v == nil {
		return nil
	}
	core := &Version{
		segBuf: v.segBuf,
		segLen: v.segLen,
	}
	if len(v.extraSegs) > 0 {
		core.extraSegs = make([]uint64, len(v.extraSegs))
		copy(core.extraSegs, v.extraSegs)
	}
	core.original = core.String()
	return core
}

func (v *Version) clone() *Version {
	if v == nil {
		return nil
	}
	cp := *v
	if len(v.extraSegs) > 0 {
		cp.extraSegs = make([]uint64, len(v.extraSegs))
		copy(cp.extraSegs, v.extraSegs)
	}
	if len(v.prerelease) > 0 {
		cp.prerelease = make([]PrereleaseIdent, len(v.prerelease))
		copy(cp.prerelease, v.prerelease)
	}
	if len(v.metadata) > 0 {
		cp.metadata = make([]string, len(v.metadata))
		copy(cp.metadata, v.metadata)
	}
	return &cp
}

// String returns the normalized canonical string representation of the version
// (without a leading "v" prefix and without leading zeros in numeric core segments),
// preserving the parsed segment count, prerelease tag, and build metadata.
func (v *Version) String() string {
	if v == nil || v.segLen == 0 {
		return ""
	}
	var b strings.Builder
	v.writeCore(&b)
	if v.prereleaseRaw != "" {
		b.WriteByte('-')
		b.WriteString(v.prereleaseRaw)
	}
	if v.metadataRaw != "" {
		b.WriteByte('+')
		b.WriteString(v.metadataRaw)
	}
	return b.String()
}

func (v *Version) coreString() string {
	if v == nil || v.segLen == 0 {
		return ""
	}
	var b strings.Builder
	v.writeCore(&b)
	return b.String()
}

func (v *Version) writeCore(b *strings.Builder) {
	n := int(v.segLen)
	if n > 4 {
		n = 4
	}
	for i := 0; i < n; i++ {
		if i > 0 {
			b.WriteByte('.')
		}
		b.WriteString(strconv.FormatUint(v.segBuf[i], 10))
	}
	for _, seg := range v.extraSegs {
		b.WriteByte('.')
		b.WriteString(strconv.FormatUint(seg, 10))
	}
	trailingZeros := int(v.segLen) - 4 - len(v.extraSegs)
	for i := 0; i < trailingZeros; i++ {
		b.WriteString(".0")
	}
}

// MarshalText implements encoding.TextMarshaler for both Version values and *Version pointers.
func (v Version) MarshalText() ([]byte, error) {
	return []byte(v.String()), nil
}

// UnmarshalText implements encoding.TextUnmarshaler using loose SemVer parsing.
func (v *Version) UnmarshalText(text []byte) error {
	if v == nil {
		return ErrNilReceiver
	}
	parsed, err := Parse(string(text))
	if err != nil {
		return err
	}
	*v = *parsed
	return nil
}
