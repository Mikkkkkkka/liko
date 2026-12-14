package prism

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"liko/internal/modfiles"
	"liko/internal/profile"
	"liko/internal/store"
)

const MaxImportArchiveBytes int64 = 10 << 30
const maxExtractedBytes uint64 = 50 << 30

type ImportWorld struct {
	Original string `json:"original"`
	Name     string `json:"name"`
}

type ImportPreview struct {
	MinecraftVersion string        `json:"minecraftVersion"`
	LoaderVersion    string        `json:"loaderVersion"`
	Mods             []string      `json:"mods"`
	Worlds           []ImportWorld `json:"worlds"`
	Warnings         []string      `json:"warnings"`
	Checksum         string        `json:"checksum"`
}

type ImportArchive struct {
	reader   *zip.ReadCloser
	Preview  ImportPreview
	gameRoot string
}

func OpenImport(filename string) (*ImportArchive, error) {
	z, err := zip.OpenReader(filename)
	if err != nil {
		return nil, errors.New("не удалось открыть ZIP Prism")
	}
	a := &ImportArchive{reader: z, Preview: ImportPreview{Mods: []string{}, Worlds: []ImportWorld{}, Warnings: []string{}}}
	if err = a.inspect(); err != nil {
		z.Close()
		return nil, err
	}
	return a, nil
}

func (a *ImportArchive) Close() error {
	return a.reader.Close()
}

