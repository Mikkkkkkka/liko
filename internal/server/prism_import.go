package server

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"

	"liko/internal/prism"
	"liko/internal/profile"
	"liko/internal/store"
)

type prismOptions struct {
	ID       string            `json:"id"`
	Name     string            `json:"name"`
	Checksum string            `json:"checksum"`
	EULA     bool              `json:"eulaAccepted"`
	Sides    map[string]string `json:"sides"`
}

// readPrismUpload streams an archive to a private temporary directory.
func readPrismUpload(w http.ResponseWriter, r *http.Request, stage string, withOptions bool) (string, string, prismOptions, error) {
	var opts prismOptions
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "multipart/form-data" {
		return "", "", opts, errors.New("ожидается ZIP-архив")
	}
	r.Body = http.MaxBytesReader(w, r.Body, prism.MaxImportArchiveBytes+(2<<20))
	mr, err := r.MultipartReader()
	if err != nil {
		return "", "", opts, err
	}
	part, err := mr.NextPart()
	if err != nil {
		return "", "", opts, err
	}
	if withOptions {
		if part.FormName() != "options" {
			return "", "", opts, errors.New("не заданы параметры импорта")
		}
		dec := json.NewDecoder(io.LimitReader(part, 1<<20))
		dec.DisallowUnknownFields()
		if err = dec.Decode(&opts); err != nil {
			return "", "", opts, errors.New("неверные параметры импорта")
		}
		part.Close()
		part, err = mr.NextPart()
		if err != nil {
			return "", "", opts, err
		}
	}
	if part.FormName() != "archive" {
		return "", "", opts, errors.New("не найден архив")
	}
	filename := filepath.Join(stage, "instance.zip")
	out, err := os.OpenFile(filename, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return "", "", opts, err
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(out, h), io.LimitReader(part, prism.MaxImportArchiveBytes+1))
	closeErr := out.Close()
	part.Close()
	if err != nil {
		return "", "", opts, err
	}
	if closeErr != nil {
		return "", "", opts, closeErr
	}
	if n > prism.MaxImportArchiveBytes {
		return "", "", opts, errors.New("архив превышает 10 ГиБ")
	}
	if _, err = mr.NextPart(); err != io.EOF {
		return "", "", opts, errors.New("лишние данные в запросе")
	}
	return filename, hex.EncodeToString(h.Sum(nil)), opts, nil
}

func (a *API) previewPrismImport(w http.ResponseWriter, r *http.Request, u store.User) {
	stage, err := os.MkdirTemp("", "liko-prism-")
	if err != nil {
		fail(w, 500, "Не удалось подготовить импорт")
		return
	}
	defer os.RemoveAll(stage)
	filename, checksum, _, err := readPrismUpload(w, r, stage, false)
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	archive, err := prism.OpenImport(filename)
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	defer archive.Close()
	archive.Preview.Checksum = checksum
	write(w, 200, archive.Preview)
}

func (a *API) importPrism(w http.ResponseWriter, r *http.Request, u store.User) {
	stage, err := os.MkdirTemp("", "liko-prism-")
	if err != nil {
		fail(w, 500, "Не удалось подготовить импорт")
		return
	}
	defer os.RemoveAll(stage)
	filename, checksum, opts, err := readPrismUpload(w, r, stage, true)
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	if checksum != opts.Checksum {
		fail(w, 400, "Архив изменился после проверки; проверь его ещё раз")
		return
	}
	if !opts.EULA {
		fail(w, 400, "Необходимо принять EULA Minecraft")
		return
	}
	archive, err := prism.OpenImport(filename)
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	defer archive.Close()
	c := profile.Configuration{Name: opts.Name, MinecraftVersion: archive.Preview.MinecraftVersion, Loader: "neoforge", LoaderVersion: archive.Preview.LoaderVersion, Image: "itzg/minecraft-server:java21", MemoryMB: 4096, GameMode: "survival", Difficulty: "normal", MaxPlayers: 20, PVP: true, MOTD: "Minecraft Server", Mods: []profile.Mod{}}
	if _, err = profile.New(opts.ID, c); err != nil {
		fail(w, 400, err.Error())
		return
	}
	if _, err = a.Store.SnapshotProfile(r.Context(), opts.ID); err == nil {
		fail(w, 409, "Профиль с таким ID уже существует")
		return
	} else if !errors.Is(err, store.ErrNotFound) {
		fail(w, 500, "Не удалось проверить профиль")
		return
	}
	data := filepath.Join(stage, "data")
	if err = os.Mkdir(data, 0700); err != nil {
		fail(w, 500, "Не удалось подготовить файлы")
		return
	}
	a.modsMu.Lock()
	defer a.modsMu.Unlock()
	mods, worlds, err := archive.Extract(data, opts.Sides, a.Mods)
	if err != nil {
		fail(w, 400, "Не удалось распаковать архив: "+err.Error())
		return
	}
	c.Mods = mods
	if _, err = profile.New(opts.ID, c); err != nil {
		fail(w, 400, err.Error())
		return
	}
	snapshot := store.ProfileSnapshot{ID: opts.ID, CurrentRevision: 1, Revisions: []profile.Configuration{c}, Worlds: worlds}
	err = a.Docker.RestoreProfileData(r.Context(), opts.ID, c.Image, data, func() error { return a.Store.ImportProfile(r.Context(), u.ID, opts.ID, snapshot) })
	if err != nil {
		fail(w, 409, fmt.Sprintf("Не удалось импортировать профиль: %v", err))
		return
	}
	write(w, 201, map[string]string{"profileId": opts.ID})
}
