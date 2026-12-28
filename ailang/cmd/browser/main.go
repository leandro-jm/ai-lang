//go:build js && wasm

// Command browser runs the same service as the HTTP server inside a demo tab.
package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"syscall/js"

	"ailang/platform"
)

type database struct {
	conn  js.Value
	dirty bool
}

// sql.js throws on SQLite errors. Turn those into ordinary errors so the
// service can roll back a failed transaction and keep serving requests.
func (db *database) call(method string, args ...any) (value js.Value, err error) {
	defer func() {
		if problem := recover(); problem != nil {
			err = fmt.Errorf("sql.js: %v", problem)
		}
	}()
	return db.conn.Call(method, args...), nil
}

func (db *database) Script(sql string) error {
	_, err := db.call("run", sql)
	return err
}

func (db *database) Exec(sql string, args []any) (int64, error) {
	if _, err := db.call("run", sql, args); err != nil {
		return 0, err
	}
	db.dirty = true
	if strings.HasPrefix(strings.ToUpper(strings.TrimSpace(sql)), "UPDATE ") {
		changes, err := db.call("getRowsModified")
		if err != nil {
			return 0, err
		}
		return int64(changes.Int()), nil
	}
	result, err := db.call("exec", "SELECT last_insert_rowid()")
	if err != nil {
		return 0, err
	}
	return int64(result.Index(0).Get("values").Index(0).Index(0).Float()), nil
}

func (db *database) Query(sql string, args []any) ([]any, error) {
	result, err := db.call("exec", sql, args)
	if err != nil {
		return nil, err
	}
	if result.Length() == 0 {
		return []any{}, nil
	}
	set := result.Index(0)
	columns, values := set.Get("columns"), set.Get("values")
	keys := make([]string, columns.Length())
	for i := range keys {
		keys[i] = columns.Index(i).String()
	}
	rows := make([]any, values.Length())
	for i := range rows {
		cells := values.Index(i)
		row := make(map[string]any, len(keys))
		for j, key := range keys {
			cell := cells.Index(j)
			switch cell.Type() {
			case js.TypeString:
				row[key] = cell.String()
			case js.TypeNumber:
				if !js.Global().Get("Number").Call("isSafeInteger", cell).Bool() {
					return nil, fmt.Errorf("expected safe integer in %s", key)
				}
				row[key] = int64(cell.Float())
			case js.TypeNull:
				row[key] = nil
			default:
				return nil, fmt.Errorf("unsupported SQLite value in %s", key)
			}
		}
		rows[i] = row
	}
	return rows, nil
}

func start(_ js.Value, args []js.Value) any {
	db := &database{conn: args[0]}
	if err := db.Script(args[1].String()); err != nil {
		return err.Error()
	}
	source, queries := []byte(args[2].String()), []byte(args[3].String())
	service, err := platform.New(source, queries, db, map[string]string{
		"admin": "oncall-admin", "viewer": "oncall-viewer",
	})
	if err != nil {
		return err.Error()
	}
	return js.FuncOf(func(_ js.Value, req []js.Value) any {
		raw := make([]byte, req[3].Length())
		js.CopyBytesToGo(raw, req[3])
		db.dirty = false
		status, payload := service.Handle(req[0].String(), req[1].String(), req[2].String(), raw)
		body, err := json.Marshal(payload)
		if err != nil {
			return []any{500, `{"error":"internal"}`}
		}
		return []any{status, string(body), db.dirty && status < 300}
	})
}

func main() {
	js.Global().Set("startOnCall", js.FuncOf(start))
	select {}
}
