package server

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestVersionCatalogCompatibilityAndCache(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Write([]byte(`{"versions":[{"version":"21.1.1","releaseTime":"2024-01-01T00:00:00Z","requires":[{"uid":"net.minecraft","equals":"1.21.1"}]},{"version":"21.1.2","releaseTime":"2024-02-01T00:00:00Z","requires":[{"uid":"net.minecraft","equals":"1.21.1"}]},{"version":"20.2.1","releaseTime":"2023-01-01T00:00:00Z","requires":[{"uid":"net.minecraft","equals":"1.20.2"}]}]}`))
	}))
	defer srv.Close()
	s := newVersionSource()
	s.url = srv.URL
	data, err := s.get()
	if err != nil {
		t.Fatal(err)
	}
	if len(data.Minecraft) != 2 || len(data.NeoForge["1.21.1"]) != 2 || data.NeoForge["1.21.1"][0] != "21.1.2" {
		t.Fatalf("unexpected catalog: %+v", data)
	}
	if _, err = s.get(); err != nil || calls != 1 {
		t.Fatalf("cache: calls=%d err=%v", calls, err)
	}
}
