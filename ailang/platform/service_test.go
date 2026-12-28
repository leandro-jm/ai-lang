package platform

import (
	"ailang/engine"
	"os"
	"reflect"
	"testing"
)

func TestManifest(t *testing.T) {
	load := func(name string) []byte {
		b, e := os.ReadFile(name)
		if e != nil {
			t.Fatal(e)
		}
		return b
	}
	s, e := New(load("../oncall.ail"), load("../../db/queries.json"), nil, nil)
	if e != nil {
		t.Fatal(e)
	}
	expected, _ := engine.Decode(load("../../web/config.json"))
	if !reflect.DeepEqual(s.ui, expected) || len(s.routes) != 8 {
		t.Fatal("API manifest mismatch")
	}
	for seconds, want := range map[int64]bool{3599: false, 3600: true, 3601: true} {
		got, er := engine.Execute(s.program, "queue", Object{"now": seconds, "ui": s.ui}, func(op, name string, a []any) (any, error) {
			return []any{Object{"created_at": int64(0), "priority": "normal", "status": "open"}}, nil
		})
		if er != nil || got.([]any)[1].(Object)["items"].([]any)[0].(Object)["urgent"] != want {
			t.Fatal(seconds, got, er)
		}
	}
}
func TestPaired(t *testing.T) {
	for s, ok := range map[string]bool{`\ud800`: false, `\udc02`: false, `\ud800\udfff`: true, `\\ud800`: true, `\ud800\ud800`: false, `\u00f8`: true} {
		if paired([]byte(s)) != ok {
			t.Fatal(s)
		}
	}
}
