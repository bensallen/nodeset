package nodeset

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
)

func TestCompare(t *testing.T) {
	tests := []struct {
		a, b string
		want int
	}{
		{"n1", "n1", 0},
		{"n1", "n2", -1},
		{"n9", "n10", -1},
		{"n10", "n9", 1},
		{"n9", "n08", -1},
		{"n08", "n10", -1},
		{"n10", "n001", -1},
		{"abc", "node1", -1},
		{"a", "a1", -1},
		{"a1", "a", 1},
		{"a1", "a1b", -1},
		{"a1b", "ab", -1},
		{"A1", "a", -1},
		{"1a", "ABC", -1},
		{"a%b", "a%sb1", -1},
		{"a%sb1", "a1b1", -1},
		{"a1b1", "a%sb1", 1},
		{"a%s1", "a1", 1},
		{"a1", "a%s1", -1},
		{"a%s1", "a10%s", -1},
		{"a10%s", "a%s1", 1},
		{"a%s1", "a2%s", -1},
		{"a%s3", "a2%s", 1},
		{"a%s1", "a1%s", -1},
		{"a1%s", "a%s1", 1},
		{"r1n2", "r2n1", -1},
		{"r1n10", "r1n9", 1},
		{"node1-b", "node2-a", 1},
		{"x99999999999999999999999", "x100000000000000000000000", -1},
		{"", "a", -1},
		{"a", "", 1},
	}
	for _, tt := range tests {
		if got := Compare(tt.a, tt.b); got != tt.want {
			t.Errorf("Compare(%q, %q) = %d, want %d", tt.a, tt.b, got, tt.want)
		}
	}
}

func TestCmpBool(t *testing.T) {
	for _, tt := range []struct {
		a, b bool
		want int
	}{{false, false, 0}, {true, true, 0}, {true, false, -1}, {false, true, 1}} {
		if got := cmpBool(tt.a, tt.b); got != tt.want {
			t.Errorf("cmpBool(%v, %v) = %d", tt.a, tt.b, got)
		}
	}
}

func TestCompareDigitsRunOut(t *testing.T) {
	// Unreachable through Compare (equal patterns), but defined.
	if compareDigits("a1", "a1b2") != -1 || compareDigits("a1b2", "a1") != 1 {
		t.Fatal("shorter digit sequence should sort first")
	}
}

func FuzzCompare(f *testing.F) {
	for _, s := range []string{"n1", "n01", "n10", "a%sb1", "a1b1", "", "1a", "x1c0s0b0n0"} {
		f.Add(s, "n2", "a%s")
	}
	f.Fuzz(func(t *testing.T, a, b, c string) {
		ab, ba := Compare(a, b), Compare(b, a)
		if ab != -ba {
			t.Fatalf("not antisymmetric: Compare(%q,%q)=%d, reverse %d", a, b, ab, ba)
		}
		if (ab == 0) != (a == b) {
			t.Fatalf("Compare(%q,%q)=%d", a, b, ab)
		}
		if ab < 0 && Compare(b, c) < 0 && Compare(a, c) >= 0 {
			t.Fatalf("not transitive: %q < %q < %q", a, b, c)
		}
	})
}

func TestSet(t *testing.T) {
	in := []string{"n10", "n2", "n2", "n1"}
	s := New(in...)
	if in[0] != "n10" {
		t.Fatal("New modified its input")
	}
	if got := s.Nodes(); !slices.Equal(got, []string{"n1", "n2", "n10"}) {
		t.Fatalf("Nodes = %q", got)
	}
	if s.Len() != 3 || !s.Contains("n10") || s.Contains("n3") {
		t.Fatal("Len/Contains wrong")
	}
	if got := slices.Collect(s.All()); !slices.Equal(got, s.Nodes()) {
		t.Fatalf("All = %q", got)
	}
	if got := s.String(); got != "n[1-2,10]" {
		t.Fatalf("String = %q", got)
	}
	var zero Set
	if zero.Len() != 0 || zero.String() != "" || zero.Contains("a") {
		t.Fatal("zero Set not empty")
	}
	if got := New("b", "a").Union(&zero).Nodes(); !slices.Equal(got, []string{"a", "b"}) {
		t.Fatalf("union with zero = %q", got)
	}
}

