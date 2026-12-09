package server

import (
	"mime"
	"net/http"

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

