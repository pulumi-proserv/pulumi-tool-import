// Copyright 2016-2026, Pulumi Corporation.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package azurenative

import (
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// Loader returns the metadata for an exact provider version. It reads a
// gzipped copy from CacheDir, or extracts the metadata from the installed
// plugin binary under PluginDir and caches it.
type Loader struct {
	CacheDir  string // <user cache>/pulumi-tool-import/azure-native by default
	PluginDir string // $PULUMI_HOME/plugins by default

	mu     sync.Mutex
	loaded map[string]*Metadata
}

// NewLoader uses the default cache and plugin directories.
func NewLoader() *Loader {
	l := &Loader{}
	if dir, err := os.UserCacheDir(); err == nil {
		l.CacheDir = filepath.Join(dir, "pulumi-tool-import", "azure-native")
	}
	home := os.Getenv("PULUMI_HOME")
	if home == "" {
		if h, err := os.UserHomeDir(); err == nil {
			home = filepath.Join(h, ".pulumi")
		}
	}
	if home != "" {
		l.PluginDir = filepath.Join(home, "plugins")
	}
	return l
}

// Load returns the metadata for version, e.g. "3.27.0".
func (l *Loader) Load(version string) (*Metadata, error) {
	version = strings.TrimPrefix(version, "v")
	if version == "" {
		return nil, errors.New("azure-native metadata: provider version is required")
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if m, ok := l.loaded[version]; ok {
		return m, nil
	}
	m, err := l.load(version)
	if err != nil {
		return nil, err
	}
	if l.loaded == nil {
		l.loaded = map[string]*Metadata{}
	}
	l.loaded[version] = m
	return m, nil
}

func (l *Loader) cachePath(version string) string {
	if l.CacheDir == "" {
		return ""
	}
	return filepath.Join(l.CacheDir, version, "metadata.json.gz")
}

func (l *Loader) load(version string) (*Metadata, error) {
	if p := l.cachePath(version); p != "" {
		m, err := readCache(p)
		if err == nil {
			return m, nil
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("reading cached azure-native %s metadata: %w", version, err)
		}
	}
	bin := l.pluginBinary(version)
	data, err := os.ReadFile(bin)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("azure-native %s plugin not installed (looked for %s); "+
				"install it with \"pulumi plugin install resource azure-native %s\"", version, bin, version)
		}
		return nil, err
	}
	m, err := ExtractFromBinary(data)
	if err != nil {
		return nil, fmt.Errorf("azure-native %s: %w", version, err)
	}
	if p := l.cachePath(version); p != "" {
		// A cache write failure only costs a re-extraction next time.
		_ = writeCache(p, m)
	}
	return m, nil
}

func (l *Loader) pluginBinary(version string) string {
	name := "pulumi-resource-azure-native"
	if os.PathSeparator == '\\' {
		name += ".exe"
	}
	return filepath.Join(l.PluginDir, "resource-azure-native-v"+version, name)
}

func readCache(path string) (*Metadata, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	zr, err := gzip.NewReader(f)
	if err != nil {
		return nil, err
	}
	defer zr.Close()
	var m Metadata
	if err := json.NewDecoder(zr).Decode(&m); err != nil {
		return nil, err
	}
	return &m, nil
}

func writeCache(path string, m *Metadata) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".metadata-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	zw := gzip.NewWriter(tmp)
	if err := json.NewEncoder(zw).Encode(m); err != nil {
		tmp.Close()
		return err
	}
	if err := zw.Close(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
