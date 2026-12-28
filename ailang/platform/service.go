// Package platform hosts route tables written in AILang. Only the host loads
// trusted SQL and session secrets. Neither is passed to application code.
package platform

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"ailang/engine"
)

type DB interface {
	Query(string, []any) ([]any, error)
	Exec(string, []any) (int64, error)
	Script(string) error
}
type Object = engine.Object
type session struct {
	user    string
	expires int64
}
type route struct{ method, path, handler string }
type Service struct {
	mu                    sync.Mutex
	db                    DB
	program               *engine.Program
	ui                    Object
	routes                []route
	statements, passwords map[string]string
	sessions              map[string]session
}

func New(source, queries []byte, db DB, passwords map[string]string) (*Service, error) {
	p, e := engine.Compile(string(source))
	if e != nil {
		return nil, e
	}
	s := &Service{db: db, program: p, passwords: passwords, sessions: make(map[string]session)}
	if err := json.Unmarshal(queries, &s.statements); err != nil {
		return nil, err
	}
	v, e := engine.Run(p, nil)
	if e != nil {
		return nil, e
	}
	manifest, ok := v.(Object)
	if !ok {
		return nil, fmt.Errorf("expected application manifest")
	}
	s.ui, ok = manifest["ui"].(Object)
	if !ok {
		return nil, fmt.Errorf("expected UI definition")
	}
	rows, ok := manifest["routes"].([]any)
	if !ok {
		return nil, fmt.Errorf("expected route table")
	}
	seen := map[string]bool{}
	for _, row := range rows {
		r, ok := row.([]any)
		if !ok || len(r) != 3 {
			return nil, fmt.Errorf("bad route")
		}
		m, _ := r[0].(string)
		path, _ := r[1].(string)
		h, _ := r[2].(string)
		f := p.Funcs[h]
		if m == "" || !strings.HasPrefix(path, "/api/") || seen[m+" "+path] || (h != "@login" && h != "@logout" && (f == nil || len(f.Params) != 1)) {
			return nil, fmt.Errorf("invalid route %v", row)
		}
		seen[m+" "+path] = true
		s.routes = append(s.routes, route{m, path, h})
	}
	return s, nil
}

func (s *Service) match(method, path string) (string, int64) {
	for _, r := range s.routes {
		if r.method != method {
			continue
		}
		if prefix, ok := strings.CutSuffix(r.path, ":id"); ok {
			raw, ok := strings.CutPrefix(path, prefix)
			if !ok || raw == "" || raw[0] < '1' || raw[0] > '9' {
				continue
			}
			id, err := strconv.ParseUint(raw, 10, 53)
			if err == nil {
				return r.handler, int64(id)
			}
		} else if r.path == path {
			return r.handler, 0
		}
	}
	return "", 0
}
func issue(n int, msg string) (int, Object) { return n, Object{"error": msg} }
func invalid() (int, Object)                { return issue(400, "invalid") }
func denied() (int, Object)                 { return issue(401, "unauthorized") }
func internal(e error) (int, Object)        { log.Print(e); return issue(500, "internal") }
func (s *Service) login(b Object, now int64) (int, Object) {
	u, ok := b["user"].(string)
	pw, pok := b["password"].(string)
	if len(b) != 2 || !ok || !pok || strings.ContainsRune(u, 0) || strings.ContainsRune(pw, 0) {
		return invalid()
	}
	secret := s.passwords[u]
	if secret == "" || subtle.ConstantTimeCompare([]byte(secret), []byte(pw)) != 1 {
		return denied()
	}
	for token, state := range s.sessions {
		if state.expires <= now {
			delete(s.sessions, token)
		}
	}
	var buf [32]byte
	rand.Read(buf[:])
	token := hex.EncodeToString(buf[:])
	s.sessions[token] = session{u, now + 8*3600}
	return 200, Object{"token": token, "user": u}
}

