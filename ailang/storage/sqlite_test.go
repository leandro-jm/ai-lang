package storage

import (
	"errors"
	"math"
	"path/filepath"
	"reflect"
	"testing"
)

func openTestDB(t *testing.T, path string) *DB {
	t.Helper()
	db, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	})
	return db
}

func TestBindAndRead(t *testing.T) {
	db := openTestDB(t, ":memory:")
	// SQLite text is length-delimited, including embedded zero bytes.
	text := "OnCall 🛠️ '); DROP TABLE tickets; --\x00end"
	rows, err := db.Query(`SELECT ? AS title, ? AS n, ? AS extra
		UNION ALL SELECT ?, ?, ?`, []any{text, int64(math.MaxInt64), nil, "", int64(math.MinInt64), "café"})
	if err != nil {
		t.Fatal(err)
	}
	want := []any{
		map[string]any{"title": text, "n": int64(math.MaxInt64), "extra": nil},
		map[string]any{"title": "", "n": int64(math.MinInt64), "extra": "café"},
	}
	if !reflect.DeepEqual(rows, want) {
		t.Fatalf("got %#v, want %#v", rows, want)
	}
	rows, err = db.Query("SELECT 1 WHERE 0", nil)
	if err != nil || rows == nil || len(rows) != 0 {
		t.Fatalf("expected empty slice, got %#v, %v", rows, err)
	}
}

func TestTriggerRollbackAndReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "oncall.db")
	db := openTestDB(t, path)
	err := db.Script(`
		PRAGMA journal_mode=WAL;
		CREATE TABLE ticket(id INTEGER PRIMARY KEY, title TEXT UNIQUE);
		CREATE TABLE event(id INTEGER PRIMARY KEY, ticket INTEGER);
		CREATE TRIGGER log AFTER INSERT ON ticket BEGIN
			INSERT INTO event VALUES (100 + NEW.id, NEW.id);
		END;
	`)
	if err != nil {
		t.Fatal(err)
	}
	const insert = "INSERT INTO ticket(title) VALUES (?)"
	id, err := db.Exec(insert, []any{"Porta"})
	if err != nil || id != 1 {
		t.Fatalf("expected ticket ID 1, got %d, %v", id, err)
	}
	if _, err := db.Exec("BEGIN IMMEDIATE", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(insert, []any{"Janela"}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(insert, []any{"Porta"}); err == nil {
		t.Fatal("duplicate title accepted")
	}
	if _, err := db.Exec("ROLLBACK", nil); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db = openTestDB(t, path)
	rows, err := db.Query("SELECT event.id, ticket.title FROM event JOIN ticket ON ticket.id=event.ticket", nil)
	want := []any{map[string]any{"id": int64(101), "title": "Porta"}}
	if err != nil || !reflect.DeepEqual(rows, want) {
		t.Fatalf("expected only committed event, got %#v, %v", rows, err)
	}
}

func TestInvalidStatementsAndClose(t *testing.T) {
	db := openTestDB(t, ":memory:")
	for _, test := range []struct {
		sql  string
		args []any
	}{
		{"", nil}, {"SELECT ?", nil}, {"SELECT 1", []any{nil}},
		{"SELECT ?", []any{true}}, {"SELECT 1; SELECT 2", nil},
		{"SELECT 1\x00", nil}, {"SELECT no_such_column", nil},
		{"SELECT 0.5", nil}, {"SELECT x'20'", nil},
	} {
		if _, err := db.Query(test.sql, test.args); err == nil {
			t.Errorf("expected error for %q with %v", test.sql, test.args)
		}
	}
	if err := db.Script("INVALID SQL"); err == nil {
		t.Error("invalid script accepted")
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("BEGIN", nil); !errors.Is(err, errClosed) {
		t.Errorf("exec after close: %v", err)
	}
	if err := db.Script("BEGIN"); !errors.Is(err, errClosed) {
		t.Errorf("script after close: %v", err)
	}
	if _, err := Open(t.TempDir()); err == nil {
		t.Fatal("expected an error opening a directory")
	}
}
