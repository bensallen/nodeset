package nodeset

import (
	"strconv"
	"strings"
	"testing"
)

// genCray64k generates 65536 Cray-style hostnames of the form
// x<cabinet>c<chassis>s<slot>b<board>n<node> across a 16x8x8x8x8 topology.
func genCray64k() []string {
	nodes := make([]string, 0, 65536)
	var b strings.Builder
	for x := 0; x < 16; x++ {
		for c := 0; c < 8; c++ {
			for s := 0; s < 8; s++ {
				for bd := 0; bd < 8; bd++ {
					for n := 0; n < 8; n++ {
						b.Reset()
						b.WriteString("x")
						b.WriteString(strconv.Itoa(1000 + x))
						b.WriteString("c")
						b.WriteString(strconv.Itoa(c))
						b.WriteString("s")
						b.WriteString(strconv.Itoa(s))
						b.WriteString("b")
						b.WriteString(strconv.Itoa(bd))
						b.WriteString("n")
						b.WriteString(strconv.Itoa(n))
						nodes = append(nodes, b.String())
					}
				}
			}
		}
	}
	return nodes
}

func BenchmarkFoldCray64k(b *testing.B) {
	in := genCray64k()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		Fold(in)
	}
}

// BenchmarkExpandCray64k expands the folded 5-dimensional Cray pattern back
// into its 65536 constituent hostnames.
func BenchmarkExpandCray64k(b *testing.B) {
	const pattern = "x[1000-1015]c[0-7]s[0-7]b[0-7]n[0-7]"
	noop := func(string) error { return nil }
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := Expand(pattern, noop); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkExpandFlat64k expands a single flat range of 65536 nodes.
func BenchmarkExpandFlat64k(b *testing.B) {
	const pattern = "node[0-65535]"
	noop := func(string) error { return nil }
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := Expand(pattern, noop); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkCompare(b *testing.B) {
	pairs := [][2]string{
		{"node0001", "node0002"},
		{"x1000c0s7b0n1", "x1000c0s7b1n0"},
		{"login1", "node0001"},
		{"node9", "node10"},
	}
	for b.Loop() {
		for _, p := range pairs {
			Compare(p[0], p[1])
		}
	}
}

// BenchmarkParseFlat64k parses a flat 64k range into a sorted Set.
func BenchmarkParseFlat64k(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		if _, err := Parse("node[0-65535]"); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkParseCray64k parses the 5-dimensional Cray pattern.
func BenchmarkParseCray64k(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		if _, err := Parse("x[1000-1015]c[0-7]s[0-7]b[0-7]n[0-7]"); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkParseCabinet40k parses Cray names whose cabinet range follows
// literal digits.
func BenchmarkParseCabinet40k(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		if _, err := Parse("x100[0-9]c[0-7]s[0-7]b[0-7]n[0-7]"); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkParseUnion64k parses many small unions, as in a group file.
func BenchmarkParseUnion64k(b *testing.B) {
	var parts []string
	for r := 0; r < 256; r++ {
		parts = append(parts, "r"+strconv.Itoa(r)+"n[0-255]")
	}
	expr := strings.Join(parts, ",")
	b.ReportAllocs()
	for b.Loop() {
		if _, err := Parse(expr); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkParseOps64k applies difference, intersection and xor to 64k sets.
func BenchmarkParseOps64k(b *testing.B) {
	const expr = "node[0-65535]!node[1000-1999]&node[0-60000]^node[59000-61000]"
	b.ReportAllocs()
	for b.Loop() {
		if _, err := Parse(expr); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkParseGroups64k resolves nested groups, as in an inventory.
func BenchmarkParseGroups64k(b *testing.B) {
	groups := map[string]string{
		"compute": "x[1000-1015]c[0-7]s[0-7]b[0-7]n[0-7]",
		"login":   "login[01-16]",
		"user":    "@login,@compute",
		"drain":   "x1000c[0-1]s[0-7]b[0-7]n[0-7]",
		"active":  "@user!@drain",
	}
	p := Parser{Groups: func(g string) (string, error) { return groups[g], nil }}
	b.ReportAllocs()
	for b.Loop() {
		if _, err := p.Parse("@active"); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkSetDifference64k(b *testing.B) {
	x, _ := Parse("node[0-65535]")
	y, _ := Parse("node[0-65535/2]")
	b.ReportAllocs()
	for b.Loop() {
		x.Difference(y)
	}
}

func BenchmarkSetContains64k(b *testing.B) {
	x, _ := Parse("x[1000-1015]c[0-7]s[0-7]b[0-7]n[0-7]")
	for b.Loop() {
		x.Contains("x1007c3s4b5n6")
	}
}

func BenchmarkSplit64k(b *testing.B) {
	x, _ := Parse("node[0-65535]")
	b.ReportAllocs()
	for b.Loop() {
		x.Split(64)
	}
}

func BenchmarkPick64k(b *testing.B) {
	x, _ := Parse("node[0-65535]")
	b.ReportAllocs()
	for b.Loop() {
		x.Pick(100, nil)
	}
}