// Normalize flat request records. Reject unsupported nested or fractional fields.
func body(raw []byte, trim bool) (Object, bool) {
	if !utf8.Valid(raw) || !paired(raw) {
		return nil, false
	}
	var b Object
	if json.Unmarshal(raw, &b) != nil || b == nil {
		return nil, false
	}
	for k, v := range b {
		switch x := v.(type) {
		case string:
			if trim {
				b[k] = strings.TrimSpace(x)
			}
		case float64:
			if math.Trunc(x) != x || math.Abs(x) > 9007199254740991 {
				return nil, false
			}
			b[k] = int64(x)
		case nil, bool:
		default:
			return nil, false
		}
	}
	return b, true
}
func (s *Service) Handle(method, path, auth string, raw []byte) (int, Object) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().Unix()
	if len(raw) > 16384 {
		return issue(413, "too_large")
	}
	if method == "GET" && len(raw) > 0 {
		return invalid()
	}
	handler, id := s.match(method, path)
	if handler == "@login" {
		b, ok := body(raw, false)
		if !ok {
			return invalid()
		}
		return s.login(b, now)
	}
	token, ok := strings.CutPrefix(auth, "Bearer ")
	state := s.sessions[token]
	if !ok || state.expires <= now {
		return denied()
	}
	if handler == "" {
		return issue(404, "not_found")
	}
	write := method != "GET"
	var b Object
	if write {
		b, ok = body(raw, true)
		if !ok {
			return invalid()
		}
		if handler == "@logout" {
			if len(b) > 0 {
				return invalid()
			}
			delete(s.sessions, token)
			return 200, Object{"ok": true}
		}
		if err := s.db.Script("BEGIN IMMEDIATE"); err != nil {
			return internal(err)
		}
	}
	txn := write || id != 0
	if !write && txn {
		if err := s.db.Script("BEGIN"); err != nil {
			return internal(err)
		}
	}
	committed := false
	if txn {
		defer func() {
			if !committed {
				s.db.Script("ROLLBACK")
			}
		}()
	}
	effect := func(op, name string, args []any) (any, error) {
		sql, ok := s.statements[name]
		if !ok {
			return nil, fmt.Errorf("unknown query %q", name)
		}
		selectStmt := strings.HasPrefix(strings.ToUpper(strings.TrimSpace(sql)), "SELECT ")
		if op == "query" && selectStmt {
			return s.db.Query(sql, args)
		}
		if op == "exec" && write && !selectStmt {
			return s.db.Exec(sql, args)
		}
		return nil, fmt.Errorf("disallowed %s %s", op, name)
	}
	d := Object{"body": b, "now": now, "user": state.user, "id": id, "ui": s.ui}
	v, e := engine.Execute(s.program, handler, d, effect)
	if e != nil {
		return internal(e)
	}
	pair, ok := v.([]any)
	if !ok || len(pair) != 2 {
		return internal(fmt.Errorf("expected [status,body]"))
	}
	n, _ := pair[0].(int64)
	out, ok := pair[1].(Object)
	if !ok || n < 200 || n > 599 {
		return internal(fmt.Errorf("bad response"))
	}
	if txn && n < 300 {
		if err := s.db.Script("COMMIT"); err != nil {
			return internal(err)
		}
		committed = true
	}
	return int(n), out
}

// encoding/json substitutes U+FFFD for unpaired surrogate escapes. Reject those
// inputs before persisting text, like the Python and TypeScript adapters.
func paired(raw []byte) bool {
	for i := 0; i < len(raw); i++ {
		if raw[i] != '\\' {
			continue
		}
		i++
		if i >= len(raw) || raw[i] != 'u' {
			continue
		}
		if i+5 > len(raw) {
			return false
		}
		r, err := strconv.ParseUint(string(raw[i+1:i+5]), 16, 16)
		if err != nil || r >= 0xdc00 && r <= 0xdfff {
			return false
		}
		i += 4
		if r < 0xd800 || r > 0xdbff {
			continue
		}
		if i+7 > len(raw) || raw[i+1] != '\\' || raw[i+2] != 'u' {
			return false
		}
		low, err := strconv.ParseUint(string(raw[i+3:i+7]), 16, 16)
		if err != nil || low < 0xdc00 || low > 0xdfff {
			return false
		}
		i += 6
	}
	return true
}