func (a *ImportArchive) inspect() error {
	if len(a.reader.File) > 200000 {
		return errors.New("слишком много файлов в архиве")
	}
	seen := map[string]bool{}
	var total uint64
	var manifest *zip.File
	roots := map[string]bool{}
	for _, f := range a.reader.File {
		name := strings.TrimSuffix(f.Name, "/")
		if name == "" || strings.Contains(name, `\`) || strings.HasPrefix(name, "/") || path.Clean(name) != name || name == ".." || strings.HasPrefix(name, "../") || !filepath.IsLocal(filepath.FromSlash(name)) {
			return errors.New("небезопасный путь в архиве")
		}
		if f.Mode()&os.ModeSymlink != 0 || (!f.FileInfo().IsDir() && !f.Mode().IsRegular()) {
			return errors.New("архив содержит неподдерживаемый тип файла")
		}
		key := strings.ToLower(name)
		if seen[key] {
			return errors.New("повторяющиеся пути в архиве")
		}
		seen[key] = true
		if f.UncompressedSize64 > maxExtractedBytes-total {
			return errors.New("распакованный архив слишком велик")
		}
		total += f.UncompressedSize64
		if name == "mmc-pack.json" {
			manifest = f
		}
		if strings.HasPrefix(name, "minecraft/") {
			roots["minecraft/"] = true
		}
		if strings.HasPrefix(name, ".minecraft/") {
			roots[".minecraft/"] = true
		}
	}
	if manifest == nil || manifest.UncompressedSize64 > 1<<20 {
		return errors.New("в архиве нет корректного mmc-pack.json")
	}
	if len(roots) > 1 {
		return errors.New("архив содержит две папки Minecraft")
	}
	for r := range roots {
		a.gameRoot = r
	}
	if a.gameRoot == "" {
		a.gameRoot = "minecraft/"
	}
	r, err := manifest.Open()
	if err != nil {
		return err
	}
	defer r.Close()
	var pack struct {
		Components []struct {
			UID     string `json:"uid"`
			Version string `json:"version"`
		} `json:"components"`
	}
	if err = json.NewDecoder(io.LimitReader(r, 1<<20)).Decode(&pack); err != nil {
		return errors.New("неверный mmc-pack.json")
	}
	for _, c := range pack.Components {
		switch c.UID {
		case "net.minecraft":
			if a.Preview.MinecraftVersion != "" {
				return errors.New("повторная версия Minecraft")
			}
			a.Preview.MinecraftVersion = c.Version
		case "net.neoforged":
			if a.Preview.LoaderVersion != "" {
				return errors.New("повторная версия NeoForge")
			}
			a.Preview.LoaderVersion = c.Version
		case "net.minecraftforge", "net.fabricmc.fabric-loader", "org.quiltmc.quilt-loader", "com.mumfrey.liteloader":
			return errors.New("поддерживаются только сборки NeoForge")
		}
	}
	c := profile.Configuration{Name: "import", MinecraftVersion: a.Preview.MinecraftVersion, Loader: "neoforge", LoaderVersion: a.Preview.LoaderVersion, Image: "itzg/minecraft-server:java21", MemoryMB: 4096}
	if err := c.Validate(); err != nil {
		return errors.New("не удалось определить версию Minecraft или NeoForge")
	}
	worlds := map[string]bool{}
	worldFolders := map[string]bool{}
	for _, f := range a.reader.File {
		if f.FileInfo().IsDir() || !strings.HasPrefix(f.Name, a.gameRoot) {
			continue
		}
		rel := strings.TrimPrefix(f.Name, a.gameRoot)
		if strings.HasPrefix(rel, "mods/") && !strings.Contains(strings.TrimPrefix(rel, "mods/"), "/") {
			name := strings.TrimPrefix(rel, "mods/")
			if strings.HasSuffix(strings.ToLower(name), ".jar") {
				if !profile.ValidModFilename(name) {
					return fmt.Errorf("недопустимое имя файла мода: %s", name)
				}
				if f.UncompressedSize64 > modfiles.MaxBytes {
					return fmt.Errorf("мод слишком велик: %s", name)
				}
				a.Preview.Mods = append(a.Preview.Mods, name)
			} else {
				a.Preview.Warnings = append(a.Preview.Warnings, "Пропущен файл mods/"+name)
			}
		}
		parts := strings.Split(rel, "/")
		if len(parts) >= 3 && parts[0] == "saves" {
			worldFolders[parts[1]] = true
		}
		if len(parts) == 3 && parts[0] == "saves" && parts[2] == "level.dat" {
			worlds[parts[1]] = true
		}
	}
	for name := range worldFolders {
		if !worlds[name] {
			a.Preview.Warnings = append(a.Preview.Warnings, "Папка мира "+name+" пропущена: нет level.dat")
		}
	}
	sort.Strings(a.Preview.Warnings)
	sort.Strings(a.Preview.Mods)
	names := make([]string, 0, len(worlds))
	for name := range worlds {
		names = append(names, name)
	}
	sort.Strings(names)
	used := map[string]bool{"config": true, "defaultconfigs": true, "mods": true, "logs": true, "libraries": true, "versions": true, "cache": true, "crash-reports": true, "backups": true, "plugins": true}
	// Reserve existing valid names before assigning replacements.
	reserved := map[string]bool{}
	for _, name := range names {
		if store.ValidWorldName(name) {
			reserved[strings.ToLower(name)] = true
		}
	}
	for _, original := range names {
		name := original
		if !store.ValidWorldName(name) || used[strings.ToLower(name)] {
			for n := 1; ; n++ {
				name = fmt.Sprintf("world-%d", n)
				if !used[strings.ToLower(name)] && !reserved[strings.ToLower(name)] {
					break
				}
			}
		}
		used[strings.ToLower(name)] = true
		a.Preview.Worlds = append(a.Preview.Worlds, ImportWorld{Original: original, Name: name})
	}
	return nil
}

// Extract prepares world and configuration data without ever writing outside dest.
func (a *ImportArchive) Extract(dest string, sides map[string]string, files *modfiles.Files) ([]profile.Mod, []store.World, error) {
	if len(sides) != len(a.Preview.Mods) {
		return nil, nil, errors.New("выбери назначение каждого мода")
	}
	mods := []profile.Mod{}
	for _, name := range a.Preview.Mods {
		if sides[name] != "client" && sides[name] != "server" && sides[name] != "both" {
			return nil, nil, fmt.Errorf("выбери назначение мода %s", name)
		}
	}
	worldMap := map[string]string{}
	worlds := []store.World{}
	for _, w := range a.Preview.Worlds {
		worldMap[w.Original] = w.Name
		worlds = append(worlds, store.World{Name: w.Name})
	}
	if len(worlds) == 0 {
		worlds = append(worlds, store.World{Name: "world"})
	}
	for _, f := range a.reader.File {
		if f.FileInfo().IsDir() || !strings.HasPrefix(f.Name, a.gameRoot) {
			continue
		}
		rel := strings.TrimPrefix(f.Name, a.gameRoot)
		if strings.HasPrefix(rel, "mods/") && !strings.Contains(strings.TrimPrefix(rel, "mods/"), "/") {
			name := strings.TrimPrefix(rel, "mods/")
			side, ok := sides[name]
			if !ok {
				continue
			}
			in, err := f.Open()
			if err != nil {
				return nil, nil, err
			}
			hash, err := files.Put(in)
			closeErr := in.Close()
			if err != nil {
				return nil, nil, fmt.Errorf("%s: %w", name, err)
			}
			if closeErr != nil {
				return nil, nil, closeErr
			}
			mods = append(mods, profile.Mod{FileName: name, SHA256: hash, Side: side})
			continue
		}
		parts := strings.Split(rel, "/")
		target := ""
		if len(parts) >= 3 && parts[0] == "saves" {
			if name, ok := worldMap[parts[1]]; ok {
				target = path.Join(append([]string{name}, parts[2:]...)...)
			}
		}
		if strings.HasPrefix(rel, "config/") || strings.HasPrefix(rel, "defaultconfigs/") {
			target = rel
		}
		if target == "" {
			continue
		}
		if !filepath.IsLocal(filepath.FromSlash(target)) {
			return nil, nil, errors.New("небезопасный путь")
		}
		outPath := filepath.Join(dest, filepath.FromSlash(target))
		if err := os.MkdirAll(filepath.Dir(outPath), 0700); err != nil {
			return nil, nil, err
		}
		out, err := os.OpenFile(outPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return nil, nil, err
		}
		in, err := f.Open()
		if err != nil {
			out.Close()
			return nil, nil, err
		}
		_, err = io.Copy(out, in)
		in.Close()
		closeErr := out.Close()
		if err != nil {
			return nil, nil, err
		}
		if closeErr != nil {
			return nil, nil, closeErr
		}
	}
	return mods, worlds, nil
}
