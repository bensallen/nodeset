package main

import (
	"fmt"
	"io"
	"math/rand/v2"
	"os"
	"strconv"
	"strings"

	"github.com/bensallen/nodeset"
	flag "github.com/spf13/pflag"
)

// op is a set operation given on the command line, applied in order.
type op struct {
	kind byte
	expr string
}

// opFlag appends each use of a flag to a shared, ordered list of ops.
type opFlag struct {
	kind byte
	ops  *[]op
}

func (f opFlag) String() string { return "" }
func (f opFlag) Type() string   { return "nodeset" }
func (f opFlag) Set(s string) error {
	*f.ops = append(*f.ops, op{f.kind, s})
	return nil
}

var (
	exit     = os.Exit
	pickRand *rand.Rand // nil uses the global source
)

func main() {
	exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func run(args []string, stdin *os.File, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("nodeset", flag.ContinueOnError)
	fs.SetOutput(stderr)

	var expand, fold, count bool
	var expandSep, foldSep string
	var split, pick, limit int
	var ops []op
	fs.BoolVarP(&expand, "expand", "e", false, "expand node sets to node list")
	fs.StringVarP(&expandSep, "separator", "S", " ", "separator between expanded nodes")
	fs.StringVar(&expandSep, "expandSeperator", " ", "separator between expanded nodes")
	_ = fs.MarkDeprecated("expandSeperator", "use --separator")
	fs.BoolVarP(&fold, "fold", "f", false, "fold node list into nodeset")
	fs.StringVarP(&foldSep, "foldSeperator", "s", ",", "separator between folded nodesets")
	fs.BoolVarP(&count, "count", "c", false, "print the number of nodes")
	fs.IntVar(&split, "split", 1, "split the result into at most N sets, one per line")
	fs.IntVar(&pick, "pick", 0, "pick N nodes at random")
	fs.IntVar(&limit, "limit", 0, fmt.Sprintf("fail if the nodesets expand to more than N nodes (default and max %d)", nodeset.MaxNodes))
	fs.VarP(opFlag{nodeset.OpDifference, &ops}, "exclude", "x", "exclude nodes in nodeset")
	fs.VarP(opFlag{nodeset.OpIntersection, &ops}, "intersection", "i", "keep only nodes also in nodeset")
	fs.VarP(opFlag{nodeset.OpXor, &ops}, "xor", "X", "keep nodes in exactly one of the result and nodeset")

	if err := fs.Parse(args); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	modes := 0
	for _, m := range []bool{expand, fold, count} {
		if m {
			modes++
		}
	}
	if modes != 1 {
		fmt.Fprintln(stderr, "Specify exactly one of --expand, --fold or --count.")
		fmt.Fprintln(stderr, "Usage of nodeset:")
		fs.PrintDefaults()
		return 1
	}

	if split < 1 || pick < 0 || limit < 0 {
		fmt.Fprintln(stderr, "--split must be at least 1, --pick and --limit at least 0.")
		return 1
	}
	expandSep = unescape(expandSep)
	foldSep = unescape(foldSep)

	inputs := fs.Args()
	if len(inputs) == 0 && isPipe(stdin) {
		data, err := io.ReadAll(stdin)
		if err != nil {
			fmt.Fprintf(stderr, "Error reading stdin: %v\n", err)
			return 1
		}
		inputs = strings.Fields(string(data))
	}

	if len(inputs) == 0 {
		fmt.Fprintln(stderr, "No nodes given.")
		return 1
	}

	// Positional nodesets are unioned, then each op applies in order.
	var expr strings.Builder
	for i, in := range inputs {
		if i > 0 {
			expr.WriteByte(nodeset.OpUnion)
		}
		expr.WriteString(in)
	}
	for _, o := range ops {
		expr.WriteByte(o.kind)
		expr.WriteString(o.expr)
	}
	set, err := nodeset.Parser{Limit: limit}.Parse(expr.String())
	if err != nil {
		fmt.Fprintf(stderr, "Error parsing nodeset: %v\n", err)
		return 1
	}

	if pick > 0 {
		set = set.Pick(pick, pickRand)
	}
	for _, part := range set.Split(split) {
		switch {
		case count:
			fmt.Fprintln(stdout, part.Len())
		case expand:
			fmt.Fprintln(stdout, strings.Join(part.Nodes(), expandSep))
		default:
			fmt.Fprintln(stdout, strings.Join(nodeset.Fold(part.Nodes()), foldSep))
		}
	}
	return 0
}

// unescape interprets escape sequences such as "\n", if any.
func unescape(s string) string {
	if u, err := strconv.Unquote(`"` + s + `"`); err == nil {
		return u
	}
	return s
}

// isPipe reports whether f is a pipe or file rather than a terminal.
func isPipe(f *os.File) bool {
	fi, err := f.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice == 0
}
