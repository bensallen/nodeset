package nodeset

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// MaxNodes limits how many nodes one pattern, or one Parse, may expand to,
// so a typo like node[0-70000000000] fails instead of exhausting memory.
var MaxNodes = 1 << 24

// SplitOnComma will split the input string on commas except for when within square brackets.
// Used for pre-processing input strings for Expand when such input has multiple node patterns
// seperated by comma like 'node[1-2],node[5-6]'
func SplitOnComma(s string) []string {
	var result []string
	inBrackets := 0
	start := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '[':
			inBrackets++
		case ']':
			inBrackets--
		case ',':
			if inBrackets <= 0 {
				result = append(result, s[start:i])
				start = i + 1
			}
		}
	}
	return append(result, s[start:])
}

// Expand takes a node set pattern like 'node[1-2]', and a function
// with the signature func(s string). It will parse the pattern
// string and calculate the numerical ranges from the pattern.
// It will then create the Cartesian product for the pattern, for example:
// rack[1-2]node[3-4] ->
// rack1node3, rack1node4, rack2node3, rack2node4.
// Addition pattern syntax supported:
// Union ranges - node[1-2,5-9]
// Step ranges - node[1-4/2]
// The supplied iter function is called per Cartesian product.
func Expand(pattern string, iter func(s string) error) error {
	if pattern == "" {
		return fmt.Errorf("empty pattern")
	}
	if iter == nil {
		return fmt.Errorf("iter function nil")
	}
	ranges, err := splitInput(pattern)
	if err != nil {
		return err
	}
	if _, err := expansionSize(pattern, ranges); err != nil {
		return err
	}

	// ix holds the current index into each dimension's value slice. One
	// byte buffer is reused, so each node costs a single allocation.
	ix := make([]int, len(ranges))
	var b []byte
	for ix[0] < len(ranges[0]) {
		b = b[:0]
		for j, k := range ix {
			b = append(b, ranges[j][k]...)
		}
		if err := iter(string(b)); err != nil {
			return err
		}
		nextIndex(ix, ranges)
	}
	return nil
}

// expandAppend appends the expansion of pattern to acc, failing with
// errLimit if it has more than limit names. All the new names share one
// backing string, so the expansion costs two allocations plus any growth of
// acc. sorted reports whether the new names are in Compare order.
func expandAppend(acc []string, pattern string, limit int) (_ []string, sorted bool, err error) {
	ranges, err := splitInput(pattern)
	if err != nil {
		return acc, false, err
	}
	sorted = inCompareOrder(ranges)
	count, err := expansionSize(pattern, ranges)
	if err != nil {
		return acc, false, err
	}
	if count > limit {
		return acc, false, errLimit
	}
	size := 0
	for _, r := range ranges {
		n := 0
		for _, v := range r {
			n += len(v)
		}
		size += n * (count / len(r))
	}
	var b strings.Builder
	b.Grow(size)
	ends := make([]int, 0, count)
	ix := make([]int, len(ranges))
	for ix[0] < len(ranges[0]) {
		for j, k := range ix {
			b.WriteString(ranges[j][k])
		}
		ends = append(ends, b.Len())
		nextIndex(ix, ranges)
	}
	all := b.String()
	if cap(acc)-len(acc) < count {
		acc = slices.Grow(acc, max(count, cap(acc)))
	}
	start := 0
	for _, e := range ends {
		acc = append(acc, all[start:e])
		start = e
	}
	return acc, sorted, nil
}

