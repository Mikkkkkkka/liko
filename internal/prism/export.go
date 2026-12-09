// Package prism builds a Prism Launcher-compatible instance archive.
package prism

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"

	"liko/internal/modfiles"
	"liko/internal/profile"
	"liko/internal/store"
)

// Build writes an instance ZIP for the specified immutable profile revision.
func Build(ctx context.Context, out io.Writer, p store.Profile, files *modfiles.Files) error {
	c := p.Configuration
	if err := c.Validate(); err != nil {
		return err
	}
	if c.Loader != "neoforge" {
		return errors.New("неподдерживаемый загрузчик")
	}
	if files == nil && len(c.Mods) > 0 {
		return errors.New("хранилище модов недоступно")
	}
	type component struct {
		UID       string `json:"uid"`
		Version   string `json:"version"`
		Important bool   `json:"important,omitempty"`
	}
	manifest := struct {
		FormatVersion int         `json:"formatVersion"`
		Components    []component `json:"components"`
	}{1, []component{{UID: "net.minecraft", Version: c.MinecraftVersion, Important: true}, {UID: "net.neoforged", Version: c.LoaderVersion}}}
	encoded, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return err
	}
	z := zip.NewWriter(out)
	write := func(name string, data []byte) error {
		w, err := z.Create(name)
		if err != nil {
			return err
		}
		_, err = w.Write(data)
		return err
	}
	// IDs are validated separately; do not insert the editable profile name into the INI file.
	if _, err = profile.New(p.ID, c); err != nil {
		return err
	}
	if err = write("instance.cfg", []byte(fmt.Sprintf("InstanceType=OneSix\nname=Liko %s r%d\n", p.ID, p.Revision))); err != nil {
		return err
	}
	if err = write("mmc-pack.json", encoded); err != nil {
		return err
	}
	for _, mod := range c.Mods {
		if mod.Side == "server" {
			continue
		}
		if err = ctx.Err(); err != nil {
			return err
		}
		modPath, err := files.Verify(mod.SHA256)
		if err != nil {
			return fmt.Errorf("%s: %w", mod.FileName, err)
		}
		file, err := os.Open(modPath)
		if err != nil {
			return err
		}
		entry, err := z.Create(path.Join("minecraft/mods", mod.FileName))
		if err == nil {
			_, err = io.Copy(entry, file)
		}
		closeErr := file.Close()
		if err != nil {
			return err
		}
		if closeErr != nil {
			return closeErr
		}
	}
	return z.Close()
}
