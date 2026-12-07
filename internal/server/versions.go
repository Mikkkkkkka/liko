package server

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"sync"
	"time"
)

type versionEntry struct {
	Version     string    `json:"version"`
	Type        string    `json:"type"`
	ReleaseTime time.Time `json:"releaseTime"`
	Requires    []struct {
		UID    string `json:"uid"`
		Equals string `json:"equals"`
	} `json:"requires"`
}
type versionCatalog struct {
	Minecraft []string            `json:"minecraft"`
	NeoForge  map[string][]string `json:"neoforge"`
}
type versionSource struct {
	mu     sync.Mutex
	client *http.Client
	url    string
	cached versionCatalog
	loaded time.Time
}

func newVersionSource() *versionSource {
	return &versionSource{client: &http.Client{Timeout: 10 * time.Second}, url: "https://meta.prismlauncher.org/v1/net.neoforged/index.json"}
}
func (s *versionSource) get() (versionCatalog, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if time.Since(s.loaded) < time.Hour && s.cached.NeoForge != nil {
		return s.cached, nil
	}
	resp, err := s.client.Get(s.url)
	if err == nil {
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			err = fmt.Errorf("metadata status %d", resp.StatusCode)
		}
	}
	if err == nil {
		var data struct {
			Versions []versionEntry `json:"versions"`
		}
		err = json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&data)
		if err == nil {
			sort.SliceStable(data.Versions, func(i, j int) bool { return data.Versions[i].ReleaseTime.After(data.Versions[j].ReleaseTime) })
			result := versionCatalog{Minecraft: []string{}, NeoForge: map[string][]string{}}
			for _, v := range data.Versions {
				if v.Version == "" {
					continue
				}
				for _, req := range v.Requires {
					if req.UID != "net.minecraft" || req.Equals == "" {
						continue
					}
					if _, ok := result.NeoForge[req.Equals]; !ok {
						result.Minecraft = append(result.Minecraft, req.Equals)
					}
					result.NeoForge[req.Equals] = append(result.NeoForge[req.Equals], v.Version)
				}
			}
			if len(result.Minecraft) == 0 {
				err = fmt.Errorf("empty metadata")
			} else {
				s.cached = result
				s.loaded = time.Now()
				return result, nil
			}
		}
	}
	if s.cached.NeoForge != nil {
		return s.cached, nil
	}
	return versionCatalog{}, err
}
