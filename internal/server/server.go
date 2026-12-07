// Package server provides the HTTP routes for the service.
package server

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// New serves the API and a built frontend from webDir.
func New(webDir string, api ...*API) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
	})
	if len(api) > 0 && api[0] != nil {
		api[0].Register(mux)
	}
	mux.HandleFunc("/api/", http.NotFound)
	files := http.FileServer(http.Dir(webDir))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		// Frontend routes return index.html; missing assets must remain 404s.
		if r.URL.Path != "/" && !strings.Contains(filepath.Base(r.URL.Path), ".") {
			if _, err := os.Stat(filepath.Join(webDir, "index.html")); err == nil {
				http.ServeFile(w, r, filepath.Join(webDir, "index.html"))
				return
			}
		}
		files.ServeHTTP(w, r)
	})
	return mux
}
