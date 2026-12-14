package server

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"liko/internal/backup"
	"liko/internal/docker"
	"liko/internal/modfiles"
	"liko/internal/profile"
	"liko/internal/store"
)

type API struct {
	Store         *store.Store
	Docker        *docker.Manager
	Mods          *modfiles.Files
	Backups       *backup.Service
	SecureCookies bool
	versions      *versionSource
	modsMu        sync.Mutex
	backupsMu     sync.RWMutex
}

func (a *API) Register(m *http.ServeMux) {
	if a.Backups != nil {
		m.HandleFunc("GET /api/backups", a.auth("admin", a.listBackups))
		m.HandleFunc("POST /api/backups", a.auth("admin", a.createBackup))
		m.HandleFunc("POST /api/backups/upload", a.auth("admin", a.uploadBackup))
		m.HandleFunc("GET /api/backups/{id}", a.auth("admin", a.downloadBackup))
		m.HandleFunc("DELETE /api/backups/{id}", a.auth("admin", a.deleteBackup))
		m.HandleFunc("POST /api/backups/{id}/restore", a.auth("admin", a.restoreBackup))
	}
	if a.Mods != nil {
		m.HandleFunc("POST /api/mod-files", a.auth("editor", a.uploadMod))
		m.HandleFunc("GET /api/mod-files/cleanup", a.auth("admin", a.previewModCleanup))
		m.HandleFunc("POST /api/mod-files/cleanup", a.auth("admin", a.runModCleanup))
	}
	if a.Docker != nil {
		m.HandleFunc("GET /api/server", a.auth("player", a.serverStatus))
		m.HandleFunc("GET /api/server/prism.zip", a.auth("player", a.downloadPrism))
		m.HandleFunc("GET /api/server/logs", a.auth("admin", a.serverLogs))
		m.HandleFunc("POST /api/server/stop", a.auth("admin", a.serverStop))
		m.HandleFunc("POST /api/server/apply", a.auth("admin", a.serverApply))
		if a.Mods != nil {
			m.HandleFunc("POST /api/prism/preview", a.auth("admin", a.previewPrismImport))
			m.HandleFunc("POST /api/prism/import", a.auth("admin", a.importPrism))
		}
	}
	if a.versions == nil {
		a.versions = newVersionSource()
	}
	m.HandleFunc("GET /api/versions", a.auth("editor", func(w http.ResponseWriter, r *http.Request, u store.User) {
		catalog, err := a.versions.get()
		if err != nil {
			fail(w, http.StatusBadGateway, "Не удалось загрузить версии; можно ввести их вручную")
			return
		}
		write(w, http.StatusOK, catalog)
	}))
	m.HandleFunc("GET /api/setup", a.setupStatus)
	m.HandleFunc("POST /api/setup", a.setup)
	m.HandleFunc("POST /api/login", a.login)
	m.HandleFunc("POST /api/logout", a.auth("player", a.logout))
	m.HandleFunc("GET /api/me", a.auth("player", func(w http.ResponseWriter, r *http.Request, u store.User) { write(w, 200, u) }))
	m.HandleFunc("GET /api/profiles", a.auth("player", a.listProfiles))
	m.HandleFunc("GET /api/profiles/{id}/worlds", a.auth("player", a.worlds))
	m.HandleFunc("POST /api/profiles/{id}/worlds", a.auth("editor", a.createWorld))
	if a.Docker != nil {
		m.HandleFunc("DELETE /api/profiles/{id}/worlds/{world}", a.auth("admin", a.deleteWorld))
		m.HandleFunc("DELETE /api/profiles/{id}", a.auth("admin", a.deleteProfile))
	}
	m.HandleFunc("POST /api/profiles", a.auth("editor", a.saveProfile))
	m.HandleFunc("PUT /api/profiles/{id}", a.auth("editor", a.saveProfile))
	m.HandleFunc("GET /api/profiles/{id}/revisions/{revision}", a.auth("player", a.getRevision))
	m.HandleFunc("GET /api/users", a.auth("admin", a.users))
	m.HandleFunc("POST /api/users", a.auth("admin", a.createUser))
	m.HandleFunc("PUT /api/users/{id}/role", a.auth("admin", a.changeRole))
	m.HandleFunc("GET /api/audit", a.auth("admin", a.audit))
}

func write(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func fail(w http.ResponseWriter, status int, msg string) {
	write(w, status, map[string]string{"error": msg})
}
func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	if !strings.HasPrefix(strings.ToLower(r.Header.Get("Content-Type")), "application/json") {
		fail(w, http.StatusUnsupportedMediaType, "Требуется JSON")
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		fail(w, 400, "Некорректный запрос")
		return false
	}
	var extra any
	if d.Decode(&extra) != io.EOF {
		fail(w, 400, "Некорректный запрос")
		return false
	}
	return true
}

