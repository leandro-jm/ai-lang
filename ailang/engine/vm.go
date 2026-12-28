package engine

import (
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	vmSafe   = 1<<53 - 1
	vmItems  = 100_000
	vmString = 1 << 20
	vmTree   = 4 << 20
)

// State is local to one evaluation. The compiler checks names, arity and AST shape.
type machine struct {
	effect       Effect
	p            *Program
	fn           *Func
	lineCol      int
	calls, depth int
	steps, space int
}

// Scopes belong to the expression that binds a name; calls never capture a caller.
type binding struct {
	name   string
	value  any
	parent *binding
}

type runtimeFailure struct{ problem *Error }

func (m *machine) fail(code, message string) {
	e := &Error{Code: code, Message: message, Col: m.lineCol}
	if m.fn != nil {
		e.Func = m.fn.Name
		e.Line = m.fn.Line
	}
	panic(runtimeFailure{e})
}

func (m *machine) spend(n int) {
	m.steps -= n
	if m.steps < 0 {
		m.fail("LIMIT", "work budget exhausted")
	}
}

func (m *machine) text(n int) {
	if n > vmString {
		m.fail("LIMIT", "string exceeds 1 MiB")
	}
	m.space -= n
	if m.space < 0 {
		m.fail("LIMIT", "text budget exhausted")
	}
}

func (m *machine) number(n int64) int64 {
	if n < -vmSafe || n > vmSafe {
		m.fail("RANGE", "integer outside safe range")
	}
	return n
}

func (m *machine) size(n int) {
	if n > vmItems {
		m.fail("LIMIT", "collection exceeds 100000 items")
	}
}

// Count shared subtrees on every appearance, before they can expand into JSON.
// A scalar costs eight units plus string bytes; a key costs its length plus eight.
func (m *machine) measure(v any, depth, left int) int {
	if depth > 64 || left < 8 {
		m.fail("LIMIT", "input or output too large or deep")
	}
	left -= 8
	switch x := v.(type) {
	case nil, bool:
	case int64:
		m.number(x)
	case string:
		if len(x) > vmString || len(x) > left {
			m.fail("LIMIT", "text too large")
		}
		if !utf8.ValidString(x) {
			m.fail("TYPE", "invalid UTF-8")
		}
		left -= len(x)
	case []any:
		m.size(len(x))
		for _, z := range x {
			left = m.measure(z, depth+1, left)
		}
	case map[string]any:
		m.size(len(x))
		for k, z := range x {
			left = m.measure(k, depth+1, left)
			left = m.measure(z, depth+1, left)
		}
	default:
		m.fail("TYPE", "expected JSON with safe integers")
	}
	return left
}

// Run evaluates a verified program. Only language errors are converted to diagnostics.
// Programmer bugs remain visible to callers. No host functions are exposed.
func Run(p *Program, input any) (any, *Error) {
	return Execute(p, "main", input, nil)
}

type Effect func(op, name string, params []any) (any, error)

// Execute invokes one entry point with capabilities scoped to this request.
func Execute(p *Program, entry string, input any, effect Effect) (output any, problem *Error) {
	defer func() {
		if r := recover(); r != nil {
			failure, ok := r.(runtimeFailure)
			if !ok {
				panic(r)
			}
			output, problem = nil, failure.problem
		}
	}()
	m := machine{p: p, effect: effect, steps: 1_000_000, space: 8 << 20}
	m.measure(input, 0, vmTree)
	output = m.invoke(entry, []any{input})
	m.measure(output, 0, vmTree)
	return output, nil
}

func (m *machine) invoke(name string, args []any) any {
	f := m.p.Funcs[name]
	if f == nil || len(f.Params) != len(args) {
		m.fail("CALL", "unknown function or wrong arity")
	}
	if m.calls >= 128 {
		m.fail("LIMIT", "call depth exceeded")
	}
	old := m.fn
	m.fn = f
	m.calls++
	var scope *binding
	for i, n := range f.Params {
		scope = &binding{n, args[i], scope}
	}
	result := m.eval(f.Body, scope)
	m.calls--
	m.fn = old
	return result
}

