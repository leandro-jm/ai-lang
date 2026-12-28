package engine

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

const MaxSource = 64 << 10

var lex = regexp.MustCompile("^[ \\t]*([a-zA-Z_][a-zA-Z_0-9]*|[0-9]+|\"(?:[^\"\\\\]|\\\\.)*\"|==|!=|>=|<=|&&|\\|\\||[-+*/%(){}\\[\\],.=!<>:])")
var identifier = regexp.MustCompile("^[a-zA-Z_][a-zA-Z_0-9]{0,62}$")
var builtin = map[string]int{"if": 3, "map": 3, "filter": 3, "fold": 5, "range": 1, "has": 2, "len": 1, "sum": 1, "upper": 1, "lower": 1, "join": 2, "str": 1, "min": 2, "max": 2, "fits": 2, "merge": 2, "put": 3, "query": 2, "exec": 2, "after": 2}
var power = map[string]int{"||": 1, "&&": 2, "==": 3, "!=": 3, "<": 4, "<=": 4, ">": 4, ">=": 4, "+": 5, "-": 5, "*": 6, "/": 6, "%": 6}

type token struct {
	text string
	col  int
}
type parser struct {
	queue []token
	pos   int
	fn    *Func
	depth int
}
type syntaxError struct{ err *Error }

func fail(f *Func, col int, code, msg string) {
	panic(syntaxError{&Error{code, msg, f.Name, f.Line, col}})
}
func (p *parser) err(code, msg string) { fail(p.fn, p.cur().col, code, msg) }
func (p *parser) cur() token           { return p.queue[p.pos] }
func (p *parser) accept(t string) bool {
	if p.cur().text != t {
		return false
	}
	p.pos++
	return true
}
func (p *parser) need(t string) {
	if !p.accept(t) {
		p.err("SYNTAX", fmt.Sprintf("expected %q, got %q", t, p.cur().text))
	}
}
func keyword(n string) bool { return n == "true" || n == "false" || n == "null" }
func (p *parser) name() string {
	n := p.cur().text
	if !identifier.MatchString(n) {
		p.err("NAME", "expected identifier of up to 63 bytes")
	}
	p.pos++
	return n
}
func (p *parser) seq(end string, one func()) {
	if p.accept(end) {
		return
	}
	for {
		one()
		if p.accept(end) {
			return
		}
		p.need(",")
	}
}
func (p *parser) expr(min int) *Node {
	p.depth++
	defer func() { p.depth-- }()
	if p.depth > 128 {
		p.err("LIMIT", "too many nested expressions")
	}
	t := p.cur()
	v := &Node{Col: t.col}
	add := func() { v.Args = append(v.Args, p.expr(1)) }
	switch {
	case t.text == "":
		p.err("SYNTAX", "expected expression at end")
	case p.accept("-"):
		v.Op = "neg"
		v.Args = []*Node{p.expr(7)}
	case p.accept("!"):
		v.Op = "!"
		v.Args = []*Node{p.expr(7)}
	case p.accept("("):
		v = p.expr(1)
		p.need(")")
	case p.accept("["):
		v.Op = "array"
		p.seq("]", add)
	case p.accept("{"):
		v.Op = "record"
		seen := map[string]bool{}
		p.seq("}", func() {
			k := p.name()
			if seen[k] {
				p.err("DUP", "duplicate field "+k)
			}
			seen[k] = true
			v.Keys = append(v.Keys, k)
			p.need(":")
			add()
		})
	case t.text[0] == '"':
		if json.Unmarshal([]byte(t.text), &v.Value) != nil {
			p.err("LITERAL", "invalid JSON string")
		}
		v.Op = "lit"
		p.pos++
	case t.text[0] >= '0' && t.text[0] <= '9':
		value, err := strconv.ParseInt(t.text, 10, 64)
		if err != nil || value > vmSafe {
			p.err("RANGE", "integer outside safe range")
		}
		v.Op = "lit"
		v.Value = value
		p.pos++
	case keyword(t.text):
		v.Op = "lit"
		if t.text != "null" {
			v.Value = t.text == "true"
		}
		p.pos++
	default:
		v.Op = "var"
		v.Name = p.name()
		if p.accept("(") {
			v.Op = "call"
			p.seq(")", add)
		}
	}
	for {
		t = p.cur()
		if p.accept(".") {
			v = &Node{Op: "field", Name: p.name(), Args: []*Node{v}, Col: t.col}
			continue
		}
		if p.accept("[") {
			v = &Node{Op: "index", Args: []*Node{v, p.expr(1)}, Col: t.col}
			p.need("]")
			continue
		}
		q := power[t.text]
		if q < min {
			return v
		}
		p.pos++
		v = &Node{Op: t.text, Args: []*Node{v, p.expr(q + 1)}, Col: t.col}
	}
}
func parseLine(src string, line int) *Func {
	f := &Func{Source: src, Line: line}
	p := parser{fn: f}
	for offset := 0; offset < len(src); {
		m := lex.FindStringSubmatchIndex(src[offset:])
		if len(m) == 0 {
			fail(f, offset+1, "TOKEN", "unexpected character")
		}
		if len(p.queue) >= 4096 {
			fail(f, offset+1, "LIMIT", "more than 4096 tokens in one function")
		}
		p.queue = append(p.queue, token{src[offset+m[2] : offset+m[3]], offset + m[2] + 1})
		offset += m[1]
	}
	p.queue = append(p.queue, token{"", len(src) + 1})
	f.Name = p.name()
	if _, ok := builtin[f.Name]; ok || keyword(f.Name) {
		fail(f, 1, "RESERVED", "reserved function name")
	}
	p.need("(")
	args := map[string]bool{}
	p.seq(")", func() {
		k := p.name()
		if args[k] || keyword(k) {
			p.err("PARAM", "reserved or repeated parameter "+k)
		}
		args[k] = true
		f.Params = append(f.Params, k)
	})
	p.need("=")
	f.Body = p.expr(1)
	if p.cur().text != "" {
		p.err("SYNTAX", "extra tokens after expression")
	}
	return f
}

