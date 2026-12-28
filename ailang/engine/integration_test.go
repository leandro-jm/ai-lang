package engine

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestCompileAndRun(t *testing.T) {
	for _, r := range []struct {
		src string
		out string
	}{
		{"main(d)=fold(range(5),acc,0,x,acc+x)", "10"},
		{"main(d)=map([1,2],x,filter([3,4],y,x+y==5))", "[[4],[3]]"},
		{"main(d)=fold([1,2,3],a,{n:0},x,{n:a.n+x})", "{\"n\":6}"},
		{"main(d)=later(5)\nlater(x)=if(x<=1,1,x*later(x-1))", "120"},
		{"main(d)=if(true||1/0==0,d,0)", "null"},
		{"main(d)=[-9/2,-9%2,1+2*3,(1+2)*3,1<=2&&3!=4]", "[-4,-1,7,9,true]"},
		{"main(d)=join(map(range(3),x,str(x)),\". \")", "\"0. 1. 2\""},
		{"main(d)=[\"aé😀\"[2],{s:\"one\"}[\"s\"]]", "[\"😀\",\"one\"]"},
	} {
		p, e := Compile(r.src)
		if e != nil {
			t.Fatal(e)
		}
		v, err := Run(p, nil)
		got, _ := json.Marshal(v)
		if err != nil || string(got) != r.out {
			t.Errorf("%s=%s err %v", r.src, got, err)
		}
	}
}

func TestInvalidSource(t *testing.T) {
	for s, want := range map[string]string{
		"": "ENTRY", "main()=1": "ENTRY", "main(d)=xx": "NAME", "main(d)=n(d)": "CALL",
		"main(d)=len()": "ARITY", "main(d)=sum(1,2)": "ARITY", "main(d)=1\nmain(d)=2": "DUP",
		"main(d)={x:1,x:2}": "DUP", "main(d)=filter([],1,true)": "BIND",
		"main(d)=fold([],x,0,x,x)": "BIND", "main(d)=[map([],x,x),x]": "NAME",
		"main(d)=fold([],a,a,x,x)": "NAME", "main(d)=9007199254740992": "RANGE",
		"main(d)=" + strings.Repeat("(", 129) + "0" + strings.Repeat(")", 129): "LIMIT",
		"main(d)=1; x()": "TOKEN", "main(d)=if(true,": "SYNTAX",
	} {
		p, e := Compile(s)
		if p != nil || e == nil || e.Code != want {
			t.Errorf("expected %s for %s, got %v", want, s, e)
		}
	}
}

func TestEditContract(t *testing.T) {
	read := func(path string) []byte {
		b, e := os.ReadFile("../examples/triage/" + path)
		if e != nil {
			t.Fatal(e)
		}
		return b
	}
	tests, _ := Decode(read("checks.json"))
	data, _ := Decode(read("input.json"))
	s := string(read("queue.ail"))
	req := Object{"op": "edit", "source": s, "input": data, "tests": tests, "patch": strings.TrimSpace(string(read("valid.patch")))}
	good := Handle(req)
	if good["ok"] != true || good["passed"] != 6 || !strings.Contains(good["source"].(string), ">=30") {
		t.Fatal(good)
	}
	for _, bad := range []string{"urgent(x)=false", "urgent(x)=x.minutes>=30", "urgent(y)=y.critical", "urgent(x)=true\nmain(d)=[]"} {
		req["patch"] = bad
		if ans := Handle(req); ans["ok"] != false || ans["source"] != nil {
			t.Fatal(ans)
		}
	}
	f := Handle(Object{"op": "focus", "source": s, "target": "urgent"})
	if f["context"] != "urgent(x)=x.critical||x.minutes>=60" {
		t.Fatal(f)
	}
	delete(req, "tests")
	if Handle(req)["ok"] != false {
		t.Fatal("edit without tests")
	}
	if _, err := Decode([]byte("1.5")); err == nil {
		t.Fatal("float")
	}
	if _, err := Decode([]byte("{}[]")); err == nil {
		t.Fatal("trailing")
	}
}
func FuzzParser(f *testing.F) {
	for _, s := range []string{"main(d)=map([1,2],x,x)", "main(x)=if(true,null,x)", "main(d)=\"a\"", "main(d)=1/0", "main(d)=fold([],x,0,y,x)", "main(d)=!![]"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		if len(s) > 2048 {
			return
		}
		Compile(s)
	})
}
