package nodeset

import (
	"iter"
	"slices"
	"strings"
)

// Set is a sorted, de-duplicated set of node names. The zero value is an
// empty set. Sets are immutable; operations return new sets.
type Set struct {
	nodes []string
}

// New returns a set of the given node names.
func New(nodes ...string) *Set {
	return fromUnsorted(slices.Clone(nodes))
}

// fromUnsorted takes ownership of nodes, sorting and de-duplicating in place.
func fromUnsorted(nodes []string) *Set {
	if !slices.IsSortedFunc(nodes, Compare) {
		slices.SortFunc(nodes, Compare)
	}
	return &Set{nodes: slices.Compact(nodes)}
}

// Len returns the number of nodes in s.
func (s *Set) Len() int { return len(s.nodes) }

// Nodes returns the nodes of s in order.
func (s *Set) Nodes() []string { return slices.Clone(s.nodes) }

// All iterates over the nodes of s in order.
func (s *Set) All() iter.Seq[string] { return slices.Values(s.nodes) }

// Contains reports whether node is in s.
func (s *Set) Contains(node string) bool {
	_, ok := slices.BinarySearchFunc(s.nodes, node, Compare)
	return ok
}

// String returns s folded into a nodeset, such as "node[1-4,7]".
func (s *Set) String() string { return strings.Join(Fold(s.nodes), ",") }

// Union returns the nodes in s or o.
func (s *Set) Union(o *Set) *Set { return merge(s, o, true, true, true) }

// Difference returns the nodes in s that are not in o.
func (s *Set) Difference(o *Set) *Set { return merge(s, o, true, false, false) }

// Intersection returns the nodes in both s and o.
func (s *Set) Intersection(o *Set) *Set { return merge(s, o, false, true, false) }

// SymmetricDifference returns the nodes in exactly one of s and o.
func (s *Set) SymmetricDifference(o *Set) *Set { return merge(s, o, true, false, true) }

// merge walks both sorted sets once, keeping nodes only in a (onlyA), in
// both (both), or only in b (onlyB).
func merge(a, b *Set, onlyA, both, onlyB bool) *Set {
	x, y := a.nodes, b.nodes
	n := 0
	if onlyA {
		n += len(x)
	}
	if onlyB {
		n += len(y)
	}
	if both && n == 0 {
		n = min(len(x), len(y))
	}
	out := make([]string, 0, n)
	i, j := 0, 0
	for i < len(x) && j < len(y) {
		switch c := Compare(x[i], y[j]); {
		case c < 0:
			if onlyA {
				out = append(out, x[i])
			}
			i++
		case c > 0:
			if onlyB {
				out = append(out, y[j])
			}
			j++
		default:
			if both {
				out = append(out, x[i])
			}
			i++
			j++
		}
	}
	if onlyA {
		out = append(out, x[i:]...)
	}
	if onlyB {
		out = append(out, y[j:]...)
	}
	return &Set{nodes: out}
}

// cmpBool returns -1 if only a is true, 1 if only b is true, else 0.
func cmpBool(a, b bool) int {
	switch {
	case a == b:
		return 0
	case a:
		return -1
	}
	return 1
}

// Compare orders node names the way ClusterShell does. Names are compared
// first by pattern, which is the name with each run of digits replaced by
// "%s". Names with the same pattern are compared run by run, by the run's
// width and then its value, so "n8" < "n9" < "n08" < "n10". It returns
// -1, 0, or +1, and 0 only when a == b.
//
// Names with several digit runs are ordered run by run, from the left.
// ClusterShell keeps those in folded order instead, so its expansion order
// can differ for them.
func Compare(a, b string) int {
	if a == b {
		return 0
	}
	// One pass compares the patterns, and remembers the first differing
	// digit run in case the patterns turn out equal.
	digits := 0
	i, j := 0, 0
	for i < len(a) && j < len(b) {
		ca, cb := a[i], b[j]
		da, db := isDigit(ca), isDigit(cb)
		switch {
		case da && db:
			si, sj := i, j
			for i++; i < len(a) && isDigit(a[i]); i++ {
			}
			for j++; j < len(b) && isDigit(b[j]); j++ {
			}
			if digits == 0 {
				if w := (i - si) - (j - sj); w != 0 {
					digits = sign(w)
				} else {
					digits = strings.Compare(a[si:i], b[sj:j])
				}
			}
		case da || db:
			// A digit run ("%s" in the pattern) against a literal byte.
			return compareSlow(a, b)
		case ca != cb:
			return sign(int(ca) - int(cb))
		default:
			i++
			j++
		}
	}
	if i < len(a) || j < len(b) {
		return cmpBool(i >= len(a), j >= len(b))
	}
	return digits
}

// sign returns -1 or 1 for a non-zero n.
func sign(n int) int {
	if n < 0 {
		return -1
	}
	return 1
}

// compareSlow implements Compare for names whose patterns put a digit run
// against a literal byte.
func compareSlow(a, b string) int {
	if c := comparePattern(a, b); c != 0 {
		return c
	}
	if c := compareDigits(a, b); c != 0 {
		return c
	}
	// Equal patterns and digit runs, but different names: only possible
	// when a name contains a literal "%s".
	return strings.Compare(a, b)
}

// comparePattern compares the patterns of a and b without building them.
func comparePattern(a, b string) int {
	var pa, pb patternReader
	pa.s, pb.s = a, b
	for {
		ca, oka := pa.next()
		cb, okb := pb.next()
		switch {
		case !oka && !okb:
			return 0
		case !oka:
			return -1
		case !okb:
			return 1
		case ca < cb:
			return -1
		case ca > cb:
			return 1
		}
	}
}

// patternReader yields the bytes of a name's pattern, in which each digit
// run reads as "%s".
type patternReader struct {
	s       string
	i       int
	pending bool // the 's' of a "%s" is next
}

func (r *patternReader) next() (byte, bool) {
	if r.pending {
		r.pending = false
		return 's', true
	}
	if r.i >= len(r.s) {
		return 0, false
	}
	c := r.s[r.i]
	r.i++
	if !isDigit(c) {
		return c, true
	}
	for r.i < len(r.s) && isDigit(r.s[r.i]) {
		r.i++
	}
	r.pending = true
	return '%', true
}

// compareDigits compares the digit runs of a and b in order, by width and
// then value. Equal-width runs compare as strings, which matches numeric
// order and has no overflow.
func compareDigits(a, b string) int {
	i, j := 0, 0
	for {
		for i < len(a) && !isDigit(a[i]) {
			i++
		}
		for j < len(b) && !isDigit(b[j]) {
			j++
		}
		if i >= len(a) || j >= len(b) {
			return cmpBool(i >= len(a), j >= len(b))
		}
		si, sj := i, j
		for i < len(a) && isDigit(a[i]) {
			i++
		}
		for j < len(b) && isDigit(b[j]) {
			j++
		}
		if c := (i - si) - (j - sj); c != 0 {
			if c < 0 {
				return -1
			}
			return 1
		}
		if c := strings.Compare(a[si:i], b[sj:j]); c != 0 {
			return c
		}
	}
}
