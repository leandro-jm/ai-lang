// Package storage binds AILang integers, text and nulls to system SQLite.
package storage

/*
#cgo linux LDFLAGS: -l:libsqlite3.so.0
#cgo darwin LDFLAGS: -lsqlite3
#include <stdlib.h>

// Public SQLite ABI subset for machines with only the runtime installed.
typedef struct sqlite3 sqlite3;
typedef struct sqlite3_stmt sqlite3_stmt;
enum { SQLITE_OK = 0, SQLITE_ROW = 100, SQLITE_DONE = 101 };
enum { SQLITE_INTEGER = 1, SQLITE_TEXT = 3, SQLITE_NULL = 5 };
int sqlite3_open(const char *, sqlite3 **);
int sqlite3_close(sqlite3 *);
int sqlite3_busy_timeout(sqlite3 *, int);
const char *sqlite3_errmsg(sqlite3 *);
int sqlite3_exec(sqlite3 *, const char *, int (*)(void *, int, char **, char **), void *, char **);
int sqlite3_prepare_v2(sqlite3 *, const char *, int, sqlite3_stmt **, const char **);
int sqlite3_finalize(sqlite3_stmt *);
int sqlite3_step(sqlite3_stmt *);
int sqlite3_bind_parameter_count(sqlite3_stmt *);
int sqlite3_bind_int64(sqlite3_stmt *, int, long long);
int sqlite3_bind_null(sqlite3_stmt *, int);
int sqlite3_bind_text(sqlite3_stmt *, int, const char *, int, void (*)(void *));
int sqlite3_changes(sqlite3 *);
long long sqlite3_last_insert_rowid(sqlite3 *);
int sqlite3_column_count(sqlite3_stmt *);
const char *sqlite3_column_name(sqlite3_stmt *, int);
int sqlite3_column_type(sqlite3_stmt *, int);
long long sqlite3_column_int64(sqlite3_stmt *, int);
const unsigned char *sqlite3_column_text(sqlite3_stmt *, int);
int sqlite3_column_bytes(sqlite3_stmt *, int);

// SQLITE_TRANSIENT makes SQLite copy the bytes before returning to Go.
static int bind_text(sqlite3_stmt *stmt, int i, _GoString_ value) {
    int n = (int)_GoStringLen(value);
    return sqlite3_bind_text(stmt, i, n ? _GoStringPtr(value) : "", n, (void (*)(void *))-1);
}
*/
import "C"

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"unsafe"
)

// DB owns one connection. The caller serializes access, including transactions.
type DB struct {
	conn *C.sqlite3
}

var errClosed = errors.New("sqlite: closed connection")

func (db *DB) failure() error {
	return fmt.Errorf("sqlite: %s", C.GoString(C.sqlite3_errmsg(db.conn)))
}

// Open opens or creates a database and waits up to five seconds for locks.
func Open(path string) (*DB, error) {
	if strings.IndexByte(path, 0) >= 0 {
		return nil, errors.New("sqlite: NUL in path")
	}
	name := C.CString(path)
	defer C.free(unsafe.Pointer(name))
	db := new(DB)
	if C.sqlite3_open(name, &db.conn) != C.SQLITE_OK || C.sqlite3_busy_timeout(db.conn, 5000) != C.SQLITE_OK {
		err := db.failure()
		db.Close()
		return nil, err
	}
	return db, nil
}

// Close releases the connection. Repeated calls are harmless.
func (db *DB) Close() error {
	if db.conn != nil {
		if C.sqlite3_close(db.conn) != C.SQLITE_OK {
			return db.failure()
		}
		db.conn = nil
	}
	return nil
}

// Script runs trusted SQL, including multiple statements and triggers.
func (db *DB) Script(sql string) error {
	if db.conn == nil {
		return errClosed
	}
	if strings.IndexByte(sql, 0) >= 0 {
		return errors.New("sqlite: NUL in script")
	}
	src := C.CString(sql)
	defer C.free(unsafe.Pointer(src))
	if C.sqlite3_exec(db.conn, src, nil, nil, nil) != C.SQLITE_OK {
		return db.failure()
	}
	return nil
}