var usernamePattern = regexp.MustCompile(`^[a-zA-Z0-9_.-]{3,32}$`)

func validRole(role string) bool { return role == "player" || role == "editor" || role == "admin" }
func passwordHash(password string) (string, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key, err := pbkdf2.Key(sha256.New, password, salt, 600000, 32)
	return hex.EncodeToString(salt) + ":" + hex.EncodeToString(key), err
}
func passwordOK(password, hash string) bool {
	parts := strings.Split(hash, ":")
	if len(parts) != 2 {
		return false
	}
	salt, e := hex.DecodeString(parts[0])
	if e != nil || len(salt) != 16 {
		return false
	}
	want, e := hex.DecodeString(parts[1])
	if e != nil || len(want) != 32 {
		return false
	}
	got, e := pbkdf2.Key(sha256.New, password, salt, 600000, 32)
	return e == nil && subtle.ConstantTimeCompare(got, want) == 1
}

type credentials struct {
	Username string `json:"username"`
	Password string `json:"password"`
	Role     string `json:"role"`
}

func validCredentials(c credentials) bool {
	return usernamePattern.MatchString(c.Username) && len(c.Password) >= 12 && len(c.Password) <= 1024
}
func (a *API) setupStatus(w http.ResponseWriter, r *http.Request) {
	n, err := a.Store.UserCount(r.Context())
	if err != nil {
		fail(w, 500, "Ошибка базы данных")
		return
	}
	write(w, 200, map[string]bool{"required": n == 0})
}
func (a *API) setup(w http.ResponseWriter, r *http.Request) {
	var c credentials
	if !decode(w, r, &c) {
		return
	}
	if !validCredentials(c) {
		fail(w, 400, "Логин: 3–32 латинских символа; пароль: не менее 12 символов")
		return
	}
	hash, err := passwordHash(c.Password)
	if err != nil {
		fail(w, 500, "Ошибка создания пользователя")
		return
	}
	_, err = a.Store.CreateUser(r.Context(), nil, c.Username, hash, "admin")
	if err != nil {
		if errors.Is(err, store.ErrConflict) {
			fail(w, 409, "Администратор уже создан")
		} else {
			fail(w, 500, "Ошибка создания пользователя")
		}
		return
	}
	write(w, 201, map[string]bool{"ok": true})
}
func (a *API) login(w http.ResponseWriter, r *http.Request) {
	var c credentials
	if !decode(w, r, &c) {
		return
	}
	u, hash, err := a.Store.UserByName(r.Context(), c.Username)
	if err != nil || !passwordOK(c.Password, hash) {
		fail(w, 401, "Неверный логин или пароль")
		return
	}
	token, err := a.Store.CreateSession(r.Context(), u.ID)
	if err != nil {
		fail(w, 500, "Ошибка создания сессии")
		return
	}
	http.SetCookie(w, &http.Cookie{Name: "liko_session", Value: token, Path: "/", HttpOnly: true, Secure: a.SecureCookies, SameSite: http.SameSiteStrictMode, MaxAge: 86400})
	write(w, 200, u)
}
func (a *API) auth(min string, next func(http.ResponseWriter, *http.Request, store.User)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie("liko_session")
		if err != nil {
			fail(w, 401, "Необходим вход")
			return
		}
		u, err := a.Store.Session(r.Context(), c.Value)
		if err != nil {
			fail(w, 401, "Необходим вход")
			return
		}
		rank := map[string]int{"player": 1, "editor": 2, "admin": 3}
		if rank[u.Role] < rank[min] {
			fail(w, 403, "Недостаточно прав")
			return
		}
		next(w, r, u)
	}
}
func (a *API) logout(w http.ResponseWriter, r *http.Request, u store.User) {
	c, _ := r.Cookie("liko_session")
	if err := a.Store.DeleteSession(r.Context(), c.Value); err != nil {
		fail(w, 500, "Ошибка выхода")
		return
	}
	http.SetCookie(w, &http.Cookie{Name: "liko_session", Path: "/", HttpOnly: true, Secure: a.SecureCookies, SameSite: http.SameSiteStrictMode, MaxAge: -1})
	write(w, 200, map[string]bool{"ok": true})
}
func (a *API) listProfiles(w http.ResponseWriter, r *http.Request, u store.User) {
	p, err := a.Store.Profiles(r.Context())
	if err != nil {
		fail(w, 500, "Ошибка базы данных")
		return
	}
	write(w, 200, p)
}

