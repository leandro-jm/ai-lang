package engine

import (
	"strings"
	"unicode/utf8"
)

func (m *machine) record(x any) Object {
	o, ok := x.(Object)
	if !ok {
		m.fail("TYPE", "expected record")
	}
	return o
}

// fits checks exact keys. Field rules are "id", [minChars,maxChars] or a list of allowed strings.
func (m *machine) fits(input any, schema Object) bool {
	o, ok := input.(Object)
	if !ok || len(o) != len(schema) {
		return false
	}
	m.spend(len(schema))
	for key, rule := range schema {
		value, found := o[key]
		if !found {
			return false
		}
		if rule == "id" {
			i, ok := value.(int64)
			if !ok || i < 1 {
				return false
			}
			continue
		}
		x, ok := value.(string)
		if !ok || strings.ContainsRune(m.str(x), 0) {
			return false
		}
		r := m.list(rule)
		if len(r) == 2 {
			if low, isInt := r[0].(int64); isInt {
				n := int64(utf8.RuneCountInString(x))
				if n < low || n > m.integer(r[1]) {
					return false
				}
				continue
			}
		}
		yes := false
		for _, v := range r {
			m.spend(1)
			if m.str(v) == x {
				yes = true
				break
			}
		}
		if !yes {
			return false
		}
	}
	return true
}
