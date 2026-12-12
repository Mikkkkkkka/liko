package server

import (
	"errors"
	"fmt"
	"mime"
	"net/http"
	"os"

	"liko/internal/backup"
	"liko/internal/docker"
	"liko/internal/store"
)

func (a *API) uploadBackup(w http.ResponseWriter, r *http.Request, u store.User) {
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "application/zip" {
		fail(w, 415, "Ожидается ZIP-архив резервной копии Liko")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, backup.MaxArchiveBytes+1)
	a.backupsMu.RLock()
	defer a.backupsMu.RUnlock()
	entry, err := a.Backups.Upload(r.Context(), r.Body)
	if err != nil {
		fail(w, 400, "Не удалось загрузить копию: "+err.Error())
		return
	}
	if err = a.Store.AuditAction(r.Context(), u.ID, "backup.upload", entry.ProfileID+"/"+entry.ID); err != nil {
		fail(w, 500, "Копия загружена, но не удалось записать событие в журнал")
		return
	}
	write(w, 201, entry)
}

func (a *API) listBackups(w http.ResponseWriter, r *http.Request, u store.User) {
	a.backupsMu.RLock()
	defer a.backupsMu.RUnlock()
	list, err := a.Backups.List()
	if err != nil {
		fail(w, 500, "Не удалось прочитать список копий")
		return
	}
	write(w, 200, list)
}
func (a *API) createBackup(w http.ResponseWriter, r *http.Request, u store.User) {
	var req struct {
		ProfileID string `json:"profileId"`
	}
	if !decode(w, r, &req) {
		return
	}
	ctx, cancel := docker.TimeoutContext()
	defer cancel()
	a.backupsMu.RLock()
	defer a.backupsMu.RUnlock()
	a.modsMu.Lock()
	defer a.modsMu.Unlock()
	entry, err := a.Backups.Create(ctx, req.ProfileID)
	if err != nil {
		fail(w, 409, err.Error())
		return
	}
	if err = a.Store.AuditAction(ctx, u.ID, "backup.create", req.ProfileID+"/"+entry.ID); err != nil {
		fail(w, 500, "Копия создана, но не удалось записать событие в журнал")
		return
	}
	write(w, 201, entry)
}
func (a *API) downloadBackup(w http.ResponseWriter, r *http.Request, u store.User) {
	a.backupsMu.RLock()
	defer a.backupsMu.RUnlock()
	path, err := a.Backups.Path(r.PathValue("id"))
	if err != nil {
		fail(w, 404, "Копия не найдена")
		return
	}
	file, err := os.Open(path)
	if err != nil {
		fail(w, 404, "Копия не найдена")
		return
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		fail(w, 500, "Не удалось прочитать копию")
		return
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="liko-backup-%s.zip"`, r.PathValue("id")))
	w.Header().Set("Cache-Control", "no-store")
	http.ServeContent(w, r, "", info.ModTime(), file)
}
func (a *API) restoreBackup(w http.ResponseWriter, r *http.Request, u store.User) {
	var req struct {
		ProfileID string `json:"profileId"`
	}
	if !decode(w, r, &req) {
		return
	}
	ctx, cancel := docker.TimeoutContext()
	defer cancel()
	a.backupsMu.RLock()
	defer a.backupsMu.RUnlock()
	a.modsMu.Lock()
	defer a.modsMu.Unlock()
	if err := a.Backups.Restore(ctx, r.PathValue("id"), req.ProfileID, u.ID); err != nil {
		fail(w, 409, err.Error())
		return
	}
	write(w, 201, map[string]string{"profileId": req.ProfileID})
}

func (a *API) deleteBackup(w http.ResponseWriter, r *http.Request, u store.User) {
	var req struct {
		ID string `json:"id"`
	}
	if !decode(w, r, &req) {
		return
	}
	id := r.PathValue("id")
	if req.ID != id {
		fail(w, 400, "Подтверждение не совпадает с копией")
		return
	}
	a.backupsMu.Lock()
	defer a.backupsMu.Unlock()
	if err := a.Store.AuditAction(r.Context(), u.ID, "backup.delete.attempt", id); err != nil {
		fail(w, 500, "Ошибка журнала")
		return
	}
	if err := a.Backups.Delete(id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			fail(w, 404, "Копия не найдена")
		} else {
			fail(w, 500, "Не удалось удалить копию")
		}
		return
	}
	if err := a.Store.AuditAction(r.Context(), u.ID, "backup.delete", id); err != nil {
		fail(w, 500, "Копия удалена, но не удалось записать событие в журнал")
		return
	}
	write(w, 200, map[string]bool{"ok": true})
}
