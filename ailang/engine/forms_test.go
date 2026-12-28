package engine

import (
	"errors"
	"reflect"
	"testing"
)

func TestFormAndEffects(t *testing.T) {
	p, e := Compile(`main(d)=if(fits(d,{title:[1,2],v:"id",k:["a","b"]}),after(exec("save",[d.v]),merge(d,put({},"updated",true))),null)`)
	if e != nil {
		t.Fatal(e)
	}
	d := Object{"title": "😀", "v": int64(1), "k": "a"}
	if _, er := Run(p, d); er == nil || er.Code != "EFFECT" {
		t.Fatal(er)
	}
	calls := 0
	fx := func(op, name string, a []any) (any, error) {
		calls++
		if op != "exec" || name != "save" || a[0] != int64(1) {
			return nil, errors.New("bad effect")
		}
		return int64(1), nil
	}
	got, er := Execute(p, "main", d, fx)
	if er != nil || len(d) != 3 || !reflect.DeepEqual(got, Object{"title": "😀", "v": int64(1), "k": "a", "updated": true}) {
		t.Fatal(er, got)
	}
	for k, x := range (Object{"k": "c", "v": true, "title": "xxx", "extra": nil}) {
		old := d[k]
		d[k] = x
		if v, e := Execute(p, "main", d, fx); v != nil || e != nil {
			t.Fatal(k, v, e)
		}
		if old == nil {
			delete(d, k)
		} else {
			d[k] = old
		}
	}
	if calls != 1 {
		t.Fatalf("unexpected writes %d", calls)
	}
}