// Only the loop body sees a new binder. Source and seed use the outer scope.
func validate(p *Program, f *Func, n *Node, scope map[string]int, depth int) {
	if depth >= 128 {
		fail(f, n.Col, "LIMIT", "expression tree too deep")
	}
	visit := func(k *Node) { validate(p, f, k, scope, depth+1) }
	if n.Op == "var" && scope[n.Name] == 0 {
		fail(f, n.Col, "NAME", "unbound variable "+n.Name)
	}
	if n.Op == "call" {
		count, found := builtin[n.Name]
		if !found {
			other := p.Funcs[n.Name]
			if other == nil {
				fail(f, n.Col, "CALL", "unknown function "+n.Name)
			}
			count = len(other.Params)
		}
		if len(n.Args) != count {
			fail(f, n.Col, "ARITY", fmt.Sprintf("%s expects %d arguments", n.Name, count))
		}
		if n.Name == "map" || n.Name == "filter" || n.Name == "fold" {
			visit(n.Args[0])
			names := []*Node{n.Args[1]}
			if n.Name == "fold" {
				visit(n.Args[2])
				names = append(names, n.Args[3])
				if names[0].Name == names[1].Name {
					fail(f, n.Col, "BIND", "fold requires distinct names")
				}
			}
			for _, b := range names {
				if b.Op != "var" {
					fail(f, b.Col, "BIND", "expected an identifier in binding position")
				}
				scope[b.Name]++
			}
			visit(n.Args[len(n.Args)-1])
			for _, b := range names {
				scope[b.Name]--
			}
			return
		}
	}
	for _, v := range n.Args {
		visit(v)
	}
}

func Compile(source string) (program *Program, problem *Error) {
	defer func() {
		if r := recover(); r != nil {
			e, ok := r.(syntaxError)
			if !ok {
				panic(r)
			}
			program = nil
			problem = e.err
		}
	}()
	if len(source) > MaxSource || !utf8.ValidString(source) {
		return nil, &Error{Code: "SOURCE", Message: "expected UTF-8, max 64 KiB"}
	}
	p := &Program{Funcs: map[string]*Func{}}
	var order []*Func
	for i, s := range strings.Split(source, "\n") {
		line := strings.TrimSpace(s)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		f := parseLine(line, i+1)
		if p.Funcs[f.Name] != nil {
			fail(f, 1, "DUP", "duplicate function")
		}
		if len(order) >= 256 {
			fail(f, 1, "LIMIT", "max 256 functions")
		}
		p.Funcs[f.Name] = f
		order = append(order, f)
	}
	if m := p.Funcs["main"]; m == nil || len(m.Params) != 1 {
		return nil, &Error{Code: "ENTRY", Message: "expected main with one parameter"}
	}
	for _, f := range order {
		scope := map[string]int{}
		for _, k := range f.Params {
			scope[k] = 1
		}
		validate(p, f, f.Body, scope, 0)
	}
	return p, nil
}