func (m *machine) integer(x any) int64 {
	n, ok := x.(int64)
	if !ok {
		m.fail("TYPE", "expected integer")
	}
	return n
}
func (m *machine) boolean(x any) bool {
	v, ok := x.(bool)
	if !ok {
		m.fail("TYPE", "expected boolean")
	}
	return v
}
func (m *machine) list(x any) []any {
	v, ok := x.([]any)
	if !ok {
		m.fail("TYPE", "expected list")
	}
	return v
}
func (m *machine) str(x any) string {
	s, ok := x.(string)
	if !ok {
		m.fail("TYPE", "expected string")
	}
	m.spend(len(s) / 64)
	return s
}
func (m *machine) scalar(x any) {
	switch x.(type) {
	case []any, map[string]any:
		m.fail("TYPE", "expected scalar for equality")
	case string:
		m.str(x)
	}
}

func (m *machine) index(v, key any, field bool) any {
	if obj, ok := v.(map[string]any); ok {
		k := m.str(key)
		out, exists := obj[k]
		if !exists {
			m.fail("FIELD", "unknown record field")
		}
		return out
	}
	if field {
		m.fail("TYPE", "expected record")
	}
	i := m.integer(key)
	switch xs := v.(type) {
	case []any:
		if i >= 0 && i < int64(len(xs)) {
			return xs[i]
		}
	case string:
		m.str(xs)
		if i >= 0 {
			for _, r := range xs {
				if i == 0 {
					out := string(r)
					m.text(len(out))
					return out
				}
				i--
			}
		}
	default:
		m.fail("TYPE", "expected record, list or string")
	}
	m.fail("INDEX", "index out of bounds")
	return nil
}

func (m *machine) binary(op string, x, y any) any {
	switch op {
	case "==", "!=":
		m.scalar(x)
		m.scalar(y)
		return (x == y) == (op == "==")
	case "<", ">", "<=", ">=":
		var cmp int
		if _, isText := x.(string); isText {
			cmp = strings.Compare(m.str(x), m.str(y))
		} else {
			a, b := m.integer(x), m.integer(y)
			if a < b {
				cmp = -1
			} else if a > b {
				cmp = 1
			}
		}
		switch op {
		case "<":
			return cmp < 0
		case ">":
			return cmp > 0
		case "<=":
			return cmp <= 0
		default:
			return cmp >= 0
		}
	case "+":
		if s, ok := x.(string); ok {
			t := m.str(y)
			m.text(len(s) + len(t))
			return s + t
		}
	}
	a, b := m.integer(x), m.integer(y)
	switch op {
	case "+":
		return m.number(a + b)
	case "-":
		return m.number(a - b)
	case "*":
		if b != 0 && (a > vmSafe/abs64(b) || a < -vmSafe/abs64(b)) {
			m.fail("RANGE", "integer product outside safe range")
		}
		return a * b
	case "/", "%":
		if b == 0 {
			m.fail("ZERO", "zero divisor")
		}
		if op == "/" {
			return a / b
		}
		return a % b
	}
	m.fail("OP", "unknown operator")
	return nil
}

func abs64(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}

