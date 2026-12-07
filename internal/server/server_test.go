package server

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRoutes(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("frontend"), 0600); err != nil {
		t.Fatal(err)
	}
	h := New(dir)
	for _, tc := range []struct {
		method, path string
		status       int
		body         string
	}{
		{"GET", "/api/health", http.StatusOK, `"status":"ok"`},
		{"GET", "/api/missing", http.StatusNotFound, "404"},
		{"GET", "/profiles", http.StatusOK, "frontend"},
		{"GET", "/missing.js", http.StatusNotFound, "404"},
		{"POST", "/profiles", http.StatusMethodNotAllowed, "method not allowed"},
	} {
		t.Run(tc.method+tc.path, func(t *testing.T) {
			w := httptest.NewRecorder()
			h.ServeHTTP(w, httptest.NewRequest(tc.method, tc.path, nil))
			if w.Code != tc.status || !strings.Contains(w.Body.String(), tc.body) {
				t.Fatalf("got %d %q", w.Code, w.Body.String())
			}
		})
	}
}
