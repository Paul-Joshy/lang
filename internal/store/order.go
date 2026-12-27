package store

import (
	"fmt"
	"strconv"
	"strings"
)

// ParseOrder reads a gram's order string. The result has one entry per target
// word, listing the 1-based native word positions it matches (empty for "-").
//
//	"1 3+4+5 2"   spaces or commas between fields
//	"1243"        digits only: one digit per field
func ParseOrder(order string, nNative, nTarget int) ([][]int, error) {
	order = strings.TrimSpace(order)
	var fields []string
	if strings.ContainsAny(order, " ,") {
		fields = strings.FieldsFunc(order, func(r rune) bool { return r == ' ' || r == ',' })
	} else if isAllDigits(order) {
		for _, r := range order {
			fields = append(fields, string(r))
		}
	} else {
		fields = []string{order}
	}
	if len(fields) != nTarget {
		return nil, fmt.Errorf("order has %d fields but the target sentence has %d words", len(fields), nTarget)
	}
	out := make([][]int, len(fields))
	for i, f := range fields {
		if f == "-" {
			continue
		}
		for _, p := range strings.Split(f, "+") {
			n, err := strconv.Atoi(p)
			if err != nil {
				return nil, fmt.Errorf("order field %q: not a number", f)
			}
			if n < 1 || n > nNative {
				return nil, fmt.Errorf("order field %q: %d is outside 1..%d", f, n, nNative)
			}
			out[i] = append(out[i], n)
		}
	}
	return out, nil
}

func isAllDigits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return s != ""
}
