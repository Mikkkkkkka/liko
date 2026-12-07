package server

import (
	"net/http"

	"liko/internal/docker"
	"liko/internal/store"
)

func (a *API) serverStatus(w http.ResponseWriter, r *http.Request, u store.User) {
	s, err := a.Docker.Status(r.Context())
	if err != nil {
		fail(w, 503, err.Error())
		return
	}
	write(w, 200, s)
}
func (a *API) serverLogs(w http.ResponseWriter, r *http.Request, u store.User) {
	logs, err := a.Docker.Logs(r.Context())
	if err != nil {
		fail(w, 503, err.Error())
		return
	}
	write(w, 200, map[string]string{"logs": logs})
}
func (a *API) serverStop(w http.ResponseWriter, r *http.Request, u store.User) {
	ctx, cancel := docker.TimeoutContext()
	defer cancel()
	if err := a.Store.AuditAction(ctx, u.ID, "server.stop", "server"); err != nil {
		fail(w, 500, "Ошибка журнала")
		return
	}
	if err := a.Docker.Stop(ctx); err != nil {
		fail(w, 502, err.Error())
		return
	}
	write(w, 200, map[string]bool{"ok": true})
}
func (a *API) serverApply(w http.ResponseWriter, r *http.Request, u store.User) {
	var req struct {
		ID       string `json:"id"`
		Revision int    `json:"revision"`
	}
	if !decode(w, r, &req) {
		return
	}
	ctx, cancel := docker.TimeoutContext()
	defer cancel()
	p, err := a.Store.Revision(ctx, req.ID, req.Revision)
	if err != nil {
		fail(w, 404, "Редакция не найдена")
		return
	}
	if err = a.Store.AuditAction(ctx, u.ID, "server.apply", req.ID); err != nil {
		fail(w, 500, "Ошибка журнала")
		return
	}
	if err = a.Docker.Apply(ctx, p); err != nil {
		fail(w, 502, err.Error())
		return
	}
	write(w, 200, map[string]bool{"ok": true})
}
