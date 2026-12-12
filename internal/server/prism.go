package server

import (
	"fmt"
	"net/http"
	"os"
	"strconv"

	"liko/internal/prism"
	"liko/internal/store"
)

func (a *API) downloadPrism(w http.ResponseWriter, r *http.Request, u store.User) {
	status, err := a.Docker.Status(r.Context())
	if err != nil {
		fail(w, 503, "Не удалось получить состояние сервера")
		return
	}
	if status.State != "running" || status.ProfileID == "" {
		fail(w, 409, "Сервер не запущен")
		return
	}
	// Hold references while building the archive against profile deletion and cleanup.
	a.modsMu.Lock()
	defer a.modsMu.Unlock()
	revision, err := strconv.Atoi(status.Revision)
	if err != nil || revision < 1 {
		fail(w, 409, "Неизвестна редакция работающего сервера")
		return
	}
	p, err := a.Store.Revision(r.Context(), status.ProfileID, revision)
	if err != nil {
		fail(w, 500, "Не найдена редакция работающего сервера")
		return
	}
	tmp, err := os.CreateTemp("", "liko-prism-*.zip")
	if err != nil {
		fail(w, 500, "Не удалось создать архив")
		return
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	if err = prism.Build(r.Context(), tmp, p, a.Mods); err != nil {
		fail(w, 500, "Не удалось собрать архив: "+err.Error())
		return
	}
	current, err := a.Docker.Status(r.Context())
	if err != nil || current.State != "running" || current.ProfileID != status.ProfileID || current.Revision != status.Revision {
		fail(w, 409, "Сервер переключился во время сборки архива; попробуй ещё раз")
		return
	}
	info, err := tmp.Stat()
	if err != nil {
		fail(w, 500, "Не удалось прочитать архив")
		return
	}
	if _, err = tmp.Seek(0, 0); err != nil {
		fail(w, 500, "Не удалось прочитать архив")
		return
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="liko-%s-r%d.zip"`, p.ID, p.Revision))
	w.Header().Set("Cache-Control", "no-store")
	http.ServeContent(w, r, "", info.ModTime(), tmp)
}
