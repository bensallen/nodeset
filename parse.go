package nodeset

import (
	"errors"
	"fmt"
	"strings"
)

// Operators in a nodeset expression. They apply left to right with equal
// precedence, as in ClusterShell: "a,b!c" is (a ∪ b) \ c.
const (
	OpUnion        = ','
	OpDifference   = '!'
	OpIntersection = '&'
	OpXor          = '^'
)

// ErrUnknownGroup is returned (wrapped) by a Resolver for a group it
// doesn't know.
var ErrUnknownGroup = errors.New("unknown group")

// Resolver returns the nodeset expression for a group name, given without
// its leading '@'. The expression may refer to other groups.
type Resolver func(group string) (string, error)

// Parser parses nodeset expressions. The zero value rejects @groups.
type Parser struct {
	// Groups resolves @group operands.
	Groups Resolver
	// Limit caps the node names expanded from patterns and taken from
	// @group references, summed over all operands. Zero or more than
	// MaxNodes means MaxNodes.
	Limit int
}

var errLimit = errors.New("limit")

// Parse parses a nodeset expression without group support. See
// Parser.Parse.
func Parse(expr string) (*Set, error) { return Parser{}.Parse(expr) }

// Parse parses a nodeset expression such as "node[1-8]!node3,@login".
//
// Operands are node patterns, as accepted by Expand, or @group names.
// Operators are ',' (union), '!' (difference), '&' (intersection), and '^'
// (symmetric difference), applied left to right. Whitespace around operands
// is ignored. The result is sorted with Compare and has no duplicates.
//
// The node names expanded from patterns and taken from @group references,
// summed over all operands, may not exceed p.Limit.
func (p Parser) Parse(expr string) (*Set, error) {
	st := parseState{p: p, left: p.limit()}
	return st.parse(expr)
}

type parseState struct {
	p      Parser
	stack  []string // groups being resolved, to detect cycles
	groups map[string]*Set
	left   int // names the parse may still expand
}

func (st *parseState) parse(expr string) (*Set, error) {
	// Consecutive unions collect into acc and are sorted once.
	var acc accum
	var cur *Set
	op := byte(OpUnion)
	rest := expr
	for {
		operand, next, nextOp := cutOperand(rest)
		operand = strings.TrimSpace(operand)
		if operand == "" {
			return nil, emptyOperand(expr, op, nextOp)
		}
		if op == OpUnion {
			if err := st.appendOperand(&acc, operand); err != nil {
				return nil, err
			}
		} else {
			if acc.nodes != nil || cur == nil {
				cur = acc.union(cur)
				acc = accum{}
			}
			o, err := st.operand(operand)
			if err != nil {
				return nil, err
			}
			switch op {
			case OpDifference:
				cur = cur.Difference(o)
			case OpIntersection:
				cur = cur.Intersection(o)
			default:
				cur = cur.SymmetricDifference(o)
			}
		}
		if nextOp == 0 {
			return acc.union(cur), nil
		}
		op, rest = nextOp, next
	}
}

// accum collects union operands, tracking whether they are still sorted
// and unique so the final sort can be skipped.
type accum struct {
	nodes    []string
	unsorted bool
}

// add notes that a.nodes[from:] were appended, and whether they were in
// Compare order.
func (a *accum) add(from int, sorted bool) {
	if !sorted || (from > 0 && from < len(a.nodes) && Compare(a.nodes[from-1], a.nodes[from]) >= 0) {
		a.unsorted = true
	}
}

// union returns cur ∪ a. It consumes a.
func (a *accum) union(cur *Set) *Set {
	var s *Set
	if a.unsorted {
		s = fromUnsorted(a.nodes)
	} else {
		s = &Set{nodes: a.nodes}
	}
	if cur == nil {
		return s
	}
	return cur.Union(s)
}

func emptyOperand(expr string, op, nextOp byte) error {
	if strings.TrimSpace(expr) == "" {
		return fmt.Errorf("empty nodeset")
	}
	if nextOp != 0 {
		op = nextOp
	}
	return fmt.Errorf("nodeset %q: missing operand for '%c'", expr, op)
}

// cutOperand splits s at the first operator outside brackets.
func cutOperand(s string) (operand, rest string, op byte) {
	depth := 0
	for i := 0; i < len(s); i++ {
		switch c := s[i]; c {
		case '[':
			depth++
		case ']':
			depth--
		case OpUnion, OpDifference, OpIntersection, OpXor:
			if depth == 0 {
				return s[:i], s[i+1:], c
			}
		}
	}
	return s, "", 0
}

func (st *parseState) appendOperand(a *accum, operand string) error {
	from := len(a.nodes)
	if operand[0] == '@' {
		g, err := st.group(operand[1:])
		if err != nil {
			return err
		}
		if err := st.spend(len(g.nodes)); err != nil {
			return err
		}
		a.nodes = append(a.nodes, g.nodes...)
		a.add(from, true)
		return nil
	}
	nodes, sorted, err := expandAppend(a.nodes, operand, st.left)
	if err == errLimit {
		return st.spend(st.left + 1)
	}
	if err != nil {
		return err
	}
	a.nodes = nodes
	a.add(from, sorted)
	st.left -= len(nodes) - from
	return nil
}

func (p Parser) limit() int {
	if p.Limit <= 0 || p.Limit > MaxNodes {
		return MaxNodes
	}
	return p.Limit
}

func (st *parseState) spend(n int) error {
	if n > st.left {
		return fmt.Errorf("nodeset expands to more than %d nodes", st.p.limit())
	}
	st.left -= n
	return nil
}

func (st *parseState) operand(operand string) (*Set, error) {
	if operand[0] == '@' {
		return st.group(operand[1:])
	}
	var a accum
	if err := st.appendOperand(&a, operand); err != nil {
		return nil, err
	}
	return a.union(nil), nil
}

func (st *parseState) group(name string) (*Set, error) {
	if s, ok := st.groups[name]; ok {
		return s, nil
	}
	if st.p.Groups == nil {
		return nil, fmt.Errorf("group @%s: no group resolver", name)
	}
	for _, g := range st.stack {
		if g == name {
			return nil, fmt.Errorf("group @%s: cycle: @%s", name, strings.Join(append(st.stack, name), " -> @"))
		}
	}
	expr, err := st.p.Groups(name)
	if err != nil {
		return nil, fmt.Errorf("group @%s: %w", name, err)
	}
	st.stack = append(st.stack, name)
	// The group's expansion is bounded by what's left, but only references
	// to it are charged.
	left := st.left
	defer func() { st.stack, st.left = st.stack[:len(st.stack)-1], left }()
	s, err := st.parse(expr)
	if err != nil {
		return nil, fmt.Errorf("group @%s: %w", name, err)
	}
	if st.groups == nil {
		st.groups = map[string]*Set{}
	}
	st.groups[name] = s
	return s, nil
}