func (m *machine) eval(n *Node, scope *binding) any {
	m.lineCol = n.Col
	m.spend(1)
	if m.depth >= 256 {
		m.fail("LIMIT", "expression depth exceeded")
	}
	m.depth++
	defer func() { m.depth--; m.lineCol = n.Col }()
	arg := func(i int) any {
		result := m.eval(n.Args[i], scope)
		m.lineCol = n.Col
		return result
	}
	switch n.Op {
	case "lit":
		return n.Value
	case "var":
		for local := scope; local != nil; local = local.parent {
			if n.Name == local.name {
				return local.value
			}
		}
		m.fail("NAME", "undefined variable")
	case "array":
		m.size(len(n.Args))
		m.spend(len(n.Args))
		a := make([]any, len(n.Args))
		for i := range a {
			a[i] = arg(i)
		}
		return a
	case "record":
		m.size(len(n.Keys))
		m.spend(len(n.Keys))
		r := make(map[string]any, len(n.Keys))
		for i, k := range n.Keys {
			r[k] = arg(i)
		}
		return r
	case "field":
		return m.index(arg(0), n.Name, true)
	case "index":
		return m.index(arg(0), arg(1), false)
	case "neg":
		return -m.integer(arg(0))
	case "!":
		return !m.boolean(arg(0))
	case "&&":
		return m.boolean(arg(0)) && m.boolean(arg(1))
	case "||":
		return m.boolean(arg(0)) || m.boolean(arg(1))
	case "call":
		switch n.Name {
		case "if":
			if m.boolean(arg(0)) {
				return arg(1)
			}
			return arg(2)
		case "map", "filter", "fold":
			xs := m.list(arg(0))
			m.spend(len(xs))
			if n.Name == "fold" {
				state := arg(2)
				for _, x := range xs {
					acc := binding{n.Args[1].Name, state, scope}
					item := binding{n.Args[3].Name, x, &acc}
					state = m.eval(n.Args[4], &item)
				}
				return state
			}
			result := make([]any, 0, len(xs))
			for _, x := range xs {
				item := binding{n.Args[1].Name, x, scope}
				value := m.eval(n.Args[2], &item)
				if n.Name == "map" {
					result = append(result, value)
				} else if m.boolean(value) {
					result = append(result, x)
				}
			}
			return result
		}
		args := make([]any, len(n.Args))
		for i := range args {
			args[i] = arg(i)
		}
		return m.call(n.Name, args)
	}
	return m.binary(n.Op, arg(0), arg(1))
}

func (m *machine) call(name string, a []any) any {
	switch name {
	case "query", "exec":
		if m.effect == nil {
			m.fail("EFFECT", "storage not available")
		}
		v, e := m.effect(name, m.str(a[0]), m.list(a[1]))
		if e != nil {
			m.fail("EFFECT", e.Error())
		}
		m.measure(v, 0, vmTree)
		return v
	case "after":
		return a[1]
	case "fits":
		return m.fits(a[0], m.record(a[1]))
	case "merge", "put":
		x := m.record(a[0])
		var y Object
		if name == "put" {
			y = Object{m.str(a[1]): a[2]}
		} else {
			y = m.record(a[1])
		}
		m.spend(len(x) + len(y))
		r := make(Object, len(x)+len(y))
		for k, v := range x {
			r[k] = v
		}
		for k, v := range y {
			r[k] = v
		}
		m.size(len(r))
		return r
	case "len":
		switch x := a[0].(type) {
		case []any:
			return int64(len(x))
		case map[string]any:
			return int64(len(x))
		default:
			return int64(utf8.RuneCountInString(m.str(x)))
		}
	case "sum":
		xs := m.list(a[0])
		m.spend(len(xs))
		var sum int64
		for _, x := range xs {
			sum = m.number(sum + m.integer(x))
		}
		return sum
	case "min":
		return min(m.integer(a[0]), m.integer(a[1]))
	case "max":
		return max(m.integer(a[0]), m.integer(a[1]))
	case "range":
		n := m.integer(a[0])
		if n < 0 {
			m.fail("RANGE", "negative range")
		}
		if n > vmItems {
			m.fail("LIMIT", "range exceeds 100000")
		}
		m.spend(int(n))
		xs := make([]any, int(n))
		for i := range xs {
			xs[i] = int64(i)
		}
		return xs
	case "has":
		xs := m.list(a[0])
		m.scalar(a[1])
		m.spend(len(xs))
		for _, x := range xs {
			m.scalar(x)
			if x == a[1] {
				return true
			}
		}
		return false
	case "upper", "lower", "str":
		var out string
		if name == "str" {
			out = strconv.FormatInt(m.integer(a[0]), 10)
		} else if name == "upper" {
			out = strings.ToUpper(m.str(a[0]))
		} else {
			out = strings.ToLower(m.str(a[0]))
		}
		m.text(len(out))
		return out
	case "join":
		xs, sep := m.list(a[0]), m.str(a[1])
		m.spend(len(xs))
		var b strings.Builder
		for i, x := range xs {
			s := m.str(x)
			need := len(s)
			if i != 0 {
				need += len(sep)
			}
			if b.Len()+need > vmString {
				m.fail("LIMIT", "join result exceeds 1 MiB")
			}
			m.text(need)
			if i != 0 {
				b.WriteString(sep)
			}
			b.WriteString(s)
		}
		return b.String()
	}
	return m.invoke(name, a)
}