// expansionSize returns how many names ranges expand to, failing above
// MaxNodes.
func expansionSize(pattern string, ranges [][]string) (int, error) {
	count := 1
	for _, r := range ranges {
		if len(r) > MaxNodes/count {
			return 0, fmt.Errorf("pattern %s, expands to more than %d nodes", pattern, MaxNodes)
		}
		count *= len(r)
	}
	return count, nil
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

// inCompareOrder reports whether the Cartesian walk of ranges yields names
// in Compare order. Compare doesn't see dimensions: it reads each run of
// digits in a name as one number, compared by width and then value. Two
// conditions make the walk match that order:
//
//   - Each dimension's values never shrink in width, so their order is
//     (width, value) order.
//   - Each digit run varies with at most one dimension. Adjacent dimensions
//     that meet at digits are read as one number. That's fine when only one
//     of them has more than one value: in x100[8-9] the constant "100"
//     doesn't change the order of 1008 and 1009. Two varying dimensions
//     don't work: n[1-2][9-10] walks as n19 n110 n29 n210, but Compare
//     orders 19, 29, 110, 210.
//
// Range values are all digits, so only a literal with a non-digit ends a
// digit run.
func inCompareOrder(ranges [][]string) bool {
	varying, prevDigit := false, false
	for _, r := range ranges {
		for k := 1; k < len(r); k++ {
			if len(r[k]) < len(r[k-1]) {
				return false
			}
		}
		first := r[0]
		if !prevDigit || !isDigit(first[0]) {
			varying = false
		}
		if len(r) > 1 {
			if varying {
				return false
			}
			varying = true
		}
		if strings.IndexFunc(first, func(c rune) bool { return c < '0' || c > '9' }) >= 0 {
			varying = false
		}
		prevDigit = isDigit(first[len(first)-1])
	}
	return true
}

// nextIndex advances ix to the next Cartesian combination, incrementing the
// rightmost dimension first and carrying over into earlier dimensions. When
// the highest combination is reached, ix[0] is left equal to len(ranges[0])
// to terminate the caller's loop.
func nextIndex(ix []int, ranges [][]string) {
	for j := len(ix) - 1; j >= 0; j-- {
		ix[j]++
		if j == 0 || ix[j] < len(ranges[j]) {
			return
		}
		ix[j] = 0
	}
}

func splitInput(input string) ([][]string, error) {
	var ranges [][]string

	for input != "" {
		if input[0] == '[' {
			end := 0
			for ; end < len(input) && input[end] != ']'; end++ {
				if end != 0 && input[end] == '[' {
					return [][]string{}, fmt.Errorf("input %s, contains a nested left bracket", input)
				}
			}
			if end == len(input) || input[end] != ']' {
				return [][]string{}, fmt.Errorf("input %s, contains a left bracket without a right bracket", input)
			}
			set, err := parseRange(input[:end+1])
			if err != nil {
				return [][]string{}, err
			}
			ranges = append(ranges, set)
			input = input[end+1:]
		} else {
			end := 0
			for ; end < len(input) && input[end] != '['; end++ {
				if input[end] == ']' {
					return [][]string{}, fmt.Errorf("input %s, contains a right bracket without a left bracket", input)
				}
			}

			ranges = append(ranges, []string{input[:end]})
			input = input[end:]
		}
	}
	return ranges, nil
}

// parseRange takes a string in the form of [1], [1-2], or [1-4/2]
// The returned range sets are deduplicated and numeric sorted.
func parseRange(rangeStr string) ([]string, error) {
	// value pairs the numeric value with its zero-padding width so sorting and
	// deduplication can operate on integers rather than re-parsing strings.
	type value struct {
		v       uint64
		padding int
	}
	var values []value

	// Remove brackets from the range string
	if len(rangeStr) > 1 && rangeStr[0] == '[' && rangeStr[len(rangeStr)-1] == ']' {
		rangeStr = rangeStr[1 : len(rangeStr)-1]
	} else {
		return []string{}, fmt.Errorf("range [%s], is missing enclosing brackets", rangeStr)
	}

	// Split the range string by ','
	for _, index := range strings.Split(rangeStr, ",") {
		index, step, err := parseStep(index)
		if err != nil {
			return []string{}, err
		}

		rangeSplit := strings.Split(index, "-")

		if len(rangeSplit) == 1 {
			if step != 0 {
				return []string{}, fmt.Errorf("range [%s], contains a step without a start and stop range", index)
			}
			val, err := strconv.ParseUint(rangeSplit[0], 10, 64)
			if err != nil {
				return []string{}, fmt.Errorf("range [%s], contains a single value that is not an integer", index)
			}
			var padding int
			if len(rangeSplit[0]) > 1 && rangeSplit[0][0] == '0' {
				padding = len(rangeSplit[0])
			}
			values = append(values, value{v: val, padding: padding})
		} else if len(rangeSplit) == 2 {
			start, err := strconv.ParseUint(rangeSplit[0], 10, 64)
			if err != nil {
				return []string{}, fmt.Errorf("range [%s], start with a value that is not an integer", index)
			}
			end, err := strconv.ParseUint(rangeSplit[1], 10, 64)
			if err != nil {
				return []string{}, fmt.Errorf("range [%s], ends with a value that is not an integer", index)
			}

			if start > end {
				return []string{}, fmt.Errorf("range [%s], starts with a value that is greater than the end value", index)
			}

			// If range start value has more than two characters and has a leading zero, assume that the output
			// should be padded to the same length as the start value.
			var padding int
			if len(rangeSplit[0]) > 1 && rangeSplit[0][0] == '0' {
				if len(rangeSplit[0]) > len(rangeSplit[1]) {
					return []string{}, fmt.Errorf("range [%s], zero padding on start value greater than end value length", index)
				}
				if rangeSplit[1][0] == '0' && (len(rangeSplit[0]) != len(rangeSplit[1])) {
					return []string{}, fmt.Errorf("range [%s], zero padding on end value must be same length as start value", index)
				}
				padding = len(rangeSplit[0])
			}

			// If step is its zero-value, default to incrementing by 1.
			if step == 0 {
				step = 1
			}
			if (end-start)/step >= uint64(MaxNodes-len(values)) {
				return []string{}, fmt.Errorf("range [%s], has more than %d values", index, MaxNodes)
			}

			// Preallocate for this segment's values.
			if cap(values)-len(values) < int((end-start)/step)+1 {
				grown := make([]value, len(values), len(values)+int((end-start)/step)+1)
				copy(grown, values)
				values = grown
			}
			for i := start; ; i += step {
				values = append(values, value{v: i, padding: padding})
				// Stop before i += step would exceed end or overflow uint64.
				// end - i cannot underflow here since i <= end always holds.
				if end-i < step {
					break
				}
			}
		} else {
			return []string{}, fmt.Errorf("range [%s], contains more than one '-'", index)
		}
	}

	// Sort numerically and deduplicate on the integer value and padding
	// before formatting, avoiding the need to re-parse formatted strings.
	// Padding no wider than the number formats the same as none.
	var num [20]byte
	for i, val := range values {
		if val.padding > 0 && val.padding <= len(strconv.AppendUint(num[:0], val.v, 10)) {
			values[i].padding = 0
		}
	}
	slices.SortFunc(values, func(a, b value) int {
		return cmp.Or(cmp.Compare(a.v, b.v), cmp.Compare(a.padding, b.padding))
	})
	values = slices.Compact(values)

	// Format the deduplicated values, padding once per value.
	// All values share one backing string.
	var b strings.Builder
	if len(values) > 0 {
		last := values[len(values)-1]
		b.Grow(len(values) * max(len(strconv.AppendUint(num[:0], last.v, 10)), last.padding))
	}
	ends := make([]int, len(values))
	for i, val := range values {
		writeUintPadded(&b, num[:], val.v, val.padding)
		ends[i] = b.Len()
	}
	all := b.String()
	rangeValues := make([]string, len(values))
	start := 0
	for i, e := range ends {
		rangeValues[i] = all[start:e]
		start = e
	}
	return rangeValues, nil
}

// writeUintPadded writes v to b, left-padded with zeros to at least width
// digits. scratch is a caller-provided buffer (>= 20 bytes) reused to avoid
// allocation.
func writeUintPadded(b *strings.Builder, scratch []byte, v uint64, width int) {
	digits := strconv.AppendUint(scratch[:0], v, 10)
	for pad := width - len(digits); pad > 0; pad-- {
		b.WriteByte('0')
	}
	b.Write(digits)
}

func parseStep(rangeStr string) (string, uint64, error) {
	var step uint64
	stepSplit := strings.Split(rangeStr, "/")
	if len(stepSplit) > 2 {
		return "", 0, fmt.Errorf("range [%s], contains more than one step delineator '/'", rangeStr)
	} else if len(stepSplit) == 2 {
		var err error
		step, err = strconv.ParseUint(stepSplit[1], 10, 64)
		if err != nil {
			return "", 0, fmt.Errorf("range [%s], contains a step that is not an integer", rangeStr)
		}
		if step == 0 {
			return "", 0, fmt.Errorf("range [%s], contains a step of zero", rangeStr)
		}
	}
	return stepSplit[0], step, nil
}
