package engine

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"reflect"
	"sort"
	"strings"
	"unicode/utf8"
)

type Object = map[string]any

const MaxRequest = 4 << 20

func normalize(v any, depth int) (any, error) {
	if depth > 72 {
		return nil, fmt.Errorf("JSON too deep")
	}
	switch t := v.(type) {
	case json.Number:
		i, e := t.Int64()
		if e != nil || i < -vmSafe || i > vmSafe {
			return nil, fmt.Errorf("expected safe integer")
		}
		return i, nil
	case []any:
		for i, x := range t {
			y, e := normalize(x, depth+1)
			if e != nil {
				return nil, e
			}
			t[i] = y
		}
	case Object:
		for k, x := range t {
			y, e := normalize(x, depth+1)
			if e != nil {
				return nil, e
			}
			t[k] = y
		}
	}
	return v, nil
}
func Decode(raw []byte) (any, error) {
	if len(raw) > MaxRequest || !utf8.Valid(raw) {
		return nil, fmt.Errorf("expected at most 4 MiB UTF-8 JSON")
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var v any
	if e := dec.Decode(&v); e != nil {
		return nil, e
	}
	if dec.Decode(new(any)) != io.EOF {
		return nil, fmt.Errorf("unexpected data after JSON")
	}
	return normalize(v, 0)
}
func problem(code, msg string) Object { return failure(&Error{Code: code, Message: msg}) }
func failure(e *Error) Object         { return Object{"ok": false, "error": e} }
func Response(o Object) []byte {
	b, e := json.Marshal(o)
	if e != nil {
		return []byte("{\"ok\":false,\"error\":{\"code\":\"JSON\"}}")
	}
	return b
}
func Request(data []byte) []byte {
	obj, e := Decode(data)
	if e != nil {
		return Response(problem("JSON", e.Error()))
	}
	req, ok := obj.(Object)
	if !ok {
		return Response(problem("REQUEST", "expected object"))
	}
	return Response(Handle(req))
}
func signature(f *Func) string { return f.Name + "(" + strings.Join(f.Params, ",") + ")" }
func focus(p *Program, target string) Object {
	f := p.Funcs[target]
	if f == nil {
		return problem("TARGET", "unknown target")
	}
	related := map[string]bool{}
	for _, fn := range p.Funcs {
		var walk func(*Node)
		walk = func(n *Node) {
			if n.Op == "call" && p.Funcs[n.Name] != nil {
				if fn == f {
					related[n.Name] = true
				}
				if n.Name == target {
					related[fn.Name] = true
				}
			}
			for _, k := range n.Args {
				walk(k)
			}
		}
		walk(fn.Body)
	}
	delete(related, target)
	neighbors := []string{}
	for name := range related {
		neighbors = append(neighbors, signature(p.Funcs[name]))
	}
	sort.Strings(neighbors)
	return Object{"ok": true, "context": f.Source, "neighbors": neighbors}
}
func Handle(req Object) Object {
	src, _ := req["source"].(string)
	op, _ := req["op"].(string)
	p, err := Compile(src)
	if err != nil {
		return failure(err)
	}
	switch op {
	case "run":
		v, e := Run(p, req["input"])
		if e != nil {
			return failure(e)
		}
		return Object{"ok": true, "result": v}
	case "focus":
		name, _ := req["target"].(string)
		return focus(p, name)
	case "check", "edit":
	default:
		return problem("OP", "use run, check, focus or edit")
	}
	if op == "edit" {
		patch, _ := req["patch"].(string)
		if strings.ContainsAny(patch, "\r\n") || len(patch) > MaxSource {
			return problem("PATCH", "one function only")
		}
		name, _, _ := strings.Cut(patch, "(")
		f := p.Funcs[strings.TrimSpace(name)]
		if f == nil {
			return problem("PATCH", "unknown function")
		}
		lines := strings.Split(src, "\n")
		lines[f.Line-1] = strings.TrimSpace(patch)
		src = strings.Join(lines, "\n")
		p, err = Compile(src)
		if err != nil {
			return failure(err)
		}
		if fn := p.Funcs[f.Name]; fn == nil || !reflect.DeepEqual(f.Params, fn.Params) {
			return problem("PATCH", "function signature must remain unchanged")
		}
	}
	tests, ok := req["tests"].([]any)
	if _, supplied := req["tests"]; supplied && !ok {
		return problem("TESTS", "expected array")
	}
	if len(tests) > 128 || op == "edit" && len(tests) == 0 {
		return problem("TESTS", "edits require 1..128 external checks")
	}
	for i, example := range tests {
		t, ok := example.(Object)
		input, hasIn := t["input"]
		want, hasOut := t["expected"]
		if !ok || !hasIn || !hasOut {
			return problem("TESTS", "each test requires input and expected")
		}
		v, e := Run(p, input)
		if e != nil || !reflect.DeepEqual(want, v) {
			answer := problem("CHECK", fmt.Sprintf("test %d failed", i+1))
			answer["test"] = i + 1
			if e != nil {
				answer["cause"] = e
			}
			return answer
		}
	}
	answer := Object{"ok": true, "passed": len(tests), "functions": len(p.Funcs)}
	if op == "edit" {
		answer["source"] = src
		if input, yes := req["input"]; yes {
			v, e := Run(p, input)
			if e != nil {
				return failure(e)
			}
			answer["result"] = v
		}
	}
	return answer
}
