package version

import "math/bits"

// Comparer defines the comparison interface for versions.
type Comparer interface {
	Compare(other *Version) int
	Equal(other *Version) bool
	LessThan(other *Version) bool
	LessThanOrEqual(other *Version) bool
	GreaterThan(other *Version) bool
	GreaterThanOrEqual(other *Version) bool
}

var _ Comparer = (*Version)(nil)

// Compare compares two versions according to SemVer 2.0.0 precedence rules
// extended to arbitrary numeric segment lengths (missing trailing segments are
// treated as 0, and build metadata is ignored).
//
// It returns:
//   - -1 if a < b
//   - 0 if a == b
//   - +1 if a > b
//
// A nil version is considered less than any non-nil version; two nil versions are equal.
// An uninitialized zero-value Version is greater than nil and less than any parsed version;
// two zero-value Versions are equal.
func Compare(a, b *Version) int {
	if a == b {
		return 0
	}
	if a == nil {
		return -1
	}
	if b == nil {
		return 1
	}
	if a.segLen == 0 || b.segLen == 0 {
		if a.segLen == b.segLen {
			return 0
		}
		if a.segLen == 0 {
			return -1
		}
		return 1
	}
	return compareNonNil(a, b)
}

func compareCoreNonNil(a, b *Version) int {
	if a.segBuf[0] != b.segBuf[0] {
		if a.segBuf[0] < b.segBuf[0] {
			return -1
		}
		return 1
	}
	if a.segBuf[1] != b.segBuf[1] {
		if a.segBuf[1] < b.segBuf[1] {
			return -1
		}
		return 1
	}
	if a.segBuf[2] != b.segBuf[2] {
		if a.segBuf[2] < b.segBuf[2] {
			return -1
		}
		return 1
	}
	if a.segBuf[3] != b.segBuf[3] {
		if a.segBuf[3] < b.segBuf[3] {
			return -1
		}
		return 1
	}
	if len(a.extraSegs) != 0 || len(b.extraSegs) != 0 {
		return compareSegments(a.extraSegs, b.extraSegs)
	}
	return 0
}

func compareNonNil(a, b *Version) int {
	if c := compareCoreNonNil(a, b); c != 0 {
		return c
	}
	if len(a.prerelease) == 0 && len(b.prerelease) == 0 {
		return 0
	}
	return comparePrerelease(a.prerelease, b.prerelease)
}

// CompareStrings parses two version strings (using loose SemVer) and compares them.
func CompareStrings(a, b string) (int, error) {
	va, err := Parse(a)
	if err != nil {
		return 0, err
	}
	vb, err := Parse(b)
	if err != nil {
		return 0, err
	}
	return compareNonNil(va, vb), nil
}

// Compare compares v against other, returning -1, 0, or +1.
func (v *Version) Compare(other *Version) int {
	return Compare(v, other)
}

// Equal reports whether v and other have equal precedence (ignoring build metadata).
func (v *Version) Equal(other *Version) bool {
	return Compare(v, other) == 0
}

// LessThan reports whether v < other.
func (v *Version) LessThan(other *Version) bool {
	return Compare(v, other) < 0
}

// LessThanOrEqual reports whether v <= other.
func (v *Version) LessThanOrEqual(other *Version) bool {
	return Compare(v, other) <= 0
}

// GreaterThan reports whether v > other.
func (v *Version) GreaterThan(other *Version) bool {
	return Compare(v, other) > 0
}

// GreaterThanOrEqual reports whether v >= other.
func (v *Version) GreaterThanOrEqual(other *Version) bool {
	return Compare(v, other) >= 0
}

// CoreEqual reports whether v and other have identical numeric core segments
// (treating missing trailing segments as 0 and ignoring prerelease/metadata).
func (v *Version) CoreEqual(other *Version) bool {
	if v == other {
		return true
	}
	if v == nil || other == nil {
		return false
	}
	if (v.segLen == 0) != (other.segLen == 0) {
		return false
	}
	if v.segBuf != other.segBuf || len(v.extraSegs) != len(other.extraSegs) {
		return false
	}
	for i := range v.extraSegs {
		if v.extraSegs[i] != other.extraSegs[i] {
			return false
		}
	}
	return true
}

