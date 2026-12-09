package server

import (
	"fmt"
	"mime"
	"net/http"
	"time"

	"liko/internal/modfiles"
	"liko/internal/profile"
	"liko/internal/store"
)

func (a *API) uploadMod(w http.ResponseWriter, r *http.Request, u store.User) {
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "application/java-archive" {
		fail(w, 415, "Ожидается файл JAR")
		return
	}
	name := r.URL.Query().Get("name")
	side := r.URL.Query().Get("side")
	if !profile.ValidModFilename(name) || (side != "client" && side != "server" && side != "both") {
		fail(w, 400, "Некорректное имя файла или назначение мода")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, modfiles.MaxBytes+1)
	a.modsMu.Lock()
	defer a.modsMu.Unlock()
	hash, err := a.Mods.Put(r.Body)
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	if err = a.Store.AuditAction(r.Context(), u.ID, "mod.upload", name); err != nil {
		fail(w, 500, "Ошибка журнала")
		return
	}
	write(w, 201, map[string]string{"fileName": name, "sha256": hash, "side": side})
}

func (a *API) cleanupCandidates(r *http.Request) ([]modfiles.Candidate, error) {
	refs, err := a.Store.ReferencedMods(r.Context())
	if err != nil {
		return nil, err
	}
	return a.Mods.Candidates(refs, time.Now())
}
func (a *API) previewModCleanup(w http.ResponseWriter, r *http.Request, u store.User) {
	a.modsMu.Lock()
	defer a.modsMu.Unlock()
	list, err := a.cleanupCandidates(r)
	if err != nil {
		fail(w, 500, "Не удалось проверить хранилище модов")
		return
	}
	write(w, 200, list)
}
func (a *API) runModCleanup(w http.ResponseWriter, r *http.Request, u store.User) {
	var req struct {
		Hashes []string `json:"hashes"`
	}
	if !decode(w, r, &req) {
		return
	}
	if len(req.Hashes) > 10000 {
		fail(w, 400, "Слишком много файлов")
		return
	}
	a.modsMu.Lock()
	defer a.modsMu.Unlock()
	list, err := a.cleanupCandidates(r)
	if err != nil {
		fail(w, 500, "Не удалось проверить хранилище модов")
		return
	}
	requested := make(map[string]bool, len(req.Hashes))
	for _, hash := range req.Hashes {
		requested[hash] = true
	}
	chosen := make([]modfiles.Candidate, 0, len(list))
	for _, c := range list {
		if requested[c.Hash] {
			chosen = append(chosen, c)
		}
	}
	if err = a.Store.AuditAction(r.Context(), u.ID, "mod.cleanup", fmt.Sprintf("requested=%d eligible=%d", len(requested), len(chosen))); err != nil {
		fail(w, 500, "Ошибка журнала")
		return
	}
	count, size, err := a.Mods.RemoveCandidates(chosen)
	if err != nil {
		fail(w, 500, fmt.Sprintf("Удалено файлов: %d; ошибка очистки: %v", count, err))
		return
	}
	write(w, 200, map[string]any{"count": count, "bytes": size})
}