type saveRequest struct {
	ID               string                `json:"id"`
	ExpectedRevision int                   `json:"expectedRevision"`
	EULA             bool                  `json:"eulaAccepted"`
	Configuration    profile.Configuration `json:"configuration"`
}

func (a *API) saveProfile(w http.ResponseWriter, r *http.Request, u store.User) {
	var req saveRequest
	if !decode(w, r, &req) {
		return
	}
	// The reference check and commit must be atomic with respect to cleanup.
	a.modsMu.Lock()
	defer a.modsMu.Unlock()
	if len(req.Configuration.Mods) > 0 {
		if a.Mods == nil {
			fail(w, 503, "Хранилище модов недоступно")
			return
		}
		for _, mod := range req.Configuration.Mods {
			if _, err := a.Mods.Verify(mod.SHA256); err != nil {
				fail(w, 400, "Файл мода отсутствует или повреждён")
				return
			}
		}
	}
	id := req.ID
	if r.Method == http.MethodPut {
		id = r.PathValue("id")
		if req.ID != "" && req.ID != id {
			fail(w, 400, "ID не совпадает")
			return
		}
		if req.ExpectedRevision < 1 {
			fail(w, 400, "Укажите редакцию")
			return
		}
	} else if req.ExpectedRevision != 0 {
		fail(w, 400, "Неверная редакция")
		return
	}
	p, err := a.Store.SaveProfile(r.Context(), u.ID, id, req.ExpectedRevision, req.Configuration, req.EULA)
	if err != nil {
		switch {
		case errors.Is(err, store.ErrConflict):
			fail(w, 409, "Профиль изменён. Обновите страницу.")
		case errors.Is(err, profile.ErrInvalid):
			fail(w, 400, err.Error())
		default:
			fail(w, 500, "Ошибка сохранения профиля")
		}
		return
	}
	write(w, 200, p)
}
func (a *API) getRevision(w http.ResponseWriter, r *http.Request, u store.User) {
	n, err := strconv.Atoi(r.PathValue("revision"))
	if err != nil || n < 1 {
		fail(w, 400, "Некорректная редакция")
		return
	}
	p, err := a.Store.Revision(r.Context(), r.PathValue("id"), n)
	if errors.Is(err, store.ErrNotFound) {
		fail(w, 404, "Редакция не найдена")
		return
	}
	if err != nil {
		fail(w, 500, "Ошибка базы данных")
		return
	}
	write(w, 200, p)
}
func (a *API) users(w http.ResponseWriter, r *http.Request, u store.User) {
	v, err := a.Store.Users(r.Context())
	if err != nil {
		fail(w, 500, "Ошибка базы данных")
		return
	}
	write(w, 200, v)
}
func (a *API) createUser(w http.ResponseWriter, r *http.Request, u store.User) {
	var c credentials
	if !decode(w, r, &c) {
		return
	}
	if !validCredentials(c) || !validRole(c.Role) {
		fail(w, 400, "Некорректный логин, пароль или роль")
		return
	}
	hash, err := passwordHash(c.Password)
	if err != nil {
		fail(w, 500, "Ошибка создания пользователя")
		return
	}
	v, err := a.Store.CreateUser(r.Context(), &u.ID, c.Username, hash, c.Role)
	if err != nil {
		fail(w, 400, "Не удалось создать пользователя; возможно, логин уже занят")
		return
	}
	write(w, 201, v)
}
func (a *API) changeRole(w http.ResponseWriter, r *http.Request, u store.User) {
	var v struct {
		Role string `json:"role"`
	}
	if !decode(w, r, &v) {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || !validRole(v.Role) {
		fail(w, 400, "Некорректные данные")
		return
	}
	err = a.Store.UpdateRole(r.Context(), u.ID, id, v.Role)
	if err != nil {
		if errors.Is(err, store.ErrConflict) {
			fail(w, 409, "Должен остаться хотя бы один администратор")
		} else if errors.Is(err, store.ErrNotFound) {
			fail(w, 404, "Пользователь не найден")
		} else {
			fail(w, 500, "Ошибка базы данных")
		}
		return
	}
	write(w, 200, map[string]bool{"ok": true})
}
func (a *API) audit(w http.ResponseWriter, r *http.Request, u store.User) {
	v, err := a.Store.Audit(r.Context())
	if err != nil {
		fail(w, 500, "Ошибка базы данных")
		return
	}
	write(w, 200, v)
}