// compareSegments compares two normalized extra-segment slices that carry no trailing zeros.
func compareSegments(a, b []uint64) int {
	minLen := len(a)
	if len(b) < minLen {
		minLen = len(b)
	}
	for i := 0; i < minLen; i++ {
		if a[i] != b[i] {
			if a[i] < b[i] {
				return -1
			}
			return 1
		}
	}
	if len(a) > len(b) {
		return 1
	}
	if len(a) < len(b) {
		return -1
	}
	return 0
}

func comparePrerelease(a, b []PrereleaseIdent) int {
	if len(a) == 0 {
		// Release version has higher precedence than prerelease.
		return 1
	}
	if len(b) == 0 {
		// Prerelease has lower precedence than release version.
		return -1
	}

	minLen := len(a)
	if len(b) < minLen {
		minLen = len(b)
	}
	for i := 0; i < minLen; i++ {
		if c := a[i].Compare(b[i]); c != 0 {
			return c
		}
	}
	if len(a) < len(b) {
		return -1
	}
	if len(a) > len(b) {
		return 1
	}
	return 0
}

// Collection is a slice of versions implementing sort.Interface in ascending precedence order.
type Collection []*Version

func (c Collection) Len() int           { return len(c) }
func (c Collection) Less(i, j int) bool { return Compare(c[i], c[j]) < 0 }
func (c Collection) Swap(i, j int)      { c[i], c[j] = c[j], c[i] }

// Sort sorts a slice of versions in place in ascending precedence order with zero heap allocations.
func Sort(versions []*Version) {
	n := len(versions)
	if n < 2 {
		return
	}
	maxDepth := 2 * bits.Len(uint(n))
	introSort(versions, maxDepth)
}

func introSort(v []*Version, maxDepth int) {
	for len(v) > 16 {
		if maxDepth == 0 {
			heapSort(v)
			return
		}
		maxDepth--
		p := partition(v)
		left, right := v[:p+1], v[p+1:]
		// Recurse on the smaller half to bound stack depth to O(log n).
		if len(left) < len(right) {
			introSort(left, maxDepth)
			v = right
		} else {
			introSort(right, maxDepth)
			v = left
		}
	}
	insertionSort(v)
}

func insertionSort(v []*Version) {
	for i := 1; i < len(v); i++ {
		key := v[i]
		j := i - 1
		for j >= 0 && Compare(key, v[j]) < 0 {
			v[j+1] = v[j]
			j--
		}
		v[j+1] = key
	}
}

// partition performs Hoare two-pointer partitioning around a median-of-three pivot,
// keeping splits balanced even on all-equal or heavy-duplicate slices.
func partition(v []*Version) int {
	mid := len(v) >> 1
	last := len(v) - 1
	if Compare(v[mid], v[0]) < 0 {
		v[0], v[mid] = v[mid], v[0]
	}
	if Compare(v[last], v[0]) < 0 {
		v[0], v[last] = v[last], v[0]
	}
	if Compare(v[last], v[mid]) < 0 {
		v[mid], v[last] = v[last], v[mid]
	}
	pivot := v[mid]
	i, j := 0, last
	for {
		for Compare(v[i], pivot) < 0 {
			i++
		}
		for Compare(pivot, v[j]) < 0 {
			j--
		}
		if i >= j {
			return j
		}
		v[i], v[j] = v[j], v[i]
		i++
		j--
	}
}

func heapSort(v []*Version) {
	n := len(v)
	for i := n/2 - 1; i >= 0; i-- {
		siftDown(v, i, n)
	}
	for end := n - 1; end > 0; end-- {
		v[0], v[end] = v[end], v[0]
		siftDown(v, 0, end)
	}
}

func siftDown(v []*Version, root, end int) {
	for {
		child := 2*root + 1
		if child >= end {
			return
		}
		if child+1 < end && Compare(v[child], v[child+1]) < 0 {
			child++
		}
		if Compare(v[root], v[child]) >= 0 {
			return
		}
		v[root], v[child] = v[child], v[root]
		root = child
	}
}