func TestSetOps(t *testing.T) {
	a := New("n1", "n2", "n3", "n4")
	b := New("n3", "n4", "n5", "n6")
	tests := []struct {
		name string
		got  *Set
		want []string
	}{
		{"union", a.Union(b), []string{"n1", "n2", "n3", "n4", "n5", "n6"}},
		{"difference", a.Difference(b), []string{"n1", "n2"}},
		{"intersection", a.Intersection(b), []string{"n3", "n4"}},
		{"xor", a.SymmetricDifference(b), []string{"n1", "n2", "n5", "n6"}},
		{"intersection empty", a.Intersection(New("x")), []string{}},
		{"difference all", a.Difference(a), []string{}},
	}
	for _, tt := range tests {
		if got := tt.got.Nodes(); !slices.Equal(got, tt.want) {
			t.Errorf("%s = %q, want %q", tt.name, got, tt.want)
		}
	}
}

func FuzzSetOps(f *testing.F) {
	f.Add("n1,n2,n3", "n2,n4")
	f.Add("", "a")
	f.Fuzz(func(t *testing.T, x, y string) {
		xs, ys := strings.Split(x, ","), strings.Split(y, ",")
		a, b := New(xs...), New(ys...)
		inA, inB := map[string]bool{}, map[string]bool{}
		for _, n := range xs {
			inA[n] = true
		}
		for _, n := range ys {
			inB[n] = true
		}
		check := func(name string, s *Set, keep func(a, b bool) bool) {
			want := map[string]bool{}
			for n := range inA {
				if keep(true, inB[n]) {
					want[n] = true
				}
			}
			for n := range inB {
				if keep(inA[n], true) {
					want[n] = true
				}
			}
			got := s.Nodes()
			if !slices.IsSortedFunc(got, Compare) || len(slices.Compact(slices.Clone(got))) != len(got) {
				t.Fatalf("%s not sorted and unique: %q", name, got)
			}
			if len(got) != len(want) {
				t.Fatalf("%s = %q, want %v", name, got, want)
			}
			for _, n := range got {
				if !want[n] {
					t.Fatalf("%s has extra %q", name, n)
				}
			}
		}
		check("union", a.Union(b), func(a, b bool) bool { return a || b })
		check("difference", a.Difference(b), func(a, b bool) bool { return a && !b })
		check("intersection", a.Intersection(b), func(a, b bool) bool { return a && b })
		check("xor", a.SymmetricDifference(b), func(a, b bool) bool { return a != b })
	})
}

