package nodeset

import (
	"fmt"
	"slices"
	"testing"
)

func TestParseExpressions(t *testing.T) {
	groups := map[string]string{
		"compute": "node[01-04]",
		"login":   "login[1-2]",
		"user":    "@login,@compute",
		"nested":  "@user,extra1",
		"even":    "node[02,04]",
		"cycle-a": "@cycle-b",
		"cycle-b": "@cycle-a",
	}
	p := Parser{Groups: func(g string) (string, error) {
		e, ok := groups[g]
		if !ok {
			return "", ErrUnknownGroup
		}
		return e, nil
	}}
	tests := []struct {
		expr    string
		want    []string
		wantErr bool
	}{
		{expr: "node1", want: []string{"node1"}},
		{expr: "node[1-4]", want: []string{"node1", "node2", "node3", "node4"}},
		{expr: "node[1-9/2]", want: []string{"node1", "node3", "node5", "node7", "node9"}},
		{expr: "node[01-10]", want: []string{"node01", "node02", "node03", "node04", "node05", "node06", "node07", "node08", "node09", "node10"}},
		{expr: "node[8-10],node[08-10]", want: []string{"node8", "node9", "node08", "node09", "node10"}},
		{expr: "node10,node2,abc", want: []string{"abc", "node2", "node10"}},
		{expr: "n10,n9,n08,n8,n1", want: []string{"n1", "n8", "n9", "n08", "n10"}},
		{expr: "x1,x01,x001,x10", want: []string{"x1", "x01", "x10", "x001"}},
		{expr: "a,a1,a01,b,ab,a1b,a1b2c,A1", want: []string{"A1", "a", "a1", "a01", "a1b", "a1b2c", "ab", "b"}},
		{expr: "abc,ABC,_a,1a,a1", want: []string{"1a", "ABC", "_a", "a1", "abc"}},
		{expr: "a%sb1,a1b1,a%b", want: []string{"a%b", "a%sb1", "a1b1"}},
		{expr: "r[1-2]n[1-2]", want: []string{"r1n1", "r1n2", "r2n1", "r2n2"}},
		{expr: "n1,n1,n[1-2]", want: []string{"n1", "n2"}},
		{expr: "n[2,1]", want: []string{"n1", "n2"}},
		{expr: "node[1-4]!node[2-3]", want: []string{"node1", "node4"}},
		{expr: "n[1-4]!n2,n7", want: []string{"n1", "n3", "n4", "n7"}},
		{expr: "n[1-4],n7!n[2-7]", want: []string{"n1"}},
		{expr: "n[1-4]!n9", want: []string{"n1", "n2", "n3", "n4"}},
		{expr: "n[1-3]!n[1-3]", want: []string{}},
		{expr: "n[1-6]&n[2-3],n9", want: []string{"n2", "n3", "n9"}},
		{expr: "n1&n2", want: []string{}},
		{expr: "b[1-4]&b[3-6]", want: []string{"b3", "b4"}},
		{expr: "c[1-4]^c[3-6]", want: []string{"c1", "c2", "c5", "c6"}},
		{expr: "n[1-3]^n[2-5]&n[1-9]", want: []string{"n1", "n4", "n5"}},
		// Names with several digit runs sort run by run, from the left.
		{expr: "n[0-2]x[0-1]!n1x0", want: []string{"n0x0", "n0x1", "n1x1", "n2x0", "n2x1"}},
		{expr: "n[1-3] , n5", want: []string{"n1", "n2", "n3", "n5"}},
		{expr: " n1 ", want: []string{"n1"}},
		{expr: "d1, d2", want: []string{"d1", "d2"}},
		{expr: "node1-a,node1-b,node2-a", want: []string{"node1-a", "node2-a", "node1-b"}},
		{expr: "@compute", want: []string{"node01", "node02", "node03", "node04"}},
		{expr: "@user", want: []string{"login1", "login2", "node01", "node02", "node03", "node04"}},
		{expr: "@nested", want: []string{"extra1", "login1", "login2", "node01", "node02", "node03", "node04"}},
		{expr: "@login,node09", want: []string{"login1", "login2", "node09"}},
		{expr: "@user!@even", want: []string{"login1", "login2", "node01", "node03"}},
		{expr: "@user&@even", want: []string{"node02", "node04"}},
		{expr: "@even^node[03-04]", want: []string{"node02", "node03"}},
		{expr: "n[1-3],", wantErr: true},
		{expr: "!n1", wantErr: true},
		{expr: "n1!", wantErr: true},
		{expr: "n1,,n2", wantErr: true},
		{expr: "n[3-1]", wantErr: true},
		{expr: "n[1-3", wantErr: true},
		{expr: "n1-3]", wantErr: true},
		{expr: "@nosuch", wantErr: true},
		{expr: "@cycle-a", wantErr: true},
		{expr: "n[a-b]", wantErr: true},
		{expr: "n[1-2/0]", wantErr: true},
		{expr: ",", wantErr: true},
		{expr: "n[0--]", wantErr: true},
		{expr: "n[0-70000000000]", wantErr: true},
		{expr: "x[0-9999]y[0-9999]", wantErr: true},
		{expr: "n[01,2]", want: []string{"n2", "n01"}},
		{expr: "\xd9", want: []string{"\xd9"}},
	}
	for _, tt := range tests {
		t.Run(fmt.Sprintf("%q", tt.expr), func(t *testing.T) {
			s, err := p.Parse(tt.expr)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if err != nil {
				return
			}
			if got := s.Nodes(); !slices.Equal(got, tt.want) {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
}