func (db *DB) prepare(sql string, args []any) (*C.sqlite3_stmt, error) {
	if db.conn == nil {
		return nil, errClosed
	}
	if strings.IndexByte(sql, 0) >= 0 {
		return nil, errors.New("sqlite: NUL in statement")
	}
	src := C.CString(sql)
	defer C.free(unsafe.Pointer(src))
	var stmt *C.sqlite3_stmt
	var tail *C.char
	if C.sqlite3_prepare_v2(db.conn, src, -1, &stmt, &tail) != C.SQLITE_OK {
		return nil, db.failure()
	}
	if stmt == nil || strings.TrimSpace(C.GoString(tail)) != "" {
		C.sqlite3_finalize(stmt)
		return nil, errors.New("sqlite: expected one statement")
	}
	if err := db.bind(stmt, args); err != nil {
		C.sqlite3_finalize(stmt)
		return nil, err
	}
	return stmt, nil
}

func (db *DB) bind(stmt *C.sqlite3_stmt, args []any) error {
	if n := int(C.sqlite3_bind_parameter_count(stmt)); n != len(args) {
		return fmt.Errorf("sqlite: expected %d arguments, got %d", n, len(args))
	}
	for i, arg := range args {
		pos := C.int(i + 1)
		var rc C.int
		switch value := arg.(type) {
		case int64:
			rc = C.sqlite3_bind_int64(stmt, pos, C.longlong(value))
		case string:
			if len(value) > math.MaxInt32 {
				return errors.New("sqlite: text too long")
			}
			rc = C.bind_text(stmt, pos, value)
		case nil:
			rc = C.sqlite3_bind_null(stmt, pos)
		default:
			return fmt.Errorf("sqlite: unsupported argument %d of type %T", pos, arg)
		}
		if rc != C.SQLITE_OK {
			return db.failure()
		}
	}
	return nil
}

// Exec runs a single statement. UPDATE returns affected rows. INSERT returns the id.
func (db *DB) Exec(sql string, args []any) (int64, error) {
	stmt, err := db.prepare(sql, args)
	if err != nil {
		return 0, err
	}
	defer C.sqlite3_finalize(stmt)
	for {
		switch C.sqlite3_step(stmt) {
		case C.SQLITE_ROW:
			continue
		case C.SQLITE_DONE:
			if strings.HasPrefix(strings.ToUpper(strings.TrimSpace(sql)), "UPDATE ") {
				return int64(C.sqlite3_changes(db.conn)), nil
			}
			return int64(C.sqlite3_last_insert_rowid(db.conn)), nil
		default:
			return 0, db.failure()
		}
	}
}

// Query materializes rows as maps and returns an empty slice when there are none.
func (db *DB) Query(sql string, args []any) ([]any, error) {
	stmt, err := db.prepare(sql, args)
	if err != nil {
		return nil, err
	}
	defer C.sqlite3_finalize(stmt)
	rows := []any{}
	var names []string
	for {
		switch C.sqlite3_step(stmt) {
		case C.SQLITE_DONE:
			return rows, nil
		case C.SQLITE_ROW:
		default:
			return nil, db.failure()
		}
		if names == nil {
			names = make([]string, int(C.sqlite3_column_count(stmt)))
			for i := range names {
				names[i] = C.GoString(C.sqlite3_column_name(stmt, C.int(i)))
			}
		}
		row := make(map[string]any, len(names))
		for i, name := range names {
			col := C.int(i)
			switch C.sqlite3_column_type(stmt, col) {
			case C.SQLITE_INTEGER:
				row[name] = int64(C.sqlite3_column_int64(stmt, col))
			case C.SQLITE_TEXT:
				p := C.sqlite3_column_text(stmt, col)
				if p == nil {
					return nil, db.failure()
				}
				row[name] = C.GoStringN((*C.char)(unsafe.Pointer(p)), C.sqlite3_column_bytes(stmt, col))
			case C.SQLITE_NULL:
				row[name] = nil
			default:
				return nil, fmt.Errorf("sqlite: unsupported data type for column %q", name)
			}
		}
		rows = append(rows, row)
	}
}