func TestParse(t *testing.T) {
	groups := map[string]string{
		"a":     "n[1-4]",
		"b":     "@a!n2",
		"bad":   "n[1-",
		"self":  "@self",
		"loopx": "n1,@loopy",
		"loopy": "@loopx",
	}
	p := Parser{Groups: func(g string) (string, error) {
		if g == "err" {
			return "", errors.New("boom")
		}
		e, ok := groups[g]
		if !ok {
			return "", ErrUnknownGroup
		}
		return e, nil
	}}
	tests := []struct {
		expr    string
		want    []string
		wantErr string
	}{
		{expr: "n[1-3]", want: []string{"n1", "n2", "n3"}},
		{expr: "@b", want: []string{"n1", "n3", "n4"}},
		{expr: "@a!@b", want: []string{"n2"}},
		{expr: "@b,@b,n0", want: []string{"n0", "n1", "n3", "n4"}},
		{expr: "n9&@a", want: []string{}},
		{expr: "n[1-2]^n[2-3],n7", want: []string{"n1", "n3", "n7"}},
		{expr: " n1 ", want: []string{"n1"}},
		{expr: "", wantErr: "empty nodeset"},
		{expr: "  ", wantErr: "empty nodeset"},
		{expr: "n1,", wantErr: "missing operand for ','"},
		{expr: "!n1", wantErr: "missing operand for '!'"},
		{expr: "n1&", wantErr: "missing operand for '&'"},
		{expr: "n1,,n2", wantErr: "missing operand for ','"},
		{expr: "n[3-1]", wantErr: "greater than the end"},
		{expr: "n1!n[3-1]", wantErr: "greater than the end"},
		{expr: "n1!@nosuch", wantErr: "group @nosuch: unknown group"},
		{expr: "@nosuch", wantErr: "group @nosuch: unknown group"},
		{expr: "@err", wantErr: "group @err: boom"},
		{expr: "@bad", wantErr: "group @bad:"},
		{expr: "@self", wantErr: "cycle: @self -> @self"},
		{expr: "@loopx", wantErr: "cycle: @loopx -> @loopy -> @loopx"},
	}
	for _, tt := range tests {
		t.Run(tt.expr, func(t *testing.T) {
			s, err := p.Parse(tt.expr)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("err = %v, want %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got := s.Nodes(); !slices.Equal(got, tt.want) {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
	if !errors.Is(func() error { _, err := p.Parse("@nosuch"); return err }(), ErrUnknownGroup) {
		t.Error("unknown group error does not wrap ErrUnknownGroup")
	}
}

func TestParseLimit(t *testing.T) {
	defer func(n int) { MaxNodes = n }(MaxNodes)
	MaxNodes = 100
	groups := map[string]string{"g": "n[1-6]", "big": "n[1-12]", "nest": "@g,@g"}
	resolve := func(g string) (string, error) { return groups[g], nil }
	tests := []struct {
		limit   int
		expr    string
		want    int
		wantErr string
	}{
		{limit: 10, expr: "n[1-10]", want: 10},
		{limit: 10, expr: "n[1-11]", wantErr: "more than 10 nodes"},
		{limit: 10, expr: "n[1-5],m[1-5]", want: 10},
		{limit: 10, expr: "n[1-5],m[1-6]", wantErr: "more than 10 nodes"},
		{limit: 10, expr: "n[1-5],n[1-6]", wantErr: "more than 10 nodes"},
		{limit: 10, expr: "n[1-6]!n[1-6]", wantErr: "more than 10 nodes"},
		{limit: 10, expr: "n[1-6]&m[1-5]", wantErr: "more than 10 nodes"},
		{limit: 10, expr: "@g", want: 6},
		{limit: 10, expr: "@g,@g", wantErr: "more than 10 nodes"},
		{limit: 12, expr: "@g,@g", want: 6},
		{limit: 12, expr: "@nest", want: 6},
		{limit: 10, expr: "@big", wantErr: "more than 10 nodes"},
		{limit: 10, expr: "n[1-4],@big", wantErr: "more than 10 nodes"},
		{limit: 0, expr: "n[1-100]", want: 100},
		{limit: 0, expr: "n[1-101]", wantErr: "more than 100"},
		{limit: 200, expr: "n[1-50],m[1-51]", wantErr: "more than 100 nodes"},
		{limit: -1, expr: "n[1-100]", want: 100},
	}
	for _, tt := range tests {
		t.Run(fmt.Sprint(tt.limit, tt.expr), func(t *testing.T) {
			s, err := Parser{Groups: resolve, Limit: tt.limit}.Parse(tt.expr)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("err = %v, want %q", err, tt.wantErr)
				}
				return
			}
			if err != nil || s.Len() != tt.want {
				t.Fatalf("Len %v, err %v; want %d", s, err, tt.want)
			}
		})
	}
}

func TestParseNoResolver(t *testing.T) {
	if _, err := Parse("@a"); err == nil || !strings.Contains(err.Error(), "no group resolver") {
		t.Fatalf("err = %v", err)
	}
	s, err := Parse("n[1-2]!n1")
	if err != nil || !slices.Equal(s.Nodes(), []string{"n2"}) {
		t.Fatalf("s %v err %v", s, err)
	}
}

func TestParseGroupResolvedOnce(t *testing.T) {
	calls := 0
	p := Parser{Groups: func(string) (string, error) { calls++; return "n[1-2]", nil }}
	if _, err := p.Parse("@g,@g!@g&@g"); err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Fatalf("resolver called %d times", calls)
	}
}

// FuzzParseUnion checks that Parse's sorted fast path agrees with sorting
// the plain expansion.
func FuzzParseUnion(f *testing.F) {
	for _, s := range []string{"n[1-3],n[2-4]", "n[9-10],n[08-09]", "a1[1-2],a[11-12]", "n[1,01],x[2-3]y[1-10]", "r[1-2]n[1-2],r1n[3-4]", "a,b,a", "x100[0-3]c[0-1]n[8-10]", "x[1-2]00[8-9]", "n[1-2]0[1-2]", "n[8-10]0[1-2]x9"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, expr string) {
		if strings.ContainsAny(expr, "!&^@") {
			return
		}
		s, err := Parse(expr)
		if err != nil {
			return
		}
		var all []string
		for _, p := range SplitOnComma(expr) {
			if err := Expand(strings.TrimSpace(p), func(n string) error { all = append(all, n); return nil }); err != nil {
				t.Fatalf("Parse ok but Expand(%q): %v", p, err)
			}
		}
		if want := New(all...).Nodes(); !slices.Equal(s.Nodes(), want) {
			t.Fatalf("Parse(%q) = %q, want %q", expr, s.Nodes(), want)
		}
		// A limit of the total expansion is enough; one less isn't.
		if _, err := (Parser{Limit: len(all)}).Parse(expr); err != nil {
			t.Fatalf("Parse(%q) with limit %d: %v", expr, len(all), err)
		}
		if len(all) > 1 {
			if _, err := (Parser{Limit: len(all) - 1}).Parse(expr); err == nil {
				t.Fatalf("Parse(%q) with limit %d succeeded", expr, len(all)-1)
			}
		}
	})
}

