package main

import (
	"context"
	"database/sql"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"liko/internal/backup"
	"liko/internal/docker"
	"liko/internal/modfiles"
	"liko/internal/server"
	"liko/internal/store"

	_ "modernc.org/sqlite"
)

func main() {
	address := os.Getenv("LIKO_ADDR")
	if address == "" {
		address = "127.0.0.1:8080"
	}
	webDir := os.Getenv("LIKO_WEB_DIR")
	if webDir == "" {
		webDir = "web/dist"
	}
	dataDir := os.Getenv("LIKO_DATA_DIR")
	if dataDir == "" {
		dataDir = "data"
	}
	if err := os.MkdirAll(dataDir, 0700); err != nil {
		log.Fatal(err)
	}
	db, err := sql.Open("sqlite", filepath.Join(dataDir, "liko.sqlite"))
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	// A single connection keeps connection-local SQLite settings consistent.
	db.SetMaxOpenConns(1)
	if _, err = db.Exec(`PRAGMA foreign_keys=ON; PRAGMA busy_timeout=5000;`); err != nil {
		log.Fatal(err)
	}
	storage := &store.Store{DB: db}
	if err = storage.Migrate(context.Background()); err != nil {
		log.Fatal(err)
	}
	mods := &modfiles.Files{Dir: filepath.Join(dataDir, "mods")}
	manager := docker.NewWithMods(docker.CLI{}, mods)
	api := &server.API{Store: storage, Mods: mods, Docker: manager, Backups: &backup.Service{Dir: filepath.Join(dataDir, "backups"), Store: storage, Docker: manager, Mods: mods}, SecureCookies: os.Getenv("LIKO_SECURE_COOKIES") == "true"}
	httpServer := &http.Server{Addr: address, Handler: server.New(webDir, api), ReadHeaderTimeout: 5 * time.Second}
	log.Printf("Liko API: http://%s", address)
	log.Fatal(httpServer.ListenAndServe())
}
