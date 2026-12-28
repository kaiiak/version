package version

import (
	"strconv"
	"strings"
)

// PrereleaseIdent represents a single immutable dot-separated identifier in a prerelease tag.
type PrereleaseIdent struct {
	raw       string
	num       uint64
	leadZeros int // byte offset of first non-zero digit (or last '0') in raw
	isNumeric bool
	numValid  bool // true iff raw[leadZeros:] fits in uint64
}

func newNumericPrereleaseIdent(raw string) PrereleaseIdent {
	norm := trimLeadingZeros(raw)
	num, ok := parseUintFast(norm)
	return PrereleaseIdent{
		raw:       raw,
		num:       num,
		leadZeros: len(raw) - len(norm),
		isNumeric: true,
		numValid:  ok,
	}
}

func newAlphanumericPrereleaseIdent(raw string) PrereleaseIdent {
	return PrereleaseIdent{
		raw: raw,
	}
}

// Raw returns the exact identifier text as parsed.
func (p PrereleaseIdent) Raw() string {
	return p.raw
}

// String returns the raw identifier text.
func (p PrereleaseIdent) String() string {
	return p.raw
}

// IsNumeric reports whether this identifier consists solely of ASCII digits.
func (p PrereleaseIdent) IsNumeric() bool {
	return p.isNumeric
}

// Uint64 returns the parsed uint64 value of a numeric identifier.
// It returns (0, false) for non-numeric identifiers, zero values, or numeric identifiers
// that exceed uint64 range.
func (p PrereleaseIdent) Uint64() (uint64, bool) {
	return p.num, p.numValid
}

// MarshalText implements encoding.TextMarshaler for PrereleaseIdent.
func (p PrereleaseIdent) MarshalText() ([]byte, error) {
	return []byte(p.raw), nil
}

// Compare compares two prerelease identifiers according to SemVer 2.0.0 §11.4:
//   - Numeric identifiers are compared numerically.
//   - Numeric identifiers always have lower precedence than non-numeric identifiers.
//   - Non-numeric identifiers are compared lexically in ASCII sort order.
func (p PrereleaseIdent) Compare(other PrereleaseIdent) int {
	if p.isNumeric && other.isNumeric {
		switch {
		case p.numValid && other.numValid:
			if p.num < other.num {
				return -1
			}
			if p.num > other.num {
				return 1
			}
			return 0
		case p.numValid:
			// p fits in uint64 while other overflows uint64, so p < other.
			return -1
		case other.numValid:
			// other fits in uint64 while p overflows uint64, so p > other.
			return 1
		default:
			return compareNormalizedNumericStrings(p.raw[p.leadZeros:], other.raw[other.leadZeros:])
		}
	}
	if p.isNumeric {
		return -1
	}
	if other.isNumeric {
		return 1
	}
	if p.raw < other.raw {
		return -1
	}
	if p.raw > other.raw {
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
	segLen        int32
	vPrefix       bool
	extraSegs     []uint64
	prerelease    []PrereleaseIdent
	original      string
	prereleaseRaw string
	metadata      []string
	metadataRaw   string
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

// MarshalText implements encoding.TextMarshaler for both Version values and *Version pointers.
// A zero-value Version returns ErrEmptyInput rather than emitting empty text that UnmarshalText would reject.
func (v Version) MarshalText() ([]byte, error) {
	if v.segLen == 0 {
		return nil, ErrEmptyInput
	}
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
