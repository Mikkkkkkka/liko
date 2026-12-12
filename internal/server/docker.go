package server

import (
	"errors"
	"net/http"
	"reflect"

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
		World    string `json:"world"`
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
	if req.World == "" {
		req.World = "world"
	}
	worlds, err := a.Store.Worlds(ctx, req.ID)
	if err != nil {
		fail(w, 500, "Ошибка базы данных")
		return
	}
	var selected *store.World
	for i := range worlds {
		if worlds[i].Name == req.World {
			selected = &worlds[i]
			break
		}
	}
	if selected == nil {
		fail(w, 404, "Мир не найден")
		return
	}
	check := func() error {
		current, err := a.Store.Revision(ctx, req.ID, req.Revision)
		if err != nil || !reflect.DeepEqual(current, p) {
			return errors.New("профиль или редакция больше не существуют")
		}
		worlds, err := a.Store.Worlds(ctx, req.ID)
		if err != nil {
			return err
		}
		for _, world := range worlds {
			if world.Name == req.World {
				return nil
			}
		}
		return errors.New("мир больше не существует")
	}
	if err = a.Docker.ApplyWorldChecked(ctx, p, *selected, check); err != nil {
		fail(w, 502, err.Error())
		return
	}
	write(w, 200, map[string]bool{"ok": true})
}

func (a *API) deleteProfile(w http.ResponseWriter, r *http.Request, u store.User) {
	var req struct {
		ID       string `json:"id"`
		Revision int    `json:"revision"`
	}
	if !decode(w, r, &req) {
		return
	}
	id := r.PathValue("id")
	if req.ID != id || req.Revision < 1 {
		fail(w, 400, "Подтверждение или редакция профиля неверны")
		return
	}
	ctx, cancel := docker.TimeoutContext()
	defer cancel()
	a.modsMu.Lock()
	defer a.modsMu.Unlock()
	check := func() error {
		profiles, err := a.Store.Profiles(ctx)
		if err != nil {
			return err
		}
		for _, p := range profiles {
			if p.ID == id {
				if p.Revision != req.Revision {
					return store.ErrConflict
				}
				return nil
			}
		}
		return store.ErrNotFound
	}
	if err := a.Docker.DeleteProfile(ctx, id, check, func() error { return a.Store.DeleteProfile(ctx, u.ID, id, req.Revision) }); err != nil {
		switch {
		case errors.Is(err, store.ErrNotFound):
			fail(w, 404, "Профиль не найден")
		case errors.Is(err, store.ErrConflict):
			fail(w, 409, "Профиль изменён; обнови страницу")
		default:
			fail(w, 409, err.Error())
		}
		return
	}
	write(w, 200, map[string]bool{"ok": true})
}

func (a *API) deleteWorld(w http.ResponseWriter, r *http.Request, u store.User) {
	id, name := r.PathValue("id"), r.PathValue("world")
	ctx, cancel := docker.TimeoutContext()
	defer cancel()
	profiles, err := a.Store.Profiles(ctx)
	if err != nil {
		fail(w, 500, "Ошибка базы данных")
		return
	}
	var image string
	for _, p := range profiles {
		if p.ID == id {
			image = p.Configuration.Image
			break
		}
	}
	if image == "" {
		fail(w, 404, "Профиль не найден")
		return
	}
	check := func() error {
		worlds, err := a.Store.Worlds(ctx, id)
		if err != nil {
			return err
		}
		for _, world := range worlds {
			if world.Name == name {
				return nil
			}
		}
		return store.ErrNotFound
	}
	err = a.Docker.DeleteWorld(ctx, id, name, image, check, func() error { return a.Store.DeleteWorld(ctx, u.ID, id, name) })
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			fail(w, 404, "Мир не найден")
		} else {
			fail(w, 409, err.Error())
		}
		return
	}
	write(w, 200, map[string]bool{"ok": true})
}

func (a *API) worlds(w http.ResponseWriter, r *http.Request, u store.User) {
	list, err := a.Store.Worlds(r.Context(), r.PathValue("id"))
	if err != nil {
		fail(w, 500, "Ошибка базы данных")
		return
	}
	write(w, 200, list)
}
func (a *API) createWorld(w http.ResponseWriter, r *http.Request, u store.User) {
	var world store.World
	if !decode(w, r, &world) {
		return
	}
	if err := a.Store.CreateWorld(r.Context(), u.ID, r.PathValue("id"), world); err != nil {
		fail(w, 400, err.Error())
		return
	}
	write(w, 201, world)
}
