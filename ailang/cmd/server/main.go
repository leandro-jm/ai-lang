package main

import (
	"ailang/platform"
	"ailang/storage"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"time"
)

func env(k, fallback string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return fallback
}
func load(file string) []byte {
	b, e := os.ReadFile(file)
	if e != nil {
		log.Fatal(e)
	}
	return b
}
func main() {
	db, e := storage.Open(env("DB_PATH", "oncall.db"))
	if e != nil {
		log.Fatal(e)
	}
	defer db.Close()
	if e = db.Script(string(load("db/schema.sql"))); e != nil {
		log.Fatal(e)
	}
	users := map[string]string{"admin": env("ADMIN_PASSWORD", "oncall-admin"), "viewer": env("VIEWER_PASSWORD", "oncall-viewer")}
	s, e := platform.New(load("ailang/oncall.ail"), load("db/queries.json"), db, users)
	if e != nil {
		log.Fatal(e)
	}
	assets := map[string]string{"/": "web/index.html", "/app.js": "web/app.js", "/style.css": "web/style.css"}
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		head := w.Header()
		head.Set("X-Content-Type-Options", "nosniff")
		head.Set("Cache-Control", "no-store")
		head.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; frame-ancestors 'none'; base-uri 'none'")
		path := r.URL.EscapedPath()
		if f, ok := assets[path]; ok && r.Method == "GET" {
			http.ServeFile(w, r, f)
			return
		}
		head.Set("Content-Type", "application/json; charset=utf-8")
		n, out := 404, map[string]any{"error": "not_found"}
		if strings.HasPrefix(path, "/api/") {
			raw, err := io.ReadAll(io.LimitReader(r.Body, 16385))
			if err != nil {
				n, out = 400, map[string]any{"error": "invalid"}
			} else {
				if len(raw) > 16384 {
					head.Set("Connection", "close")
				}
				n, out = s.Handle(r.Method, path, r.Header.Get("Authorization"), raw)
			}
		}
		b, err := json.Marshal(out)
		if err != nil {
			http.Error(w, "{}", 500)
			return
		}
		w.WriteHeader(n)
		w.Write(b)
	})
	server := http.Server{Addr: "127.0.0.1:" + env("PORT", "8080"), Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 20 * time.Second, IdleTimeout: 60 * time.Second}
	log.Printf("AILang 0.4 • http://%s", server.Addr)
	log.Fatal(server.ListenAndServe())
}