func TestSplit(t *testing.T) {
	s := New("n1", "n2", "n3", "n4", "n5")
	tests := []struct {
		n    int
		want [][]string
	}{
		{1, [][]string{{"n1", "n2", "n3", "n4", "n5"}}},
		{2, [][]string{{"n1", "n2", "n3"}, {"n4", "n5"}}},
		{3, [][]string{{"n1", "n2"}, {"n3", "n4"}, {"n5"}}},
		{5, [][]string{{"n1"}, {"n2"}, {"n3"}, {"n4"}, {"n5"}}},
		{9, [][]string{{"n1"}, {"n2"}, {"n3"}, {"n4"}, {"n5"}}},
	}
	for _, tt := range tests {
		var got [][]string
		for _, p := range s.Split(tt.n) {
			got = append(got, p.Nodes())
		}
		if !slices.EqualFunc(got, tt.want, slices.Equal) {
			t.Errorf("Split(%d) = %q, want %q", tt.n, got, tt.want)
		}
	}
	if got := New().Split(3); len(got) != 0 {
		t.Errorf("empty Split = %v", got)
	}
	defer func() {
		if recover() == nil {
			t.Error("Split(0) did not panic")
		}
	}()
	s.Split(0)
}

func TestPick(t *testing.T) {
	s, _ := Parse("n[1-100]")
	if s.Pick(100, nil) != s || s.Pick(200, nil) != s {
		t.Error("Pick of all nodes should return s")
	}
	if got := s.Pick(0, nil); got.Len() != 0 {
		t.Errorf("Pick(0) = %v", got)
	}
	r := rand.New(rand.NewPCG(1, 2))
	seen := map[string]bool{}
	for range 200 {
		p := s.Pick(5, r)
		if p.Len() != 5 || !slices.IsSortedFunc(p.nodes, Compare) {
			t.Fatalf("Pick(5) = %v", p.nodes)
		}
		for n := range p.All() {
			if !s.Contains(n) {
				t.Fatalf("picked %q not in set", n)
			}
			seen[n] = true
		}
	}
	if len(seen) < 90 {
		t.Errorf("only %d distinct nodes picked", len(seen))
	}
	if got := s.Pick(3, nil); got.Len() != 3 {
		t.Errorf("global Pick(3) = %v", got)
	}
}

func TestAt(t *testing.T) {
	s, _ := Parse("n[1-10]")
	tests := []struct {
		i      int
		want   string
		wantOK bool
	}{
		{i: 0, want: "n1", wantOK: true},
		{i: 2, want: "n3", wantOK: true},
		{i: 9, want: "n10", wantOK: true},
		{i: 10},
		{i: -1},
	}
	for _, tt := range tests {
		got, ok := s.At(tt.i)
		if got != tt.want || ok != tt.wantOK {
			t.Errorf("At(%d) = %q, %v, want %q, %v", tt.i, got, ok, tt.want, tt.wantOK)
		}
	}
	if _, ok := New().At(0); ok {
		t.Error("At(0) on empty set ok")
	}
}

// FuzzParse checks any expression, with operators and groups, parses to a
// sorted, unique set within the limit that survives a Fold round trip.
func FuzzParse(f *testing.F) {
	for _, s := range []string{"n[1-8]!n3,@login", "@all&n[2-4]^n9", "@nest,x[01-10/3]", "@loop", "n[1-5000]", "a[1-2]b[1-2],@g!@g", " n1 , n2 ", "n[9-10]0[1-2]"} {
		f.Add(s)
	}
	groups := map[string]string{"login": "n[1-2]", "all": "n[1-10],@login", "nest": "@all!@login", "loop": "@loop", "g": "x[1-3]"}
	p := Parser{Limit: 4096, Groups: func(g string) (string, error) {
		if e, ok := groups[g]; ok {
			return e, nil
		}
		return "", ErrUnknownGroup
	}}
	f.Fuzz(func(t *testing.T, expr string) {
		s, err := p.Parse(expr)
		if err != nil {
			return
		}
		got := s.Nodes()
		if len(got) > p.Limit {
			t.Fatalf("Parse(%q) has %d nodes", expr, len(got))
		}
		if !slices.IsSortedFunc(got, Compare) || len(slices.Compact(slices.Clone(got))) != len(got) {
			t.Fatalf("Parse(%q) not sorted and unique: %q", expr, got)
		}
		if len(got) == 0 {
			return
		}
		back, err := Parse(s.String())
		if err != nil || !slices.Equal(back.Nodes(), got) {
			t.Fatalf("Parse(%q) = %q folds to %q, which parses to %v, %v", expr, got, s.String(), back, err)
		}
	})
}
