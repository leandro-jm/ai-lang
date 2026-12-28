package engine

import (
	"reflect"
	"strings"
	"testing"
)

func vmNode(op, name string, args ...*Node) *Node {
	return &Node{Op: op, Name: name, Args: args, Col: 7}
}
func vmLit(v any) *Node                    { return &Node{Op: "lit", Value: v} }
func vmInt(v int64) *Node                  { return vmLit(v) }
func vmVar(s string) *Node                 { return vmNode("var", s) }
func vmOp(s string, args ...*Node) *Node   { return vmNode(s, "", args...) }
func vmCall(s string, args ...*Node) *Node { return vmNode("call", s, args...) }
func vmMain(body *Node) *Program {
	return &Program{Funcs: map[string]*Func{"main": {Name: "main", Params: []string{"d"}, Body: body, Line: 3}}}
}

func TestVMExpressions(t *testing.T) {
	x, y := vmVar("x"), vmVar("y")
	zeros := vmOp("/", vmInt(1), vmInt(0))
	seq := vmCall("range", vmInt(4))
	const sample = "aéï💡"
	tests := []struct {
		body *Node
		want any
	}{
		{vmOp("/", vmInt(-5), vmInt(2)), int64(-2)},
		{vmOp("%", vmInt(-5), vmInt(2)), int64(-1)},
		{vmOp("neg", vmInt(5)), int64(-5)},
		{vmCall("min", vmInt(9), vmInt(10)), int64(9)},
		{vmCall("max", vmInt(9), vmInt(-4)), int64(9)},
		{vmCall("if", vmLit(false), zeros, vmInt(3)), int64(3)},
		{vmOp("||", vmLit(true), zeros), true},
		{vmOp("&&", vmLit(false), zeros), false},
		{vmOp("==", vmInt(0), vmLit(false)), false},
		{vmOp("==", vmLit(nil), vmLit(nil)), true},
		{vmOp("!=", vmLit("1"), vmInt(1)), true},
		{vmOp(">", vmLit("á"), vmLit("a")), true},
		{vmCall("upper", vmLit(sample)), "AÉÏ💡"},
		{vmCall("lower", vmLit("AÉÏ💡")), sample},
		{vmCall("len", vmLit(sample)), int64(4)},
		{vmOp("index", vmLit(sample), vmInt(3)), "💡"},
		{vmOp("index", seq, vmInt(3)), int64(3)},
		{vmCall("has", seq, vmInt(1)), true},
		{vmCall("join", vmCall("map", seq, x, vmCall("str", x)), vmLit("/")), "0/1/2/3"},
		{vmCall("sum", vmCall("filter", seq, x, vmOp(">", x, vmInt(1)))), int64(5)},
		{vmCall("fold", seq, y, vmLit(""), x, vmOp("+", y, vmCall("str", x))), "0123"},
		{vmCall("map", vmCall("range", vmInt(0)), y, y), []any{}},
		{vmCall("map", seq, x, vmOp("+", x, vmCall("sum", vmCall("map", seq, x, x)))), []any{int64(6), int64(7), int64(8), int64(9)}},
	}
	for i, tc := range tests {
		got, err := Run(vmMain(tc.body), nil)
		if err != nil || !reflect.DeepEqual(got, tc.want) {
			t.Errorf("case %d: %v, %v; expected %v", i, got, err, tc.want)
		}
	}
}

func TestVMRecordAndRecursion(t *testing.T) {
	n, d := vmVar("n"), vmVar("d")
	fac := vmCall("if", vmOp("<=", n, vmInt(1)), vmInt(1), vmOp("*", n, vmCall("fac", vmOp("-", n, vmInt(1)))))
	rec := vmOp("record", vmCall("fac", vmNode("field", "n", d)), vmOp("index", d, vmLit("tag")), vmCall("len", d))
	rec.Keys = []string{"value", "label", "size"}
	p := vmMain(rec)
	p.Funcs["fac"] = &Func{Name: "fac", Params: []string{"n"}, Body: fac, Line: 1}
	sample := map[string]any{"n": int64(5), "tag": "fatorial"}
	got, e := Run(p, sample)
	want := map[string]any{"value": int64(120), "label": "fatorial", "size": int64(2)}
	if e != nil || !reflect.DeepEqual(got, want) || sample["n"] != int64(5) {
		t.Fatal(got, e)
	}
}

func TestVMGuards(t *testing.T) {
	d, x := vmVar("d"), vmVar("x")
	tests := []struct {
		body  *Node
		input any
		code  string
	}{
		{vmCall("if", vmInt(1), vmLit("wrong"), vmInt(1)), nil, "TYPE"},
		{vmCall("filter", vmOp("array", vmInt(3)), x, x), nil, "TYPE"},
		{vmOp("index", vmOp("array"), vmInt(1)), nil, "INDEX"},
		{vmNode("field", "bad", d), map[string]any{}, "FIELD"},
		{vmOp("==", vmOp("array"), vmOp("array")), nil, "TYPE"},
		{vmOp("+", vmInt(vmSafe), vmInt(1)), nil, "RANGE"},
		{vmOp("*", vmInt(vmSafe), vmInt(-vmSafe)), nil, "RANGE"},
		{vmOp("%", vmInt(1), vmInt(0)), nil, "ZERO"},
		{vmCall("range", vmInt(-1)), nil, "RANGE"},
		{vmCall("range", vmInt(vmItems+1)), nil, "LIMIT"},
		{vmCall("main", d), nil, "LIMIT"},
		{vmCall("map", vmCall("range", vmInt(100)), x, vmCall("range", vmInt(50000))), nil, "LIMIT"},
		{vmCall("join", vmOp("array", d, d), vmLit("")), strings.Repeat("a", vmString), "LIMIT"},
		{vmOp("array", d, d, d, d), strings.Repeat("a", vmString), "LIMIT"},
		{vmCall("fold", vmCall("range", vmInt(45)), vmVar("a"), vmInt(1), x, vmOp("array", vmVar("a"), vmVar("a"))), nil, "LIMIT"},
		{vmCall("fold", vmCall("range", vmInt(85)), vmVar("a"), vmInt(1), x, vmOp("array", vmVar("a"))), nil, "LIMIT"},
		{d, int64(vmSafe + 1), "RANGE"},
		{d, 1.5, "TYPE"},
	}
	for i, tc := range tests {
		got, e := Run(vmMain(tc.body), tc.input)
		if got != nil || e == nil || e.Code != tc.code {
			t.Errorf("error %d: %v, wanted %s", i, e, tc.code)
		}
	}
	_, e := Run(vmMain(vmOp("/", vmInt(9), vmInt(0))), nil)
	if e == nil || e.Func != "main" || e.Line != 3 || e.Col != 7 {
		t.Fatal(e)
	}
}
