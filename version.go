package version

import (
	"strconv"
	"strings"
)

// PrereleaseIdent represents a single dot-separated identifier in a prerelease tag.
type PrereleaseIdent struct {
	Raw       string
	IsNumeric bool
	Num       uint64
	overflow  bool
}

// String returns the raw identifier text.
func (p PrereleaseIdent) String() string {
	return p.Raw
}

// Compare compares two prerelease identifiers according to SemVer 2.0.0 §11.4:
//   - Numeric identifiers are compared numerically.
//   - Numeric identifiers always have lower precedence than non-numeric identifiers.
//   - Non-numeric identifiers are compared lexically in ASCII sort order.
func (p PrereleaseIdent) Compare(other PrereleaseIdent) int {
	if p.IsNumeric && other.IsNumeric {
		if !p.overflow && !other.overflow {
			if p.Num < other.Num {
				return -1
			}
			if p.Num > other.Num {
				return 1
			}
			return 0
		}
		return compareNumericStrings(p.Raw, other.Raw)
	}
	if p.IsNumeric {
		return -1
	}
	if other.IsNumeric {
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

// compareNumericStrings compares two non-negative base-10 integer strings numerically,
// ignoring leading zeros. It handles arbitrarily large integers without allocation.
func compareNumericStrings(a, b string) int {
	a = trimLeadingZeros(a)
	b = trimLeadingZeros(b)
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
// Fields are ordered so the hottest comparison fields (segBuf, segments, prerelease)
// sit together in the first cache line. Unused slots of segBuf are always zero,
// matching SemVer trailing-zero semantics for versions with up to 4 segments.
type Version struct {
	segBuf        [4]uint64
	segments      []uint64
	prerelease    []PrereleaseIdent
	original      string
	prereleaseRaw string
	metadata      []string
	metadataRaw   string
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
	return v.segmentAt(0)
}

// Minor returns the second numeric segment (or 0 if omitted or nil).
func (v *Version) Minor() uint64 {
	return v.segmentAt(1)
}

// Patch returns the third numeric segment (or 0 if omitted or nil).
func (v *Version) Patch() uint64 {
	return v.segmentAt(2)
}

func (v *Version) segmentAt(idx int) uint64 {
	if v == nil || idx < 0 || idx >= len(v.segments) {
		return 0
	}
	return v.segments[idx]
}

// Segments returns a copy of the parsed numeric core segments.
func (v *Version) Segments() []uint64 {
	if v == nil || len(v.segments) == 0 {
		return nil
	}
	out := make([]uint64, len(v.segments))
	copy(out, v.segments)
	return out
}

// SegmentCount returns the number of explicitly parsed numeric core segments.
func (v *Version) SegmentCount() int {
	if v == nil {
		return 0
	}
	return len(v.segments)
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
	core := &Version{}
	if len(v.segments) <= len(core.segBuf) {
		n := copy(core.segBuf[:], v.segments)
		core.segments = core.segBuf[:n]
	} else {
		core.segments = v.Segments()
	}
	core.original = core.String()
	return core
}

// String returns the normalized canonical string representation of the version
// (without a leading "v" prefix and without leading zeros in numeric core segments),
// preserving the parsed segment count, prerelease tag, and build metadata.
func (v *Version) String() string {
	if v == nil || len(v.segments) == 0 {
		return ""
	}
	var b strings.Builder
	for i, seg := range v.segments {
		if i > 0 {
			b.WriteByte('.')
		}
		b.WriteString(strconv.FormatUint(seg, 10))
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

// MarshalText implements encoding.TextMarshaler.
func (v *Version) MarshalText() ([]byte, error) {
	if v == nil {
		return nil, nil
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
	if len(parsed.segments) <= len(v.segBuf) {
		v.segments = v.segBuf[:len(parsed.segments)]
	}
	return nil
}
